// Package app wires every webmcp-kit package into the App Name server: configuration, credentials,
// logging, storage, sign-in, allow-list, sessions, CSRF, OAuth for agents with the device grant for
// scripts, the MCP endpoint, the audit log and the web app. Product code goes into its own packages and is
// registered on the mux here, always through httpx.Handle.
package app

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/auth/breakglass"
	"github.com/Nyv3n/webmcp-kit/auth/handlers"
	"github.com/Nyv3n/webmcp-kit/auth/oauthas"
	"github.com/Nyv3n/webmcp-kit/auth/oidc"
	"github.com/Nyv3n/webmcp-kit/auth/secretbox"
	"github.com/Nyv3n/webmcp-kit/auth/session"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/config"
	"github.com/Nyv3n/webmcp-kit/httpx"
	"github.com/Nyv3n/webmcp-kit/logx"
	"github.com/Nyv3n/webmcp-kit/mcpx"
	"github.com/Nyv3n/webmcp-kit/sqlitex"
	"github.com/Nyv3n/webmcp-kit/sqlitex/store"
	"github.com/Nyv3n/webmcp-kit/templates"
	"github.com/Nyv3n/webmcp-kit/webassets"

	"appslug/internal/storage"
	"appslug/web"
)

const (
	// EnvPrefix starts every setting name (APP_PUBLIC_URL, ...).
	EnvPrefix = "APP_"
	// Name is the product name shown in pages and titles.
	Name = "App Name"
	// Lead is one sentence on what the app is for (sign-in page).
	Lead = "App Name: replace this sentence with what the app is for."
	// ScriptKind is the app credential scripts receive through the device grant.
	ScriptKind = token.Kind("script")
	// CLIClient is the static OAuth client of the device grant.
	CLIClient = "appslug-cli"
	// MCPPath is the OAuth-protected MCP endpoint.
	MCPPath = "/mcp"
)

// Prefixes are the credential prefixes: the five kit kinds and the app's own.
var Prefixes = map[token.Kind]string{
	token.KindSession: "aps_", token.KindOAuthAccess: "apa_", token.KindOAuthRefresh: "apr_",
	token.KindOAuthCode: "apc_", token.KindDeviceCode: "apv_", ScriptKind: "apx_",
}

// App is the wired server.
type App struct {
	Handler http.Handler
	Mux     *http.ServeMux
	DB      *sqlitex.DB
	Store   *store.Stores
	Allow   *allowlist.Service
	Tokens  *token.Registry
	Audit   *audit.Log
}

// Load reads the configuration from the environment (all problems at once).
func Load(env func(string) (string, bool), environ []string) (config.Kit, error) {
	l := config.NewLoader(EnvPrefix, env, environ)
	l.SetDefault("LISTEN_ADDR", "0.0.0.0:8080")
	k := config.LoadKit(l)
	return k, l.Finish()
}

// Build wires every kit package in the documented order; logw receives the JSON log lines.
func Build(ctx context.Context, k config.Kit, logw io.Writer) (*App, error) {
	reg, err := token.NewRegistry(Prefixes)
	if err != nil {
		return nil, err
	}
	log := logx.New(logw, k.LogLevel, logx.NewRedactor(reg.RedactPattern(), []string{k.OIDC.ClientSecret, k.AdminToken}, !k.LogEmails))
	box, err := secretbox.OpenKeyFile(k.SecretKeyFile, true)
	if err != nil {
		return nil, err
	}
	db, err := storage.Open(ctx, k.DataDir)
	if err != nil {
		return nil, err
	}
	a := &App{DB: db, Store: store.New(db), Tokens: reg}
	base := k.PublicURL.String()
	a.Audit = audit.New(a.Store.Audit, log)
	sessions := session.NewManager(a.Store.Sessions, session.Options{CookieName: "appslug", Secure: k.PublicURL.Scheme == "https",
		Idle: k.SessionIdle, Max: k.SessionMax, Tokens: reg})
	brand := templates.Brand{Name: Name, Logo: web.Logo(), Lead: Lead}
	pages, err := templates.New(brand)
	if err != nil {
		return nil, err
	}
	favicon, err := webassets.FaviconHandler(brand.Logo)
	if err != nil {
		return nil, err
	}
	creds := &scriptCredentials{db: db, tokens: reg}
	oauth, err := oauthas.New(a.Store.OAuth, oauthas.Options{
		Issuer:        base,
		Resources:     []oauthas.Resource{{Path: MCPPath, Name: Name + " MCP", Scopes: []string{"read", "write"}}},
		StaticClients: []oauthas.StaticClient{{ID: CLIClient, Name: Name + " command line", Scopes: []string{"read"}}},
		Tokens:        reg, Box: box, Audit: a.Audit,
		Device: &oauthas.DeviceOptions{
			Hints:      oauthas.Schema{{Name: "host", Label: "Computer", Type: "string", Max: 64}},
			Form:       oauthas.Schema{{Name: "label", Label: "Label", Type: "string", Required: true, Max: 40}},
			Issue:      creds.issue,
			ResultPage: pages.DeviceResult,
		},
	})
	if err != nil {
		return nil, err
	}
	hooks := append([]allowlist.RevokeHook{sessions.RevokeHook()}, oauth.RevokeHooks()...)
	hooks = append(hooks, creds)
	a.Allow = allowlist.New(a.Store.AllowList, allowlist.Options{AdminEmails: k.AdminEmails, Audit: a.Audit}, hooks...)
	creds.allow = a.Allow
	bg, err := breakglass.New(k.AdminToken, k.AdminTokenDisabled)
	if err != nil {
		return nil, err
	}
	guard := handlers.CSRFGuard(base, box)
	d := handlers.Deps{
		RP: oidc.New(oidc.Config{Issuer: k.OIDC.Issuer, ClientID: k.OIDC.ClientID, ClientSecret: k.OIDC.ClientSecret,
			RedirectURL: base + "/auth/callback", SwitchPrompt: k.OIDC.SwitchPrompt}),
		Box: box, Sessions: sessions, Allow: a.Allow, CSRF: guard, Audit: a.Audit, Pages: pages,
		Brand: brand, PublicURL: base, Log: log,
	}

	mux := http.NewServeMux()
	a.Mux = mux
	health := httpx.Health(db.Ping)
	httpx.Handle(mux, "GET /api/v1/healthz", health)
	httpx.Handle(mux, "GET /api/v1/readyz", health)
	httpx.Handle(mux, "/auth/", handlers.SignIn(d))
	httpx.Handle(mux, "GET /api/v1/me", handlers.Me(d, nil))
	al := handlers.AllowList(d)
	httpx.Handle(mux, "/api/v1/allowlist", al)
	httpx.Handle(mux, "/api/v1/allowlist/", al)
	httpx.Handle(mux, "/api/v1/accounts/", al)
	httpx.Handle(mux, "GET /api/v1/audit", audit.Handler(a.Audit))
	oauth.Routes(mux)
	oauth.API(mux, handlers.OAuthCaller)
	httpx.Handle(mux, "GET /_kit/", webassets.Handler())
	httpx.Handle(mux, "GET "+webassets.FaviconPath, favicon)
	httpx.Handle(mux, "GET "+webassets.FaviconICOPath, favicon)
	shell, assets := webApp(web.Dist())
	httpx.Handle(mux, "GET /{$}", shell)
	httpx.Handle(mux, "GET /assets/", assets)
	httpx.HandleFunc(mux, "GET /api/v1/whoami", whoami)
	httpx.Handle(mux, MCPPath, mcpx.Handler(newMCP, mcpx.Options{
		ResourceMetadataURL: base + "/.well-known/oauth-protected-resource" + MCPPath,
		Verify:              handlers.MCPVerify,
	}))

	a.Handler = httpx.Chain(httpx.Options{
		Log: log, PublicURL: k.PublicURL, Hosted: k.Hosted, TrustedProxies: k.TrustedProxies,
		Limits: httpx.Limits{PerRoute: map[string]int64{MCPPath: 4 << 20}},
		Rate:   httpx.RateOptions{PerSecond: k.RateLimit, Burst: k.RateBurst, StrictPerMinute: k.RateStrict},
		Auth: handlers.NewAuthenticator(handlers.AuthOptions{Sessions: sessions, Allow: a.Allow, Tokens: reg, BreakGlass: bg,
			OAuth: oauth, Audit: a.Audit, AppBearer: creds.bearer}),
		CSRF:            guard,
		Audit:           a.Audit,
		Public:          PublicRoutes,
		CacheShell:      func(r *http.Request) bool { return r.URL.Path == "/" },
		CacheAssets:     func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/assets/") },
		SignInRedirect:  []httpx.Route{{Method: "GET", Pattern: "/device"}},
		BearerChallenge: oauth.Challenge,
	}, mux)
	return a, nil
}

// PublicRoutes are the app's own unauthenticated routes on top of the kit's fixed list: the built web
// app's static files.
var PublicRoutes = []httpx.Route{{Method: "GET", Pattern: "/assets/"}}

// whoami answers the caller; scripts use it to check their credential.
func whoami(w http.ResponseWriter, r *http.Request) {
	p, _ := httpx.PrincipalFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"actor": p.Actor()})
}

// newMCP builds the MCP server of one request; tools act with exactly the caller's rights.
func newMCP(_ *http.Request, principal any) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "appslug", Version: "0"}, &mcp.ServerOptions{
		Instructions: mcpx.Instructions(Lead, "Call whoami to see which person you act for."),
	})
	mcp.AddTool(s, &mcp.Tool{Name: "whoami", Description: "Return the email of the person this agent acts for. Takes no arguments. Example result: \"ada@example.org\"."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			p, _ := principal.(httpx.Principal)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: p.Actor()}}}, nil, nil
		})
	return s
}
