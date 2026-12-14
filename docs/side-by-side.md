# Side by side: what "both apps conform" means

The apps built on webmcp-kit conform when every line below holds for each of them. The kit's v1.0.0 is tagged
only when it holds for both.

## Pin

- [ ] The kit is the git submodule `webmcp-kit/`, checked out at a tag; both apps pin the same tag.
- [ ] `MANIFEST.md` names that tag and its commit; `scripts/dev.* check-kit` passes.
- [ ] `.golangci.yml` (outside the app block), `.editorconfig` and `.gitattributes` equal the kit's copies.

## Checks

- [ ] The kit's conformance suite runs in the app's tests against its real wiring, with no skipped group.
- [ ] The design check passes; the app's exceptions file holds only entries with a reason.
- [ ] `scripts/dev.* all` is green: formatting, lint, tests, web checks and design check.
- [ ] The image builds with `scripts/dev.* docker` from pinned bases only, and its container answers
      `healthcheck -ready`.

## Same look and behaviour

- [ ] The web app uses the kit's `AppShell`, sign-in card, consent, device approval, allow-list, agents and audit
      components; no screen defines its own buttons, tables, forms, menus or dialogs.
- [ ] Colours come only from the kit's tokens, plus the app colour files it declares in `design.config.json`.
- [ ] Icons come from the kit's icon set; the logo is in the kit's icon format.
- [ ] Sign-in, OAuth for agents, the device grant for scripts, sessions, CSRF, the audit log and the break-glass
      admin token come from the kit packages, wired in the documented order.
- [ ] Settings use the kit's names under the app's prefix; `check-config` reports problems the same way.
- [ ] The setup script is the kit's, with `local-oidc` and `team` modes and the four TLS modes.
- [ ] Both apps run on one machine at the same time in `local-oidc` mode: each has its own app port (`Port` /
      `KIT_PORT`) and its own development provider port (`DevidpPort` / `KIT_DEVIDP_PORT`; the starter uses 8080
      and 8495, so the second app picks others, e.g. 8081 and 8496). The setup refuses a port that is in use.
- [ ] Sign-out uses the kit's `AppShell` (which calls `signOut()`); after it, the old session cookie gets 401 on
      `GET /api/v1/me` (conformance group `sessions`).
- [ ] Pages use the kit's widths (`AppShell` `width`: wide for lists, tables and detail views, readable for forms
      and prose), detail pages have a `PageHead` `back` link, and searches use `Combobox`.
- [ ] The account menu has one "Account" entry; the account page shows its sections as `Tabs`.
- [ ] The browser tab shows the logo in the accent colour on every page, the sign-in page included
      (`webassets.FaviconHandler` at `GET /favicon.svg` and `GET /favicon.ico`, linked from `index.html`).

## Allowed differences

Only these differ between the apps:

- the product name, slug, settings prefix and token prefixes;
- the logo;
- the navigation entries;
- the product screens, product API and MCP tools;
- the app colour files declared in `design.config.json`;
- app credential kinds and their opt-in routes, app settings, and app depguard rules (in the app block).