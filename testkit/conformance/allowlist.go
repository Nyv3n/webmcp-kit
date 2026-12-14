//go:build !webmcpkit_production

package conformance

import (
	"fmt"
	"net/http"
	"testing"
)

// groupAllowList: the allow-list REST, the removal cascade across kit and app kinds, impact equals ended.
func groupAllowList(t *testing.T, h *harness) {
	admin := h.admin(t)
	t.Run("rest", func(t *testing.T) {
		a := h.call(t, admin, "POST", "/api/v1/allowlist", map[string]string{"email": "Dave@Example.test", "note": "n"}, true)
		if a.status != http.StatusCreated || a.str("email") != "dave@example.test" || a.str("source") == "" {
			t.Fatalf("add: %d %s", a.status, a.body)
		}
		if a := h.call(t, admin, "POST", "/api/v1/allowlist", map[string]string{"email": "dave@example.test"}, true); a.status != http.StatusConflict || a.str("rule") != "already-listed" {
			t.Fatalf("duplicate: %d %s", a.status, a.body)
		}
		if a := h.call(t, admin, "POST", "/api/v1/allowlist", map[string]string{"email": "not an email"}, true); a.status != http.StatusUnprocessableEntity ||
			a.str("rule") != "email-format" || a.str("field") != "email" {
			t.Fatalf("format: %d %s", a.status, a.body)
		}
		a = h.call(t, admin, "GET", "/api/v1/allowlist?q=dave", nil, false)
		items, _ := a.json["items"].([]any)
		if a.status != 200 || len(items) != 1 {
			t.Fatalf("list: %d %s", a.status, a.body)
		}
		if a := h.call(t, admin, "GET", "/api/v1/allowlist/nobody@example.test/impact", nil, false); a.status != http.StatusNotFound {
			t.Fatalf("impact of unknown: %d", a.status)
		}
		if a := h.call(t, admin, "DELETE", "/api/v1/allowlist/"+h.tg.AdminEmail, nil, true); a.status != http.StatusConflict || a.str("rule") != "last-admin" {
			t.Fatalf("removing the only admin: %d %s", a.status, a.body)
		}
		bob := h.client()
		if err := h.tg.Seed.AllowList("dave@example.test", false); err != nil {
			t.Fatal(err)
		}
		h.signIn(t, bob, "dave@example.test", "/")
		if a := h.call(t, bob, "GET", "/api/v1/allowlist", nil, false); a.status != http.StatusForbidden {
			t.Fatalf("non-admin list: %d", a.status)
		}
	})
	t.Run("cascade", func(t *testing.T) {
		email := "erin@example.test"
		if err := h.tg.Seed.AllowList(email, false); err != nil {
			t.Fatal(err)
		}
		erin := h.client()
		h.signIn(t, erin, email, "/")
		creds := map[string]string{}
		for _, k := range h.tg.AppKinds {
			c, err := h.tg.Seed.AppCredential(k, email)
			if err != nil {
				t.Fatalf("seed %s: %v", k, err)
			}
			creds[string(k)] = c
		}
		if h.tg.AppProbe != "" {
			for k, c := range creds {
				if a := h.call(t, h.bearerClient(c), "GET", h.tg.AppProbe, nil, false); a.status != 200 {
					t.Fatalf("%s credential before removal: %d", k, a.status)
				}
			}
		}
		imp := h.call(t, admin, "GET", "/api/v1/allowlist/"+email+"/impact", nil, false)
		if imp.status != 200 || imp.json["sessions"] != float64(1) || imp.json["last_admin"] != false {
			t.Fatalf("impact: %d %s", imp.status, imp.body)
		}
		appCounts := map[string]float64{}
		if list, ok := imp.json["app"].([]any); ok {
			for _, x := range list {
				m := x.(map[string]any)
				appCounts[m["kind"].(string)] = m["count"].(float64)
			}
		}
		del := h.call(t, admin, "DELETE", "/api/v1/allowlist/"+email, nil, true)
		ended, _ := del.json["ended"].(map[string]any)
		if del.status != 200 || ended == nil {
			t.Fatalf("remove: %d %s", del.status, del.body)
		}
		for _, k := range []string{"sessions", "agents", "device_requests"} {
			if ended[k] != imp.json[k] {
				t.Errorf("%s: ended %v, impact %v", k, ended[k], imp.json[k])
			}
		}
		for k, n := range appCounts {
			if ended[k] != n {
				t.Errorf("app kind %s: ended %v, impact %v", k, ended[k], n)
			}
		}
		if a := h.call(t, erin, "GET", "/api/v1/me", nil, false); a.status != http.StatusUnauthorized {
			t.Fatalf("session after removal: %d", a.status)
		}
		if h.tg.AppProbe != "" {
			for k, c := range creds {
				if a := h.call(t, h.bearerClient(c), "GET", h.tg.AppProbe, nil, false); a.status != http.StatusUnauthorized {
					t.Errorf("%s credential after removal: %d", k, a.status)
				}
			}
		}
		if a := h.call(t, admin, "DELETE", "/api/v1/allowlist/"+email, nil, true); a.status != http.StatusNotFound {
			t.Fatalf("second removal: %d", a.status)
		}
	})
	t.Run("accounts", func(t *testing.T) {
		email := "frank@example.test"
		if err := h.tg.Seed.AllowList(email, false); err != nil {
			t.Fatal(err)
		}
		frank := h.client()
		h.signIn(t, frank, email, "/")
		me := h.call(t, frank, "GET", "/api/v1/me", nil, false)
		id := fmt.Sprint(int64(me.json["account"].(map[string]any)["id"].(float64)))
		if a := h.call(t, admin, "PATCH", "/api/v1/accounts/"+id, map[string]bool{"disabled": true}, true); a.status != 200 || a.json["disabled"] != true {
			t.Fatalf("disable: %d %s", a.status, a.body)
		}
		if a := h.call(t, frank, "GET", "/api/v1/me", nil, false); a.status != http.StatusUnauthorized {
			t.Fatalf("disabled person still signed in: %d", a.status)
		}
		if a := h.call(t, admin, "PATCH", "/api/v1/accounts/"+id, map[string]bool{"disabled": false}, true); a.status != 200 {
			t.Fatalf("enable: %d", a.status)
		}
	})
}
