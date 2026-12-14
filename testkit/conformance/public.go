//go:build !webmcpkit_production

package conformance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Nyv3n/webmcp-kit/httpx"
)

var wildcard = regexp.MustCompile(`\{[^}]*\}`)

// groupPublic: every route of the app answers anonymous callers with 401 unless it is on the fixed kit
// list or the app's declared list.
func groupPublic(t *testing.T, h *harness) {
	public := http.NewServeMux()
	for _, r := range append(kitPublic(), h.tg.Public...) {
		p := r.Pattern
		if r.Method != "" {
			p = r.Method + " " + p
		}
		public.HandleFunc(p, func(http.ResponseWriter, *http.Request) {})
	}
	isPublic := func(method, path string) bool {
		_, pat := public.Handler(httptest.NewRequestWithContext(context.Background(), method, path, nil))
		return pat != ""
	}
	probes := append([]httpx.Route{
		{Method: "GET", Pattern: "/api/v1/me"}, {Method: "GET", Pattern: "/api/v1/allowlist"}, {Method: "GET", Pattern: "/api/v1/agents"},
		{Method: "GET", Pattern: "/api/v1/audit"}, {Method: "POST", Pattern: "/auth/logout"}, {Method: "GET", Pattern: "/api/v1/oauth/request"},
		{Method: "POST", Pattern: "/api/v1/oauth/approve"}, {Method: "DELETE", Pattern: "/api/v1/allowlist/x@example.test"},
		{Method: "GET", Pattern: "/api/v1/device/BCDF-GHJK"},
	}, h.tg.Routes...)
	if len(h.tg.Routes) == 0 {
		t.Error("Target.Routes is empty: pass httpx.Routes(mux) so every route is checked")
	}
	for _, r := range probes {
		method := r.Method
		if method == "" {
			method = "GET"
		}
		path := wildcard.ReplaceAllString(r.Pattern, "x")
		if strings.HasSuffix(path, "/") && path != "/" {
			path += "probe"
		}
		if isPublic(method, path) {
			continue
		}
		req, _ := http.NewRequest(method, h.base+path, nil) //nolint:noctx // test client
		a := h.do(t, h.client(), req)
		if a.status == http.StatusUnauthorized {
			continue
		}
		if method == "GET" && a.status == http.StatusFound && strings.HasPrefix(a.header.Get("Location"), "/auth/login?return_to=") {
			continue // browser route: sends anonymous people to sign-in, shows no data
		}
		t.Errorf("anonymous %s %s answered %d; only the documented public routes may answer without credentials", method, path, a.status)
	}
	public200 := []string{"/api/v1/healthz", "/api/v1/readyz", "/.well-known/oauth-authorization-server"}
	if _, ok := h.tg.Seed.(ResourceSeeder); !ok {
		public200 = append(public200, "/.well-known/oauth-protected-resource")
	}
	for _, p := range public200 {
		if a := h.call(t, h.client(), "GET", p, nil, false); a.status != 200 {
			t.Errorf("public %s: %d", p, a.status)
		}
	}
	// The tab icon is public, so the sign-in page and a signed-out browser get it (webassets.FaviconHandler).
	for _, p := range []string{"/favicon.svg", "/favicon.ico"} {
		if a := h.call(t, h.client(), "GET", p, nil, false); a.status != 200 || a.header.Get("Content-Type") != "image/svg+xml" {
			t.Errorf("public %s: %d %q; mount webassets.FaviconHandler(logo) at GET /favicon.svg and GET /favicon.ico",
				p, a.status, a.header.Get("Content-Type"))
		}
	}
	if _, ok := h.tg.Seed.(ResourceSeeder); ok {
		h.admin(t)
		path, _ := h.seededResource(t, h.tg.AdminEmail)
		h.resourceScope(t, h.client(), path) // anonymous: the resource's own metadata is public
	}
}
