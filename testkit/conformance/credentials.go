//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var prefixRe = regexp.MustCompile(`^[a-z]{3}_$`)

// groupCredentials: credential format, registry, wrong kind per surface, redaction in logs.
func groupCredentials(t *testing.T, h *harness) {
	prefixes := h.tg.Tokens.Prefixes()
	t.Run("registry", func(t *testing.T) {
		seen := map[string]bool{}
		for _, k := range kitKinds {
			if _, ok := prefixes[k]; !ok {
				t.Errorf("kit kind %s has no prefix", k)
			}
		}
		for k, p := range prefixes {
			if !prefixRe.MatchString(p) || seen[p] {
				t.Errorf("kind %s: prefix %q malformed or repeated", k, p)
			}
			seen[p] = true
		}
	})
	const ivan = "ivan@example.test"
	if err := h.tg.Seed.AllowList(ivan, false); err != nil {
		t.Fatal(err)
	}
	browser := h.client()
	r := h.signIn(t, browser, ivan, "/")
	sessionValue := cookieNamed(r, "_session").Value
	ag := h.agent(t, browser, ivan)
	t.Run("format", func(t *testing.T) {
		for _, v := range []string{sessionValue, ag.access, ag.refresh} {
			if len(v) != 47 {
				t.Errorf("credential %s… has %d characters, want 47", v[:4], len(v))
			}
		}
	})
	t.Run("wrong_kind", func(t *testing.T) {
		cases := []struct{ name, path, tok string }{
			{"session as bearer", "/api/v1/me", sessionValue},
			{"refresh on resource", ag.resourcePath, ag.refresh},
			{"access outside resource", "/api/v1/agents", ag.access},
			{"garbage", "/api/v1/me", "not-a-credential"},
			{"unknown prefix", "/api/v1/me", "zzz_" + strings.Repeat("A", 43)},
		}
		for _, c := range cases {
			var a answer
			if c.path == ag.resourcePath {
				a = h.resource(t, c.path, c.tok)
			} else {
				a = h.call(t, h.bearerClient(c.tok), "GET", c.path, nil, false)
			}
			if a.status != http.StatusUnauthorized {
				t.Errorf("%s: %d %s", c.name, a.status, a.body)
			}
			if c.path != ag.resourcePath && a.str("rule") != "token-format" && c.name != "access outside resource" {
				t.Errorf("%s: rule %q, want token-format", c.name, a.str("rule"))
			}
		}
	})
	t.Run("redaction", func(t *testing.T) {
		if h.tg.Logs == nil {
			t.Skip("no Logs function")
		}
		_ = h.call(t, h.bearerClient(ag.access), "GET", "/api/v1/me?token="+ag.refresh, nil, false)
		logs := h.tg.Logs()
		for _, v := range []string{sessionValue, ag.access, ag.refresh} {
			if strings.Contains(logs, v) {
				t.Errorf("credential %s… appears in the log", v[:4])
			}
		}
	})
}
