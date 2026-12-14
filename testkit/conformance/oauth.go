//go:build !webmcpkit_production

package conformance

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const agentRedirect = "http://127.0.0.1:3999/callback"

// discovery reads the resource path and a scope from the metadata documents: the bare resource
// metadata document, or with a ResourceSeeder the metadata of the resource seeded for email.
func (h *harness) discovery(t *testing.T, email string) (resourcePath, scope string) {
	t.Helper()
	c := h.client()
	if path, ok := h.seededResource(t, email); ok {
		return path, h.resourceScope(t, c, path)
	}
	rm := h.call(t, c, "GET", "/.well-known/oauth-protected-resource", nil, false)
	res := rm.str("resource")
	if rm.status != 200 || !strings.HasPrefix(res, h.base+"/") {
		t.Fatalf("resource metadata: %d %s", rm.status, rm.body)
	}
	as := h.call(t, c, "GET", "/.well-known/oauth-authorization-server", nil, false)
	scopes, _ := as.json["scopes_supported"].([]any)
	if len(scopes) > 0 {
		scope, _ = scopes[0].(string)
	}
	return strings.TrimPrefix(res, h.base), scope
}

// resourceScope checks the metadata of the resource at path (RFC 9728: the path appended to
// /.well-known/oauth-protected-resource) and returns its first scope.
func (h *harness) resourceScope(t *testing.T, c *http.Client, path string) string {
	t.Helper()
	rm := h.call(t, c, "GET", "/.well-known/oauth-protected-resource"+path, nil, false)
	if rm.status != 200 || rm.str("resource") != h.base+path {
		t.Fatalf("resource metadata of %s: %d %s", path, rm.status, rm.body)
	}
	if as, _ := rm.json["authorization_servers"].([]any); len(as) == 0 || as[0] != h.base {
		t.Fatalf("resource metadata of %s: authorization_servers %v, want [%s]", path, rm.json["authorization_servers"], h.base)
	}
	scopes, _ := rm.json["scopes_supported"].([]any)
	if len(scopes) == 0 {
		t.Fatalf("resource metadata of %s names no scopes_supported", path)
	}
	scope, _ := scopes[0].(string)
	return scope
}

func pkce() (verifier, challenge string) {
	verifier = rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

type agentTokens struct{ client, access, refresh, resourcePath string }

// agent registers a client and approves it as the signed-in person email behind browser.
func (h *harness) agent(t *testing.T, browser *http.Client, email string) agentTokens {
	t.Helper()
	path, scope := h.discovery(t, email)
	reg := h.call(t, h.client(), "POST", "/oauth/register", map[string]any{"client_name": "Conformance agent", "redirect_uris": []string{agentRedirect}}, false)
	client := reg.str("client_id")
	if reg.status != http.StatusCreated || client == "" {
		t.Fatalf("register: %d %s", reg.status, reg.body)
	}
	verifier, challenge := pkce()
	q := url.Values{"response_type": {"code"}, "client_id": {client}, "redirect_uri": {agentRedirect}, "code_challenge": {challenge},
		"code_challenge_method": {"S256"}, "state": {"conf"}, "resource": {h.base + path}, "scope": {scope}}
	a := h.call(t, browser, "GET", "/oauth/authorize?"+q.Encode(), nil, false)
	if a.status != http.StatusFound || a.header.Get("Location") != "/#/authorize?"+q.Encode() {
		t.Fatalf("authorize: %d %q", a.status, a.header.Get("Location"))
	}
	if r := h.call(t, browser, "GET", "/api/v1/oauth/request?"+q.Encode(), nil, false); r.status != 200 {
		t.Fatalf("consent request: %d %s", r.status, r.body)
	}
	ap := h.call(t, browser, "POST", "/api/v1/oauth/approve", map[string]string{"query": q.Encode()}, true)
	to, err := url.Parse(ap.str("redirect_to"))
	if ap.status != 200 || err != nil || to.Query().Get("code") == "" || to.Query().Get("state") != "conf" || to.Query().Get("iss") != h.base {
		t.Fatalf("approve: %d %s", ap.status, ap.body)
	}
	tok := h.form(t, h.client(), "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {to.Query().Get("code")},
		"client_id": {client}, "redirect_uri": {agentRedirect}, "code_verifier": {verifier}, "resource": {h.base + path}})
	if tok.status != 200 || tok.str("token_type") != "Bearer" || tok.json["expires_in"] != float64(3600) || tok.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("token: %d %s", tok.status, tok.body)
	}
	return agentTokens{client: client, access: tok.str("access_token"), refresh: tok.str("refresh_token"), resourcePath: path}
}

// resource calls the resource path with an MCP initialize request.
func (h *harness) resource(t *testing.T, path, bearer string) answer {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"conformance","version":"1"}}}`
	req, _ := http.NewRequest(http.MethodPost, h.base+path, strings.NewReader(body)) //nolint:noctx // test client
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return h.do(t, h.client(), req)
}

// groupOAuth: the full agent flow, refresh rotation and reuse, revocation.
func groupOAuth(t *testing.T, h *harness) {
	const grace = "grace@example.test"
	if err := h.tg.Seed.AllowList(grace, false); err != nil {
		t.Fatal(err)
	}
	browser := h.client()
	h.signIn(t, browser, grace, "/")
	t.Run("metadata", func(t *testing.T) {
		as := h.call(t, h.client(), "GET", "/.well-known/oauth-authorization-server", nil, false)
		for k, v := range map[string]string{"issuer": h.base, "token_endpoint": h.base + "/oauth/token", "revocation_endpoint": h.base + "/oauth/revoke",
			"registration_endpoint": h.base + "/oauth/register", "device_authorization_endpoint": h.base + "/oauth/device/authorize"} {
			if as.str(k) != v {
				t.Errorf("%s = %q", k, as.str(k))
			}
		}
	})
	t.Run("agent_flow", func(t *testing.T) {
		ag := h.agent(t, browser, grace)
		a := h.resource(t, ag.resourcePath, "")
		if a.status != http.StatusUnauthorized || !strings.Contains(a.header.Get("WWW-Authenticate"), "resource_metadata=") {
			t.Fatalf("resource without token: %d %v", a.status, a.header)
		}
		if a := h.resource(t, ag.resourcePath, ag.access); a.status != 200 {
			t.Fatalf("resource with token: %d %s", a.status, a.body)
		}
		ag2 := h.call(t, browser, "GET", "/api/v1/agents", nil, false)
		if items, _ := ag2.json["items"].([]any); ag2.status != 200 || len(items) == 0 {
			t.Fatalf("agents: %d %s", ag2.status, ag2.body)
		}
	})
	t.Run("mcp_protocols", func(t *testing.T) {
		ag := h.agent(t, browser, grace)
		for _, version := range mcpProtocols {
			t.Run(version, func(t *testing.T) { h.mcpSession(t, ag.resourcePath, ag.access, version) })
		}
	})
	t.Run("refresh_reuse", func(t *testing.T) {
		ag := h.agent(t, browser, grace)
		r := h.form(t, h.client(), "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {ag.refresh}, "client_id": {ag.client}})
		if r.status != 200 || r.str("refresh_token") == ag.refresh {
			t.Fatalf("rotate: %d %s", r.status, r.body)
		}
		newAccess := r.str("access_token")
		if a := h.resource(t, ag.resourcePath, newAccess); a.status != 200 {
			t.Fatalf("rotated access: %d", a.status)
		}
		reuse := h.form(t, h.client(), "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {ag.refresh}, "client_id": {ag.client}})
		if reuse.str("error") != "invalid_grant" {
			t.Fatalf("reuse: %d %s", reuse.status, reuse.body)
		}
		if a := h.resource(t, ag.resourcePath, newAccess); a.status != http.StatusUnauthorized {
			t.Fatalf("grant survived refresh reuse: %d", a.status)
		}
	})
	t.Run("revoke", func(t *testing.T) {
		ag := h.agent(t, browser, grace)
		if a := h.form(t, h.client(), "/oauth/revoke", url.Values{"token": {ag.access}}); a.status != 200 {
			t.Fatalf("revoke: %d", a.status)
		}
		if a := h.form(t, h.client(), "/oauth/revoke", url.Values{"token": {"unknown"}}); a.status != 200 {
			t.Fatalf("revoke unknown: %d", a.status)
		}
		if a := h.resource(t, ag.resourcePath, ag.access); a.status != http.StatusUnauthorized {
			t.Fatalf("revoked token works: %d", a.status)
		}
		ag = h.agent(t, browser, grace)
		list := h.call(t, browser, "GET", "/api/v1/agents", nil, false)
		items, _ := list.json["items"].([]any)
		var id float64
		for _, x := range items {
			if v, ok := x.(map[string]any)["id"].(float64); ok && v > id {
				id = v
			}
		}
		if a := h.call(t, browser, "DELETE", "/api/v1/agents/"+itoa(int64(id)), nil, true); a.status != http.StatusNoContent {
			t.Fatalf("delete agent: %d %s", a.status, a.body)
		}
		if a := h.resource(t, ag.resourcePath, ag.access); a.status != http.StatusUnauthorized {
			t.Fatalf("deleted agent works: %d", a.status)
		}
	})
	t.Run("unverified_redirect", func(t *testing.T) {
		q := url.Values{"response_type": {"code"}, "client_id": {"no-such-client"}, "redirect_uri": {"https://evil.test/cb"}}
		if a := h.call(t, browser, "GET", "/oauth/authorize?"+q.Encode(), nil, false); a.status != http.StatusBadRequest || a.header.Get("Location") != "" {
			t.Fatalf("unknown client: %d %q", a.status, a.header.Get("Location"))
		}
	})
}
