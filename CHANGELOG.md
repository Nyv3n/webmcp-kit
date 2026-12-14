# Changelog

All notable changes to webmcp-kit are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the kit uses [Semantic Versioning](https://semver.org/).
Each version names what apps must change when they move to it.

## [Unreleased]

## [1.2.1] - 2026-12-14

### Fixed

- The Docker Compose file the setup writes now passes `<PREFIX>OIDC_SWITCH_PROMPT` to the app (default
  `select_account`); before, a value in `.env` was ignored.

### What apps must change

- Move the pin to v1.2.1. New setups get the line. An existing deployment keeps working unchanged, because the app
  defaults to `select_account`; to use `login` there, add
  `<PREFIX>OIDC_SWITCH_PROMPT: ${<PREFIX>OIDC_SWITCH_PROMPT:-select_account}` under the app's `environment:` in
  `deploy/compose.yaml` and set the value in `.env` (rerunning the setup's `settings` step also works, but asks every
  question again and rewrites `.env`).

## [1.2.0] - 2026-12-14

### Added

- Switching accounts. Providers such as Google keep their own session, so after a sign-out the next sign-in used to
  return the same account at once. Now `POST /auth/logout` sets a sign-out marker cookie (`<name>_signedout`), and the
  next `GET /auth/login` sends `prompt=select_account`, which shows the provider's account chooser; a successful
  sign-in clears the marker. `GET /auth/login?account=choose` asks for the chooser explicitly: the sign-in card's new
  "Use another account" link, `AppShell`'s new "Switch account" menu item (sign out, then the chooser) and the retry
  link of "Access not granted" use it.
- `oidc.ChooseAccount()` for `RP.Begin` (now variadic; existing calls are unchanged), `oidc.Config.SwitchPrompt`,
  `session.Manager.SignedOutCookie()`, setting `<PREFIX>OIDC_SWITCH_PROMPT` (`select_account` default, or `login`) in
  `config.OIDC.SwitchPrompt`.

### What apps must change

- Recommended: pass `SwitchPrompt: k.OIDC.SwitchPrompt` in the app's `oidc.Config`, so the setting takes effect;
  without it the kit uses `select_account`. Nothing else: the menu item and the link come with `AppShell` and
  `SignInCard`.

## [1.1.0] - 2026-12-14

### Added

- The setup and `tasks docker` build the image on a machine with only Docker. Each of the three build inputs (pnpm
  executable, Go vendor directory, pnpm store) comes from the host tool when it is there in the right version, as
  before, otherwise from a throwaway container of the Dockerfile template's own pinned node or golang image, with
  network for that step only (`tooling/inputs.sh`, `inputs.ps1`). The output names the path per input. `docker
  -ContainerInputs`, setup `--container-inputs` or `KIT_CONTAINER_INPUTS=yes` force the containers. The image build
  stays offline and pinned, and both paths give the same image.

### What apps must change

- Nothing. Move the pin to v1.1.0; apps whose own docs list Go, Node and pnpm as setup requirements can say that
  Docker is enough.

## [1.0.0] - 2026-12-14

The stable release: the public API (Go packages outside `internal/`, components and their props, classes, tokens,
settings, templates, the auth contract, tooling and container templates) is frozen and follows Semantic Versioning
from here on ([docs/adopting.md](docs/adopting.md), part 4). This release removes what 0.3.1 deprecated and closes the
gaps the apps reported while migrating: the development provider in an app's own tests and demos, and the audit table
for audit views other than the admin log; and the fixes from the owner's hand test of both apps (sign-out, dialogs,
file inputs, page widths, back links, searches, menus in tables, button states, setup ports, the tab icon). How to
take it into use: [docs/adopting.md](docs/adopting.md), sections 1.3, 1.4, 2.8, 3.2 and 4.

### Removed

- **Breaking**: `mcpx.Options.ResourcePath`, deprecated in 0.3.1. `mcpx.Handler` never read it: the mount point is
  the app's route and the resource comes from `oauthas.Options` (`Resources` or `ResourceFor`).
- **Breaking**: `AppShell` prop `onsignout`. The shell signs out itself through `signOut()` and calls the new
  `onsignedout` after the server confirmed; an app's own handler could post to the wrong path and drop the session
  in the page while the server kept it.
- **Breaking**: `AppShell` prop `width` (`'readable'` pages) and the token `--content-max`. Every page now has the header's
  width, so pages line up; paragraphs cap themselves at 72ch and `.field` at the new token `--field-max` (40rem).

### Added

- Icons `pin` and `pin-off` (Lucide 1.89.0), for pin toggles.
- `testkit/devidptest.New(Options)`: the development provider with the app's own issuer address, clients, people
  (`Person`, `DefaultPeople`) and clock, returning a `Provider` with `Handler()` and `Issuer()`, for an app's test
  helpers, demos and development tools. `devidptest.SignIn(ctx, client, baseURL, email)` signs a person in to a kit
  app and returns its session cookie without `testing.TB`; `ErrNotSignedIn` when the app refuses the person.
- Build tag `webmcpkit_production`: the task runner's `build` target, the image build (both Dockerfile templates)
  and the vendoring for the image set `-tags embedweb,webmcpkit_production`. `testkit/devidptest` is excluded under
  that tag, so a production binary that imports it does not compile.
- `AuditTable` props `path` (default `/audit`) and `filters` (default `true`): the table reads any audit endpoint
  with the kit's query (`limit`, `action`, `outcome`, `actor`, `cursor`) and page shape (`items`, `next_cursor`),
  e.g. one project's history, and can hide the filter form for an endpoint without filters. It reloads from the first
  page when `path` changes and ignores a late answer for the previous path.
- `signOut()` (`@webmcp-kit/ui`, `lib/session.svelte`): `POST /auth/logout` with the CSRF token; resolves only on a
  2xx answer and then clears the session; throws `ApiError` otherwise and the person stays signed in (a 401 also
  clears the session). `AppShell` uses it and shows a failure in the still open account menu; prop `onsignedout`.
- `AppShell` prop `width` (`'wide'`, the default, or `'readable'`) and token `--content-wide` (100rem).
- `PageHead` prop `back` (`{ href, label }`): a link to the parent page above the h1, read as "Back to <label>";
  class `page-back`.
- `Combobox` (ARIA 1.2 combobox with a listbox): sync `options` or async `search(query, cursor, { limit, signal })`
  answering `{ items, next_cursor }`; `pageSize` (default 10) with "Show more"; `debounce` (default 250 ms); empty
  (`emptyText`) and error states; arrows, Enter, Escape, Home/End; works inside dialogs and `Field` (`id`,
  `describedby`, `invalid`) or with `label`; `onselect(option | null)`, `onsubmit(text)`, bindable `query` and
  `value`; types `ComboboxOption`, `ComboboxPage`, `ComboboxSearch`; classes `combobox`, `combobox-pop`,
  `combobox-option`, `combobox-more`, `combobox-msg`.
- `webassets.Favicon(logo)`, `webassets.FaviconHandler(logo)`, `FaviconPath` (`/favicon.svg`) and `FaviconICOPath`
  (`/favicon.ico`): the logo as an SVG tab icon stroked in the accent colour (light and dark), cached, with a CSP that
  allows only its own style block by hash. Both paths are on `httpx.KitPublic()`. `webassets.Icon.Markup()` renders
  an icon's shapes with the icon format's allow-list.
- Conformance: group `public` requires `GET /favicon.svg` and `GET /favicon.ico` to answer `200 image/svg+xml`
  without sign-in; group `sessions` checks that the old session cookie gets 401 on `GET /api/v1/me` after
  `POST /auth/logout`.
- Setup, `settings` step (ps1 and sh): refuses an app port (`Port` / `KIT_PORT`, in `local-oidc` and `localhost`
  mode) or development provider port (`DevidpPort` / `KIT_DEVIDP_PORT`, in `local-oidc` mode) that is already in use
  on 127.0.0.1, naming the port and the setting to change.
- `Menu` items marked `data-menu-keep` leave the menu open when chosen; class `menu-status` for a result shown in it.

### Changed

- The audit log's `action` and `actor` filters (`audit.Filter`, `GET /audit`, the SQLite store) match any part of
  the stored value, ignoring case, so typing "alice" finds `alice@…` and `user:alice@…`. The action filter accepts a
  partial name (rule `action-filter`: up to 64 letters, `_` and dots) instead of a whole `area.verb`.
- `AuditTable` filters apply live: action and outcome choices at once, typed text after a 250 ms pause, Enter at
  once. The Filter button is gone. Every kit filter and search field is live; apps follow the same rule.
- `AppShell` content is wide by default (`--content-wide`, about 1600px) instead of capped at `--content-max`
  (72rem); `width="readable"` keeps the old width for forms and prose. The header follows the width.
- `AllowListAdmin` filters with a `Combobox` instead of a field and a Search button: the table follows the text after
  a pause in typing (one request for list and table), the list suggests people, and choosing one shows only them.
- `Menu` popups and `Combobox` lists are placed with `position: fixed` next to their control (corrected for a
  transformed or filtered ancestor), so a scrolling table or dialog body no longer clips them.
- Buttons hover in the accent tint (`--accent-subtle`, `--accent-border`) instead of `--sunken`; `btn-danger` has its
  own hover; every button has a pressed state. An icon-only `CopyButton` shows "Copied" or "Copy failed" as a word
  for two seconds.
- `templates` renders logos through `webassets.Icon.Markup` (same allow-list and escaping) and its pages link
  `/favicon.svg` when the brand has a logo.

- `testkit/devidptest` accepts only loopback addresses: `Start` and `New` refuse an issuer that is not a plain-http
  loopback URL and redirect URIs that are not loopback. `Start` now builds on `New`; its behaviour is unchanged.
- Shared lint configuration (`tooling/.golangci.yml`, also the starter's copy): the `kit-testkit-only-in-tests`
  rule denies `testkit/conformance` and `testkit/design` outside tests instead of all of `testkit`, so test helper
  packages, demos and development tools may import `testkit/devidptest`.

### Fixed

- The header moved when navigating between wide and readable pages, and between short and long pages: it now
  always keeps the wide width, and the scrollbar gutter is reserved (`scrollbar-gutter: stable`).
- The development provider service in `docker/compose.fragment.yaml` explains that the stack restarts with
  `docker compose up -d`: recreating only `app` left the provider in the old container's network namespace.
- Dialogs placed directly in a page body or reading column sat at the top of the window: the flow spacing
  (`.page-body > * + *`, `.reading > * + *`) overrode their auto margins. Dialogs are now left out of it.
- A `Combobox` list opened while its dialog was still scaling in stayed misplaced; popups are placed again when
  an animation or transition ends.
- The development provider's sign-in page was titled "Development sign-in · Development sign-in"; it is now
  "Development sign-in". Server pages (`templates`) leave out the ` · <brand>` suffix when the page title equals
  the brand name.
- Setup in `local-oidc` mode built no development provider image on Windows PowerShell: the images step passed
  `-Devidp` to the task runner as single characters, so the start step tried to pull `<slug>-devidp:local`.
- The PowerShell task runner split a single command argument into characters, which broke `serve`.
- Dialogs opened in the upper part of the page: every dialog is now centred in the viewport (fixed, `margin: auto`,
  also when a reset changed the browser's margin) and scrolls its body when taller than the viewport.
- The native file input's button ("Choose file", localised) sat off-centre in its field: `input[type=file].input` is
  as tall as the other controls, with its button centred and styled like a kit button.
- Buttons on a hovered table row showed no hover (both used `--sunken`).
- `GET /favicon.ico` answered 401 to a signed-out browser; the tab icon is public now.

### What apps must change

- **Required**: drop `width` from `AppShell` and any app CSS that uses `--content-max` or narrows a page.
- **Required**: drop `onsignout` from `AppShell` and any own sign-out request (e.g. a client with `base: ''` posting
  `/auth/logout`, or one that posted `/api/v1/auth/logout`). The shell signs out through `signOut()`; pass
  `onsignedout={() => (location.hash = '#/')}` for what follows. An own sign-out button elsewhere calls
  `await signOut()` and shows the error it throws.
- **Required**: serve and link the tab icon (docs/adopting.md 1.3): `favicon, err := webassets.FaviconHandler(brand.Logo)`,
  `httpx.Handle(mux, "GET "+webassets.FaviconPath, favicon)` and the same for `webassets.FaviconICOPath`;
  `<link rel="icon" type="image/svg+xml" href="/favicon.svg" />` in `index.html`; `/favicon.svg` in the dev server's
  proxy list. Delete an own favicon generator. The conformance group `public` fails until this is done.
- Set the page width per route: `<AppShell width={readable.has(route.name) ? 'readable' : 'wide'}>`; lists, tables,
  detail and explore pages stay wide (the default), forms and prose ask for `'readable'`.
- Detail pages pass `back={{ href, label }}` to `PageHead` instead of drawing their own back links.
- Replace search fields with a Search button by `Combobox` (`options` or `search`; inside `Field` with
  `id={f.id} describedby={f.describedby}`); a filter that applies while typing does so in `search`.
- Keep the account menu to one link, `<a class="menu-item" href="#/account" onclick={close}>Account</a>`; the account
  page shows its sections as `Tabs`.
- Open row edit forms in a `Dialog`, never inside the table row.
- Give each app on one machine its own `Port` and `DevidpPort` (`tasks.config.*`, `setup.config.*`; the starter has
  8080 and 8495).
- Remove app CSS that re-centred dialogs, styled file inputs, positioned menus or added button hovers.

- **Required**: stop setting `mcpx.Options.ResourcePath`; delete the field from the `mcpx.Options` literal (the
  build fails while it is set). Nothing replaces it: the route the app mounts the handler on and
  `oauthas.Options.Resources` / `ResourceFor` already say everything.
- **Required**: copy the kit's `tooling/.golangci.yml` over the app's `.golangci.yml` again, keeping the app block
  (`check-kit` reports the drift until then).
- An app that keeps its own copy of the development provider for its test environment, demo or seed scripts
  replaces it with `testkit/devidptest` and deletes the copy (docs/adopting.md 2.8):
  - provider: `devidptest.New(devidptest.Options{Issuer: idpURL, Now: clock.Now, People: people,
    Clients: []devidptest.Client{{ID: clientID, Secret: clientSecret, Redirects: []string{base + "/auth/callback"}}}})`,
    served with `Handler()` on a loopback listener or `httptest` server (`Issuer` and redirects must be loopback);
  - people: `devidptest.Person{Email, Name}` (`Unverified: true` for a person whose email is not verified); the
    subject is derived from the email;
  - sign-in in helpers and the demo seed: `devidptest.SignIn(ctx, nil, base, email)` returns the session cookie;
    `errors.Is(err, devidptest.ErrNotSignedIn)` when the app refused the person;
  - the import is allowed outside `_test.go` files; a production package that imports it no longer compiles with
    the kit's `build` target or image build (tag `webmcpkit_production`), so keep it out of the app's main package
    and everything it imports.
- An app with an audit view of its own (e.g. a project's history) can use the kit's table:
  ``<AuditTable client={api} path={`/projects/${encodeURIComponent(slug)}/audit`} filters={false} pageSize={20} />``.
  Its endpoint answers `GET <path>?limit=&cursor=` (and `action`, `outcome`, `actor` when `filters` stays on) with
  `{ "items": [...], "next_cursor": string | null }` and items shaped like the kit's audit entries: `id`, `at`,
  `actor`, `action`, `target`, `outcome` (`ok`, `denied` or `failed`) and a `detail` object (singular).
- Apps that build without the kit's task runner add the tag themselves: `go build -tags embedweb,webmcpkit_production`.

## [0.3.2] - 2026-12-14

Fixes reported by a cgo app. Backward compatible: nothing is removed or renamed. How to take it into use:
[docs/adopting.md](docs/adopting.md), section 3.4.

### Fixed

- `tasks docker` builds cgo apps whose modules keep C sources or headers in directories without Go files (e.g.
  tree-sitter grammars: `src/parser.c`, `src/tree_sitter/api.h`), which `go mod vendor` drops. The vendor build
  context now comes from `tooling/vendor.ps1` / `vendor.sh`: `go mod vendor`, then every module that provides a cgo
  package to `MainPackage` and lacks such files in the vendor directory is copied whole from the module cache, after
  `go mod verify` has checked the cache against `go.sum`. Detection is automatic; the Docker build stays offline with
  `-mod=vendor`, and a module cache that does not match `go.sum` stops the build.
- `check-kit` warns when `go.mod` has no tool line for `github.com/Nyv3n/webmcp-kit/cmd/devidp` or `.../cmd/designcheck`
  (without them `go mod vendor` leaves the commands out and the image cannot build `devidp`); docs/adopting.md 3.4
  names the required tool block.

### What apps must change

- Nothing is required: cgo apps need no setting, the affected modules are found automatically. Their modules must be
  in the host's module cache (`go mod download`, checked against `go.sum`), as before.
- Apps without the tool block in `go.mod` add it (the warning shows it):
  `tool ( github.com/Nyv3n/webmcp-kit/cmd/designcheck  github.com/Nyv3n/webmcp-kit/cmd/devidp )`.

## [0.3.1] - 2026-12-14

Fixes reported by an app whose OAuth resources are all created at run time. Backward compatible: nothing is
removed or renamed. How to take it into use: [docs/adopting.md](docs/adopting.md), sections 2.7 and 3.3.

### Added

- `conformance.ResourceSeeder`, an optional interface of `Target.Seed`: `Resource(email) (path, error)` creates a
  protected resource the person may use and returns its path. When the seeder implements it, the `oauth` and
  `credentials` groups run their agents against that resource, and the `public` group checks the resource's own
  metadata document (RFC 9728, `/.well-known/oauth-protected-resource<path>`) instead of the bare one.
- Task config key `Manifest` (`tasks.config.psd1`) / `KIT_MANIFEST` (`tasks.config.sh`): the manifest the gate
  check reads, relative to the app root (default `MANIFEST.md`), e.g. `requirements/MANIFEST.md`. The starter's
  configs name the default.

### Fixed

- The conformance suite can test an app without a fixed resource (only `oauthas.Options.ResourceFor`): it no
  longer requires the bare `/.well-known/oauth-protected-resource` to answer 200 or reads the resource path from
  it when the seeder implements `ResourceSeeder`. Apps with fixed resources run exactly as before.
- `check-kit` (and the setup's `kit` step, which runs it) reads a manifest outside the app root and names that
  manifest in its messages; a manifest path that is absolute or leaves the app root is refused.

### Deprecated

- `mcpx.Options.ResourcePath`: `mcpx.Handler` never read it (the mount point is the app's route, the resource comes
  from `oauthas.Options`). Leave it unset; it is removed in 1.0.0.

### What apps must change

- Nothing is required.
- Apps whose resources come only from `ResourceFor` enable the full suite: implement
  `Resource(email string) (string, error)` on the conformance seeder (create a project the person may use and return
  its `/p/{slug}/mcp`) and drop `oauth` and `credentials` from `Target.Skip`.
- Apps whose manifest is not `MANIFEST.md` at the root set `Manifest = 'requirements/MANIFEST.md'` in
  `tasks.config.psd1` and `KIT_MANIFEST='requirements/MANIFEST.md'` in `tasks.config.sh`.
- Optional: delete `ResourcePath: ...` from `mcpx.Options` (linters report the deprecation).

## [0.3.0] - 2026-12-14

How to take it into use: [docs/adopting.md](docs/adopting.md), sections 1.4 and 1.5 and part 3. Fixes for problems the
consuming apps reported while adopting v0.1.0 and v0.2.0, run-time OAuth resources, tooling, container templates and
a starter for new apps.

### Added

- **Starter** (`starter/`): an app wired to every kit package (sign-in, allow-list, sessions, CSRF, OAuth for
  agents, the device grant issuing a script credential, MCP with one sample tool, audit, the web app with the kit's
  shell and admin screens) with `serve`, `check-config`, `healthcheck [-ready]` and `backup <file>`.
  `tooling/new-app.ps1` creates an app from it and replaces every placeholder.
- **Task runner** `tooling/tasks.ps1` and `tooling/tasks.sh` behind one-line `scripts/dev.*`, configured by
  `tasks.config.psd1` / `tasks.config.sh`; targets `all build test bench lint fmt web web-check web-test serve
  devidp docker docker-up demo designcheck check-kit`, all offline.
- **Gate check** `tooling/check-kit.ps1` / `.sh`: the kit submodule present, initialised, clean, on the tag that
  `MANIFEST.md` names, and the shared `.golangci.yml`, `.editorconfig`, `.gitattributes` unchanged.
- **Setup** `tooling/setup/setup.ps1` / `.sh`: resumable steps `kit docker settings secrets images check start`,
  modes `local-oidc` and `team`, TLS modes `localhost`, `acme`, `own-cert`, `own-proxy` (`CADDY_TLS_MODE`, read
  only by Caddy and the setup), `--status`, `--redo`, `--reset`, `--yes`; `.env` and `secrets/` private to the user.
- **Container templates**: `docker/Dockerfile.tmpl` (distroless static) and `docker/Dockerfile.cgo.tmpl`
  (distroless cc), both offline with every base pinned by digest; `docker/Caddyfile.tmpl` and
  `docker/compose.fragment.yaml` (hardened app service, secrets as files); renderer `tooling/render.ps1` / `.sh`.
- **Formatting**: Prettier 3.10.2 with prettier-plugin-svelte 4.2.0 (shared `tooling/.prettierrc.json`), run by
  `fmt`; shared `tooling/svelte-check.config.json`.
- **Docs**: `docs/ops/idp-registration.md`, `docs/ops/proxy-tls.md`, `docs/ops/backup.md`, `docs/side-by-side.md`
  and part 3 of `docs/adopting.md`.
- `Skeleton` kind `block`: one tall shape (one by default) for a chart, an editor or a preview; class
  `skeleton-block`.
- Design check rule `exception-format` and the `Fix` field of `design.Finding`, which says how to resolve findings
  about the exceptions file.
- Conformance group `oauth` connects MCP clients on the stateless 2026-07-28 protocol and on the older protocols
  with the initialize handshake (2025-11-25, 2025-06-18, 2025-03-26) to the app's MCP path; `mcpx` already served
  both, the test now guards it.
- `oauthas.Options.ResourceFor(path) (Resource, bool)` resolves protected resources created at run time (one per
  project, `/p/{slug}/mcp`) and `oauthas.Options.Scopes` names their scopes for the server metadata. The fixed
  `Resources` list is the same lookup. Tokens stay audience-bound; `oauthas.Server.Resource(path)` answers the
  resource a request path lies in.
- `handlers.AuthOptions.AppBearerAt(r, kind)` opts the app's own credential kinds in outside `/api/v1`: on resource
  paths next to OAuth access tokens and on other routes (a webhook). `handlers.MCPVerify` passes such app principals.

### Changed

- **Breaking for the design check**: exceptions are keyed by file and exact literal, without a line number:
  `<path> <literal>  # <reason>`. One line accepts every occurrence of that literal in that file, so edits above it
  no longer make it stale. The former `<path>:<line> <literal>` form is refused with `exception-format`.
- **Breaking for the wiring**: `handlers.AuthOptions.ResourcePaths` and `oauthas.Server.ResourcePaths` are removed;
  the authenticator asks the authorization server which paths are resources.

### Fixed

- `AppShell`: a page that loads its data before rendering its `h1` now gets its title and heading focus too.
  After a route change focus goes to `<main>` first; the first `h1` that appears in `<main>` within 10 seconds
  sets `document.title` and takes focus, unless the person has already moved focus. On the first route only the
  title follows. Focus on navigation is unchanged for pages that render their `h1` at once.
- Menus inside the glass header (account, admin, "More") are opaque (`--surface`, no backdrop filter): a backdrop
  filter nested in the header's blurs nothing, so the page showed through sharply.
- `createClient` looks up the global `fetch` on every request instead of binding it at creation, so a stub
  installed later (tests) is used. An injected `fetch` option still wins.
- `sqlitex.Open` reads an existing file's identity read-only first and refuses another app's database or a newer
  schema before changing anything: no switch to WAL (header bytes 18/19), no change-counter bump, no `-wal`/`-shm`.
- The shipped `tooling/.golangci.yml` no longer applies the kit's layering rules (`**/config/**`, `**/audit/**`, ...)
  to an app's own packages with the same names; those rules live only in the kit's own root `.golangci.yml`.

### What apps must change

- Rewrite `design-exceptions.txt`: delete `:<line>` from every entry (keep one entry per file and literal). The
  check prints the replacement line for each old entry.
- Delete `ResourcePaths: ...` from `handlers.AuthOptions` (the resources come from `oauthas.Options`).
- Copy the new `tooling/.golangci.yml` to the app root (the gate check reports the drift until then).
- Pages may drop workarounds that set `document.title` or focus after loading.
- Optional: to adopt the tooling, replace the app's own `scripts/dev.*` and setup scripts with the thin wrappers of
  `docs/adopting.md` 3.1, add the configuration files of 3.2 and copy the shared lint, editor and git settings (3.3).

## [0.2.0] - 2026-12-13

The server and auth packages: sign-in through any OpenID Connect provider, allow-list, sessions, CSRF, OAuth 2.1
for agents with the device grant for scripts, the HTTP chain, MCP wiring, outbound requests and the conformance
suite. How to take it into use: [docs/adopting.md](docs/adopting.md), part 2; normative behaviour in
[docs/auth-contract.md](docs/auth-contract.md), settings in [docs/config.md](docs/config.md), defences and
benchmarks in [docs/security.md](docs/security.md).

### Added

- **Core**: `auth/token` (`Registry` of credential prefixes per kind, `New`, `Parse`, `Require`, `Hash`, `Hint`,
  `RedactPattern`; errors `ErrMalformed`, `ErrWrongKind`), `auth/secretbox` (`New`, `OpenKeyFile`, `Seal`/`Open`
  with string contexts, HKDF `Derive`), `config` (`Loader` with `String Required RequiredMsg Secret Int Bool
  Duration List Renamed SetDefault Errorf Warnings Finish`, `LoadKit`, `Kit`, `RunCheck`, `WriteSettings`,
  `Problems`, `ParseDuration`, `IsLoopbackHost`, `GoogleIssuer`), `logx` (JSON logger, `Redactor`, access log,
  `WithRequest`/`RequestFrom`, `StatusWriter`), `audit` (`Log`, `Record`, `List`, `Sweep`, `Handler` for
  `GET /api/v1/audit?limit&action&outcome&actor&cursor`, shared action names, `WithActor`/`ActorFrom`),
  `sqlitex` (`Open` with application id guard, migrations, `InTx`, `Ping`, `Check` states, `Backup`,
  `ReferenceSchema`) and `sqlitex/store` (reference stores for every auth interface).
- **Auth**: `auth/session` (server-side sessions, idle 8 h / maximum 7 d, `RevokeHook`), `auth/oidc` (relying
  party with state, nonce, PKCE, strict `email_verified`; sealed login state; `SafeReturnPath`),
  `auth/allowlist` (admission rules, admin bootstrap, binding reset, last-admin guard, `RevokeHook` cascade in one
  transaction, impact preview), `auth/csrf` (exact Origin plus HMAC token of the session hash),
  `auth/breakglass` (hash-only operator token), `auth/oauthas` (metadata, dynamic registration with cap and
  eviction, authorization code with S256, refresh rotation with reuse detection, revocation, consent and agents
  REST, device authorization grant with app `Hints`/`Form` schemas and `Issue` hook, `Verify`, `RevokeHooks`,
  `Challenge`), `auth/handlers` (`SignIn`, `Me`, `AllowList`, `NewAuthenticator`, `CSRFGuard`, `OAuthCaller`,
  `MCPVerify`).
- **Server**: `httpx` (`Chain` in fixed order, security headers, body limits, token buckets, client address from
  trusted proxies, host check, RFC 9457 problems, `DecodeJSON`, `Health`, `Handle`/`HandleFunc`/`Routes`,
  `KitPublic`, `Caller` principal), `mcpx` (stateless bearer-protected MCP handler, `ToolError`, `Result`,
  `Instructions`), `egress` (connect-time checked outbound client), `templates` (sign-in result, device result,
  error and development sign-in pages).
- **Development and tests**: `cmd/devidp` (loopback-only development identity provider: alice, bob, carol, and
  mallory with an unverified email), `testkit/devidptest`, `testkit/conformance` (`Run`, `Target`, `Seeder`,
  groups `public headers problems signin sessions csrf allowlist credentials oauth device limits audit`) and the
  test app `testkit/conformance/testapp`.
- **Web**: component `DeviceApprove` (with types `DeviceField`, `DeviceFormState`).

### What apps must change

- Move the kit submodule to `v0.2.0`; wire the packages in the order of docs/adopting.md part 2 and run
  `conformance.Run` in the app's tests with no skipped groups before release.
- Settings come only from the environment (`<APP>_*`, secrets also as `_FILE`); unknown `<APP>_*` names stop the
  start. Renamed settings (fresh installs, no compatibility names):
  - Publisher app: `SLIPWAY_PUBLIC_BASE_URL` → `SLIPWAY_PUBLIC_URL`.
  - Code-knowledge app: `ATLAS_LISTEN` → `ATLAS_LISTEN_ADDR`; `ATLAS_BREAKGLASS_TOKEN_FILE` →
    `ATLAS_ADMIN_TOKEN_FILE`; `ATLAS_LIMIT_RPM` / `ATLAS_LIMIT_LOGIN_RPM` → `ATLAS_RATE_LIMIT*` for the general and
    strict buckets (archive and batch limits stay app settings); `ATLAS_RETENTION_AUDIT_DAYS` →
    `ATLAS_AUDIT_RETENTION_DAYS`; `ATLAS_TLS_*` are removed (apps never serve TLS).
- Problem codes are kebab case (`invalid-input`, `rate-limited`, …) with `type` `<base>/problems/<code>`; the CSRF
  token is `csrf_token` from `GET /api/v1/me`; the break-glass setting is `<APP>_ADMIN_TOKEN`.
- The device verification URI is `<base>/device` (it redirects to the SPA's `#/device`), not `/#/device`.
- Account admin and disable actions move to `PATCH /api/v1/accounts/{id}` and binding reset to
  `POST /api/v1/allowlist/{email}/binding-reset`, replacing the apps' own user and member endpoints for those
  fields.
- Every route is registered with `httpx.Handle`/`HandleFunc`; credentials use the app's registered prefixes and
  start fresh (old prefixes are not accepted).

## [0.1.0] - 2026-12-13

The design package: one brand look with the blue accent, guarded by the design check. How to take it into use:
[docs/adopting.md](docs/adopting.md), part 1.

### Added

- **Module and package**: Go module `github.com/Nyv3n/webmcp-kit` (package skeletons for the later versions) and
  the pnpm package `@webmcp-kit/ui` (`web/`) with exports `.`, `./lib/*`, `./styles/*`, `./theme.js`,
  `./icons/icons.json`.
- **Tokens** (`web/styles/tokens.css`), each colour one `light-dark()` pair:
  `--bg --surface --sunken --border --border-strong --fg --fg-muted`;
  `--success-* --warning-* --danger-*` (`-subtle -border -text -solid -on-solid`);
  `--info-subtle --info-border --info-text`; `--accent-subtle --accent-border --accent-text --accent-solid
  --accent-on-solid`; `--focus`; `--gradient-stop-1 --gradient-stop-2 --gradient-stop-3 --gradient-brand`;
  `--glass-header --glass-menu --glass-backdrop --glass-blur`; `--stripes`; `--font-sans --font-mono`;
  `--text-xs … --text-3xl`; `--space-1 … --space-8`; `--radius-sm --radius --radius-lg --radius-pill`;
  `--control-h --row-h --header-h --content-max`; `--shadow-float`; `--dur-fast --dur-base --dur-slow --ease-out
  --ease-in-out`. Theme selection through `color-scheme` and `data-theme="light"|"dark"`; reduced-motion and
  forced-colors rules.
- **Classes** (`web/styles/base.css`, `web/styles/components.css`, layers `kit.base`, `kit.components`, `app`):
  layout `stack stack-sm stack-lg row row-lg spread grow section-head panel cols-2 narrow sr-only skip-link reading
  muted nowrap num eyebrow`; `icon`; buttons `btn btn-primary btn-danger btn-danger-solid btn-link btn-sm btn-icon
  btn-full-phone`; forms `field field-label field-help field-error input input-narrow check group check-grid
  form-grid form-inline form-actions chips chip`; tables and lists `table-wrap table table-stack row-actions list`;
  `badge badge-success badge-warning badge-danger badge-accent badge-info tag`; cards `card card-cover
  card-initials card-body card-footer card-link card-grid clamp-2`; `tabs tab`; `status status-error
  status-warning status-success status-info notice notice-warning`; `empty skeleton skeleton-group secret
  secret-value`; menus `menu menu-pop menu-item menu-label menu-sep menu-head menu-list`; dialogs `dialog
  dialog-sm dialog-head dialog-body dialog-actions`; `toasts toast collapse collapse-body`; text `em-accent
  em-status mono lead copy-block code-big`; shell `app-header app-header-inner band brand page-name main-nav
  nav-item nav-more nav-overflow nav-panel account-btn avatar account-name phone-menu-btn app-main page-head
  page-title page-title-row title-bar page-actions page-body crumbs`; `signin-page signin-card signin-body
  signin-brand decision decision-ask`.
- **Theme script** `web/theme.js`: storage key `theme`, values `light`, `dark`; load it in `<head>` before the
  stylesheets.
- **Icons** `web/icons/icons.json` (51 icons, Lucide 1.89.0 plus four drawn in the same style) and
  `web/icons/index.ts` (`icons`, `isIconName`, types `IconName`, `Icon`, `IconEntry`, `Shape`, `ShapeTag`).
- **Components** (`@webmcp-kit/ui`): `Button`, `Icon`, `Badge`, `Tag`, `Breadcrumb`, `PageHead`, `Tabs`, `Menu`,
  `Dialog`, `ConfirmHost`, `ToastHost`, `Field`, `Status`, `Empty`, `Skeleton`, `Pager`, `Time`, `CopyButton`,
  `Secret`, `ThemeSelect`, `AppShell`, `SignInCard`, `ConsentPage`, `AllowListAdmin`, `AgentsList`, `AuditTable`.
- **Client helpers** (`@webmcp-kit/ui/lib/*`): `api` (`createClient`, `ApiClient`, `ClientOptions`, `ApiError`,
  `Problem`, `errorText`), `router` (`matchRoute`, `href`, `hrefQuery`, `routeQuery`, `pageTitle`, `RouteDef`,
  `Route`), `session.svelte` (`session`, `loadSession`, `clearSession`, `Account`), `toast.svelte` (`toast`,
  `dismiss`, `toasts`, `Toast`), `confirm.svelte` (`confirmAction`, `answer`, `confirmation`, `questionParts`,
  `ConfirmRequest`), `clipboard` (`copyText`), `theme.svelte` (`Theme`, `parseTheme`, `setTheme`, `theme`), `time`
  (`relativeTime`, `timeUntil`).
- **Go `webassets`**: `FS`, `Handler`, `Path`, `Prefix`, `Icon` (with JSON form), `Shape`; serves the kit files at
  `/_kit/` under content-hashed names with immutable caching.
- **Design check**: Go package `testkit/design` (`Config`, `LoadConfig`, `Check`, `Run`, `Finding`, rules
  `colour-literal`, `icon-unsafe`, `icon-unknown`, `exception-stale`) and the command `cmd/designcheck`
  (`-config design.config.json`, exit 1 on findings). Config keys: `tokenFile`, `colourFiles`, `exceptions`,
  `sources`, `icons`.
- **Tooling**: shared `tooling/.golangci.yml` (kit layering between `# kit:begin` and `# kit:end`, app rules
  between `# app:begin` and `# app:end`), `tooling/.editorconfig`, `tooling/.gitattributes`.

### What apps must change

- Add the kit as a submodule at `v0.1.0`, depend on `@webmcp-kit/ui` through the pnpm workspace, load `theme.js`
  and the three stylesheets in the documented order, and move app rules into layer `app`.
- Replace app-local tokens, classes, components and the theme script with the kit's; the accent is blue for every
  app, and the storage key is `theme`.
- Move app-only colours (for example release-channel badges as `badge-<tone>`) into colour files declared in
  `design.config.json`; run the design check.
- The client helpers send `X-CSRF-Token` from `GET /api/v1/me` `csrf_token`; `pageTitle(label, product)` replaces
  app route-title tables.
