# Configuration

Environment variables only, plus secret files. `<APP>` is the app's prefix (e.g. `MYAPP`); the kit reads
the names below through `config.LoadKit`, the app adds its own through the same `config.Loader`. No configuration
file is read. The setup script writes `.env` and `secrets/`.

## 1. Kit settings

| Variable | Required | Default | Rule and message on error |
|---|---|---|---|
| `<APP>_PUBLIC_URL` | yes | – | absolute origin (no path, query or fragment); `https` unless the host is loopback; "set <APP>_PUBLIC_URL to the address people open, e.g. https://app.example.com" |
| `<APP>_LISTEN_ADDR` | no | `0.0.0.0:8080` (apps may set their own default with `Loader.SetDefault`) | `host:port` |
| `<APP>_DATA_DIR` | no | `/data` | exists or creatable, writable |
| `<APP>_OIDC_ISSUER` | no | `https://accounts.google.com` | https URL (http only for a loopback development issuer) |
| `<APP>_OIDC_CLIENT_ID` | yes | – | non-empty; message names the redirect URI to register: `<PUBLIC_URL>/auth/callback` |
| `<APP>_OIDC_CLIENT_SECRET` / `_FILE` | yes | – | non-empty |
| `<APP>_OIDC_SWITCH_PROMPT` | no | `select_account` | `select_account` or `login`: the prompt that shows the provider's account chooser after a sign-out or on "Use another account" (`login` for providers without `select_account`) |
| `<APP>_ADMIN_EMAILS` | yes | – | comma list, ≥ 1 full email, lower-cased; bootstrap only, never demotes |
| `<APP>_SECRET_KEY_FILE` | no | `<DATA_DIR>/secret.key` (created 0600, 32 random bytes, on first start) | file of exactly 32 bytes or 64 hex characters; key of `secretbox` and source of the CSRF key |
| `<APP>_ADMIN_TOKEN` / `_FILE` | no | unset (break-glass off) | ≥ 32 characters |
| `<APP>_ADMIN_TOKEN_DISABLED` | no | `false` | boolean; `true` ignores the token |
| `<APP>_SESSION_IDLE` | no | `8h` | duration ≥ 1m |
| `<APP>_SESSION_MAX` | no | `7d` | duration ≥ idle, ≤ 90d; also the cookie `Max-Age` |
| `<APP>_TRUSTED_PROXIES` | hosted: yes | – (none) | addresses or CIDRs; `*` and `0.0.0.0/0` refused |
| `<APP>_RATE_LIMIT` | no | `20` | requests per second per client, 1–10000 |
| `<APP>_RATE_LIMIT_BURST` | no | `40` | ≥ rate |
| `<APP>_RATE_LIMIT_STRICT` | no | `10` | requests per minute per address on sign-in, OAuth, device and failed bearer |
| `<APP>_AUDIT_RETENTION_DAYS` | no | `365` | 1–3650 |
| `<APP>_LOG_LEVEL` | no | `info` | `debug info warn error` |
| `<APP>_LOG_EMAILS` | no | `true` | `false` masks emails in logs (audit keeps them) |
| `GOMEMLIMIT` | no | set by the Dockerfile template (app value) | Go runtime |

Durations: Go syntax (`90m`, `8h`) plus whole days (`7d`).

## 2. Rules

- **Secrets**: for every secret `X`, `X_FILE` names a file whose content (trimmed of one trailing newline) is the
  value; if both are set the file wins and a warning (not an error) names the inline variable. An empty or
  unreadable file is an error naming the variable and the path.
- **No TLS settings**: there is no `<APP>_TLS_*` setting; such a name is an unknown setting. TLS is configured in the
  Caddy fragment of the kit's ops templates.
- **Hosted mode** = `PUBLIC_URL` host is not loopback. Hosted requires `https`, at least one trusted proxy, and a
  listen address that is not published without the proxy (documented; checked only as "TRUSTED_PROXIES set").
  Loopback mode allows `http`, plain cookie names and no proxies.
- **Unknown names**: any environment variable starting with `<APP>_` that neither the kit nor the app declared is an
  error naming it. Apps may register hints for old names (`Renamed`), shown in the message ("<old> is no longer read;
  use <new>" or the app's text). No special cases are built into the kit.
- **All errors at once**: the loader collects every problem; start fails with one line per problem and exit code 1.
- **Never logged**: secret values; `check-config` prints `(set)` for them.

## 3. `check-config` command

Each app exposes `<binary> check-config` built on `config.RunCheck`: loads exactly as `serve` does, runs app
checks (e.g. `sqlitex.Check` read-only: empty, current, older, foreign, newer), prints the effective non-secret
settings and `ok`, or every problem one per line; exit 0 or 1; opens no listener and writes nothing (the secret key
file is not created by `check-config`; a missing default key file is reported as "will be created on first start").
