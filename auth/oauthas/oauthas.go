package oauthas

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/secretbox"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

// Resource is a protected resource (an MCP endpoint) at Path, e.g. "/mcp" or "/p/alpha/mcp". Its URL
// (Issuer + Path) is the audience of every access token issued for it: a token is accepted only there.
type Resource struct {
	Path, Name string
	Scopes     []string
}

// StaticClient is a client the app declares (used by the device grant; never evicted).
type StaticClient struct {
	ID, Name string
	Scopes   []string
}

// Options configure the authorization server.
type Options struct {
	// Issuer is the public URL.
	Issuer string
	// Resources are the fixed resources. ResourceFor resolves resources created at run time (one per
	// project, ...): it answers the resource at exactly path, or false. It is called for request paths
	// and their parents on resource requests, so it must be cheap. The fixed list is consulted first;
	// at least one of the two is required.
	Resources   []Resource
	ResourceFor func(path string) (Resource, bool)
	// Scopes are the scopes of resources from ResourceFor, for the server metadata (the fixed
	// resources' scopes are added automatically).
	Scopes        []string
	StaticClients []StaticClient
	// ClientCap bounds dynamic clients (default 2,000).
	ClientCap int
	// AccessTTL (default 1 h), RefreshTTL (default 30 d), CodeTTL (default 120 s).
	AccessTTL, RefreshTTL, CodeTTL time.Duration
	Tokens                         *token.Registry
	// Box is reserved for sealed values; optional.
	Box    *secretbox.Box
	Audit  *audit.Log
	Device *DeviceOptions
	// Now is the clock (default time.Now).
	Now func() time.Time
}

// Caller is the signed-in caller of the consent, agents and device REST: a person (Person true) or the
// break-glass admin (AccountID 0, Admin true, Person false).
type Caller struct {
	AccountID int64
	Email     string
	Admin     bool
	Person    bool
}

// SessionResolver returns the caller of r, false when anonymous.
type SessionResolver func(r *http.Request) (Caller, bool)

// Principal is a verified access token.
type Principal struct {
	AccountID, GrantID int64
	Scope, Resource    string
}

// ErrInvalidToken is returned by Verify for unknown, revoked, expired or misplaced access tokens.
var ErrInvalidToken = errors.New("oauthas: invalid access token")

// Server is the OAuth 2.1 authorization server (authorization code with PKCE, refresh rotation,
// dynamic registration, revocation, device authorization grant).
type Server struct {
	s    Store
	o    Options
	sess SessionResolver
}

// New validates o and registers the static clients.
func New(s Store, o Options) (*Server, error) {
	o.Issuer = strings.TrimSuffix(o.Issuer, "/")
	var errs []error
	if o.Issuer == "" {
		errs = append(errs, errors.New("oauthas: Issuer is required"))
	}
	if o.Tokens == nil {
		errs = append(errs, errors.New("oauthas: Tokens is required"))
	}
	if len(o.Resources) == 0 && o.ResourceFor == nil {
		errs = append(errs, errors.New("oauthas: at least one Resource or a ResourceFor resolver is required"))
	}
	for _, r := range o.Resources {
		if !validResource(r, r.Path) {
			errs = append(errs, fmt.Errorf("oauthas: resource %q needs a path starting with / and at least one scope", r.Path))
		}
	}
	if o.Device != nil && o.Device.Issue == nil {
		errs = append(errs, errors.New("oauthas: Device.Issue is required"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if o.ClientCap <= 0 {
		o.ClientCap = 2000
	}
	if o.AccessTTL <= 0 {
		o.AccessTTL = time.Hour
	}
	if o.RefreshTTL <= 0 {
		o.RefreshTTL = 30 * 24 * time.Hour
	}
	if o.CodeTTL <= 0 {
		o.CodeTTL = 120 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if d := o.Device; d != nil {
		if d.TTL <= 0 {
			d.TTL = 600 * time.Second
		}
		if d.Interval <= 0 {
			d.Interval = 5 * time.Second
		}
		if d.PendingCap <= 0 {
			d.PendingCap = 1000
		}
		if err := errors.Join(d.Hints.check(), d.Form.check()); err != nil {
			return nil, err
		}
	}
	srv := &Server{s: s, o: o}
	for _, c := range o.StaticClients {
		if c.ID == "" || c.Name == "" {
			return nil, errors.New("oauthas: static clients need an id and a name")
		}
		if err := s.UpsertStaticClient(context.Background(), Client{ID: c.ID, Name: c.Name, Static: true, CreatedAt: srv.now()}); err != nil {
			return nil, err
		}
	}
	return srv, nil
}

func (s *Server) now() time.Time { return s.o.Now().UTC() }

func (s *Server) record(ctx context.Context, e audit.Entry) {
	if s.o.Audit != nil {
		_ = s.o.Audit.Record(ctx, nil, e)
	}
}

func validResource(r Resource, path string) bool {
	return r.Path == path && strings.HasPrefix(path, "/") && len(r.Scopes) > 0
}

// resourceAt is the one resource lookup: the fixed list, then the resolver; an answer for another path
// than the one asked (or without scopes) is ignored.
func (s *Server) resourceAt(path string) (Resource, bool) {
	if i := slices.IndexFunc(s.o.Resources, func(r Resource) bool { return r.Path == path }); i >= 0 {
		return s.o.Resources[i], true
	}
	if s.o.ResourceFor == nil || !strings.HasPrefix(path, "/") {
		return Resource{}, false
	}
	r, ok := s.o.ResourceFor(path)
	if !ok || !validResource(r, path) {
		return Resource{}, false
	}
	return r, true
}

// resource resolves a resource URL (Issuer + path).
func (s *Server) resource(uri string) (Resource, bool) {
	path, ok := strings.CutPrefix(uri, s.o.Issuer)
	if !ok {
		return Resource{}, false
	}
	return s.resourceAt(path)
}

// Resource returns the protected resource a request path lies in: the resource at the path itself or
// at its nearest parent ("/p/alpha/mcp/sse" lies in "/p/alpha/mcp").
func (s *Server) Resource(requestPath string) (Resource, bool) {
	for p := requestPath; len(p) > 1 && strings.HasPrefix(p, "/"); p = p[:strings.LastIndex(p, "/")] {
		if r, ok := s.resourceAt(p); ok {
			return r, true
		}
	}
	return Resource{}, false
}

func (s *Server) staticClient(id string) (StaticClient, bool) {
	i := slices.IndexFunc(s.o.StaticClients, func(c StaticClient) bool { return c.ID == id })
	if i < 0 {
		return StaticClient{}, false
	}
	return s.o.StaticClients[i], true
}

// Routes registers the metadata and OAuth endpoints (public routes).
func (s *Server) Routes(mux *http.ServeMux) {
	httpx.HandleFunc(mux, "GET /.well-known/oauth-authorization-server", s.metadata)
	httpx.HandleFunc(mux, "GET /.well-known/oauth-protected-resource", s.resourceMetadata)
	httpx.HandleFunc(mux, "GET /.well-known/oauth-protected-resource/", s.resourceMetadata)
	httpx.HandleFunc(mux, "POST /oauth/register", s.register)
	httpx.HandleFunc(mux, "GET /oauth/authorize", s.authorize)
	httpx.HandleFunc(mux, "POST /oauth/token", s.tokenEndpoint)
	httpx.HandleFunc(mux, "POST /oauth/revoke", s.revoke)
	if s.o.Device != nil {
		httpx.HandleFunc(mux, "POST /oauth/device/authorize", s.deviceAuthorize)
	}
}

// API registers the session REST (consent, agents, device approval) and GET /device; sess resolves the
// caller (also used by GET /oauth/authorize to send anonymous people to sign-in).
func (s *Server) API(mux *http.ServeMux, sess SessionResolver) {
	s.sess = sess
	httpx.HandleFunc(mux, "GET /api/v1/oauth/request", s.consentRequest)
	httpx.HandleFunc(mux, "POST /api/v1/oauth/approve", s.consentDecision(true))
	httpx.HandleFunc(mux, "POST /api/v1/oauth/deny", s.consentDecision(false))
	httpx.HandleFunc(mux, "GET /api/v1/agents", s.listAgents)
	httpx.HandleFunc(mux, "DELETE /api/v1/agents/{id}", s.deleteAgent)
	if s.o.Device != nil {
		httpx.HandleFunc(mux, "GET /device", s.devicePage)
		httpx.HandleFunc(mux, "GET /api/v1/device/{code}", s.deviceInfo)
		httpx.HandleFunc(mux, "POST /api/v1/device/{code}/approve", s.deviceDecision(true))
		httpx.HandleFunc(mux, "POST /api/v1/device/{code}/deny", s.deviceDecision(false))
	}
}

// Challenge returns the WWW-Authenticate value for a 401 on a resource path ("" elsewhere).
func (s *Server) Challenge(r *http.Request) string {
	if res, ok := s.Resource(r.URL.Path); ok {
		return `Bearer resource_metadata="` + s.o.Issuer + "/.well-known/oauth-protected-resource" + res.Path + `"`
	}
	return ""
}

func (s *Server) metadata(w http.ResponseWriter, _ *http.Request) {
	scopes := slices.Clone(s.o.Scopes)
	for _, r := range s.o.Resources {
		for _, sc := range r.Scopes {
			if !slices.Contains(scopes, sc) {
				scopes = append(scopes, sc)
			}
		}
	}
	m := map[string]any{
		"issuer":                                     s.o.Issuer,
		"authorization_endpoint":                     s.o.Issuer + "/oauth/authorize",
		"token_endpoint":                             s.o.Issuer + "/oauth/token",
		"registration_endpoint":                      s.o.Issuer + "/oauth/register",
		"revocation_endpoint":                        s.o.Issuer + "/oauth/revoke",
		"response_types_supported":                   []string{"code"},
		"grant_types_supported":                      []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":           []string{"S256"},
		"token_endpoint_auth_methods_supported":      []string{"none"},
		"revocation_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                           scopes,
	}
	if s.o.Device != nil {
		m["device_authorization_endpoint"] = s.o.Issuer + "/oauth/device/authorize"
		m["grant_types_supported"] = []string{"authorization_code", "refresh_token", grantDevice}
	}
	httpx.WriteJSON(w, http.StatusOK, m)
}

func (s *Server) resourceMetadata(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/.well-known/oauth-protected-resource")
	var res Resource
	ok := false
	if path == "" && len(s.o.Resources) == 1 && s.o.ResourceFor == nil {
		res, ok = s.o.Resources[0], true // the only resource, also at the bare metadata URL
	} else if path != "" {
		res, ok = s.resourceAt(path)
	}
	if !ok {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "not-found", Detail: "No protected resource lives at " + path + ".",
			Suggestion: "append the resource path, e.g. /.well-known/oauth-protected-resource/mcp"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.o.Issuer + res.Path,
		"resource_name":            res.Name,
		"authorization_servers":    []string{s.o.Issuer},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         res.Scopes,
	})
}

// oauthError writes an RFC 6749 error answer.
func oauthError(w http.ResponseWriter, status int, code, desc string) {
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

func (s *Server) caller(r *http.Request) (Caller, bool) {
	if s.sess == nil {
		return Caller{}, false
	}
	return s.sess(r)
}

// person requires a signed-in person; it writes the problem and returns false otherwise.
func (s *Server) person(w http.ResponseWriter, r *http.Request) (Caller, bool) {
	c, ok := s.caller(r)
	if !ok {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "Sign in first."})
		return c, false
	}
	if !c.Person {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "forbidden", Rule: "person-required",
			Detail: "Only a signed-in person can decide this; the admin token and agents cannot."})
		return c, false
	}
	return c, true
}

func actorEntry(c Caller, action, targetType, target string, outcome audit.Outcome, detail map[string]any) audit.Entry {
	e := audit.Entry{Action: action, Outcome: outcome, TargetType: targetType, Target: target, Detail: detail}
	switch {
	case c.Person:
		id := c.AccountID
		e.ActorID, e.Actor = &id, c.Email
	case c.Admin:
		e.Actor = "breakglass"
	}
	return e
}
