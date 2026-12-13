# Adopting webmcp-kit

How an app takes the kit into use. Part 1 covers the design package (kit v0.1.0); later parts cover the server
and auth packages and the ops templates as they are released. What changes between versions is listed in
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
- The API client sends the CSRF token returned by `GET /api/v1/me` (`csrf_token`):
  `createClient({ onUnauthorized, csrf: () => session.csrfToken })`.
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
- `exceptions`: accepted literals, one per line, each with a reason:
  `web/src/Preview.svelte:12 #5865f2  # imitates a third-party client on purpose`. A line without a reason, or one
  that no longer matches a finding, is itself a finding.
- Run it as a command, `go run ./webmcp-kit/cmd/designcheck -config design.config.json` (exit 1 on findings), or
  from a Go test with `design.Run(t, cfg)` after `design.LoadConfig("design.config.json")`.

Findings name file, line, literal and rule: `colour-literal`, `icon-unsafe`, `icon-unknown`, `exception-stale`.

### 1.6 Public and internal material

Apps keep the kit's rule: the public repository holds only what is needed to build, run, deploy and operate.
Specifications, design notes, behaviour specs and agent instructions live in a separate internal repository. Public
files (code, comments, tests, tools, configuration, public docs) never link to, mention or read internal
material; the design check configuration names no documentation file.
