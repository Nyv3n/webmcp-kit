package conformance

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// groupSignIn: sign-in outcomes, refusal pages, binding and reset, return path.
func groupSignIn(t *testing.T, h *harness) {
	t.Run("success", func(t *testing.T) {
		if err := h.tg.Seed.AllowList("bob@example.test", false); err != nil {
			t.Fatal(err)
		}
		r := h.signIn(t, h.client(), "bob@example.test", "/#/somewhere?x=1")
		drain(r)
		if r.StatusCode != http.StatusFound || r.Header.Get("Location") != h.base+"/#/somewhere?x=1" {
			t.Fatalf("answer %d, Location %q", r.StatusCode, r.Header.Get("Location"))
		}
		if cookieNamed(r, "_session") == nil {
			t.Fatal("no session cookie")
		}
		if c := cookieNamed(r, "_login"); c == nil || c.MaxAge >= 0 {
			t.Fatal("login cookie not cleared")
		}
	})
	t.Run("refusals", func(t *testing.T) {
		for _, x := range []struct{ person, text string }{
			{"mallory@example.test", "Ask an admin to add mallory@example.test."}, // email not verified
			{"carol@example.test", "Ask an admin to add carol@example.test."},     // not on the list
		} {
			r := h.signIn(t, h.client(), x.person, "/")
			b := readBody(r)
			if r.StatusCode != http.StatusForbidden || !strings.Contains(b, "Access not granted") || !strings.Contains(b, x.text) ||
				r.Header.Get("Cache-Control") != "no-store" || cookieNamed(r, "_session") != nil {
				t.Fatalf("%s: %d\n%s", x.person, r.StatusCode, b)
			}
		}
	})
	t.Run("pages", func(t *testing.T) {
		c := h.client()
		r, _ := c.Get(h.base + "/auth/callback?state=x&code=y")
		b := readBody(r)
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(b, "Sign-in expired") || !strings.Contains(b, `href="/auth/login?return_to=%2F"`) {
			t.Fatalf("no login cookie: %d\n%s", r.StatusCode, b)
		}
		r, _ = c.Get(h.base + "/auth/login?return_to=" + url.QueryEscape("/back"))
		drain(r)
		r, _ = c.Get(h.base + "/auth/callback?error=access_denied&state=x")
		b = readBody(r)
		if r.StatusCode != http.StatusUnauthorized || !strings.Contains(b, "Sign-in cancelled") || strings.Contains(b, "access_denied") ||
			!strings.Contains(b, `href="/auth/login?return_to=%2Fback"`) {
			t.Fatalf("provider error: %d\n%s", r.StatusCode, b)
		}
		low := strings.ToLower(b)
		if strings.Count(low, "<script") != strings.Count(low, `<script src="/_kit/`) {
			t.Fatal("result page has an inline or foreign script")
		}
		for _, bad := range []string{"<style", " style=", " onload=", " onclick="} {
			if strings.Contains(low, bad) {
				t.Fatalf("result page contains %q", bad)
			}
		}
	})
	t.Run("return_path", func(t *testing.T) {
		if err := h.tg.Seed.AllowList("bob@example.test", false); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"//evil.test", "/\\evil.test", "https://evil.test", "/%2F%2Fevil.test", "/" + strings.Repeat("a", 600)} {
			r := h.signIn(t, h.client(), "bob@example.test", bad)
			drain(r)
			if r.Header.Get("Location") != h.base+"/" {
				t.Errorf("return_to %q led to %q", bad, r.Header.Get("Location"))
			}
		}
	})
	t.Run("binding", func(t *testing.T) {
		admin := h.admin(t)
		if err := h.tg.Seed.AllowList("carol@example.test", false); err != nil {
			t.Fatal(err)
		}
		drain(h.signIn(t, h.client(), "carol@example.test", "/"))
		h.tg.IDP.Tamper(func(c map[string]any) {
			if c["email"] == "carol@example.test" {
				c["sub"] = "rebound-subject"
			}
		})
		defer h.tg.IDP.Tamper(nil)
		r := h.signIn(t, h.client(), "carol@example.test", "/")
		b := readBody(r)
		if r.StatusCode != http.StatusForbidden || !strings.Contains(b, "Ask an admin to reset your sign-in.") {
			t.Fatalf("issuer mismatch: %d\n%s", r.StatusCode, b)
		}
		if a := h.call(t, admin, "POST", "/api/v1/allowlist/carol@example.test/binding-reset", nil, true); a.status != http.StatusNoContent {
			t.Fatalf("binding reset: %d %s", a.status, a.body)
		}
		r = h.signIn(t, h.client(), "carol@example.test", "/")
		drain(r)
		if r.StatusCode != http.StatusFound {
			t.Fatalf("after reset: %d", r.StatusCode)
		}
		h.tg.IDP.Tamper(func(c map[string]any) {
			if c["email"] == "carol@example.test" {
				c["sub"] = "third-subject"
			}
		})
		r = h.signIn(t, h.client(), "carol@example.test", "/")
		drain(r)
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("reset not consumed: %d", r.StatusCode)
		}
	})
}
