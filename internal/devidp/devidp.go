package devidp

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"

	"github.com/Nyv3n/webmcp-kit/templates"
	"github.com/Nyv3n/webmcp-kit/webassets"
)

// Person is a test identity.
type Person struct {
	Subject, Email, Name string
	// Unverified makes the ID token say email_verified=false.
	Unverified bool
}

// Client is an accepted relying party; redirects are matched exactly.
type Client struct {
	ID, Secret string
	Redirects  []string
}

// Options configure a Provider.
type Options struct {
	// Issuer is the provider's URL as both the browser and the relying party reach it.
	Issuer  string
	Clients []Client
	People  []Person
	// Now is the clock (default time.Now).
	Now func() time.Time
}

// DefaultPeople are alice, bob and carol (email verified) and mallory (not verified), @example.test.
func DefaultPeople() []Person {
	return []Person{
		{Email: "alice@example.test", Name: "Alice"},
		{Email: "bob@example.test", Name: "Bob"},
		{Email: "carol@example.test", Name: "Carol"},
		{Email: "mallory@example.test", Name: "Mallory", Unverified: true},
	}
}

// Provider is an in-memory OpenID provider for development and tests. It is never part of an app image.
type Provider struct {
	opt    Options
	pages  *templates.Renderer
	key    *rsa.PrivateKey
	kid    string
	signer jose.Signer

	mu     sync.Mutex
	codes  map[string]grant
	tamper func(map[string]any)
}

type grant struct {
	person    Person
	client    string
	redirect  string
	nonce     string
	challenge string
	expires   time.Time
}

const (
	codeTTL    = time.Minute
	idTokenTTL = 5 * time.Minute
	maxCodes   = 1024
)

// New creates a provider with a fresh signing key.
func New(opt Options) (*Provider, error) {
	if opt.Issuer == "" || len(opt.Clients) == 0 || len(opt.People) == 0 {
		return nil, errors.New("devidp: issuer, at least one client and at least one person are required")
	}
	for _, c := range opt.Clients {
		if c.ID == "" || c.Secret == "" || len(c.Redirects) == 0 {
			return nil, errors.New("devidp: every client needs an id, a secret and a redirect URI")
		}
		for _, u := range c.Redirects {
			if !validRedirect(u) {
				return nil, errors.New("devidp: invalid redirect URI " + u)
			}
		}
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	opt.Issuer = strings.TrimSuffix(opt.Issuer, "/")
	opt.People = slices.Clone(opt.People)
	for i := range opt.People {
		p := &opt.People[i]
		if p.Email == "" {
			return nil, errors.New("devidp: every person needs an email")
		}
		if p.Subject == "" {
			sum := sha256.Sum256([]byte(p.Email))
			p.Subject = base64.RawURLEncoding.EncodeToString(sum[:12])
		}
		if p.Name == "" {
			p.Name, _, _ = strings.Cut(p.Email, "@")
		}
	}
	pages, err := templates.New(templates.Brand{Name: "Development sign-in", Logo: webassets.Icon{Shapes: []webassets.Shape{
		{Tag: "circle", Attrs: map[string]string{"cx": "12", "cy": "8", "r": "4"}},
		{Tag: "path", Attrs: map[string]string{"d": "M4 21c0-4.4 3.6-8 8-8s8 3.6 8 8"}},
	}}, Lead: "Test identity provider."})
	if err != nil {
		return nil, err
	}
	p := &Provider{opt: opt, pages: pages, codes: map[string]grant{}}
	if err := p.newKey(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Provider) newKey() error {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	kid := rand.Text()[:16]
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.key == nil {
		p.key, p.kid = key, kid
	}
	p.signer = signer
	return nil
}

// UseForeignKey signs from now on with a key the JWKS does not publish.
func (p *Provider) UseForeignKey() error { return p.newKey() }

// SetTamper changes the claims of every ID token issued from now on (nil: none).
func (p *Provider) SetTamper(f func(map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tamper = f
}

// Handler serves discovery, JWKS, the authorization page (picker), the token endpoint and /_kit/ assets.
func (p *Provider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /jwks", p.jwks)
	mux.HandleFunc("GET /authorize", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	mux.Handle("GET /_kit/", webassets.Handler())
	return mux
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                p.opt.Issuer,
		"authorization_endpoint":                p.opt.Issuer + "/authorize",
		"token_endpoint":                        p.opt.Issuer + "/token",
		"jwks_uri":                              p.opt.Issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"scopes_supported":                      []string{"openid", "email", "profile"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	k, kid := &p.key.PublicKey, p.kid
	p.mu.Unlock()
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: k, KeyID: kid, Algorithm: string(jose.RS256), Use: "sig"}}})
}

func (p *Provider) client(id string) (Client, bool) {
	for _, c := range p.opt.Clients {
		if c.ID == id {
			return c, true
		}
	}
	return Client{}, false
}

// authorize validates the request, then shows the picker or, with person=<email>, issues a code.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect := q.Get("redirect_uri")
	c, ok := p.client(q.Get("client_id"))
	if !ok || !slices.Contains(c.Redirects, redirect) {
		http.Error(w, "unknown client or invalid redirect_uri", http.StatusBadRequest)
		return
	}
	back := func(v url.Values) {
		u, _ := url.Parse(redirect)
		x := u.Query()
		for k, vs := range v {
			x[k] = vs
		}
		x.Set("state", q.Get("state"))
		x.Set("iss", p.opt.Issuer)
		u.RawQuery = x.Encode()
		http.Redirect(w, r, u.String(), http.StatusFound) //nolint:gosec // redirect_uri matched exactly against the registered list
	}
	switch {
	case q.Get("response_type") != "code":
		back(url.Values{"error": {"unsupported_response_type"}})
		return
	case !slices.Contains(strings.Fields(q.Get("scope")), "openid"):
		back(url.Values{"error": {"invalid_scope"}})
		return
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		back(url.Values{"error": {"invalid_request"}})
		return
	}
	person, ok := p.find(q.Get("person"))
	if !ok {
		q.Del("person")
		people := make([]templates.Person, len(p.opt.People))
		for i, pp := range p.opt.People {
			people[i] = templates.Person{Name: pp.Name, Email: pp.Email}
			if pp.Unverified {
				people[i].Note = "email not verified"
			}
		}
		p.pages.DevIDPPicker(w, people, "/authorize?"+q.Encode())
		return
	}
	code := rand.Text()
	p.mu.Lock()
	p.gc()
	if len(p.codes) >= maxCodes {
		p.mu.Unlock()
		back(url.Values{"error": {"temporarily_unavailable"}})
		return
	}
	p.codes[code] = grant{person: person, client: c.ID, redirect: redirect, nonce: q.Get("nonce"),
		challenge: q.Get("code_challenge"), expires: p.opt.Now().Add(codeTTL)}
	p.mu.Unlock()
	back(url.Values{"code": {code}})
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		tokenError(w, "invalid_request")
		return
	}
	id, secret, basic := r.BasicAuth()
	if basic {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	c, ok := p.client(id)
	if !ok || subtle.ConstantTimeCompare([]byte(secret), []byte(c.Secret)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="devidp"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		tokenError(w, "unsupported_grant_type")
		return
	}
	code := r.PostForm.Get("code")
	p.mu.Lock()
	g, ok := p.codes[code]
	delete(p.codes, code) // single use, also on failure
	p.mu.Unlock()
	if !ok || p.opt.Now().After(g.expires) || g.client != c.ID || g.redirect != r.PostForm.Get("redirect_uri") {
		tokenError(w, "invalid_grant")
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(g.challenge)) != 1 {
		tokenError(w, "invalid_grant")
		return
	}
	idToken, err := p.IDToken(c.ID, g.person, g.nonce)
	if err != nil {
		http.Error(w, "sign: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": rand.Text(), "token_type": "Bearer", "expires_in": int(idTokenTTL / time.Second), "id_token": idToken,
	})
}

// IDToken signs an ID token for person and audience client, after the tamper function if set.
func (p *Provider) IDToken(client string, person Person, nonce string) (string, error) {
	now := p.opt.Now()
	claims := map[string]any{
		"iss": p.opt.Issuer, "sub": person.Subject, "aud": client,
		"iat": now.Unix(), "exp": now.Add(idTokenTTL).Unix(),
		"email": person.Email, "email_verified": !person.Unverified, "name": person.Name,
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	p.mu.Lock()
	tamper, signer := p.tamper, p.signer
	p.mu.Unlock()
	if tamper != nil {
		tamper(claims)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		return "", err
	}
	return jws.CompactSerialize()
}

func (p *Provider) find(email string) (Person, bool) {
	for _, pp := range p.opt.People {
		if email != "" && strings.EqualFold(pp.Email, email) {
			return pp, true
		}
	}
	return Person{}, false
}

// gc drops expired codes; p.mu is held.
func (p *Provider) gc() {
	now := p.opt.Now()
	for c, g := range p.codes {
		if now.After(g.expires) {
			delete(p.codes, c)
		}
	}
}

func validRedirect(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Fragment == ""
}

func tokenError(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
