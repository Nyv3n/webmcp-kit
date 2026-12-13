package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/auth/breakglass"
	"github.com/Nyv3n/webmcp-kit/auth/csrf"
	"github.com/Nyv3n/webmcp-kit/auth/oauthas"
	"github.com/Nyv3n/webmcp-kit/auth/oidc"
	"github.com/Nyv3n/webmcp-kit/auth/secretbox"
	"github.com/Nyv3n/webmcp-kit/auth/session"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
	"github.com/Nyv3n/webmcp-kit/templates"
)

// Deps are what the sign-in, account and allow-list handlers need.
type Deps struct {
	RP        *oidc.RP
	Box       *secretbox.Box
	Sessions  *session.Manager
	Allow     *allowlist.Service
	CSRF      *csrf.Guard
	Audit     *audit.Log
	Pages     *templates.Renderer
	Brand     templates.Brand
	PublicURL string
	Log       *slog.Logger
}

// CSRFGuard returns the guard for the chain: cookie-authenticated persons only, token derived from the
// session hash with a key derived from the secret key.
func CSRFGuard(publicURL string, box *secretbox.Box) *csrf.Guard {
	person := func(r *http.Request) (httpx.Principal, bool) {
		p, ok := httpx.PrincipalFrom(r.Context())
		return p, ok && p.Kind == httpx.KindPerson
	}
	return csrf.New(publicURL, box.Derive(csrf.KeyInfo),
		func(r *http.Request) bool { _, ok := person(r); return ok },
		func(r *http.Request) ([32]byte, bool) {
			p, ok := person(r)
			if !ok {
				return [32]byte{}, false
			}
			return p.SessionHash, true
		})
}

// AuthOptions configure the authenticator.
type AuthOptions struct {
	Sessions   *session.Manager
	Allow      *allowlist.Service
	Tokens     *token.Registry
	BreakGlass *breakglass.Token
	// OAuth verifies access tokens on its protected resources (fixed or resolved at run time, see
	// oauthas.Options.ResourceFor); a request path inside a resource is a resource request.
	OAuth *oauthas.Server
	Audit *audit.Log
	// AppBearer authenticates the app's own credential kinds: on /api/v1 every app kind, elsewhere only
	// where AppBearerAt opts the kind in (nil: no app credentials accepted).
	AppBearer func(r *http.Request, kind token.Kind, hash [32]byte) (httpx.Principal, error)
	// AppBearerAt opts app credential kinds in outside /api/v1: on a resource path next to OAuth access
	// tokens (e.g. connection credentials on /p/{slug}/mcp) or on another route (a webhook). It is asked
	// only after the credential parsed as an app kind; kit kinds never reach it.
	AppBearerAt func(r *http.Request, kind token.Kind) bool
}

type authenticator struct{ o AuthOptions }

// NewAuthenticator resolves callers in this order: an Authorization header on /api/v1, on a resource
// path or on a route where AppBearerAt accepts its app kind (break-glass token, OAuth access token on
// resource paths, app credentials on /api/v1 and where opted in), then the session cookie. Credentials
// of a kind not accepted on the surface answer 401 rule token-format without a lookup.
func NewAuthenticator(o AuthOptions) httpx.Authenticator {
	return &authenticator{o}
}

var errFormat = &httpx.Error{Code: "unauthorized", Rule: "token-format",
	Detail: "The credential is malformed or of a kind this endpoint does not accept.", Suggestion: "send Authorization: Bearer <credential>"}

func (a *authenticator) resource(p string) (string, bool) {
	if a.o.OAuth == nil {
		return "", false
	}
	r, ok := a.o.OAuth.Resource(p)
	return r.Path, ok
}

// appAt reports whether bearer is an app credential opted in at r outside /api/v1 and resources.
func (a *authenticator) appAt(r *http.Request, bearer string) bool {
	if a.o.AppBearerAt == nil || a.o.AppBearer == nil {
		return false
	}
	kind, _, err := a.o.Tokens.Parse(bearer)
	return err == nil && !isKitKind(kind) && a.o.AppBearerAt(r, kind)
}

func (a *authenticator) Authenticate(r *http.Request) (httpx.Principal, error) {
	onAPI := strings.HasPrefix(r.URL.Path, "/api/v1/")
	if h := r.Header.Get("Authorization"); h != "" {
		scheme, bearer, ok := strings.Cut(h, " ")
		bearer = strings.TrimSpace(bearer)
		valid := ok && strings.EqualFold(scheme, "Bearer") && bearer != ""
		resource, onResource := "", false
		if !onAPI {
			resource, onResource = a.resource(r.URL.Path)
		}
		switch {
		case (onAPI || onResource) && !valid:
			return nil, errFormat
		case onAPI || onResource:
			return a.bearer(r, bearer, resource, onResource)
		case valid && a.appAt(r, bearer):
			return a.bearer(r, bearer, "", false)
		}
	}
	if !a.o.Sessions.HasCookie(r) {
		return nil, nil
	}
	stale := &httpx.StaleCookie{Clear: a.o.Sessions.Clear}
	s, ok, err := a.o.Sessions.FromRequest(r)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, stale
	}
	acc, err := a.o.Allow.Account(r.Context(), s.AccountID)
	if errors.Is(err, allowlist.ErrNotFound) || err == nil && acc.DisabledAt != nil {
		return nil, stale
	}
	if err != nil {
		return nil, err
	}
	return &httpx.Caller{Kind: httpx.KindPerson, AccountID: acc.ID, Email: acc.Email, Name: acc.Name, Admin: acc.Admin, SessionHash: s.Hash}, nil
}

func (a *authenticator) bearer(r *http.Request, bearer, resource string, onResource bool) (httpx.Principal, error) {
	if a.o.BreakGlass.Enabled() && a.o.BreakGlass.Match(bearer) {
		if a.o.Audit != nil {
			_ = a.o.Audit.Record(r.Context(), nil, audit.Entry{Action: audit.BreakglassUse, Outcome: audit.OK, Actor: "breakglass",
				TargetType: "path", Target: r.Method + " " + r.URL.Path})
		}
		return &httpx.Caller{Kind: httpx.KindBreakGlass, Admin: true, Name: "breakglass"}, nil
	}
	if onResource && a.appAt(r, bearer) {
		kind, hash, _ := a.o.Tokens.Parse(bearer)
		return a.o.AppBearer(r, kind, hash)
	}
	if onResource {
		p, err := a.o.OAuth.Verify(r.Context(), bearer, resource)
		switch {
		case errors.Is(err, token.ErrMalformed) || errors.Is(err, token.ErrWrongKind):
			return nil, errFormat
		case errors.Is(err, oauthas.ErrInvalidToken):
			return nil, &httpx.Error{Code: "unauthorized", Detail: "The access token is unknown, expired, revoked or for another resource.",
				Suggestion: "refresh the token or authorize again"}
		case err != nil:
			return nil, err
		}
		acc, err := a.o.Allow.Account(r.Context(), p.AccountID)
		if err != nil || acc.DisabledAt != nil {
			return nil, &httpx.Error{Code: "unauthorized", Detail: "The person behind this agent can no longer sign in."}
		}
		return &httpx.Caller{Kind: httpx.KindAgent, AccountID: acc.ID, Email: acc.Email, Name: acc.Name, Admin: acc.Admin,
			GrantID: p.GrantID, Scope: p.Scope, Resource: p.Resource}, nil
	}
	kind, hash, err := a.o.Tokens.Parse(bearer)
	if err != nil || isKitKind(kind) || a.o.AppBearer == nil {
		return nil, errFormat
	}
	return a.o.AppBearer(r, kind, hash)
}

func isKitKind(k token.Kind) bool {
	switch k {
	case token.KindSession, token.KindOAuthAccess, token.KindOAuthRefresh, token.KindOAuthCode, token.KindDeviceCode:
		return true
	}
	return false
}

// OAuthCaller is the oauthas.SessionResolver over the chain's principal: persons decide; the admin
// token and credentials of agents or apps are callers that cannot decide (403 person-required).
func OAuthCaller(r *http.Request) (oauthas.Caller, bool) {
	p, ok := httpx.PrincipalFrom(r.Context())
	if !ok {
		return oauthas.Caller{}, false
	}
	return oauthas.Caller{AccountID: p.AccountID, Email: p.Email, Admin: p.Admin, Person: p.Kind == httpx.KindPerson}, true
}

// MCPVerify is the mcpx verify function behind the chain: the chain already authenticated the bearer
// on the resource path, so it returns the chain's principal (an agent, the admin token, or an app
// credential the app opted in on the resource with AuthOptions.AppBearerAt).
func MCPVerify(ctx context.Context, _ string) (any, error) {
	p, ok := httpx.PrincipalFrom(ctx)
	if !ok || p.Kind != httpx.KindAgent && p.Kind != httpx.KindBreakGlass && p.Kind != httpx.KindApp {
		return nil, errors.New("handlers: no agent principal on this request")
	}
	return p, nil
}

func actor(p httpx.Principal) allowlist.Actor {
	return allowlist.Actor{AccountID: p.AccountID, Label: p.Actor()}
}
