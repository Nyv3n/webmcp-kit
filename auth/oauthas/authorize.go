package oauthas

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

const registerLimit = 64 << 10

// validRedirect accepts https URLs and plain-http loopback URLs, without fragment.
func validRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Fragment != "" || strings.Contains(raw, "#") || u.User != nil {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		if h == "localhost" {
			return true
		}
		ip := net.ParseIP(h)
		return ip != nil && ip.IsLoopback()
	}
	return false
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, registerLimit)
	var req struct {
		Name       string   `json:"client_name"`
		Redirects  []string `json:"redirect_uris"`
		AuthMethod string   `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			httpx.WriteProblem(w, r, err)
			return
		}
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "The body must be a JSON object.")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	switch {
	case req.Name == "" || utf8.RuneCountInString(req.Name) > 100:
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "client_name must have 1 to 100 characters.")
		return
	case len(req.Redirects) < 1 || len(req.Redirects) > 5:
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris must list 1 to 5 URIs.")
		return
	case req.AuthMethod != "" && req.AuthMethod != "none":
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "token_endpoint_auth_method must be none (public clients with PKCE).")
		return
	}
	for _, u := range req.Redirects {
		if !validRedirect(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri",
				"Each redirect URI must be https://… or http://127.0.0.1, localhost or [::1] with a port, without fragment; got "+u+".")
			return
		}
	}
	now := s.now()
	c := Client{ID: rand.Text(), Name: req.Name, RedirectURIs: req.Redirects, CreatedAt: now, LastUsedAt: now}
	full := false
	err := s.s.InTx(r.Context(), func(tx *sql.Tx) error {
		n, err := s.s.CountDynamicClients(r.Context(), tx)
		if err != nil {
			return err
		}
		if n >= s.o.ClientCap {
			ok, err := s.s.EvictClient(r.Context(), tx, now)
			if err != nil {
				return err
			}
			if !ok {
				full = true
				return nil
			}
		}
		return s.s.CreateClient(r.Context(), tx, c)
	})
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	if full {
		oauthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "Too many registered clients; try again later.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"client_id": c.ID, "client_name": c.Name, "redirect_uris": c.RedirectURIs, "client_id_issued_at": now.Unix(),
		"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"},
	})
}

// authRequest is a validated authorization request.
type authRequest struct {
	client   Client
	redirect string
	state    string
	resource Resource
	scope    string
	q        url.Values
}

// authError is a failure that goes back to the client's redirect URI.
type authError struct{ code, desc string }

// parseAuth validates q. A nil *authRequest with a nil authError means the client or redirect is
// unknown (never redirect).
func (s *Server) parseAuth(r *http.Request, q url.Values) (*authRequest, *authError) {
	c, err := s.s.Client(r.Context(), q.Get("client_id"))
	if err != nil || c.Static || !slices.Contains(c.RedirectURIs, q.Get("redirect_uri")) {
		return nil, nil
	}
	a := &authRequest{client: c, redirect: q.Get("redirect_uri"), state: q.Get("state"), q: q}
	if q.Get("response_type") != "code" {
		return a, &authError{"unsupported_response_type", "response_type must be code."}
	}
	if q.Get("code_challenge_method") != "S256" || len(q.Get("code_challenge")) < 43 || len(q.Get("code_challenge")) > 128 {
		return a, &authError{"invalid_request", "PKCE is required: code_challenge with code_challenge_method=S256."}
	}
	res := q.Get("resource")
	if res == "" && len(s.o.Resources) == 1 && s.o.ResourceFor == nil {
		res = s.o.Issuer + s.o.Resources[0].Path
	}
	var ok bool
	if a.resource, ok = s.resource(res); !ok {
		return a, &authError{"invalid_target", "resource must be the URL of one of this server's protected resources (" +
			s.o.Issuer + "/<path>, as named in the resource_metadata of its 401 answer); got " + strconv.Quote(res) + "."}
	}
	scopes := strings.Fields(q.Get("scope"))
	if len(scopes) == 0 {
		scopes = a.resource.Scopes
	}
	for _, sc := range scopes {
		if !slices.Contains(a.resource.Scopes, sc) {
			return a, &authError{"invalid_scope", "scope " + sc + " is not offered; offered: " + strings.Join(a.resource.Scopes, " ") + "."}
		}
	}
	a.scope = strings.Join(scopes, " ")
	return a, nil
}

func (s *Server) redirectTo(a *authRequest, v url.Values) string {
	u, _ := url.Parse(a.redirect)
	x := u.Query()
	for k, vs := range v {
		x[k] = vs
	}
	if a.state != "" {
		x.Set("state", a.state)
	}
	x.Set("iss", s.o.Issuer)
	u.RawQuery = x.Encode()
	return u.String()
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a, ae := s.parseAuth(r, q)
	if a == nil {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "bad-request", Rule: "client-redirect",
			Detail: "The client is unknown or the redirect_uri is not registered for it.", Suggestion: "register the client again"})
		return
	}
	if ae != nil {
		http.Redirect(w, r, s.redirectTo(a, url.Values{"error": {ae.code}, "error_description": {ae.desc}}), http.StatusFound) //nolint:gosec // registered redirect
		return
	}
	target := "/#/authorize?" + r.URL.RawQuery
	if _, ok := s.caller(r); !ok {
		http.Redirect(w, r, "/auth/login?return_to="+url.QueryEscape(target), http.StatusFound)
		return
	}
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: always a same-origin "/#/" path
}

// consentQuery reads and validates the authorization query of the consent REST.
func (s *Server) consentQuery(w http.ResponseWriter, r *http.Request, raw string) (*authRequest, bool) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "invalid-input", Field: "query", Rule: "query", Detail: "The authorization query is malformed."})
		return nil, false
	}
	a, ae := s.parseAuth(r, q)
	if a == nil {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "invalid-input", Field: "client_id", Rule: "client-redirect",
			Detail: "The client is unknown or the redirect_uri is not registered for it."})
		return nil, false
	}
	if ae != nil {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "invalid-input", Field: "query", Rule: ae.code, Detail: ae.desc})
		return nil, false
	}
	return a, true
}

func (s *Server) consentRequest(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.caller(r); !ok {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "Sign in first."})
		return
	}
	a, ok := s.consentQuery(w, r, r.URL.RawQuery)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"client":   map[string]string{"id": a.client.ID, "name": a.client.Name},
		"resource": s.o.Issuer + a.resource.Path, "resource_name": a.resource.Name, "scope": a.scope, "redirect_uri": a.redirect,
	})
}

func (s *Server) consentDecision(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := s.person(w, r)
		if !ok {
			return
		}
		var body struct {
			Query string `json:"query"`
		}
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		a, ok := s.consentQuery(w, r, body.Query)
		if !ok {
			return
		}
		if !approve {
			s.record(r.Context(), actorEntry(c, audit.AgentDeny, "client", a.client.Name, audit.OK, map[string]any{"client_id": a.client.ID}))
			httpx.WriteJSON(w, http.StatusOK, map[string]string{"redirect_to": s.redirectTo(a, url.Values{"error": {"access_denied"}})})
			return
		}
		plain, hash, err := s.o.Tokens.New(token.KindOAuthCode)
		if err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		now := s.now()
		resource := s.o.Issuer + a.resource.Path
		err = s.s.SaveConsent(r.Context(), nil, Consent{ClientID: a.client.ID, AccountID: c.AccountID, Resource: resource, Scope: a.scope, CreatedAt: now})
		if err == nil {
			err = s.s.CreateCode(r.Context(), Code{Hash: hash, ClientID: a.client.ID, AccountID: c.AccountID, RedirectURI: a.redirect,
				Challenge: a.q.Get("code_challenge"), Resource: resource, Scope: a.scope, ExpiresAt: now.Add(s.o.CodeTTL)})
		}
		if err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		s.record(r.Context(), actorEntry(c, audit.AgentApprove, "client", a.client.Name, audit.OK,
			map[string]any{"client_id": a.client.ID, "resource": resource, "scope": a.scope}))
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"redirect_to": s.redirectTo(a, url.Values{"code": {plain}})})
	}
}
