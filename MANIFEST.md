# Dependency manifest

Every third-party artefact webmcp-kit is built from: exact version, hash, official source, vetting date and reason.
Lockfiles (`go.sum`, `web/pnpm-lock.yaml`) are the machine-readable source and must match this file. Rows vetted
on 2026-12-07 were vetted for Slipway and are carried over unchanged; rows dated 2026-12-13 (the formatter and the
images of the ops templates) were vetted and approved by the owner for the kit. Re-vet before changing a pin. The
AI agent fetches nothing that is not listed here, and only from the source named.

## 1. Toolchains (installed by the owner)

| Tool | Version | Source | Vetted |
|---|---|---|---|
| Go | 1.27.4, `GOTOOLCHAIN=local` | https://go.dev/dl/ | 2026-12-07 |
| Node.js | 26.14.0 (build time only) | https://nodejs.org/dist/v26.14.0/ | 2026-12-07 |
| pnpm | 12.26.0 | https://www.npmjs.com/package/pnpm/v/12.26.0 | 2026-12-07 |
| golangci-lint | 2.15.0 | https://github.com/golangci/golangci-lint/releases/tag/v2.15.0 | 2026-12-07 |

## 2. Go modules (direct)

Source for all: the Go module proxy and checksum database (https://proxy.golang.org, https://sum.golang.org).

| Module | Version | go.sum hash | Reason | Vetted |
|---|---|---|---|---|
| github.com/coreos/go-oidc/v3 | v3.21.0 | `h1:wZo4Q9Pum8dYEj0eMUPrqR+kvuGkeUplbLpNCkBqoWM=` | OIDC discovery and ID-token verification; not in the standard library | 2026-12-07 |
| golang.org/x/oauth2 | v0.38.0 | `h1:uW7XQbcu1eoiQS7uMJvLOjPMl04bTbmY1VeRPxvbspI=` | OAuth code exchange and PKCE helpers (Go project) | 2026-12-07 |
| github.com/go-jose/go-jose/v4 | v4.1.9 | `h1:pKfeQkig1NmgK4hJrZYXLEYURXfoJB61Larw0uIW4gY=` | JOSE for go-oidc; pinned above go-oidc's minimum for CVE fixes | 2026-12-07 |
| github.com/modelcontextprotocol/go-sdk | v1.9.0 | `h1:XVjBrIMg82x7ff2bqwSPgRThLp4TC1lGTX74Ofaie1g=` | official MCP SDK (Streamable HTTP) | 2026-12-07 |
| github.com/google/jsonschema-go | v0.4.3 | `h1:/DBOLZTfDow7pe2GmaJNhltueGTtDKICi8V8p+DQPd0=` | MCP tool schemas (used by the SDK) | 2026-12-07 |
| modernc.org/sqlite | v1.64.0 | `h1:xCoLcRc2g33gLkmaRrcsJLitr4TRMQGGb3H4HYs3mbM=` | pure-Go SQLite (no cgo) for `sqlitex` | 2026-12-07 |
| github.com/google/uuid | v1.6.0 | `h1:NIvaJDMOsjHA8n1jAhLSgzrAzy1Hgr+hNrb57e+94F0=` | request and event ids | 2026-12-07 |

Indirect modules are those listed in `go.sum`; they arrive only through the rows above.

## 3. npm packages (build and test time only, `web/`)

Source for all: https://registry.npmjs.org. Exact versions, frozen lockfile, 7-day minimum release age.

| Package | Version | Integrity | Reason | Vetted |
|---|---|---|---|---|
| svelte | 5.59.2 | `sha512-XsSgJYzoRJ1GfD5IOJorwRy77eIEv8I1p+3wDQGkDIEbVd8BFXCy4PTQ8diPtuazRRHq6IWidBg2m3rDrqNtcA==` | component compiler (no runtime framework shipped) | 2026-12-07 |
| vite | 8.4.0 | `sha512-X2nUJg+9cutlz3hzqyO6p+WTwk9H257DjwAEf9EQYUFrQbDItmetadi9gYmb+l7VDy4r3VXLUnmLTwuPmzejDw==` | bundler | 2026-12-07 |
| @sveltejs/vite-plugin-svelte | 7.3.2 | `sha512-86J4nBLeTqYYIx/paBIRqYJMFYlpTS2sepUdQ6tUyU1jxqRV72ejOrIV2wsqlOsKlkM+h0G1SgwoHI30N+n9CA==` | Svelte in Vite | 2026-12-07 |
| typescript | 6.0.3 | `sha512-y2TvuxSZPDyQakkFRPZHKFm+KKVqIisdg9/CZwm9ftvKXLP8NRWj38/ODjNbr43SsoXqNuAisEf1GdCxqWcdBw==` | type checking | 2026-12-07 |
| svelte-check | 4.7.8 | `sha512-laZ49GFHZ3b0z2PWinJWL0syehc/PTR8aHaUaTiBkWJ+4Y38nhxjmXsSz7CbGa3VdKopViVbrBH3bGNqIAI0bQ==` | Svelte type and a11y checks | 2026-12-07 |
| vitest | 5.1.2 | `sha512-VIa2wXV208WraXUbzH+dQUrGcFpPuaiRA8HlhXS8R6/sy9cynw6OMqGj8fmAlH1hot7huTCtWUE14+FdXU3eLw==` | tests | 2026-12-07 |
| jsdom | 31.0.1 | `sha512-CbhJL8ZQg3eKswxSZth4QO9tW0jPIhmR0vtSXQSbKSfWbwIT6hoRc17wdHIVTQ43KI0mdV5iTJr3281IDgVZ5g==` | DOM for tests | 2026-12-07 |
| @testing-library/svelte | 5.2.6 | `sha512-1Y8cEg/BtV4J6g9irkY0ksz+ueDFYLiikjTLiqvQPkOUeDzR4gg2zECBf8yrOrCy3e2TAOYMcaysFa0bQMyk1w==` | component tests | 2026-12-07 |
| prettier | 3.10.2 | `sha512-VQGIFOC0JNYLvfT57+Tre9wvgpc1Njx0JcnTDwRD6IFQGPTfPMghvi2A7gSwa/I0emKTK4KpBIN4mWYHyCDNDQ==` | web formatter for `fmt` (Svelte, TypeScript, CSS); no standard-library alternative; MIT; GHSA-4cm8-f57v-mqm6 and GHSA-9hxv-gfx2-vh6m do not affect 3.10.2; owner-approved | 2026-12-13 |
| prettier-plugin-svelte | 4.2.0 | `sha512-VgUFSR6+7/KLloVSIgKMwY/9OFxaixY/xsOBUCP95ZKaxSa6JBtLKzq6L1L/Tw6Jc1C7K+op7D1Yu5qD+YdPHA==` | Svelte 5 support for Prettier; maintained by the Svelte core team; MIT; no advisories; owner-approved | 2026-12-13 |

## 4. Bundled data

| Artefact | Version | Source | Licence | Vetted |
|---|---|---|---|---|
| Lucide icon drawing data (subset, sanitised) | 1.89.0 | https://github.com/lucide-icons/lucide/releases/tag/1.89.0 | ISC (+ MIT for Feather-derived icons) | 2026-12-10 |

`pin` and `pin-off` were added on 2026-12-14 from the same tag (`icons/pin.svg` sha256
`55e8e5e04bcb671179fc1dd589abf09cf6a1e71301ff14eb739419cfab6011e7`, `icons/pin-off.svg` sha256
`149a4fb01201562c05dd7eb53573090cd3a0ba5b111686c45e2df8c6cd04a3be`); only their `path` data is kept.

## 5. Container images (used by `docker/` templates, by digest)

| Image | Digest | Vetted |
|---|---|---|
| `golang:1.27.4-trixie` | `sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28` | 2026-12-07 |
| `node:26.14.0-alpine3.25` | `sha256:454d0b047f8c94058fee4e5c4c05c6ff84eb61989321c334cbb6f343f295a9eb` | 2026-12-07 |
| `gcr.io/distroless/static-debian13:nonroot` | `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5` | 2026-12-07 |
| `gcr.io/distroless/cc-debian13:nonroot` (cgo variant; glibc, libstdc++, libgcc_s, no OpenSSL; Apache-2.0; keyless cosign-signed) | `sha256:147226966a55b5d45e282d5c504872f2b0abcc2ef2a3a7eba44f8e175f872bdd` (multi-arch index) | 2026-12-13 |
| `caddy:2.11.9-alpine` (Caddy 2.11.9; every published Caddy advisory fixed at or before it; Apache-2.0) | `sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0` (multi-arch index) | 2026-12-13 |

Sources: Docker Hub official images (`golang`, `node`, `caddy`) and `gcr.io/distroless` (Google). Every template
names its images by digest; a tag alone is never pulled.
