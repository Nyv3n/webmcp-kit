//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"strings"
	"testing"
)

// groupSessions: cookie attributes, unknown cookies, logout.
func groupSessions(t *testing.T, h *harness) {
	if err := h.tg.Seed.AllowList("bob@example.test", false); err != nil {
		t.Fatal(err)
	}
	secure := strings.HasPrefix(h.base, "https://")
	t.Run("cookie", func(t *testing.T) {
		r := h.signIn(t, h.client(), "bob@example.test", "/")
		c := cookieNamed(r, "_session")
		if c == nil {
			t.Fatal("no session cookie")
		}
		if secure != strings.HasPrefix(c.Name, "__Host-") || c.Secure != secure || !c.HttpOnly || c.Path != "/" ||
			c.SameSite != http.SameSiteLaxMode || c.Domain != "" || c.MaxAge <= 0 {
			t.Fatalf("cookie %+v", c)
		}
		if k, _, err := h.tg.Tokens.Parse(c.Value); err != nil || k != "session" {
			t.Fatalf("cookie value is not a session credential: %v", err)
		}
	})
	t.Run("unknown_cookie", func(t *testing.T) {
		r := h.signIn(t, h.client(), "bob@example.test", "/")
		name := cookieNamed(r, "_session").Name
		forged, _, _ := h.tg.Tokens.New("session")
		req, _ := http.NewRequest(http.MethodGet, h.base+"/api/v1/me", nil) //nolint:noctx // test client
		req.AddCookie(&http.Cookie{Name: name, Value: forged})              //nolint:gosec // G124: a forged request cookie, not a cookie that is set
		a := h.do(t, h.client(), req)
		if a.status != http.StatusUnauthorized {
			t.Fatalf("unknown session: %d", a.status)
		}
		expired := false
		for _, c := range a.resp.Cookies() {
			if c.Name == name && c.MaxAge < 0 {
				expired = true
			}
		}
		if !expired {
			t.Fatal("unknown session cookie not expired in the answer")
		}
	})
	t.Run("logout", func(t *testing.T) {
		c := h.client()
		old := cookieNamed(h.signIn(t, c, "bob@example.test", "/"), "_session")
		if old == nil {
			t.Fatal("no session cookie")
		}
		if a := h.call(t, c, "GET", "/api/v1/me", nil, false); a.status != 200 || a.header.Get("Cache-Control") != "no-store" {
			t.Fatalf("me: %d", a.status)
		}
		a := h.call(t, c, "POST", "/auth/logout", nil, true)
		if a.status != http.StatusNoContent {
			t.Fatalf("logout: %d %s", a.status, a.body)
		}
		if a := h.call(t, c, "GET", "/api/v1/me", nil, false); a.status != http.StatusUnauthorized {
			t.Fatalf("me after logout: %d", a.status)
		}
		// The browser drops the expired cookie, but the server must end the session too: the old cookie,
		// sent again by a client that kept it, is refused.
		req, _ := http.NewRequest(http.MethodGet, h.base+"/api/v1/me", nil) //nolint:noctx // test client
		req.AddCookie(&http.Cookie{Name: old.Name, Value: old.Value})       //nolint:gosec // G124: a replayed request cookie, not a cookie that is set
		if a := h.do(t, h.client(), req); a.status != http.StatusUnauthorized {
			t.Fatalf("old session cookie after logout: %d, want 401 (the session must end on the server)", a.status)
		}
		if a := h.call(t, h.client(), "POST", "/auth/logout", nil, false); a.status != http.StatusUnauthorized {
			t.Fatalf("logout without session: %d", a.status)
		}
	})
	t.Run("me", func(t *testing.T) {
		c := h.client()
		h.signIn(t, c, "bob@example.test", "/")
		a := h.call(t, c, "GET", "/api/v1/me", nil, false)
		acc, _ := a.json["account"].(map[string]any)
		if acc == nil || acc["email"] != "bob@example.test" || acc["id"] == nil || acc["name"] == nil || acc["admin"] != false || a.str("csrf_token") == "" {
			t.Fatalf("me: %s", a.body)
		}
	})
}
