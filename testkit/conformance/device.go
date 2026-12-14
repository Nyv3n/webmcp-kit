//go:build !webmcpkit_production

package conformance

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/Nyv3n/webmcp-kit/auth/token"
)

var userCode = regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ2-9]{4}-[BCDFGHJKLMNPQRSTVWXZ2-9]{4}$`)

var kitKinds = []token.Kind{token.KindSession, token.KindOAuthAccess, token.KindOAuthRefresh, token.KindOAuthCode, token.KindDeviceCode}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// groupDevice: the full script flow of the device authorization grant.
func groupDevice(t *testing.T, h *harness) {
	if h.tg.DeviceClient == "" {
		t.Skip("no DeviceClient configured")
	}
	script := h.client()
	start := h.form(t, script, "/oauth/device/authorize", url.Values{"client_id": {h.tg.DeviceClient}})
	uc, dc := start.str("user_code"), start.str("device_code")
	if start.status != 200 || !userCode.MatchString(uc) || start.str("verification_uri") != h.base+"/device" ||
		start.str("verification_uri_complete") != h.base+"/device?code="+uc || start.json["expires_in"] != float64(600) || start.json["interval"] != float64(5) {
		t.Fatalf("device authorize: %d %s", start.status, start.body)
	}
	if k, _, err := h.tg.Tokens.Parse(dc); err != nil || k != token.KindDeviceCode {
		t.Fatalf("device_code kind: %v", err)
	}
	poll := func() answer {
		return h.form(t, script, "/oauth/token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {dc}, "client_id": {h.tg.DeviceClient}})
	}
	if a := poll(); a.str("error") != "authorization_pending" {
		t.Fatalf("first poll: %d %s", a.status, a.body)
	}
	if a := poll(); a.str("error") != "slow_down" {
		t.Fatalf("fast poll: %d %s", a.status, a.body)
	}
	if a := h.call(t, h.client(), "GET", "/device?code="+uc, nil, false); a.status != http.StatusFound ||
		a.header.Get("Location") != "/auth/login?return_to="+url.QueryEscape("/device?code="+uc) {
		t.Fatalf("anonymous /device: %d %q", a.status, a.header.Get("Location"))
	}
	if err := h.tg.Seed.AllowList("heidi@example.test", false); err != nil {
		t.Fatal(err)
	}
	approver := h.client()
	h.signIn(t, approver, "heidi@example.test", "/")
	if a := h.call(t, approver, "GET", "/device?code="+uc, nil, false); a.status != http.StatusFound || a.header.Get("Location") != "/#/device?code="+uc {
		t.Fatalf("/device: %d %q", a.status, a.header.Get("Location"))
	}
	if a := h.call(t, approver, "GET", "/device?code=BCDF-GHJK", nil, false); a.status != http.StatusNotFound {
		t.Fatalf("/device unknown code: %d", a.status)
	}
	info := h.call(t, approver, "GET", "/api/v1/device/"+uc, nil, false)
	if info.status != 200 || info.str("user_code") != uc || info.str("status") != "pending" || info.json["form"] == nil {
		t.Fatalf("device info: %d %s", info.status, info.body)
	}
	if a := h.call(t, approver, "POST", "/api/v1/device/"+uc+"/approve", h.tg.DeviceForm, true); a.status != http.StatusNoContent {
		t.Fatalf("approve: %d %s", a.status, a.body)
	}
	a := poll()
	cred := a.str("access_token")
	k, _, err := h.tg.Tokens.Parse(cred)
	if a.status != 200 || err != nil || slices.Contains(kitKinds, k) || a.str("token_type") != "Bearer" {
		t.Fatalf("issue: %d %s (kind %s)", a.status, a.body, k)
	}
	if a := poll(); a.str("error") != "expired_token" {
		t.Fatalf("second poll after issue: %d %s", a.status, a.body)
	}
	// deny
	start = h.form(t, script, "/oauth/device/authorize", url.Values{"client_id": {h.tg.DeviceClient}})
	dc = start.str("device_code")
	if a := h.call(t, approver, "POST", "/api/v1/device/"+start.str("user_code")+"/deny", nil, true); a.status != http.StatusNoContent {
		t.Fatalf("deny: %d %s", a.status, a.body)
	}
	if a := poll(); a.str("error") != "access_denied" {
		t.Fatalf("denied poll: %d %s", a.status, a.body)
	}
	if a := h.form(t, script, "/oauth/device/authorize", url.Values{"client_id": {"no-such-client"}}); a.str("error") != "invalid_client" {
		t.Fatalf("unknown client: %d %s", a.status, a.body)
	}
}
