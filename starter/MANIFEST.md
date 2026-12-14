# Dependency manifest

Every third-party artefact App Name is built from: exact version, hash or digest, official source, vetting date
and reason. Lockfiles (`go.sum`, `pnpm-lock.yaml`) are the machine-readable source and must match this file. The
rows of the kit's own `webmcp-kit/MANIFEST.md` (Go modules, npm packages, images) apply here unchanged; this file
lists the kit itself and whatever the app adds. The gate check (`scripts/dev.ps1 check-kit`) compares the kit row
with the submodule.

| Artefact | Tag | Commit | Reason |
|---|---|---|---|
| webmcp-kit | vX.Y.Z | 0000000000000000000000000000000000000000 | shared foundation (git submodule `webmcp-kit/`) |

## App dependencies

None besides the kit's.
