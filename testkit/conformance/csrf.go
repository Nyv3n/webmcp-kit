//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"testing"
)

func sendTo(t *testing.T, h *harness, c *http.Client, method, path, origin, token string) answer {
	t.Helper()
	req, _ := http.NewRequest(method, h.base+path, nil) //nolint:noctx // test client
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("X-CSRF-Token", token)
	}
	return h.do(t, c, req)
}

// groupCSRF: exact Origin and the session-derived token on cookie requests that change state.
func groupCSRF(t *testing.T, h *harness) {
	if err := h.tg.Seed.AllowList("bob@example.test", false); err != nil {
		t.Fatal(err)
	}
	c := h.client()
	h.signIn(t, c, "bob@example.test", "/")
	tok := h.call(t, c, "GET", "/api/v1/me", nil, false).str("csrf_token")
	// Refusals are probed outside /auth/*, so the strict rate bucket of sign-in is not drained.
	send := func(origin, token string) answer { return sendTo(t, h, c, "DELETE", "/api/v1/agents/0", origin, token) }
	for _, origin := range []string{"", "null", "https://evil.test", h.base + ".evil.test"} {
		if a := send(origin, tok); a.status != http.StatusForbidden || a.str("rule") != "csrf-origin" {
			t.Errorf("origin %q: %d %s", origin, a.status, a.body)
		}
	}
	for _, bad := range []string{"", "AAAA", tok + "x"} {
		if a := send(h.base, bad); a.status != http.StatusForbidden || a.str("rule") != "csrf-token" {
			t.Errorf("token %q: %d %s", bad, a.status, a.body)
		}
	}
	// the token belongs to the session: another session's token fails
	other := h.client()
	h.signIn(t, other, "bob@example.test", "/")
	otherTok := h.call(t, other, "GET", "/api/v1/me", nil, false).str("csrf_token")
	if otherTok == tok {
		t.Fatal("two sessions share a CSRF token")
	}
	if a := send(h.base, otherTok); a.status != http.StatusForbidden {
		t.Fatalf("foreign token: %d", a.status)
	}
	if a := sendTo(t, h, c, "POST", "/auth/logout", h.base, tok); a.status != http.StatusNoContent {
		t.Fatalf("valid: %d %s", a.status, a.body)
	}
}
