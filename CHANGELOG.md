# Changelog

All notable changes to webmcp-kit are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the kit uses [Semantic Versioning](https://semver.org/).
Each version names what apps must change when they move to it.

## [Unreleased]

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
