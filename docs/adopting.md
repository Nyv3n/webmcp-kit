# Adopting webmcp-kit

How an app takes the kit into use. Part 1 covers the design package (kit v0.1.0), part 2 the server and auth
packages (kit v0.2.0), part 3 the tooling, container templates and the starter (kit v0.3.0), part 4 the versioning
policy from kit v1.0.0 on. What changes between versions is listed in [CHANGELOG.md](../CHANGELOG.md).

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

**Tab icon (favicon).** The kit draws the app's logo (the icon format, the same `logo.json` the sign-in pages use) as
an SVG stroked in the kit's accent colour (`--accent-text`, light and dark) and serves it on the public routes
`GET /favicon.svg` and `GET /favicon.ico` (both on `httpx.KitPublic()`, so the sign-in page and a signed-out
browser get it). Wire it once next to `webassets.Handler()`:

```go
favicon, err := webassets.FaviconHandler(brand.Logo) // refuses a logo it cannot draw
if err != nil {
	return err
}
httpx.Handle(mux, "GET "+webassets.FaviconPath, favicon)    // /favicon.svg
httpx.Handle(mux, "GET "+webassets.FaviconICOPath, favicon) // /favicon.ico, asked for by browsers on their own
```

and link it in the SPA's `index.html` (the kit's server pages link it themselves when the brand has a logo):

```html
<link rel="icon" type="image/svg+xml" href="/favicon.svg" />
```

The development server proxies `/favicon.svg` to the Go server like `/_kit`. `webassets.Favicon(logo)` returns
the SVG bytes for other uses. An app that drew its own favicon (e.g. a data URI written by a Vite plugin) deletes
that code; the conformance group `public` fails until both routes answer `200 image/svg+xml` without sign-in.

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
- `AuditTable` reads the admin log at `/audit` by default. For another audit view (e.g. one project's history) pass
  `path`: ``<AuditTable client={api} path={`/projects/${slug}/audit`} filters={false} />``. The endpoint answers
  `GET <path>?limit=<n>[&action=&outcome=&actor=][&cursor=]` with `{ "items": [...], "next_cursor": string | null }`,
  each item shaped like the kit's audit entries (`id`, `at`, `actor`, `action`, `target`, `outcome` `ok`/`denied`/
  `failed`, `detail` object; `audit.Handler` answers exactly this). `filters={false}` hides the action, outcome
  and actor form for an endpoint that does not filter. `action` and `actor` match any part of the stored value,
  ignoring case, since the table filters while someone types; an app endpoint should match the same way. The table
  starts again from the first page when `path` changes.
- **Sign-out** belongs to the kit: the account menu's "Sign out" calls `signOut()` (from `@webmcp-kit/ui`), which
  posts to the kit's real route `POST /auth/logout` (outside `/api/v1`, so never through the app's API client) with
  the CSRF token. It resolves only when the server confirmed (2xx) and then clears the session; otherwise it throws
  an `ApiError` and the person stays signed in, and `AppShell` shows the error inside the still open menu. Pass
  `onsignedout` for what follows (e.g. `onsignedout={() => (location.hash = '#/')}`); there is no `onsignout`. An app
  with its own sign-out button calls `await signOut()` and shows the error it throws.
- **Switching accounts**: the account menu also has "Switch account" (sign out, then `/auth/login?account=choose`),
  the sign-in card a "Use another account" link, and the first sign-in after a sign-out shows the provider's account
  chooser (sign-out marker cookie); otherwise Google signs the person in again with the account it remembers. Pass
  the setting through: `oidc.New(oidc.Config{..., SwitchPrompt: k.OIDC.SwitchPrompt})` (empty means
  `select_account`).
- **Page width**: every page has one width, the header's (`--content-wide`, 100rem), so headings, tabs and edges line
  up on every page. Paragraphs cap themselves at 72ch and form fields at `--field-max` (40rem); don't narrow a page
  with app CSS. Dialogs keep their own widths.
- **Back link**: detail pages pass `back` to `PageHead`, e.g. `<PageHead title={item.name} back={{ href: '#/items',
  label: 'Items' }} />`; it renders "‹ Items" above the h1, read as "Back to Items".
- **Filters are live.** Every field that filters or searches applies while the person types or chooses: choices at
  once, typed text after a 250 ms pause, Enter at once. No Filter or Search button next to a field (`AuditTable`,
  `AllowListAdmin` and `Combobox` already work this way).
- **Searches** use `Combobox` instead of a text field and a Search button: a sync list
  (`options={[{ value, label, detail? }]}`) or an async `search(query, cursor, { limit, signal })` answering
  `{ items, next_cursor }` (`ComboboxSearch`, `ComboboxPage`). It shows `pageSize` matches (default 10) with "Show
  more", waits `debounce` ms (default 250) before searching, drops late answers, shows empty (`emptyText`) and error
  states, and works with the keyboard (arrows, Enter, Escape, Home/End once a match is highlighted) and inside
  dialogs. Inside `Field` pass `id={f.id} describedby={f.describedby}`; otherwise `label`. `onselect(option | null)`
  reports a choice (null when cleared), `onsubmit(text)` Enter without a highlighted match. A filter that should
  apply while typing does its filtering in `search` (as `AllowListAdmin` does: its first page also becomes the table).
- **Account menu**: one "Account" entry per app, linking to the app's account page, which shows its sections (profile,
  agents, tokens, ...) as `Tabs`:
  `{#snippet accountMenu(close)}<a class="menu-item" href="#/account" onclick={close}>Account</a>{/snippet}`.
  The kit adds the theme choice and Sign out itself. An item marked `data-menu-keep` leaves a `Menu` open when chosen.
- **Dialogs** are centred in the viewport and scroll their body when taller than it. Edit forms of a table row open
  in a `Dialog`, never inside the row. `Menu` popups and `Combobox` lists are placed with `position: fixed`, so a
  scrolling table or dialog body does not clip them.
- **Buttons**: every variant has a hover (accent tint, visible on a hovered table row) and a pressed state; download
  links are `Button` with `href` and `download` and get the same. `CopyButton` swaps icon and label to "Copied" or
  "Copy failed" for two seconds (as a word also when `iconOnly`) and announces it. File inputs take the class `input`.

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
- Since v0.3.0 a line carries no line number. The former form `<path>:<line> <literal>  # <reason>` is refused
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
   `oauth.API(mux, handlers.OAuthCaller)`, `webassets.Handler()` at `/_kit/`, `webassets.FaviconHandler(logo)` at
   `GET /favicon.svg` and `GET /favicon.ico` (1.3), the MCP endpoint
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

The `oauth` and `credentials` groups find the resource their agents use in the bare
`/.well-known/oauth-protected-resource` document, which the kit serves only for an app with exactly one fixed
resource. An app whose resources are created at run time (2.6a) lets its seeder also implement
`conformance.ResourceSeeder`: `Resource(email)` creates a resource the person (already allow-listed and signed in)
may use and returns its path. The suite then uses that resource and, in the `public` group, checks its own metadata
document (`/.well-known/oauth-protected-resource/p/{slug}/mcp`) instead of the bare one. The device group needs no
resource.

```go
func (s *seeder) Resource(email string) (string, error) {
	slug, err := s.app.CreateProject(email, "conformance-"+strconv.Itoa(s.next())) // the person may use it
	return "/p/" + slug + "/mcp", err
}
```

Groups can be skipped by name (`Target.Skip`) while an app migrates; skips are listed in the test output. For a
manual check, run `go run ./webmcp-kit/cmd/devidp -prefix MYAPP -client myapp:dev-secret:http://127.0.0.1:8080/auth/callback`
in one terminal tab and the app with the printed settings in another, then sign in as alice (admin), as mallory
(email not verified) and as a person who is not on the list.

### 2.8 The development provider in the app's tests, demos and tools

`testkit/devidptest` is the kit's development OpenID provider as a library. `Start(t, clients...)` runs it for one
test with the fixed test people. For a test helper package, a demo or a seed script that needs its own people,
issuer address or clock, use `New` and `SignIn`, which need no `testing.TB`:

```go
idpSrv := httptest.NewUnstartedServer(nil) // or a listener on 127.0.0.1 in a demo
idp, err := devidptest.New(devidptest.Options{
	Issuer:  "http://" + idpSrv.Listener.Addr().String(),
	Clients: []devidptest.Client{{ID: "myapp", Secret: "dev-secret", Redirects: []string{base + "/auth/callback"}}},
	People:  []devidptest.Person{{Email: "alice@example.test", Name: "Alice"}, {Email: "bob@example.test"}},
	Now:     clock.Now, // optional: the same clock the app uses
})
idpSrv.Config.Handler = idp.Handler()
idpSrv.Start()
// start the app with <PREFIX>_OIDC_ISSUER=idp.Issuer(), client id and secret as above, then:
cookie, err := devidptest.SignIn(ctx, nil, base, "alice@example.test") // the app's "<name>_session" cookie
```

`People` defaults to `DefaultPeople()` (alice, bob, carol, and mallory with an unverified email). `SignIn` returns
`devidptest.ErrNotSignedIn` when the app refuses the person, and another error when the provider does not know them.

The provider signs in anyone who picks a person, so it stays out of production in two ways: `New` and `Start` refuse
an issuer that is not a plain-http loopback URL and redirect URIs that are not loopback, and every file of the package
has the build constraint `!webmcpkit_production`. The task runner's `build` target and the image build compile the
app with `-tags embedweb,webmcpkit_production`, so a production package that imports `devidptest` does not compile.
The shared lint configuration allows the import outside `_test.go` files; only `testkit/conformance` and
`testkit/design` stay test-only.

## 3. Tooling, containers and the starter

A new app starts from the starter: `webmcp-kit/tooling/new-app.ps1 -Name 'Demo Board' -Slug demo -Prefix DEMO
-Tokens dm -Target ../demo` copies `starter/`, replaces the placeholders (`App Name`, `appslug`, `APP_`, the token
prefixes `ap?_`), and prints the steps to add the kit as a submodule. Existing apps adopt the pieces below one by
one.

### 3.1 Thin scripts

The app keeps two pairs of one-line scripts; everything else lives in the kit:

```powershell
# scripts/dev.ps1
& (Join-Path $PSScriptRoot '../webmcp-kit/tooling/tasks.ps1') -Root (Join-Path $PSScriptRoot '..') @args
exit $LASTEXITCODE
```

```sh
#!/bin/sh
# scripts/dev.sh
cd "$(dirname "$0")/.." && exec sh webmcp-kit/tooling/tasks.sh "$@"
```

`scripts/setup.ps1` and `scripts/setup.sh` call `webmcp-kit/tooling/setup/setup.ps1 --root <app>` and
`setup.sh` the same way. Targets: `all build test bench lint fmt web web-check web-test serve devidp docker
docker-up demo designcheck check-kit` (`help` lists them). Every target runs offline (`GOTOOLCHAIN=local`,
`GOFLAGS=-mod=mod`, `GOPROXY=off`). `serve`, `devidp` and `docker-up` keep running: start them in their own
terminal.

### 3.2 Configuration files

| File | Keys |
|---|---|
| `tasks.config.psd1` / `tasks.config.sh` | `Name`, `Slug`, `EnvPrefix` (with the trailing `_`), `Binary`, `MainPackage`, `WebDir`, `Port`, `ComposeFile`, `Dockerfile` (`Dockerfile.tmpl` or `Dockerfile.cgo.tmpl`), `MemLimit`, `GoMemLimit`, `ExtraCopy`, `ExtraRuntimeCopy`, `Manifest` (default `MANIFEST.md`), `ExtraTargets` (sh: the same names as `KIT_*` variables) |
| `setup.config.psd1` / `setup.config.sh` | `ProxySubnet` (compose network of Caddy and the app), `DevidpPort`, `MaxBody` (Caddy's request body limit), `Settings` (extra questions of the team mode: `NAME|Question|Default`) |

`ExtraTargets` adds app targets; it cannot replace a kit target (only `demo` may be supplied by the app).

Each app on one machine needs its own ports: `Port` (`KIT_PORT`) and, for `local-oidc` mode, `DevidpPort`
(`KIT_DEVIDP_PORT`). The starter uses 8080 and 8495; a second app on the same machine picks others (e.g. 8081 and
8496) in both the `.psd1` and the `.sh` file. The setup's settings step refuses a port that is already in use on
127.0.0.1 (the app port in `local-oidc` and `localhost` mode, the provider port in `local-oidc` mode), naming the
port and the setting to change.

### 3.3 Shared lint, editor and git settings

Copy `tooling/.golangci.yml`, `tooling/.editorconfig` and `tooling/.gitattributes` to the app root. The app adds
its own depguard rules only between `# app:begin` and `# app:end` in `.golangci.yml`. The gate check
(`scripts/dev.* check-kit`, also the first step of `all`, `docker` and the setup) fails when the copies drift,
when the kit submodule is missing, uninitialised, dirty or not on a tag, or when the manifest does not name the
submodule's tag and commit in the row `| webmcp-kit | <tag> | <commit> | ... |`. The manifest is `MANIFEST.md` at the
app root unless `tasks.config.psd1` sets `Manifest` and `tasks.config.sh` sets `KIT_MANIFEST` to another path relative
to the app root (e.g. `requirements/MANIFEST.md`).

Web formatting uses the kit's pinned Prettier with `tooling/.prettierrc.json`: add `prettier` and
`prettier-plugin-svelte` at the kit's exact versions to the app's web package (`fmt` refuses other versions).

### 3.4 Container image

`scripts/dev.* docker` renders `webmcp-kit/docker/Dockerfile.tmpl` (or `Dockerfile.cgo.tmpl` for cgo builds on the
glibc distroless base) with the task configuration into `.cache/docker/Dockerfile` and builds `<slug>:local` for
linux/amd64. The build is offline: every base image is pinned by digest, and Go modules (`go mod vendor`), the
pnpm executable (checked against the integrity in `pnpm-lock.yaml`) and the pnpm store come in as build contexts.
`-Devidp` also builds the development provider image for local-oidc mode.

The three inputs need no tools on the machine besides Docker (`tooling/inputs.ps1` / `inputs.sh`). Each comes from
the host tool when it is there in the right version (npm for the pnpm executable; Go of the template's golang image,
1.27.4, for the vendor directory; pnpm of `package.json`'s `packageManager` for the store), otherwise from a
throwaway container of the template's own pinned base image, with network for that step only: `npm pack` in the node
image, `go mod download` (against `go.sum`, module cache in the volume `<slug>-gomod`) and `vendor.sh` in the golang
image, `pnpm fetch --frozen-lockfile` in the node image into `.cache/docker/pnpm-store`. The output names the path per
input ("host pnpm 12.26.0", "container node:26.14.0-alpine3.25"). On Linux the containers run as the invoking user.
`docker -ContainerInputs` (setup: `--container-inputs`; or `KIT_CONTAINER_INPUTS=yes`) always uses the containers.
The integrity check of the pnpm executable and the offline image build are the same on both paths.

The image builds the kit's `devidp` from the vendored modules (`-mod=vendor`), so the app's `go.mod` must name the
kit commands in its tool block, as the starter's does; otherwise `go mod vendor` leaves them out and the build fails.
`check-kit` warns when a line is missing.

```
tool (
	github.com/Nyv3n/webmcp-kit/cmd/designcheck
	github.com/Nyv3n/webmcp-kit/cmd/devidp
)
```

Go modules come in through `tooling/vendor.ps1` / `vendor.sh`: `go mod vendor`, then, for cgo builds, every module
that provides a cgo package to `MainPackage` (linux/amd64, tag `embedweb`) and keeps C, C++, assembly or header files
in directories without Go files (which `go mod vendor` drops, e.g. a tree-sitter grammar's `src/parser.c` and
`src/tree_sitter/api.h`) is copied whole from the module cache into the vendor directory, after `go mod verify` has
checked the module cache against `go.sum`. The detection is automatic. On the host path nothing is fetched, so the
modules must be in the host's module cache (`go mod download`, checked against `go.sum`); the container path
downloads them into its own cache first. The Docker build itself stays offline with
`-mod=vendor`. A module cache that does not match `go.sum` stops the build with the fix (`go clean -modcache`, then
`go mod download`).

The image runs as user 65532 with `/data` as its volume, `ENTRYPOINT ["/app/<binary>"]`, `CMD ["serve"]` and a
`HEALTHCHECK` that runs `<binary> healthcheck`. The binary must therefore offer `serve`, `check-config`,
`healthcheck [-ready]` (GET `/api/v1/healthz` or `/api/v1/readyz` on the listen port) and `backup <file>`, as the
starter's `cmd/app/main.go` does. `ExtraCopy` adds build-stage lines, `ExtraRuntimeCopy` run-stage lines (native
libraries of a cgo build).

### 3.5 Compose and TLS

The setup script renders `docker/compose.fragment.yaml` into `deploy/compose.yaml` and, for `acme` and
`own-cert`, `docker/Caddyfile.tmpl` into `deploy/Caddyfile`; both are generated files (git-ignored). The app
service is hardened (`read_only`, `tmpfs /tmp`, `cap_drop: [ALL]`, `no-new-privileges`, `pids_limit`,
`mem_limit`), takes its secrets as files from `secrets/`, and keeps its data in the `data` volume. TLS modes and
proxy settings: [ops/proxy-tls.md](ops/proxy-tls.md); provider registration:
[ops/idp-registration.md](ops/idp-registration.md); backups: [ops/backup.md](ops/backup.md).

### 3.6 Setup

`scripts/setup.* --mode local-oidc` sets everything up on one machine with the development provider;
`--mode team` asks for the public address, the provider and the TLS mode. Steps `kit docker settings secrets
images check start` are recorded in `.setup-state.json` and skipped once done; `--status`, `--redo <step>`,
`--reset` (never touches volumes) and `--yes` (values from the environment, for automation) control them. `.env`
and `secrets/` are readable by the current user only. The settings step stops when a port the app would publish on
this machine is in use (3.2); when it is the app's own running stack, stop it first (`docker compose -f
<ComposeFile> down`) and run the step again (`--redo settings`).

### 3.7 Side by side

What "both apps conform" means at kit v1.0.0: [side-by-side.md](side-by-side.md).

## 4. Versions and upgrades

From v1.0.0 the kit follows [Semantic Versioning](https://semver.org/) for its whole public API: exported Go
identifiers of every package outside `internal/`, Svelte components and their props, the `@webmcp-kit/ui` exports,
CSS class and token names, the settings names under the app's prefix, the HTML templates, the auth contract
([auth-contract.md](auth-contract.md)), the task runner targets and config keys, the setup script's options, the
Dockerfile and compose templates and their parameters, and the shared lint, editor and git settings.

- **MAJOR** (`v2.0.0`): something an app relies on is removed, renamed or behaves differently in a way that can break
  it (including a stricter security default an app must act on). The commit carries `!`, and the changelog's
  "What apps must change" says exactly what to do.
- **MINOR** (`v1.1.0`): something is added (a package, function, prop, setting with a safe default, target), or
  something is deprecated. Deprecated parts keep working until the next MAJOR and are marked `Deprecated:` in Go
  and in the changelog.
- **PATCH** (`v1.0.1`): fixes that need no change in the app, or only an optional one.

Changes to the shared configuration files (`tooling/.golangci.yml` outside the app block, `.editorconfig`,
`.gitattributes`) make `check-kit` report drift until the app copies them again; the changelog names them.

To upgrade: check out the new tag in the `webmcp-kit/` submodule, update the row in the manifest, copy the shared
configuration files if the changelog names them, follow "What apps must change", then run `scripts/dev.* all`.
