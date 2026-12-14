//go:build !webmcpkit_production

package devidptest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/internal/devidp"
)

// Person is a test identity the provider offers on its picker page.
type Person struct {
	// Email is required; Name defaults to the part before "@".
	Email, Name string
	// Unverified makes the ID token say email_verified=false (the app must refuse the sign-in).
	Unverified bool
}

// Options configure a Provider made with New.
type Options struct {
	// Issuer is the provider's URL as the browser and the app reach it: a plain-http loopback URL such
	// as http://127.0.0.1:8495 (httptest servers qualify). Anything else is refused.
	Issuer string
	// Clients are the apps the provider accepts; every redirect URI must be a loopback URL, matched exactly.
	Clients []Client
	// People are offered on the picker page (default DefaultPeople).
	People []Person
	// Now is the clock for codes and ID tokens (default time.Now), e.g. a test clock the app also uses.
	Now func() time.Time
}

// Provider is the development OpenID provider for an app's own tests, demos and development tools. It
// signs in anyone who picks a person, so New accepts only loopback addresses, and the package is left out
// of builds with the webmcpkit_production tag that the kit's image and build tasks set.
type Provider struct {
	issuer string
	p      *devidp.Provider
}

// DefaultPeople are alice, bob and carol (email verified) and mallory (not verified), all @example.test.
func DefaultPeople() []Person {
	in := devidp.DefaultPeople()
	out := make([]Person, len(in))
	for i, p := range in {
		out[i] = Person{Email: p.Email, Name: p.Name, Unverified: p.Unverified}
	}
	return out
}

// New makes a provider; serve its Handler at Issuer. Example:
//
//	srv := httptest.NewUnstartedServer(nil)
//	issuer := "http://" + srv.Listener.Addr().String()
//	idp, err := devidptest.New(devidptest.Options{Issuer: issuer,
//		Clients: []devidptest.Client{{ID: "myapp", Secret: "dev-secret", Redirects: []string{base + "/auth/callback"}}}})
//	srv.Config.Handler = idp.Handler()
//	srv.Start()
func New(opt Options) (*Provider, error) {
	issuer := strings.TrimSuffix(opt.Issuer, "/")
	if err := loopbackURL(issuer, false); err != nil {
		return nil, fmt.Errorf("devidptest: Issuer %w", err)
	}
	if len(opt.Clients) == 0 {
		return nil, errors.New("devidptest: at least one client is needed, e.g. {ID: \"myapp\", Secret: \"dev-secret\", Redirects: []string{\"http://127.0.0.1:8080/auth/callback\"}}")
	}
	cs := make([]devidp.Client, len(opt.Clients))
	for i, c := range opt.Clients {
		for _, r := range c.Redirects {
			if err := loopbackURL(r, true); err != nil {
				return nil, fmt.Errorf("devidptest: client %q redirect URI %w", c.ID, err)
			}
		}
		cs[i] = devidp.Client{ID: c.ID, Secret: c.Secret, Redirects: c.Redirects}
	}
	people := opt.People
	if len(people) == 0 {
		people = DefaultPeople()
	}
	ps := make([]devidp.Person, len(people))
	for i, p := range people {
		ps[i] = devidp.Person{Email: p.Email, Name: p.Name, Unverified: p.Unverified}
	}
	p, err := devidp.New(devidp.Options{Issuer: issuer, Clients: cs, People: ps, Now: opt.Now})
	if err != nil {
		return nil, fmt.Errorf("devidptest: %w", err)
	}
	return &Provider{issuer: issuer, p: p}, nil
}

// Issuer is the provider's issuer URL, for the app's OIDC issuer setting.
func (p *Provider) Issuer() string { return p.issuer }

// Handler serves discovery, JWKS, the picker page, the token endpoint and the kit's page assets.
func (p *Provider) Handler() http.Handler { return p.p.Handler() }

// ErrNotSignedIn means the app answered the callback without a session cookie: it refused the person
// (not on the allow-list, email not verified) or the sign-in failed.
var ErrNotSignedIn = errors.New("devidptest: the app did not sign the person in")

// SignIn runs the browser sign-in of a kit app at baseURL as email and returns the app's session cookie
// ("<name>_session", attributes as the app set them). It is SignIn without testing.TB, for test helpers,
// demos and seed scripts: GET <baseURL>/auth/login?return_to=/, pick email on the provider's page, then
// GET the app's callback with the login cookie. c must not follow redirects (nil: a client that does
// not). A person the provider does not know is an error; a refused one is ErrNotSignedIn.
func SignIn(ctx context.Context, c *http.Client, baseURL, email string) (*http.Cookie, error) {
	if c == nil {
		c = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	type step struct {
		status   int
		location string
		cookies  []*http.Cookie
	}
	get := func(u string, cookies []*http.Cookie) (step, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return step{}, err
		}
		for _, ck := range cookies {
			req.AddCookie(ck)
		}
		resp, err := c.Do(req)
		if err != nil {
			return step{}, err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return step{resp.StatusCode, resp.Header.Get("Location"), resp.Cookies()}, nil
	}
	start, err := get(strings.TrimSuffix(baseURL, "/")+"/auth/login?return_to=%2F", nil)
	if err != nil {
		return nil, err
	}
	if start.status != http.StatusFound {
		return nil, fmt.Errorf("devidptest: sign-in start answered %d, want 302", start.status)
	}
	authURL, err := url.Parse(start.location)
	if err != nil {
		return nil, err
	}
	q := authURL.Query()
	q.Set("person", email)
	authURL.RawQuery = q.Encode()
	picked, err := get(authURL.String(), nil)
	if err != nil {
		return nil, err
	}
	if picked.status != http.StatusFound {
		return nil, fmt.Errorf("devidptest: the provider answered %d for %q; is the person one of its People?", picked.status, email)
	}
	cb, err := get(picked.location, start.cookies)
	if err != nil {
		return nil, err
	}
	for _, ck := range cb.cookies {
		if strings.HasSuffix(ck.Name, "_session") && ck.Value != "" {
			return ck, nil
		}
	}
	return nil, fmt.Errorf("%w: callback answered %d", ErrNotSignedIn, cb.status)
}

// loopbackURL accepts http URLs on a loopback host (and https too when anyScheme is set).
func loopbackURL(raw string, anyScheme bool) error {
	u, err := url.Parse(raw)
	ok := err == nil && u.Host != "" && (u.Scheme == "http" || anyScheme && u.Scheme == "https")
	if ok {
		host := u.Hostname()
		ip := net.ParseIP(host)
		ok = strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
	}
	if !ok {
		return fmt.Errorf("%q is not a loopback URL; the development provider signs in anyone, so it serves only "+
			"loopback, e.g. http://127.0.0.1:8495", raw)
	}
	return nil
}
