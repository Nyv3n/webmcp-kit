//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"testing"
)

// groupProblems: RFC 9457 answers with type, title, status and request id.
func groupProblems(t *testing.T, h *harness) {
	a := h.call(t, h.client(), "GET", "/api/v1/me", nil, false)
	if a.status != http.StatusUnauthorized || a.header.Get("Content-Type") != "application/problem+json" ||
		a.header.Get("Cache-Control") != "no-store" || a.str("type") != h.base+"/problems/unauthorized" ||
		a.str("title") == "" || a.json["status"] != float64(401) || a.str("request_id") == "" ||
		a.str("request_id") != a.header.Get("X-Request-ID") || a.header.Get("WWW-Authenticate") == "" {
		t.Fatalf("401 problem: %d %v %s", a.status, a.header, a.body)
	}
	admin := h.admin(t)
	a = h.call(t, admin, "POST", "/api/v1/allowlist", map[string]string{"email": "x"}, true)
	if a.status != http.StatusUnprocessableEntity || a.str("type") != h.base+"/problems/invalid-input" || a.str("field") != "email" ||
		a.str("rule") != "email-format" || a.str("detail") == "" {
		t.Fatalf("422 problem: %d %s", a.status, a.body)
	}
	a = h.call(t, admin, "POST", "/api/v1/allowlist", "not an object", true)
	if a.status != http.StatusUnprocessableEntity || a.str("type") != h.base+"/problems/invalid-input" {
		t.Fatalf("malformed body: %d %s", a.status, a.body)
	}
}
