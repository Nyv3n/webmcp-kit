//go:build !webmcpkit_production

package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
	"github.com/Nyv3n/webmcp-kit/testkit/devidptest"
)

// Target describes the app under test. The suite talks to Handler in-process as a browser, an agent
// and a script would, and to IDP over loopback.
type Target struct {
	// Handler is the app's complete handler (the httpx chain around its router).
	Handler http.Handler
	// PublicURL is the app's <APP>_PUBLIC_URL.
	PublicURL string
	// IDP is the provider the app's OIDC client is configured with; its client must accept
	// <PublicURL>/auth/callback.
	IDP *devidptest.IDP
	// Seed prepares data the suite cannot create through the API. An app without a fixed resource
	// (only oauthas.Options.ResourceFor) also implements ResourceSeeder.
	Seed Seeder
	// Public lists the app's own unauthenticated routes (static files); the kit's list is fixed.
	Public []httpx.Route
	// Routes lists every route the app registered (httpx.Routes of its mux), for the public-route check.
	Routes []httpx.Route
	// Tokens is the app's credential registry.
	Tokens *token.Registry
	// Skip names groups to skip while an app migrates; skipped groups are listed in the report.
	Skip []string
	// AdminEmail is a person the app admits as admin (in <APP>_ADMIN_EMAILS); default alice@example.test.
	AdminEmail string
	// DeviceClient is a static OAuth client id for the device grant; empty skips the device group.
	DeviceClient string
	// DeviceForm holds valid approval form values for the app's device form schema.
	DeviceForm map[string]any
	// AppProbe is an /api/v1 path (GET) that accepts the app's own bearer credentials and answers 200;
	// it is used to show that a removed person's app credentials stop working. Empty skips that check.
	AppProbe string
	// AppKinds are the app credential kinds the seeder can create.
	AppKinds []token.Kind
	// Logs returns everything the app logged so far; nil skips the redaction check.
	Logs func() string
}

// Seeder creates data that has no public API in the kit contract.
type Seeder interface {
	// AllowList puts email on the allow-list; admin makes its account an admin once it exists (or right
	// away for an email in the admin list).
	AllowList(email string, admin bool) error
	// AppCredential issues an app credential of kind to the account with email and returns it.
	AppCredential(kind token.Kind, email string) (string, error)
}

// ResourceSeeder is implemented by a Seeder of an app whose OAuth resources are created at run time
// (oauthas.Options.ResourceFor, e.g. one /p/{slug}/mcp per project) and that has no fixed resource, so
// the bare /.well-known/oauth-protected-resource document answers 404. When Target.Seed implements it:
//   - the oauth and credentials groups run their agents against a resource from Resource instead of the
//     one named by the bare document (the device group issues app credentials and needs no resource);
//   - the public group checks the resource's own metadata document (RFC 9728, path appended to
//     /.well-known/oauth-protected-resource) instead of the bare one.
//
// Apps with fixed resources need not implement it; their run is unchanged. It is a separate interface
// rather than a Target field because such a resource exists only once the app created it for someone,
// and a separate interface keeps every existing Seeder compiling.
type ResourceSeeder interface {
	// Resource creates a protected resource that the person with email (allow-listed and signed in
	// already) may use, and returns its path, e.g. "/p/conformance-grace/mcp". The suite calls it once
	// per person.
	Resource(email string) (path string, err error)
}

// Groups in run order. The audit group runs last and checks actions recorded by the others.
var Groups = []string{"public", "headers", "problems", "signin", "sessions", "csrf", "allowlist", "credentials", "oauth",
	"device", "limits", "audit"}

// Run runs every group against tg.
func Run(t *testing.T, tg Target) {
	t.Helper()
	if tg.AdminEmail == "" {
		tg.AdminEmail = "alice@example.test"
	}
	h := &harness{tg: tg, base: strings.TrimSuffix(tg.PublicURL, "/")}
	u, err := url.Parse(h.base)
	if err != nil || u.Host == "" {
		t.Fatalf("conformance: PublicURL %q is not an origin", tg.PublicURL)
	}
	h.host = u.Host
	runs := map[string]func(*testing.T, *harness){
		"public": groupPublic, "headers": groupHeaders, "problems": groupProblems, "signin": groupSignIn,
		"sessions": groupSessions, "csrf": groupCSRF, "allowlist": groupAllowList, "credentials": groupCredentials,
		"oauth": groupOAuth, "device": groupDevice, "limits": groupLimits, "audit": groupAudit,
	}
	var skipped []string
	for _, g := range Groups {
		if slices.Contains(tg.Skip, g) {
			skipped = append(skipped, g)
			continue
		}
		t.Run(g, func(t *testing.T) { runs[g](t, h) })
	}
	if len(skipped) > 0 {
		t.Logf("conformance: skipped groups: %s", strings.Join(skipped, ", "))
	}
}

type harness struct {
	tg   Target
	base string
	host string
	addr atomic.Int64

	mu        sync.Mutex
	resources map[string]string // email -> seeded resource path
}

// seededResource returns the resource ResourceSeeder created for email, creating it on first use; ok
// is false when the app has no ResourceSeeder.
func (h *harness) seededResource(t *testing.T, email string) (path string, ok bool) {
	t.Helper()
	rs, ok := h.tg.Seed.(ResourceSeeder)
	if !ok {
		return "", false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, done := h.resources[email]; done {
		return p, true
	}
	p, err := rs.Resource(email)
	if err != nil {
		t.Fatalf("seed resource for %s: %v", email, err)
	}
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "/.well-known/") || strings.ContainsAny(p, "?#") {
		t.Fatalf("seed resource for %s: path %q must be an absolute request path such as /p/x/mcp", email, p)
	}
	if h.resources == nil {
		h.resources = map[string]string{}
	}
	h.resources[email] = p
	return p, true
}

// inProcess sends requests for the app's host to the handler, everything else over the network.
type inProcess struct {
	h    *harness
	addr string
}

func (p inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != p.h.host {
		return http.DefaultTransport.RoundTrip(r)
	}
	r = r.Clone(r.Context())
	r.RemoteAddr = p.addr
	r.RequestURI = r.URL.RequestURI()
	if r.Body == nil {
		r.Body = http.NoBody
	}
	rec := httptest.NewRecorder()
	p.h.tg.Handler.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// client is a browser-like client with its own cookies and its own client address (so the strict
// rate bucket of one group never affects another).
func (h *harness) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	n := h.addr.Add(1)
	addr := fmt.Sprintf("198.18.%d.%d:40000", n/250, n%250+1)
	return &http.Client{Jar: jar, Transport: inProcess{h: h, addr: addr},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// bearerClient sends Authorization: Bearer tok on every request.
func (h *harness) bearerClient(tok string) *http.Client {
	c := h.client()
	c.Transport = header{c.Transport, "Authorization", "Bearer " + tok}
	return c
}

type header struct {
	rt          http.RoundTripper
	name, value string
}

func (x header) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(x.name, x.value)
	return x.rt.RoundTrip(r)
}

func (h *harness) signIn(t *testing.T, c *http.Client, person, returnTo string) page {
	t.Helper()
	return read(h.tg.IDP.SignIn(t, c, h.base+"/auth/login?return_to="+url.QueryEscape(returnTo), person)) //nolint:bodyclose // read closes it
}

// page is a read and closed answer: status, headers, cookies set and body.
type page struct {
	status  int
	header  http.Header
	cookies []*http.Cookie
	body    string
}

func read(r *http.Response) page {
	b, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	return page{status: r.StatusCode, header: r.Header, cookies: r.Cookies(), body: string(b)}
}

// person seeds email and returns a signed-in client.
func (h *harness) person(t *testing.T, email string, admin bool) *http.Client {
	t.Helper()
	if err := h.tg.Seed.AllowList(email, admin); err != nil {
		t.Fatalf("seed %s: %v", email, err)
	}
	c := h.client()
	r := h.signIn(t, c, email, "/")
	if r.status != http.StatusFound {
		t.Fatalf("sign-in of %s answered %d", email, r.status)
	}
	return c
}

func (h *harness) admin(t *testing.T) *http.Client { return h.person(t, h.tg.AdminEmail, true) }

type answer struct {
	status int
	header http.Header
	body   []byte
	json   map[string]any
	resp   *http.Response
}

func (a answer) str(k string) string { s, _ := a.json[k].(string); return s }

// call sends a JSON request; csrf adds Origin and the token from /api/v1/me.
func (h *harness) call(t *testing.T, c *http.Client, method, path string, body any, csrf bool) answer {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, h.base+path, rd) //nolint:noctx // test client
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf {
		req.Header.Set("Origin", h.base)
		req.Header.Set("X-CSRF-Token", h.call(t, c, "GET", "/api/v1/me", nil, false).str("csrf_token"))
	}
	return h.do(t, c, req)
}

func (h *harness) form(t *testing.T, c *http.Client, path string, v url.Values) answer {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, h.base+path, strings.NewReader(v.Encode())) //nolint:noctx // test client
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return h.do(t, c, req)
}

func (h *harness) do(t *testing.T, c *http.Client, req *http.Request) answer {
	t.Helper()
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	a := answer{status: resp.StatusCode, header: resp.Header, body: b, resp: resp}
	_ = json.Unmarshal(b, &a.json)
	return a
}

// kitPublic is the fixed list of unauthenticated routes (docs/auth-contract.md section 1).
func kitPublic() []httpx.Route { return httpx.KitPublic() }

func cookieNamed(r page, suffix string) *http.Cookie {
	for _, c := range r.cookies {
		if strings.HasSuffix(c.Name, suffix) {
			return c
		}
	}
	return nil
}

// get sends a GET with c and reads the answer.
func get(t *testing.T, c *http.Client, u string) page {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return read(r)
}
