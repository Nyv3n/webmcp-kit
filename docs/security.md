# Security

What the kit's server and auth packages defend against, how, and how it is checked. The normative behaviour is in
[auth-contract.md](auth-contract.md) and [config.md](config.md); the conformance suite (`testkit/conformance`)
runs it against an app.

## Threats and defences

| Threat | Defence | Package |
|---|---|---|
| Anonymous access to data | deny by default: every route answers 401 unless it is on the fixed public list (below) or the app's declared static files | `httpx`, conformance group `public` |
| Stolen or guessed credentials | 256-bit random credentials with registered prefixes, stored only as SHA-256 hashes, shown once; format checked before any lookup | `auth/token` |
| Login CSRF, code injection, replay | state, nonce and PKCE (S256) per sign-in, sealed in a 600 s login cookie (`secretbox`, context `webmcp-kit/login`); constant-time state compare | `auth/oidc`, `auth/handlers` |
| Forged ID tokens | signature (JWKS), issuer, audience, expiry and nonce verified; `email_verified` must be the JSON value `true` | `auth/oidc` |
| Account takeover through another provider or subject | account bound to issuer and subject; changing it needs an admin's binding reset, consumed once and audited | `auth/allowlist` |
| Open redirects | `return_to` limited to same-origin paths (≤ 500 bytes, decoded checks); OAuth redirects only to exactly registered URIs | `auth/oidc`, `auth/oauthas` |
| Cross-site request forgery | exact `Origin` plus `X-CSRF-Token` = HMAC-SHA256 of the session hash with a derived key, on every cookie request that changes state | `auth/csrf` |
| Session theft and fixation | server-side sessions, new credential per sign-in, `HttpOnly`, `SameSite=Lax`, `Secure` and `__Host-` when hosted; idle 8 h, maximum 7 d | `auth/session` |
| Agents exceeding the person's rights | OAuth grants bound to one person, one resource and a scope; 1 h access tokens; refresh rotation with reuse detection that revokes the grant | `auth/oauthas` |
| Removed people keeping access | removal and disabling run every revoke hook (sessions, agents, device requests, app credentials) in one transaction; the last admin cannot be removed | `auth/allowlist` |
| Device-code phishing | short user codes without vowels, 600 s lifetime, approval only by a signed-in person after seeing client and hints, polling interval enforced (`slow_down`) | `auth/oauthas` |
| Brute force and floods | per-client token bucket, strict per-address bucket on sign-in, OAuth, device and failed bearer attempts, bounded key tables | `httpx` |
| Oversized bodies | JSON 256 KiB, form 16 KiB, registration 64 KiB, device authorization 4 KiB, MCP 4 MiB; 413 problem | `httpx`, `mcpx` |
| DNS rebinding against the app | Host header must be the public host or loopback | `httpx` |
| Spoofed client addresses | `X-Forwarded-For` read only from configured proxies, right to left | `httpx` |
| Server-side request forgery | outbound client checks the address it connects to (no private, loopback, link-local, CGNAT, multicast), https only, no redirects, timeouts, capped bodies | `egress` |
| Clickjacking, script injection | CSP without inline script or style, `frame-ancestors 'none'`, `X-Frame-Options: DENY`, `nosniff`, `no-referrer`, COOP | `httpx`, `templates` |
| Secrets in logs and answers | redaction of registered credential prefixes, bearer values, configured secrets and `t code token state` query values; 500 answers carry no detail | `logx`, `httpx` |
| Lost operator access | optional break-glass token (≥ 32 characters, hash only, never a cookie), every use audited; cannot approve consent or devices | `auth/breakglass` |

## Public routes

`GET /api/v1/healthz`, `GET /api/v1/readyz`, `GET /auth/login`, `GET /auth/callback`,
`GET /.well-known/oauth-authorization-server`, `GET /.well-known/oauth-protected-resource[/<path>]`,
`POST /oauth/register`, `GET /oauth/authorize`, `POST /oauth/token`, `POST /oauth/revoke`,
`POST /oauth/device/authorize`, `GET /`, `GET /_kit/*`, `GET /favicon.svg` and `GET /favicon.ico`, plus the app's declared static files
(`httpx.Options.Public`). `httpx.KitPublic()` returns the kit's list.

## Limits

| Limit | Default | Setting |
|---|---|---|
| General bucket | 20 requests/s per client, burst 40 | `<APP>_RATE_LIMIT`, `<APP>_RATE_LIMIT_BURST` |
| Strict bucket | 10 requests/min per address | `<APP>_RATE_LIMIT_STRICT` |
| Rate key table | 50,000 keys per bucket | `httpx.RateOptions.MaxKeys` |
| Dynamic OAuth clients | 2,000 (least recently used without grant evicted) | `oauthas.Options.ClientCap` |
| Pending device requests | 1,000 | `oauthas.DeviceOptions.PendingCap` |
| Lifetimes | code 120 s, access 1 h, refresh 30 d, device code 600 s, login state 600 s | `oauthas.Options` |

## Audit names

`signin.ok`, `signin.refused` (reasons `provider-unavailable`, `token-invalid`, `internal`, `provider-error`,
`state-invalid`, `email-unverified`, `not-allow-listed`, `account-disabled`, `issuer-mismatch`), `signout`,
`allowlist.add`, `allowlist.remove`, `admin.grant`, `admin.revoke`, `account.disable`, `account.enable`,
`account.binding_reset`, `account.binding`, `agent.approve`, `agent.deny`, `agent.revoke`, `credential.issue`,
`credential.revoke`, `device.approve`, `device.deny`, `breakglass.use`, `ratelimit.hit`. Apps add their own in the
same `<area>.<verb>` form. Entries never hold secrets.

## Conformance coverage

| Group | Checks |
|---|---|
| `public` | every registered route answers anonymous callers with 401 (or a sign-in redirect for listed browser routes) unless public |
| `headers` | security headers on every kind of answer, HSTS only when hosted, no `Server` |
| `problems` | RFC 9457 fields, `request_id` equal to `X-Request-ID`, field and rule on invalid input |
| `signin` | success and cookies, refusal pages, cancelled and expired sign-ins, return path rules, binding and reset |
| `sessions` | cookie attributes, unknown cookie, logout (the old session cookie is refused afterwards), `GET /api/v1/me` |
| `csrf` | Origin and token rules, token bound to the session |
| `allowlist` | REST rows, removal cascade over kit and app kinds, impact equals what removal ends, accounts |
| `credentials` | prefix registry, credential format, wrong kind per surface, redaction in logs |
| `oauth` | metadata, full agent flow, refresh rotation and reuse, revocation, unknown client never redirected |
| `device` | full script flow: authorize, pending, `slow_down`, approval, single issue, deny, unknown client |
| `limits` | body limits and the strict bucket with `Retry-After` |
| `audit` | shared action names recorded by the groups above, filters, admin-only listing |

## Benchmarks

Recorded on 2026-12-13, Go 1.27.4, windows/amd64, Intel Core i7-10700K, `go test -bench` with `-count 3` (5 for the
session benchmark); medians shown.

| Benchmark | Result | Target |
|---|---|---|
| `BenchmarkChain` (`httpx`: full middleware chain, bearer principal, 200 answer) | 6.7 µs/op, 46 allocs | chain overhead < 1 ms median |
| `BenchmarkSessionCSRF` (`auth/handlers`: session lookup, account, CSRF and handler on SQLite) | 151 µs/op; p95 ≈ 1.0 ms (Windows timer granularity) | auth + CSRF < 20 ms p95 |
| `BenchmarkParse` (`auth/token`: format check and hash) | 0.24 µs/op, 1 alloc | – |
| `BenchmarkLimiter` (`httpx`: token bucket, 1,024 keys) | 51 ns/op, 0 allocs | – |
