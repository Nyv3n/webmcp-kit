# Adopting webmcp-kit

How an app takes the kit into use. Part 1 covers the design package (kit v0.1.0), part 2 the server and auth
packages (kit v0.2.0); the ops templates follow in a later part. What changes between versions is listed in
[CHANGELOG.md](../CHANGELOG.md).

## 1. Design package

### 1.1 Add the kit at a tag

The kit is a git submodule pinned to a tag; apps never follow a branch.

```sh
git submodule add https://github.com/Nyv3n/webmcp-kit.git webmcp-kit
git -C webmcp-kit checkout v0.1.0
git add .gitmodules webmcp-kit
```

Go code that uses kit packages (for example `webassets` or the design checker) points the module at the
submodule in the app's `go.mod`:

```text
require github.com/Nyv3n/webmcp-kit v0.1.0
replace github.com/Nyv3n/webmcp-kit => ./webmcp-kit
```

The kit adds no dependency the app does not already pin; compare the app's `MANIFEST.md` with the kit's
[MANIFEST.md](../MANIFEST.md).

### 1.2 Use the ui package from the pnpm workspace

`pnpm-workspace.yaml` at the app root lists the app's web package and the kit's:

```yaml
packages:
  - web
  - webmcp-kit/web
```

The app's `web/package.json` depends on it through the workspace:

```json
{ "dependencies": { "@webmcp-kit/ui": "workspace:*" } }
```

The package ships Svelte 5 and TypeScript sources; the app's own Vite and `@sveltejs/vite-plugin-svelte` compile
them. `svelte` is a peer dependency at the version in the kit's manifest.

### 1.3 Load the theme script and the stylesheets

The theme script must run in `<head>` before any stylesheet, so the stored theme applies from the first paint. It
is a separate file (the Content Security Policy allows no inline scripts). The Go server serves the kit files with
`webassets.Handler()` at `/_kit/` under content-hashed names and writes the hashed path into the page:

```go
mux.Handle(webassets.Prefix, webassets.Handler())
page := strings.ReplaceAll(indexHTML, "/_kit/theme.js", webassets.Path("theme.js"))
```

```html
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <script src="/_kit/theme.js"></script>
  <title>App name</title>
</head>
```

The stylesheets are imported in this order before the app's own CSS:

```ts
import '@webmcp-kit/ui/styles/tokens.css';
import '@webmcp-kit/ui/styles/base.css';
import '@webmcp-kit/ui/styles/components.css';
import './app.css'; // rules in @layer app
```

The kit's rules live in the CSS layers `kit.base` and `kit.components`; the app's rules go in layer `app`, which
wins over both. Colours come only from the tokens in `tokens.css` (one palette, blue accent).

Server-rendered pages (sign-in results, errors) load the same files through `webassets.Path("tokens.css")` and so
on.

### 1.4 Components and helpers

```ts
import { AppShell, Button, PageHead, ToastHost } from '@webmcp-kit/ui';
import type { IconName, IconEntry } from '@webmcp-kit/ui';
import { createClient } from '@webmcp-kit/ui/lib/api';
import { loadSession, session } from '@webmcp-kit/ui/lib/session.svelte';
```

- `AppShell` takes the product name, logo (an icon entry: `[["path", {"d": "…"}], …]` in the icon style),
  navigation, account and admin menu as props; it mounts `ConfirmHost` and `ToastHost` itself.
- After each `routeKey` change `AppShell` sets the document title from the page's `h1` and moves focus to it. A
  page that loads its data before rendering its `h1` needs nothing extra: focus goes to `<main>` first, and the
  first `h1` that appears in `<main>` within 10 seconds sets the title and takes focus (unless the person has
  already moved focus). Render exactly one `h1` per page, ideally `PageHead`.
- The API client sends the CSRF token returned by `GET /api/v1/me` (`csrf_token`):
  `createClient({ onUnauthorized, csrf: () => session.csrfToken })`. Without a `fetch` option it looks up the
  global `fetch` on every request, so a stub installed after the client was created (in tests) is used.
- `Skeleton` kinds: `rows` (table), `cards` (card grid), `text` (lines) and `block` (one tall area such as a
  chart, an editor or a preview).
- Badge tones other than the kit's render the class `badge-<tone>`; the app defines it in a colour file (1.5).

### 1.5 Design check

Each app has a `design.config.json` at its root. The checker reads only the files it names; it never reads
documentation.

```json
{
  "tokenFile": "webmcp-kit/web/styles/tokens.css",
  "colourFiles": ["web/src/styles/badges.css"],
  "exceptions": "design-exceptions.txt",
  "sources": ["web/src/**/*.{svelte,css,ts}", "internal/**/*.html"],
  "icons": "webmcp-kit/web/icons/icons.json"
}
```

- `colourFiles`: app files that may define colour values (for example extra badge tones), using
  `light-dark()` pairs like the tokens.
- `exceptions`: accepted literals, one per line, as `<path> <literal>  # <reason>`:
  `web/src/Preview.svelte #5865f2  # imitates a third-party client on purpose`. A line accepts every occurrence of
  that exact literal in that file, so edits elsewhere in the file never make it stale. A line without a reason, or
  one whose literal no longer occurs in the file, is itself a finding (`exception-stale`).
- Since v0.2.1 a line carries no line number. The former form `<path>:<line> <literal>  # <reason>` is refused
  with `exception-format`, and the finding prints the line to write instead; migrate by deleting `:<line>` from
  each entry (one entry per file and literal is enough).
- Run it as a command, `go run ./webmcp-kit/cmd/designcheck -config design.config.json` (exit 1 on findings), or
  from a Go test with `design.Run(t, cfg)` after `design.LoadConfig("design.config.json")`.

Findings name file, line, literal and rule: `colour-literal`, `icon-unsafe`, `icon-unknown`, `exception-stale`,
`exception-format`; findings about the exceptions file also say how to fix them.

### 1.6 Public and internal material

Apps keep the kit's rule: the public repository holds only what is needed to build, run, deploy and operate.
Specifications, design notes, behaviour specs and agent instructions live in a separate internal repository. Public
files (code, comments, tests, tools, configuration, public docs) never link to, mention or read internal
material; the design check configuration names no documentation file.

## 2. Server and auth packages

The normative behaviour is in [auth-contract.md](auth-contract.md), the settings in [config.md](config.md) and the
defences in [security.md](security.md). `testkit/conformance/testapp/main.go` is a complete, minimal wiring of
every package; read it next to this part.

### 2.1 Module

Keep the `replace` directive of part 1.1 and move the tag to `v0.2.0`:

```text
require github.com/Nyv3n/webmcp-kit v0.2.0
replace github.com/Nyv3n/webmcp-kit => ./webmcp-kit
```

The server packages use the OpenID Connect, OAuth 2, JOSE, MCP SDK and SQLite modules listed in the kit's
[MANIFEST.md](../MANIFEST.md); the app's `go.sum` must hold the same versions.

### 2.2 Wiring order

1. **Configuration**: `l := config.NewLoader("MYAPP", os.LookupEnv, os.Environ())`, `k := config.LoadKit(l)`,
   then the app's own settings through `l`, then `l.Finish()` (every problem at once). `check-config` uses
   `config.RunCheck`.
2. **Credentials**: `token.NewRegistry` with a prefix for each kit kind (`session`, `oauth_access`,
   `oauth_refresh`, `oauth_code`, `device_code`) and for each app kind (three lower-case letters and `_`).
3. **Logging**: `logx.New(w, k.LogLevel, logx.NewRedactor(reg.RedactPattern(), secrets, !k.LogEmails))`.
4. **Keys and data**: `secretbox.OpenKeyFile(k.SecretKeyFile, true)`; `sqlitex.Open` with the app id and the
   migrations (the reference schema `sqlitex.ReferenceSchema` as `0001`, the app's own after it).
5. **Stores and services**: `audit.New`, `session.NewManager`, `templates.New(brand)`, `oauthas.New` (resources,
   static clients, device options), then `allowlist.New` with the revoke hooks:
   `sessions.RevokeHook()`, `oauth.RevokeHooks()...`, then the app's.
6. **Handlers**: `handlers.Deps{…}`, `handlers.CSRFGuard(publicURL, box)`; register routes on one `http.ServeMux`
   with `httpx.Handle`: `handlers.SignIn` at `/auth/`, `handlers.Me`, `handlers.AllowList` at
   `/api/v1/allowlist`, `/api/v1/allowlist/` and `/api/v1/accounts/`, `audit.Handler`, `oauth.Routes`,
   `oauth.API(mux, handlers.OAuthCaller)`, `webassets.Handler()` at `/_kit/`, the MCP endpoint
   (`mcpx.Handler` with `Verify: handlers.MCPVerify`) and the app's routes.
7. **Chain**: `httpx.Chain(httpx.Options{…}, mux)` with `Auth: handlers.NewAuthenticator(…)`, the CSRF guard,
   `SignInRedirect: [{GET /device}]`, `BearerChallenge: oauth.Challenge`, and `Limits.PerRoute` raising the MCP
   path to 4 MiB.

Register every route through `httpx.Handle` or `httpx.HandleFunc`: the conformance suite checks the routes
`httpx.Routes(mux)` returns and fails on any route that answers anonymous callers without being public.

### 2.3 Store interfaces or the reference schema

Each auth package defines the store it needs (`allowlist.Store`, `session.Store`, `audit.Store`,
`oauthas.Store`). Apps that start fresh apply `sqlitex.ReferenceSchema` and use `sqlitex/store`
(`store.New(db)`). Apps with existing tables implement the interfaces on them; the reference schema shows the
columns, constraints and indexes the behaviour relies on (unique issuer and subject, hashed credentials,
`prev_refresh_hash`, one pending device request per user code).

### 2.4 Revoke hooks

Removing a person from the allow-list or disabling the account ends everything they hold in one transaction.
An app that issues its own credentials (deploy tokens, script credentials) adds an `allowlist.RevokeHook`:

```go
type scriptHook struct{ db *sqlitex.DB }

func (scriptHook) Kind() string  { return "script" }
func (scriptHook) Label() string { return "Script credentials" }
func (h scriptHook) Count(ctx context.Context, accountID int64) (int, []allowlist.Item, error) { … }
func (scriptHook) Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM app_credential WHERE account_id = ?`, accountID)
	…
}
```

`Count` feeds the impact preview (`GET /api/v1/allowlist/{email}/impact`, field `app`); `Revoke` runs inside
the removal transaction, and an error rolls back the removal.

### 2.5 Device sign-in for scripts

Scripts get credentials through the device authorization grant. The app declares a static client
(`oauthas.StaticClient`), the hint fields scripts may send (`DeviceOptions.Hints`), the fields the approving
person fills in (`DeviceOptions.Form`) and `DeviceOptions.Issue`, which mints the app credential inside the
request's transaction on the first poll after approval. `DeviceOptions.ResultPage` is usually
`templates.Renderer.DeviceResult`. The SPA shows `DeviceApprove` from `@webmcp-kit/ui` at `#/device`; `GET /device`
sends people there.

### 2.6 App credentials on the API

App credential kinds are accepted on `/api/v1` through `handlers.AuthOptions.AppBearer`, which receives the kind
and hash of a well-formed credential and returns the principal (`*httpx.Caller` with `Kind: httpx.KindApp` and the
owner's account) or an `*httpx.Error` with code `unauthorized`. Kit kinds are never accepted there.

Outside `/api/v1` app kinds are accepted only where `handlers.AuthOptions.AppBearerAt(r, kind)` says so: on a
resource path next to OAuth access tokens (for example connection credentials on `/p/{slug}/mcp`) or on another
route such as a webhook. `handlers.MCPVerify` passes those app principals to the MCP handler; the app's tools decide
what they may do. Everything else keeps the refusal of a wrong kind: 401 rule `token-format`, with the resource's
`WWW-Authenticate` challenge on resource paths.

```go
AppBearerAt: func(r *http.Request, kind token.Kind) bool {
	return kind == ConnKind && projectRoute.MatchString(r.URL.Path) // /p/{slug}/mcp and /p/{slug}/hook
},
```

### 2.6a Resources created at run time

An app with one MCP endpoint per project declares a resolver instead of (or next to) the fixed list. The kit's
authenticator no longer takes a list of resource paths: it asks the authorization server, so fixed and resolved
resources behave the same everywhere (authorize, metadata, challenge, verification).

```go
oauthas.Options{
	Scopes: []string{"read", "write"}, // for the server metadata
	ResourceFor: func(path string) (oauthas.Resource, bool) {
		slug, ok := projectSlug(path) // "/p/{slug}/mcp" -> slug, only for existing projects
		if !ok {
			return oauthas.Resource{}, false
		}
		return oauthas.Resource{Path: path, Name: "Project " + slug, Scopes: []string{"read", "write"}}, true
	},
}
```

The resolver runs for request paths and their parents on resource requests: keep it cheap (an in-memory index or
a cached lookup). A token is bound to the resource it was issued for; deleting a project makes its tokens invalid.

### 2.7 Conformance test in the app

Each app runs the suite in its own tests, against its real wiring:

```go
func TestConformance(t *testing.T) {
	idp := devidptest.Start(t, devidptest.Client{ID: "myapp", Secret: "s", Redirects: []string{base + "/auth/callback"}})
	app := buildApp(t, idp.URL) // the same wiring as main
	conformance.Run(t, conformance.Target{
		Handler: app.Handler, PublicURL: base, IDP: idp, Seed: app.Seeder(), Routes: httpx.Routes(app.Mux),
		Tokens: app.Tokens, AdminEmail: "alice@example.test", DeviceClient: "myapp-cli",
		DeviceForm: map[string]any{"label": "ci"}, AppKinds: []token.Kind{"script"}, Logs: logs.String,
	})
}
```

Groups can be skipped by name (`Target.Skip`) while an app migrates; skips are listed in the test output. For a
manual check, run `go run ./webmcp-kit/cmd/devidp -prefix MYAPP -client myapp:dev-secret:http://127.0.0.1:8080/auth/callback`
in one terminal tab and the app with the printed settings in another, then sign in as alice (admin), as mallory
(email not verified) and as a person who is not on the list.
