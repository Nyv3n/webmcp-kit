//go:build !webmcpkit_production

// Command testapp is a minimal app wired to every kit package. The kit's conformance test runs the
// suite against it; it also runs by hand for a manual sign-in check:
//
//	go run ./cmd/devidp -prefix TESTAPP -client testapp:secret:http://127.0.0.1:8080/auth/callback
//	TESTAPP_PUBLIC_URL=http://127.0.0.1:8080 TESTAPP_OIDC_ISSUER=http://127.0.0.1:8495 \
//	TESTAPP_OIDC_CLIENT_ID=testapp TESTAPP_OIDC_CLIENT_SECRET=secret \
//	TESTAPP_ADMIN_EMAILS=alice@example.test TESTAPP_DATA_DIR=./tmp go run ./testkit/conformance/testapp
//
// It is a test fixture, not a starter: no product logic, credentials of the app kind "script" only.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing/fstest"
	"time"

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
)

const (
	appID      = 0x74737431 // "tst1"
	scriptKind = token.Kind("script")
)

// appSchema adds the app's own credential table next to the kit's reference schema.
const appSchema = `CREATE TABLE app_credential (
    hash       BLOB    PRIMARY KEY CHECK (length(hash) = 32),
    account_id INTEGER NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    hint       TEXT    NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;`

type app struct {
	handler http.Handler
	mux     *http.ServeMux
	db      *sqlitex.DB
	st      *store.Stores
	allow   *allowlist.Service
	reg     *token.Registry
	now     func() time.Time
	// projects holds the slugs of the resources created at run time (variant projects only).
	projects sync.Map
}

// variant selects the app's OAuth resources: the fixed resource /mcp (the zero value) or, with projects,
// only resources created at run time at /p/{slug}/mcp through oauthas.Options.ResourceFor.
type variant struct{ projects bool }

// AddProject creates the resource /p/{slug}/mcp and returns its path.
func (a *app) AddProject(slug string) string {
	a.projects.Store(slug, struct{}{})
	return "/p/" + slug + "/mcp"
}

// project resolves a resource path "/p/{slug}/mcp" of an existing project.
func (a *app) project(path string) (oauthas.Resource, bool) {
	rest, ok := strings.CutPrefix(path, "/p/")
	slug, ok2 := strings.CutSuffix(rest, "/mcp")
	if !ok || !ok2 || slug == "" || strings.Contains(slug, "/") {
		return oauthas.Resource{}, false
	}
	if _, ok := a.projects.Load(slug); !ok {
		return oauthas.Resource{}, false
	}
	return oauthas.Resource{Path: path, Name: "Project " + slug, Scopes: []string{"read", "write"}}, true
}

func main() {
	l := config.NewLoader("TESTAPP", os.LookupEnv, os.Environ())
	k := config.LoadKit(l)
	if err := l.Finish(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := os.MkdirAll(k.DataDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	a, err := build(ctx, k, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = a.db.Close() }()
	srv := &http.Server{Addr: k.ListenAddr, Handler: a.handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown) //nolint:contextcheck // the run context is already done
	}()
	fmt.Fprintf(os.Stderr, "testapp listening on %s (public URL %s)\n", k.ListenAddr, k.PublicURL)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// build wires every kit package in the documented order, with the fixed resource /mcp.
func build(ctx context.Context, k config.Kit, logw io.Writer) (*app, error) {
	return buildVariant(ctx, k, logw, variant{})
}

// buildVariant wires every kit package in the documented order.
func buildVariant(ctx context.Context, k config.Kit, logw io.Writer, v variant) (*app, error) {
	reg, err := token.NewRegistry(map[token.Kind]string{token.KindSession: "tsa_", token.KindOAuthAccess: "tsb_",
		token.KindOAuthRefresh: "tsc_", token.KindOAuthCode: "tsd_", token.KindDeviceCode: "tse_", scriptKind: "tsx_"})
	if err != nil {
		return nil, err
	}
	log := logx.New(logw, k.LogLevel, logx.NewRedactor(reg.RedactPattern(), []string{k.OIDC.ClientSecret, k.AdminToken}, !k.LogEmails))
	box, err := secretbox.OpenKeyFile(k.SecretKeyFile, true)
	if err != nil {
		return nil, err
	}
	db, err := sqlitex.Open(ctx, filepath.Join(k.DataDir, "testapp.db"), sqlitex.Options{AppID: appID, Migrations: fstest.MapFS{
		"0001_auth.sql": {Data: []byte(sqlitex.ReferenceSchema)},
		"0002_app.sql":  {Data: []byte(appSchema)},
	}})
	if err != nil {
		return nil, err
	}
	a := &app{db: db, st: store.New(db), reg: reg, now: time.Now}
	base := k.PublicURL.String()
	auditLog := audit.New(a.st.Audit, log)
	sessions := session.NewManager(a.st.Sessions, session.Options{CookieName: "testapp", Secure: k.PublicURL.Scheme == "https",
		Idle: k.SessionIdle, Max: k.SessionMax, Tokens: reg})
	logo := webassets.Icon{Shapes: []webassets.Shape{
		{Tag: "rect", Attrs: map[string]string{"x": "4", "y": "4", "width": "16", "height": "16", "rx": "3"}}}}
	pages, err := templates.New(templates.Brand{Name: "Test App", Logo: logo, Lead: "Kit test app"})
	if err != nil {
		return nil, err
	}
	favicon, err := webassets.FaviconHandler(logo)
	if err != nil {
		return nil, err
	}
	resources := oauthas.Options{Resources: []oauthas.Resource{{Path: "/mcp", Name: "Test App MCP", Scopes: []string{"read", "write"}}}}
	if v.projects {
		resources = oauthas.Options{ResourceFor: a.project, Scopes: []string{"read", "write"}}
	}
	oauth, err := oauthas.New(a.st.OAuth, oauthas.Options{
		Issuer:        base,
		Resources:     resources.Resources,
		ResourceFor:   resources.ResourceFor,
		Scopes:        resources.Scopes,
		StaticClients: []oauthas.StaticClient{{ID: "testapp-cli", Name: "Test script", Scopes: []string{"read"}}},
		Tokens:        reg, Box: box, Audit: auditLog,
		Device: &oauthas.DeviceOptions{
			Hints:      oauthas.Schema{{Name: "host", Label: "Host", Type: "string", Max: 64}},
			Form:       oauthas.Schema{{Name: "label", Label: "Label", Type: "string", Required: true, Max: 40}},
			Issue:      a.issueScript,
			ResultPage: pages.DeviceResult,
		},
	})
	if err != nil {
		return nil, err
	}
	hooks := append([]allowlist.RevokeHook{sessions.RevokeHook()}, oauth.RevokeHooks()...)
	hooks = append(hooks, scriptHook{a})
	a.allow = allowlist.New(a.st.AllowList, allowlist.Options{AdminEmails: k.AdminEmails, Audit: auditLog}, hooks...)
	bg, err := breakglass.New(k.AdminToken, k.AdminTokenDisabled)
	if err != nil {
		return nil, err
	}
	guard := handlers.CSRFGuard(base, box)
	d := handlers.Deps{
		RP: oidc.New(oidc.Config{Issuer: k.OIDC.Issuer, ClientID: k.OIDC.ClientID, ClientSecret: k.OIDC.ClientSecret,
			RedirectURL: base + "/auth/callback", SwitchPrompt: k.OIDC.SwitchPrompt}),
		Box: box, Sessions: sessions, Allow: a.allow, CSRF: guard, Audit: auditLog, Pages: pages,
		Brand: templates.Brand{Name: "Test App"}, PublicURL: base, Log: log,
	}

	mux := http.NewServeMux()
	a.mux = mux
	health := httpx.Health(db.Ping)
	httpx.Handle(mux, "GET /api/v1/healthz", health)
	httpx.Handle(mux, "GET /api/v1/readyz", health)
	httpx.Handle(mux, "/auth/", handlers.SignIn(d))
	httpx.Handle(mux, "GET /api/v1/me", handlers.Me(d, nil))
	al := handlers.AllowList(d)
	httpx.Handle(mux, "/api/v1/allowlist", al)
	httpx.Handle(mux, "/api/v1/allowlist/", al)
	httpx.Handle(mux, "/api/v1/accounts/", al)
	httpx.Handle(mux, "GET /api/v1/audit", audit.Handler(auditLog))
	oauth.Routes(mux)
	oauth.API(mux, handlers.OAuthCaller)
	httpx.Handle(mux, "GET /_kit/", webassets.Handler())
	httpx.Handle(mux, "GET "+webassets.FaviconPath, favicon)
	httpx.Handle(mux, "GET "+webassets.FaviconICOPath, favicon)
	httpx.HandleFunc(mux, "GET /{$}", shell)
	httpx.HandleFunc(mux, "GET /api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		p, _ := httpx.PrincipalFrom(r.Context())
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"actor": p.Actor()})
	})
	if v.projects {
		httpx.HandleFunc(mux, "/p/{slug}/mcp", func(w http.ResponseWriter, r *http.Request) {
			mcpx.Handler(newMCP, mcpx.Options{
				ResourceMetadataURL: base + "/.well-known/oauth-protected-resource" + r.URL.Path,
				Verify:              handlers.MCPVerify,
			}).ServeHTTP(w, r)
		})
	} else {
		httpx.Handle(mux, "/mcp", mcpx.Handler(newMCP, mcpx.Options{
			ResourceMetadataURL: base + "/.well-known/oauth-protected-resource/mcp",
			Verify:              handlers.MCPVerify,
		}))
	}

	a.handler = httpx.Chain(httpx.Options{
		Log: log, PublicURL: k.PublicURL, Hosted: k.Hosted, TrustedProxies: k.TrustedProxies,
		Limits: httpx.Limits{PerRoute: map[string]int64{"/mcp": 4 << 20}},
		Rate:   httpx.RateOptions{PerSecond: k.RateLimit, Burst: k.RateBurst, StrictPerMinute: k.RateStrict},
		Auth: handlers.NewAuthenticator(handlers.AuthOptions{Sessions: sessions, Allow: a.allow, Tokens: reg, BreakGlass: bg,
			OAuth: oauth, Audit: auditLog, AppBearer: a.scriptBearer}),
		CSRF:            guard,
		Audit:           auditLog,
		CacheShell:      func(r *http.Request) bool { return r.URL.Path == "/" },
		SignInRedirect:  []httpx.Route{{Method: "GET", Pattern: "/device"}},
		BearerChallenge: oauth.Challenge,
	}, mux)
	return a, nil
}

var shellPage = template.Must(template.New("shell").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Test App</title><script src="{{.Theme}}"></script>
<link rel="stylesheet" href="{{.Tokens}}"><link rel="stylesheet" href="{{.Base}}"><link rel="stylesheet" href="{{.Components}}">
</head><body><main class="page"><h1>Test App</h1>
<p>Kit test app. <a href="/auth/login?return_to=%2F">Sign in</a>, then open <a href="/api/v1/me">/api/v1/me</a>.</p>
</main></body></html>`))

func shell(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = shellPage.Execute(w, map[string]string{"Theme": webassets.Path("theme.js"), "Tokens": webassets.Path("tokens.css"),
		"Base": webassets.Path("base.css"), "Components": webassets.Path("components.css")})
}

func newMCP(_ *http.Request, principal any) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "testapp", Version: "0"}, &mcp.ServerOptions{
		Instructions: mcpx.Instructions("Kit test app.", "Call whoami to see who you act as."),
	})
	mcp.AddTool(s, &mcp.Tool{Name: "whoami", Description: "Return the person this agent acts for. Takes no arguments."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			p, _ := principal.(httpx.Principal)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: p.Actor()}}}, nil, nil
		})
	return s
}

// issueScript mints the app credential for an approved device request (inside the request's transaction).
func (a *app) issueScript(ctx context.Context, tx *sql.Tx, req oauthas.DeviceRequest) (string, time.Duration, map[string]any, error) {
	if req.ApprovedBy == nil {
		return "", 0, nil, errors.New("testapp: device request without approver")
	}
	plain, hash, err := a.reg.New(scriptKind)
	if err != nil {
		return "", 0, nil, err
	}
	label, _ := req.Decision["label"].(string)
	ttl := 24 * time.Hour
	_, err = tx.ExecContext(ctx, `INSERT INTO app_credential(hash, account_id, name, hint, expires_at) VALUES (?, ?, ?, ?, ?)`,
		hash[:], *req.ApprovedBy, label, token.Hint(plain), a.now().Add(ttl).UnixMilli())
	return plain, ttl, map[string]any{"label": label}, err
}

// scriptBearer authenticates the app's own credentials on /api/v1.
func (a *app) scriptBearer(r *http.Request, kind token.Kind, hash [32]byte) (httpx.Principal, error) {
	if kind != scriptKind {
		return nil, &httpx.Error{Code: "unauthorized", Rule: "token-format", Detail: "This credential is not accepted here."}
	}
	var accountID int64
	err := a.db.R.QueryRowContext(r.Context(), `SELECT account_id FROM app_credential WHERE hash = ? AND expires_at > ?`,
		hash[:], a.now().UnixMilli()).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &httpx.Error{Code: "unauthorized", Detail: "The credential is unknown, expired or revoked."}
	}
	if err != nil {
		return nil, err
	}
	acc, err := a.allow.Account(r.Context(), accountID)
	if err != nil || acc.DisabledAt != nil {
		return nil, &httpx.Error{Code: "unauthorized", Detail: "The credential's owner can no longer sign in."}
	}
	return &httpx.Caller{Kind: httpx.KindApp, AccountID: acc.ID, Email: acc.Email, Name: acc.Name, Admin: acc.Admin}, nil
}

// scriptHook revokes the app credentials of a person whose access ends.
type scriptHook struct{ a *app }

func (scriptHook) Kind() string  { return "script" }
func (scriptHook) Label() string { return "Script credentials" }

func (h scriptHook) Count(ctx context.Context, accountID int64) (int, []allowlist.Item, error) {
	rows, err := h.a.db.R.QueryContext(ctx, `SELECT name, hint FROM app_credential WHERE account_id = ? ORDER BY name`, accountID)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = rows.Close() }()
	var items []allowlist.Item
	for rows.Next() {
		var it allowlist.Item
		if err := rows.Scan(&it.Name, &it.Hint); err != nil {
			return 0, nil, err
		}
		items = append(items, it)
	}
	return len(items), items, rows.Err()
}

func (scriptHook) Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM app_credential WHERE account_id = ?`, accountID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
