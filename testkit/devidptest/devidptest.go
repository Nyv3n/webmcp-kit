package devidptest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Nyv3n/webmcp-kit/internal/devidp"
)

// Client is a relying party the provider accepts.
type Client struct {
	ID, Secret string
	Redirects  []string
}

// IDP is a development OpenID provider running in-process on a loopback port. It knows the fixed test
// people alice, bob and carol (email verified) and mallory (email not verified), plus dave, erin, frank,
// grace, heidi, ivan and judy (email verified) for suites that need more people, all @example.test.
type IDP struct {
	// URL is the issuer.
	URL string
	p   *devidp.Provider
}

// Start runs a provider for the test's lifetime.
func Start(t testing.TB, clients ...Client) *IDP {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	issuer := "http://" + srv.Listener.Addr().String()
	cs := make([]devidp.Client, len(clients))
	for i, c := range clients {
		cs[i] = devidp.Client{ID: c.ID, Secret: c.Secret, Redirects: c.Redirects}
	}
	people := devidp.DefaultPeople()
	for _, n := range []string{"Dave", "Erin", "Frank", "Grace", "Heidi", "Ivan", "Judy"} {
		people = append(people, devidp.Person{Name: n, Email: strings.ToLower(n) + "@example.test"})
	}
	p, err := devidp.New(devidp.Options{Issuer: issuer, Clients: cs, People: people})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = p.Handler()
	srv.Start()
	t.Cleanup(srv.Close)
	return &IDP{URL: issuer, p: p}
}

// Tamper changes the claims of every ID token issued from now on (nil: no change), to test the relying
// party's checks: wrong issuer, audience, expiry, nonce, email_verified, subject.
func (i *IDP) Tamper(f func(claims map[string]any)) { i.p.SetTamper(f) }

// ForeignKey makes the provider sign ID tokens with a key it does not publish.
func (i *IDP) ForeignKey() {
	if err := i.p.UseForeignKey(); err != nil {
		panic(err)
	}
}

var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Authorize picks person on the provider's page for authURL (the relying party's redirect to the
// provider) and returns the callback URL the provider redirects to, carrying code and state.
func (i *IDP) Authorize(t testing.TB, authURL, person string) *url.URL {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("person", person)
	u.RawQuery = q.Encode()
	resp, err := noFollow.Get(u.String()) //nolint:noctx // test helper
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("devidptest: provider answered %d for %s", resp.StatusCode, person)
	}
	cb, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return cb
}

// SignIn runs a browser sign-in: GET startURL (the app's /auth/login?return_to=...), pick person at the
// provider, then GET the app's callback. client must keep cookies (a cookie jar) and must not follow
// redirects. The callback's answer is returned unread: a 302 with the session cookie on success, a
// result page otherwise.
func (i *IDP) SignIn(t testing.TB, client *http.Client, startURL, person string) *http.Response {
	t.Helper()
	resp, err := client.Get(startURL) //nolint:noctx // test helper
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(loc, i.URL) {
		t.Fatalf("devidptest: sign-in start answered %d, Location %q", resp.StatusCode, loc)
	}
	cb := i.Authorize(t, loc, person)
	resp, err = client.Get(cb.String()) //nolint:noctx // test helper
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
