//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"strings"
	"testing"
)

// securityHeaders are set on every answer.
var securityHeaders = map[string]string{
	"Content-Security-Policy": "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
		"form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'",
	"X-Content-Type-Options":     "nosniff",
	"Referrer-Policy":            "no-referrer",
	"X-Frame-Options":            "DENY",
	"Cross-Origin-Opener-Policy": "same-origin",
	"Permissions-Policy":         "geolocation=(), camera=(), microphone=()",
}

// groupHeaders: security headers on answers of every kind, HSTS only when hosted, no Server header.
func groupHeaders(t *testing.T, h *harness) {
	hosted := strings.HasPrefix(h.base, "https://")
	for _, x := range []struct{ method, path string }{
		{"GET", "/api/v1/healthz"}, {"GET", "/api/v1/me"}, {"POST", "/oauth/token"}, {"GET", "/auth/callback"}, {"GET", "/no/such/page"},
	} {
		req, _ := http.NewRequest(x.method, h.base+x.path, nil) //nolint:noctx // test client
		a := h.do(t, h.client(), req)
		for k, v := range securityHeaders {
			if got := a.header.Get(k); got != v {
				t.Errorf("%s %s: %s = %q", x.method, x.path, k, got)
			}
		}
		if hsts := a.header.Get("Strict-Transport-Security"); hosted != (hsts != "") {
			t.Errorf("%s %s: HSTS %q (hosted %v)", x.method, x.path, hsts, hosted)
		}
		if a.header.Get("Server") != "" {
			t.Errorf("%s %s: Server header %q", x.method, x.path, a.header.Get("Server"))
		}
	}
	if a := h.call(t, h.client(), "GET", "/api/v1/healthz", nil, false); a.header.Get("Cache-Control") != "no-store" {
		t.Errorf("API answer Cache-Control %q", a.header.Get("Cache-Control"))
	}
}
