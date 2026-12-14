package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/csrf"
	"github.com/Nyv3n/webmcp-kit/internal/problem"
	"github.com/Nyv3n/webmcp-kit/logx"
)

// Options configure the chain.
type Options struct {
	Log            *slog.Logger
	PublicURL      *url.URL
	Hosted         bool
	TrustedProxies []netip.Prefix
	// AllowedHosts are extra Host names besides the public URL's host and loopback names.
	AllowedHosts []string
	Limits       Limits
	Rate         RateOptions
	// Auth resolves the caller; nil Principal = anonymous.
	Auth Authenticator
	CSRF *csrf.Guard
	// Public lists the app's own unauthenticated routes (static files) on top of KitPublic.
	Public []Route
	// CacheShell and CacheAssets select answers cached as no-cache and immutable.
	CacheShell, CacheAssets func(*http.Request) bool
	// SignInRedirect lists browser routes (GET) that send anonymous people to sign-in instead of 401.
	SignInRedirect []Route
	// BearerChallenge returns the WWW-Authenticate value for a 401 on r (e.g. the resource metadata of
	// an OAuth-protected path), or "" for the default.
	BearerChallenge func(*http.Request) string
	// Audit records ratelimit.hit (once per key per minute).
	Audit *audit.Log
	// Now is the clock of the rate limiter (default time.Now).
	Now func() time.Time
}

// Limits are request body limits in bytes (defaults: JSON 256 KiB, form 16 KiB); PerRoute maps a path
// prefix to its own limit (longest prefix wins).
type Limits struct {
	JSON, Form int64
	PerRoute   map[string]int64
}

// RateOptions configure the token buckets: general per client (PerSecond, Burst; default 20, 40) and
// strict per address (StrictPerMinute, default 10) on StrictPrefixes and failed bearer attempts. MaxKeys
// bounds each key table (default 50,000). Exempt requests skip the general bucket.
type RateOptions struct {
	PerSecond, Burst, StrictPerMinute, MaxKeys int
	StrictPrefixes                             []string
	Exempt                                     func(*http.Request) bool
}

// Authenticator resolves the caller of a request. It returns nil for anonymous requests, an *Error with
// code unauthorized for a credential that is malformed, unknown or not accepted here (charged to the
// strict bucket), or a *StaleCookie when a session cookie is unknown or expired.
type Authenticator interface {
	Authenticate(r *http.Request) (Principal, error)
}

// StaleCookie tells the chain to treat the request as anonymous and expire the cookie with Clear.
type StaleCookie struct{ Clear func(http.ResponseWriter) }

func (*StaleCookie) Error() string { return "httpx: stale session cookie" }

// Route is a method and a ServeMux pattern ("" method = any).
type Route struct{ Method, Pattern string }

// KitPublic returns the fixed list of routes that answer without credentials.
func KitPublic() []Route {
	return []Route{
		{"GET", "/api/v1/healthz"}, {"GET", "/api/v1/readyz"},
		{"GET", "/auth/login"}, {"GET", "/auth/callback"},
		{"GET", "/.well-known/oauth-authorization-server"},
		{"GET", "/.well-known/oauth-protected-resource"}, {"GET", "/.well-known/oauth-protected-resource/"},
		{"POST", "/oauth/register"}, {"GET", "/oauth/authorize"}, {"POST", "/oauth/token"}, {"POST", "/oauth/revoke"},
		{"POST", "/oauth/device/authorize"},
		{"GET", "/{$}"}, {"GET", "/_kit/"}, {"GET", "/favicon.svg"}, {"GET", "/favicon.ico"},
	}
}

// CallerKind tells how a caller authenticated.
type CallerKind int

// Caller kinds.
const (
	KindPerson     CallerKind = iota + 1 // session cookie
	KindAgent                            // OAuth access token on a resource path
	KindBreakGlass                       // the operator's admin token
	KindApp                              // an app credential (deploy token, script credential, ...)
)

// Caller is an authenticated principal. Agents and app credentials act with the rights of the
// person (AccountID) they belong to.
type Caller struct {
	Kind        CallerKind
	AccountID   int64
	Email, Name string
	Admin       bool
	GrantID     int64
	Scope       string
	Resource    string
	// SessionHash is the hash of the session credential (persons only); the CSRF token derives from it.
	SessionHash [32]byte
	// App carries what an app's own authenticator wants to pass on.
	App any
}

// Principal is the authenticated caller; nil means anonymous.
type Principal = *Caller

// Actor returns the audit label: the email, "breakglass" or "agent:<grant id>".
func (c *Caller) Actor() string {
	switch {
	case c == nil:
		return "anonymous"
	case c.Kind == KindBreakGlass:
		return "breakglass"
	case c.Kind == KindAgent:
		return "agent:" + strconv.FormatInt(c.GrantID, 10)
	}
	return c.Email
}

// Person reports whether the caller is a signed-in person (session cookie).
func (c *Caller) Person() bool { return c != nil && c.Kind == KindPerson }

type ctxKey int

const (
	principalKey ctxKey = iota
	loggerKey
)

// RequestID returns the id the chain gave the request ("" outside the chain).
func RequestID(ctx context.Context) string { id, _ := logx.RequestFrom(ctx); return id }

// ClientIP returns the client address after the trusted-proxy rule ("" outside the chain).
func ClientIP(ctx context.Context) string { _, ip := logx.RequestFrom(ctx); return ip }

// PrincipalFrom returns the authenticated caller.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok && p != nil
}

// WithPrincipal stores p in ctx (for tests and app middleware).
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

func loggerFrom(ctx context.Context) *slog.Logger {
	l, _ := ctx.Value(loggerKey).(*slog.Logger)
	return l
}

// Chain wraps app in the kit's middleware, in this fixed order: recover, request id, client IP, host
// check, headers, size limits, rate limits, authentication, CSRF. Security headers are set before the
// first check, so every answer carries them, errors and panics included.
func Chain(o Options, app http.Handler) http.Handler {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	c := &chain{o: o, base: strings.TrimSuffix(o.PublicURL.String(), "/")}
	c.hosts = allowedHosts(o)
	c.public = routeMux(append(KitPublic(), o.Public...))
	c.redirect = routeMux(o.SignInRedirect)
	c.limits = withLimitDefaults(o.Limits)
	r := withRateDefaults(o.Rate)
	c.general = newLimiter(float64(r.PerSecond), float64(r.Burst), r.MaxKeys)
	c.strict = newLimiter(float64(r.StrictPerMinute)/60, float64(r.StrictPerMinute), r.MaxKeys)
	c.rate = r
	inner := app
	if o.CSRF != nil {
		inner = o.CSRF.Middleware(app)
	}
	c.app = inner
	logged := logx.AccessLog(o.Log)(c)
	// The request id and client address are set before the access log, so its line carries them.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b [8]byte
		_, _ = rand.Read(b[:])
		ctx := logx.WithRequest(r.Context(), hex.EncodeToString(b[:]), clientIP(r, o.TrustedProxies))
		logged.ServeHTTP(w, r.WithContext(ctx))
	})
}

type chain struct {
	o        Options
	base     string
	hosts    map[string]bool
	public   *http.ServeMux
	redirect *http.ServeMux
	limits   Limits
	rate     RateOptions
	general  *limiter
	strict   *limiter
	app      http.Handler
}

func (c *chain) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// recover
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler { //nolint:errorlint // sentinel compared by identity, as net/http does
				panic(p)
			}
			c.o.Log.ErrorContext(r.Context(), "panic", "panic", fmt.Sprint(p))
			if sw, ok := w.(*logx.StatusWriter); !ok || sw.Status == 0 {
				problem.Write(w, r, errors.New("panic"))
			}
		}
	}()
	// request id and client IP (set by the outer handler of Chain)
	id := RequestID(r.Context())
	ctx := problem.WithBase(r.Context(), c.base)
	ctx = context.WithValue(ctx, loggerKey, c.o.Log)
	r = r.WithContext(ctx)
	setSecurityHeaders(w.Header(), id, c.o.Hosted)
	// host check
	if !c.hostAllowed(r.Host) {
		problem.Write(w, r, &Error{Code: "forbidden", Rule: "host", Value: r.Host,
			Detail: "This address is not served here.", Suggestion: "open " + c.base})
		return
	}
	// headers
	c.cacheHeaders(w.Header(), r)
	// size limits
	if !c.limitBody(w, r) {
		return
	}
	// rate limits
	client := ClientIP(ctx)
	if c.strictPath(r.URL.Path) && !c.take(w, r, c.strict, "strict:"+client) {
		return
	}
	if (c.rate.Exempt == nil || !c.rate.Exempt(r)) && !c.take(w, r, c.general, client) {
		return
	}
	// authentication
	var p Principal
	if c.o.Auth != nil {
		var err error
		p, err = c.o.Auth.Authenticate(r)
		var stale *StaleCookie
		var pe *Error
		switch {
		case errors.As(err, &stale):
			stale.Clear(w)
			p = nil
		case errors.As(err, &pe) && pe.Code == "unauthorized":
			if !c.take(w, r, c.strict, "strict:"+client) {
				return
			}
			c.unauthorized(w, r, pe)
			return
		case err != nil:
			WriteProblem(w, r, err)
			return
		}
	}
	if p == nil {
		if !c.isPublic(r) {
			if c.redirectToSignIn(r) {
				http.Redirect(w, r, "/auth/login?return_to="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
				return
			}
			c.unauthorized(w, r, &Error{Code: "unauthorized", Detail: "Sign in, or send a credential as Authorization: Bearer <credential>."})
			return
		}
	} else {
		ctx = WithPrincipal(ctx, p)
		var aid *int64
		if p.AccountID != 0 {
			v := p.AccountID
			aid = &v
		}
		ctx = audit.WithActor(ctx, audit.Actor{ID: aid, Label: p.Actor(), Admin: p.Admin})
		r = r.WithContext(ctx)
	}
	c.app.ServeHTTP(w, r)
}

func (c *chain) unauthorized(w http.ResponseWriter, r *http.Request, e *Error) {
	if c.o.BearerChallenge != nil {
		if v := c.o.BearerChallenge(r); v != "" {
			w.Header().Set("WWW-Authenticate", v)
		}
	}
	problem.Write(w, r, e)
}

func routeMux(routes []Route) *http.ServeMux {
	m := http.NewServeMux()
	seen := map[string]bool{}
	for _, rt := range routes {
		p := rt.Pattern
		if rt.Method != "" {
			p = rt.Method + " " + p
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		m.HandleFunc(p, func(http.ResponseWriter, *http.Request) {})
	}
	return m
}

func matches(m *http.ServeMux, r *http.Request) bool {
	_, pat := m.Handler(r)
	return pat != ""
}

func (c *chain) isPublic(r *http.Request) bool { return matches(c.public, r) }

func (c *chain) redirectToSignIn(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && matches(c.redirect, r)
}

func (c *chain) strictPath(p string) bool {
	for _, pre := range c.rate.StrictPrefixes {
		if p == pre || strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}

func (c *chain) take(w http.ResponseWriter, r *http.Request, l *limiter, key string) bool {
	ok, wait, report := l.allowReport(key, c.o.Now())
	if ok {
		return true
	}
	if report && c.o.Audit != nil {
		_ = c.o.Audit.Record(r.Context(), nil, audit.Entry{Action: audit.RateLimitHit, Outcome: audit.Denied, Actor: "anonymous",
			TargetType: "path", Target: r.URL.Path, Detail: map[string]any{"bucket": strings.Split(key, ":")[0]}})
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
	problem.Write(w, r, &Error{Code: "rate-limited", Detail: "Too many requests; retry after the number of seconds in Retry-After."})
	return false
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
