# Authentication and authorization contract

Normative for every app on the kit; the conformance suite (`testkit/conformance`) is its executable form. `<base>`
is the public URL (`<APP>_PUBLIC_URL`, origin only). `<name>` is the app's cookie name parameter. Errors on
`/api/v1` are RFC 9457 problems (section 9); OAuth endpoints use RFC 6749 JSON errors.

## 1. Public routes (complete list)

| Method and path | Purpose |
|---|---|
| `GET /api/v1/healthz` | liveness `{"status":"ok"}` |
| `GET /api/v1/readyz` | readiness `{"status":"ok"}` or 503 problem `unavailable` (no detail) |
| `GET /auth/login`, `GET /auth/callback` | sign-in flow |
| `GET /.well-known/oauth-authorization-server` | RFC 8414 metadata |
| `GET /.well-known/oauth-protected-resource<resource path>` | RFC 9728 metadata per resource (and the bare path for the default resource) |
| `POST /oauth/register` | dynamic client registration |
| `GET /oauth/authorize` | validates, then 302 to the SPA consent route (or error redirect to a registered URI) |
| `POST /oauth/token` | code, refresh and device-code grants |
| `POST /oauth/revoke` | RFC 7009 |
| `POST /oauth/device/authorize` | RFC 8628 device authorization |
| `GET /`, static assets of the SPA and `webassets` (`/_kit/*`) | shell and assets, no data |
| `GET /favicon.svg`, `GET /favicon.ico` | the tab icon (`webassets.FaviconHandler`): the logo in the accent colour, no data |
| app-declared static files | listed by the app, no data (e.g. hook scripts) |

Everything else: 401 problem `unauthorized` for anonymous callers. `GET /device` and `POST /auth/logout` are not
public. The conformance suite enumerates the app's router and fails on any unlisted unauthenticated route.

## 2. Sign-in

| Step | Behaviour |
|---|---|
| `GET /auth/login?return_to=<path>` | `return_to` sanitised (section 3); state (32 B), nonce (32 B), PKCE verifier (32 B, S256); login-state cookie `__Host-<name>_login` (or `<name>_login` on loopback http) sealed with `secretbox` context `webmcp-kit/login`, `Max-Age=600`, `HttpOnly; SameSite=Lax; Path=/`; strict rate bucket; 302 to the issuer's authorization endpoint with `scope=openid email profile`; with `account=choose`, or when the sign-out marker cookie is present (section Logout), also `prompt=<OIDC_SWITCH_PROMPT>` (default `select_account`: the provider's account chooser); other `account` values are ignored |
| `GET /auth/callback?state&code` | open the login cookie (missing, tampered, older than 600 s → expired); compare state in constant time; exchange the code with the verifier; verify ID token signature, issuer, audience, expiry, nonce; apply admission (section 2.1); clear the login cookie; create the session; set the session cookie; expire the sign-out marker; audit; 302 to `<base><return_to>` |
| `error=access_denied` (or any `error`) from the provider | "Sign-in cancelled" page; raw `error` only in log and audit |

### 2.1 Admission (in order; the first failing rule decides)

1. ID token valid → else "Sign-in failed".
2. `email_verified == true` (missing = false) → else refused, reason `email-unverified`.
3. Email (lower-cased, trimmed) on the allow-list or in `<APP>_ADMIN_EMAILS` → else `not-allow-listed`.
4. If an account with that email exists: not disabled → else `account-disabled`; same issuer and subject, or a
   binding reset is pending → else `issuer-mismatch`.
5. Accept: create or update the account (admin emails become admins on first sign-in, never demoted later), start
   a session, audit `signin.ok` (and `account.binding` when a reset was consumed).

### Session cookie

`__Host-<name>_session` on https or `<name>_session` on loopback http; value = `session` credential;
`Path=/; HttpOnly; SameSite=Lax`; `Secure` on https; `Max-Age` = `<APP>_SESSION_MAX` in seconds. Expiry
`min(last_seen + <APP>_SESSION_IDLE, created + <APP>_SESSION_MAX)`; defaults 8 h and 7 d. An expired or unknown
session cookie is treated as absent and the cookie is expired in the answer.

## 3. `return_to` rules

Accepted only if: starts with `/`; second character is not `/` or `\`; no control characters (U+0000–U+001F,
U+007F); length ≤ 500 bytes; percent-decoding does not produce `//`, `/\` or control characters at the start.
Otherwise `/`. The value travels only inside the sealed login cookie and in retry links (URL-encoded).

## 4. CSRF

- Applies to `POST PUT PATCH DELETE` requests that carry the session cookie and no `Authorization` header.
- `Origin` must equal `<base>` exactly (scheme, host, port). Missing, `null` or different → 403 `forbidden`, rule
  `csrf-origin`, suggestion "send the request from <base>".
- `X-CSRF-Token` must equal `base64url(HMAC-SHA256(csrf key, session hash))` (csrf key = HKDF-SHA256 of the
  secret key, info `webmcp-kit/csrf`); compared in constant time. Missing or wrong → 403 `forbidden`, rule
  `csrf-token`, suggestion "reload the page to get a fresh token".
- The token is returned as `csrf_token` by `GET /api/v1/me` and changes when the session changes.
- Bearer-authenticated requests and query-token requests (app-defined, e.g. upload links) are not
  cookie-authenticated and skip both checks.

### `GET /api/v1/me` (session)

`200 {"account": {"id", "email", "name", "admin"}, "csrf_token": "…", …app fields}`; `Cache-Control: no-store`.

## 5. Allow-list REST (admin session or break-glass)

| Method and path | Request | Answer | Errors | Audit |
|---|---|---|---|---|
| `GET /api/v1/allowlist?q=&cursor=` | – | `200 {"items":[{"email","source","added_by","added_at","note","account":{"id","name","admin","disabled","last_login_at"}\|null}],"next_cursor"}` sorted by email, 100 per page | – | – |
| `POST /api/v1/allowlist` | `{"email","note"?}` | `201` entry | `invalid-input` field `email` rule `email-format`; `conflict` rule `already-listed` | `allowlist.add` |
| `GET /api/v1/allowlist/{email}/impact` | – | `200 {"sessions":n,"agents":n,"device_requests":n,"app":[{"kind","label","count","items":[{"name","hint"}]}],"last_admin":bool}` | `not-found` | – |
| `DELETE /api/v1/allowlist/{email}` | – | `200 {"ended":{"sessions":n,"agents":n,"device_requests":n,"<app kind>":n}}` | `not-found`; `conflict` rule `last-admin`, suggestion "grant admin to someone else first" | `allowlist.remove` with counts |
| `POST /api/v1/allowlist/{email}/binding-reset` | – | `204` | `not-found` (no account) | `account.binding_reset` |
| `PATCH /api/v1/accounts/{id}` | `{"admin"?: bool, "disabled"?: bool}` | `200` account | `conflict` rule `last-admin` | `admin.grant`/`admin.revoke`/`account.disable`/`account.enable` |

Disabling runs the removal cascade without deleting the entry. Removing one's own entry answers 200; the next
request is 401. `{email}` is the URL-encoded normalised email. Apps may register extra `source` values.

## 6. OAuth 2.1 authorization server

- Metadata (`/.well-known/oauth-authorization-server`): `issuer=<base>`, `authorization_endpoint`,
  `token_endpoint`, `registration_endpoint`, `revocation_endpoint`, `device_authorization_endpoint`,
  `response_types_supported=["code"]`, `grant_types_supported=["authorization_code","refresh_token",
  "urn:ietf:params:oauth:grant-type:device_code"]`, `code_challenge_methods_supported=["S256"]`,
  `token_endpoint_auth_methods_supported=["none"]`, `scopes_supported` (app).
- Resource metadata: `resource=<base><resource path>`, `authorization_servers=[<base>]`,
  `bearer_methods_supported=["header"]`, `resource_name` (app parameter).
- `POST /oauth/register` (JSON ≤ 64 KiB): `client_name` ≤ 100, `redirect_uris` 1–5, each `https://…` or
  `http://127.0.0.1|localhost|[::1]:<port>/…`, no fragment; `201` with `client_id`. Cap and eviction per
  at most 2,000 dynamic clients by default; on overflow the least recently used client without an active grant is
  evicted; if none can be evicted, registration answers `temporarily_unavailable`.
- `GET /oauth/authorize`: `response_type=code`, `client_id`, `redirect_uri` (exact match), `code_challenge`
  (S256), `state`, `resource` (must be one of the app's resources), `scope`. Unknown client or redirect → 400 page,
  never a redirect. Other errors → redirect with `error`, `error_description`, `iss`, `state`. Valid → 302 to
  `/#/authorize?<query>` (SPA `ConsentPage`); anonymous people pass through sign-in with `return_to` set.
- Consent REST (session + CSRF): `GET /api/v1/oauth/request?<authorize query>` →
  `{"client":{"id","name"},"resource","resource_name","scope","redirect_uri"}`; `POST /api/v1/oauth/approve` and
  `POST /api/v1/oauth/deny` with the same query as JSON → `{"redirect_to"}`; audited `agent.approve`/`agent.deny`.
  Break-glass cannot approve (403 rule `person-required`).
- `POST /oauth/token` (form ≤ 16 KiB, `Cache-Control: no-store`):
  `authorization_code` (code `oauth_code` kind, 120 s, single use; verifier; redirect and resource must match) →
  `{"access_token":"<oauth_access>","token_type":"Bearer","expires_in":3600,"refresh_token":"<oauth_refresh>",
  "scope"}`; `refresh_token` → rotated pair; a previously rotated refresh token revokes the grant and answers
  `invalid_grant`.
- `POST /oauth/revoke` (form `token`, optional `token_type_hint`, `client_id`): revokes the grant of an access or
  refresh token; always `200`.
- Agents REST (session): `GET /api/v1/agents` → `{"items":[{"id","client_name","resource","scope","created_at",
  "last_used_at"}]}`; `DELETE /api/v1/agents/{id}` → 204, audited `agent.revoke`.
- Bearer use: access tokens are accepted only on the app's resource paths, for the resource they were issued for;
  failures answer 401 with `WWW-Authenticate: Bearer resource_metadata="<base>/.well-known/oauth-protected-resource<path>"`
  and count in the strict bucket.
- Resources: a fixed list (`oauthas.Options.Resources`) and/or a resolver for resources created at run time
  (`oauthas.Options.ResourceFor(path) (Resource, bool)`, e.g. one resource per project at `/p/{slug}/mcp`). Both are
  one lookup (the fixed list first; a resolver answer for another path than the one asked is ignored), used by
  authorize, the resource metadata, the 401 challenge and token verification. A request path lies in the resource
  at the path itself or at its nearest parent (`/p/a/mcp/sse` lies in `/p/a/mcp`). Tokens stay audience-bound: a
  token issued for `/p/a/mcp` is refused at `/p/b/mcp`, and refused everywhere once the resolver no longer knows its
  resource. Resource metadata answers for every path the lookup accepts and 404 otherwise; the bare metadata URL
  and a missing `resource` on authorize only fall back when there is exactly one fixed resource and no resolver.
  `scopes_supported` in the server metadata is the fixed resources' scopes plus `oauthas.Options.Scopes`.
- App credentials on resource paths: an app may accept its own credential kinds next to OAuth access tokens, opted in
  per kind and route by `handlers.AuthOptions.AppBearerAt(r, kind)`; the credential is then authenticated by the
  app's `AppBearer` (principal kind `app`). The same predicate opts app kinds in on other routes outside `/api/v1`
  (a webhook). Kinds not opted in answer like any wrong kind (401 rule `token-format`, with the resource's challenge);
  authorization of what the credential may do stays in the app, server-side.

## 7. Device authorization grant (RFC 8628)

`POST /oauth/device/authorize` (form ≤ 4 KiB; strict bucket): `client_id` (an app static client), optional
`scope`, optional app hint fields →

```json
{"device_code":"<device_code kind>","user_code":"WDJB-MJHT","verification_uri":"<base>/device",
 "verification_uri_complete":"<base>/device?code=WDJB-MJHT","expires_in":600,"interval":5}
```

Errors: `invalid_client`, `invalid_scope`, `invalid_request` (hint fields fail the app schema), `slow_down`
(pending cap).

`POST /oauth/token` with `grant_type=urn:ietf:params:oauth:grant-type:device_code`, `device_code`, `client_id`:

| Situation | Answer |
|---|---|
| pending | 400 `authorization_pending` |
| polled sooner than `interval` | 400 `slow_down`, interval +5 s |
| denied | 400 `access_denied` |
| expired, cancelled, or already issued | 400 `expired_token` |
| approved, first poll | 200 `{"access_token":"<app credential>","token_type":"Bearer","expires_in":<s>,"scope", …app fields}` |

`GET /device?code=` (session; anonymous → sign-in with `return_to=/device?code=…`): known pending code → 302
`/#/device?code=<code>`; unknown, expired or used → `device-result` template, 404/410, retry text "start the
script again".

Approval REST (session + CSRF; person only, not break-glass, not agents → 403 rule `person-required`):
`GET /api/v1/device/{user_code}` → `{"user_code","client_name","hints","expires_at","status","form":<app field
schema>}`; `POST /api/v1/device/{user_code}/approve` `{…app form values}` → 204 (app validation errors as
problems), audited `device.approve` and `credential.issue` (`via: device`); `POST /api/v1/device/{user_code}/deny`
→ 204, audited `device.deny`. Unknown or expired → `not-found`.

## 8. Credentials

Format `<prefix><base64url(32 random bytes), no padding>` (47 chars). Prefix: three lower-case ASCII letters + `_`.
Stored as SHA-256; hint = last 4 chars; shown once. Kit kinds an app must register: `session`, `oauth_access`,
`oauth_refresh`, `oauth_code`, `device_code`; apps add their own. A presented credential whose prefix is not
registered, whose length or alphabet is wrong, or whose kind is not accepted on that surface → 401 problem
`unauthorized`, rule `token-format` (no lookup made). Lifetimes: session per config; access 1 h; refresh app
option (default 30 d); code 120 s; device code 600 s.

## 9. Problems and refusal outcomes

`application/problem+json`, `Cache-Control: no-store`, fields `type` (`<base>/problems/<code>`), `title`,
`status`, `detail`, `field`, `rule`, `value` (omitted if it could carry a secret), `suggestion`, `docs`,
`request_id`. 500 answers carry only `type`, `title`, `status`, `request_id`.

### Sign-in result pages (`templates/signin-result.html`)

| Cause | Title | Status | Retry link | Audit |
|---|---|---|---|---|
| provider discovery or token endpoint unreachable | Sign-in is unavailable | 503 | `/auth/login?return_to=<original>` | `signin.refused` reason `provider-unavailable`, outcome `failed` |
| ID token invalid, exchange rejected | Sign-in failed | 400 | same | reason `token-invalid`, `failed` |
| internal error | Sign-in failed | 500 | same | reason `internal`, `failed` |
| provider returned `error` | Sign-in cancelled | 401 | same | reason `provider-error` + raw code in detail |
| login cookie missing, tampered or expired; state mismatch | Sign-in expired | 400 | same | reason `state-invalid` |
| email unverified, not allow-listed, account disabled, issuer mismatch | Access not granted | 403 | `/auth/login?account=choose&return_to=/` (another account, through the provider's account chooser); text "Ask an admin to add <email>." (issuer mismatch: "Ask an admin to reset your sign-in.") | reason `email-unverified` / `not-allow-listed` / `account-disabled` / `issuer-mismatch`, outcome `denied` |

Pages: app name and logo from parameters, shared stylesheet and `theme.js` from `webassets`, no inline style or
script, `Cache-Control: no-store`, follow the stored theme.

### Logout

`POST /auth/logout` (session + CSRF): deletes the session, expires the cookie, sets the sign-out marker
`__Host-<name>_signedout` (or `<name>_signedout` on loopback http; value `1`, `Max-Age=2592000`, `HttpOnly;
SameSite=Lax; Path=/`), audits `signout`, answers 204. The marker makes the next sign-in ask the provider for its
account chooser, because providers such as Google keep their own session and would otherwise sign the person in
again with the same account; a successful sign-in expires it, a refused one keeps it. The kit does not sign people
out of the provider (Google offers no `end_session_endpoint`, and doing so would end every other session of the
person there).
Without a session: 401.

## 10. Break-glass

`<APP>_ADMIN_TOKEN` or `_FILE` (≥ 32 chars; disabled by `<APP>_ADMIN_TOKEN_DISABLED=true`): `Authorization: Bearer
<token>` on `/api/v1/*` and MCP paths acts as admin with actor `breakglass`; each use audited `breakglass.use`;
cannot approve consent or device requests; never accepted as a cookie.

## 11. Rate limits and limits

General per-client bucket (`<APP>_RATE_LIMIT` per second, burst `<APP>_RATE_LIMIT_BURST`); strict per-address
bucket (`<APP>_RATE_LIMIT_STRICT` per minute) on `/auth/*`, `/oauth/*`, `/device`, `/api/v1/device/*` and every
failed bearer attempt. Exceeded → 429 problem `rate-limited` with `Retry-After` (seconds), audited
`ratelimit.hit` once per key per minute. Apps may exempt routes from the general bucket (e.g. upload streams).
Body limits (defaults, apps may raise per route): JSON 256 KiB, form 16 KiB, OAuth registration 64 KiB, device
authorization 4 KiB, MCP 4 MiB; over limit → 413 `payload-too-large`.

## 12. Wiring notes

- Kit packages register their routes with `httpx.Handle`; apps register theirs the same way, so
  `httpx.Routes(mux)` lists every route for the public-route check of the conformance suite.
- `GET /device` sends anonymous people to sign-in because the app lists it in `httpx.Options.SignInRedirect`;
  401 answers on resource paths carry the challenge from `oauthas.Server.Challenge` (`httpx.Options.BearerChallenge`).
- The MCP body limit of 4 MiB applies when the app sets it for its resource path in `httpx.Limits.PerRoute`
  (the chain's default for JSON is 256 KiB); `mcpx.Options.MaxBody` bounds the handler itself.
