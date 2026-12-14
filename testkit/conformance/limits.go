//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// groupLimits: body limits answer 413, the strict bucket answers 429 with Retry-After.
func groupLimits(t *testing.T, h *harness) {
	admin := h.admin(t)
	t.Run("body", func(t *testing.T) {
		big := map[string]string{"email": "x@example.test", "note": strings.Repeat("a", 300<<10)}
		if a := h.call(t, admin, "POST", "/api/v1/allowlist", big, true); a.status != http.StatusRequestEntityTooLarge || a.str("type") != h.base+"/problems/payload-too-large" {
			t.Errorf("JSON over 256 KiB: %d %s", a.status, a.body[:min(200, len(a.body))])
		}
		reg := map[string]any{"client_name": "x", "redirect_uris": []string{agentRedirect}, "pad": strings.Repeat("a", 65<<10)}
		if a := h.call(t, h.client(), "POST", "/oauth/register", reg, false); a.status != http.StatusRequestEntityTooLarge {
			t.Errorf("registration over 64 KiB: %d", a.status)
		}
		if a := h.form(t, h.client(), "/oauth/token", url.Values{"pad": {strings.Repeat("a", 17<<10)}}); a.status != http.StatusRequestEntityTooLarge {
			t.Errorf("form over 16 KiB: %d", a.status)
		}
		if h.tg.DeviceClient != "" {
			if a := h.form(t, h.client(), "/oauth/device/authorize", url.Values{"client_id": {h.tg.DeviceClient}, "pad": {strings.Repeat("a", 5<<10)}}); a.status != http.StatusRequestEntityTooLarge {
				t.Errorf("device authorization over 4 KiB: %d", a.status)
			}
		}
	})
	t.Run("strict_bucket", func(t *testing.T) {
		c := h.client()
		for i := range 500 {
			req, _ := http.NewRequest(http.MethodGet, h.base+"/auth/login", nil) //nolint:noctx // test client
			a := h.do(t, c, req)
			if a.status == http.StatusTooManyRequests {
				if a.header.Get("Retry-After") == "" || a.str("type") != h.base+"/problems/rate-limited" {
					t.Fatalf("429 without Retry-After or problem: %v %s", a.header, a.body)
				}
				return
			}
			if i == 499 {
				t.Fatal("no 429 after 500 sign-in starts from one address")
			}
		}
	})
}
