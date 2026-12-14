//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"slices"
	"testing"
)

// groupAudit: the shared action names recorded by the other groups, filters and admin-only access.
func groupAudit(t *testing.T, h *harness) {
	admin := h.admin(t)
	seen := map[string]bool{}
	cursor := ""
	for range 50 {
		path := "/api/v1/audit?limit=200"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		a := h.call(t, admin, "GET", path, nil, false)
		if a.status != 200 {
			t.Fatalf("audit: %d %s", a.status, a.body)
		}
		items, _ := a.json["items"].([]any)
		for _, x := range items {
			seen[x.(map[string]any)["action"].(string)] = true
		}
		next, _ := a.json["next_cursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	want := []string{"signin.ok", "signin.refused"}
	ran := func(g string) bool { return !slices.Contains(h.tg.Skip, g) }
	if ran("sessions") {
		want = append(want, "signout")
	}
	if ran("signin") {
		want = append(want, "account.binding_reset", "account.binding")
	}
	if ran("allowlist") {
		want = append(want, "allowlist.add", "allowlist.remove", "account.disable", "account.enable")
	}
	if ran("oauth") {
		want = append(want, "agent.approve", "agent.revoke")
	}
	if ran("device") && h.tg.DeviceClient != "" {
		want = append(want, "device.approve", "device.deny", "credential.issue")
	}
	if ran("limits") {
		want = append(want, "ratelimit.hit")
	}
	for _, w := range want {
		if !seen[w] {
			t.Errorf("audit action %s not recorded", w)
		}
	}
	a := h.call(t, admin, "GET", "/api/v1/audit?outcome=denied&limit=50", nil, false)
	items, _ := a.json["items"].([]any)
	for _, x := range items {
		if o := x.(map[string]any)["outcome"]; o != "denied" {
			t.Fatalf("outcome filter returned %v", o)
		}
	}
	if err := h.tg.Seed.AllowList("judy@example.test", false); err != nil {
		t.Fatal(err)
	}
	judy := h.client()
	h.signIn(t, judy, "judy@example.test", "/")
	if a := h.call(t, judy, "GET", "/api/v1/audit", nil, false); a.status != http.StatusForbidden {
		t.Fatalf("non-admin audit: %d", a.status)
	}
}
