<#
.SYNOPSIS
Task runner shared by every app on webmcp-kit: tasks.ps1 [-Root <app>] <target> [args].

.DESCRIPTION
Apps call it through a thin scripts/dev.ps1 and describe themselves in tasks.config.psd1 at the app root
(Name, Slug, EnvPrefix, Binary, MainPackage, WebDir, Port, ComposeFile, Dockerfile, MemLimit, GoMemLimit,
ExtraCopy, ExtraRuntimeCopy, ExtraTargets). Every target runs offline: GOTOOLCHAIN=local, GOPROXY=off,
GOFLAGS=-mod=mod (-mod=vendor when the app has vendor/), pnpm without network. tasks.sh does the same in
POSIX shell. Unknown targets list the available ones and exit 2.
#>
# Continue: native tools report through exit codes; with Stop, PowerShell 5.1 turns their stderr into errors.
$ErrorActionPreference = 'Continue'
$KitDir = Split-Path -Parent $PSScriptRoot

$Root = (Get-Location).Path
$Target = $null
$Rest = @()
for ($i = 0; $i -lt $args.Count; $i++) {
  if ($args[$i] -eq '-Root' -and $i + 1 -lt $args.Count) { $Root = $args[++$i]; continue }
  if (-not $Target) { $Target = "$($args[$i])"; continue }
  $Rest += $args[$i]
}
$Root = (Resolve-Path $Root).Path

$KitTargets = [ordered]@{
  'all'         = 'check-kit, fmt -Check, lint, test, web-check, web-test, designcheck'
  'build'       = 'web, then the Go binary into bin/'
  'test'        = 'go test ./... (with -race where cgo and a C compiler are present)'
  'bench'       = 'benchmarks, results in bin/bench.txt'
  'lint'        = 'golangci-lint with the shared .golangci.yml'
  'fmt'         = 'gofmt -s and the pinned Prettier; fmt -Check only reports'
  'web'         = 'build the web package'
  'web-check'   = 'svelte-check with the shared options'
  'web-test'    = 'vitest run'
  'serve'       = 'build, then run the binary with .env against devidp (own terminal tab)'
  'devidp'      = 'run the development identity provider (own terminal tab)'
  'docker'      = 'check-kit, then build the image from pinned bases (-Devidp: also the devidp image)'
  'docker-up'   = 'docker compose up -d with the generated compose file (own terminal tab for logs)'
  'demo'        = 'app-defined demo data (ExtraTargets.demo); default: no demo'
  'designcheck' = 'the design check with design.config.json'
  'check-kit'   = 'gate check: kit submodule clean, on the tag the manifest names, shared config unchanged'
}

function Fail([string]$Message, [int]$Code = 1) {
  Write-Host "tasks: $Message" -ForegroundColor Red
  exit $Code
}

$cfgPath = Join-Path $Root 'tasks.config.psd1'
if (-not (Test-Path $cfgPath)) { Fail "no tasks.config.psd1 in $Root (copy it from webmcp-kit/starter)" 2 }
$Cfg = Import-PowerShellDataFile $cfgPath
$Extra = if ($Cfg.ExtraTargets) { $Cfg.ExtraTargets } else { @{} }
foreach ($name in $Extra.Keys) {
  if ($KitTargets.Contains($name) -and $name -ne 'demo') {
    Fail "app target '$name' in tasks.config.psd1 would replace the kit target of that name; rename it" 2
  }
}

function Show-Targets {
  Write-Host 'usage: scripts/dev.ps1 <target> [args]'
  Write-Host 'targets:'
  foreach ($k in $KitTargets.Keys) { Write-Host ('  {0,-12} {1}' -f $k, $KitTargets[$k]) }
  foreach ($k in ($Extra.Keys | Sort-Object)) { if ($k -ne 'demo') { Write-Host ('  {0,-12} {1}' -f $k, "app target ($($Extra[$k]))") } }
}
if (-not $Target -or -not ($KitTargets.Contains($Target) -or $Extra.ContainsKey($Target))) {
  if ($Target) { Write-Host "tasks: unknown target '$Target'" }
  Show-Targets
  exit 2
}

# Offline build environment for every target.
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'off'
$env:GOFLAGS = if (Test-Path (Join-Path $Root 'vendor')) { '-mod=vendor' } else { '-mod=mod' }
Set-Location $Root

$Web = Join-Path $Root $Cfg.WebDir
$Exe = if ($env:OS -eq 'Windows_NT') { '.exe' } else { '' }
$Docker = if ($env:KIT_DOCKER) { $env:KIT_DOCKER } else { 'docker' }

# Run invokes a native command and stops the runner with its exit code when it fails.
function Run {
  # No param block: arguments such as -s or --target reach the command unchanged.
  $exe = $args[0]
  $rest = if ($args.Count -gt 1) { $args[1..($args.Count - 1)] } else { @() }
  & $exe @rest
  if ($LASTEXITCODE -ne 0) { Fail "$exe $($rest -join ' ') failed (exit $LASTEXITCODE)" $LASTEXITCODE }
}

function Note-OwnTab([string]$What) {
  Write-Host "tasks: $What runs until stopped; start it in its own terminal tab (Ctrl-C stops it)." -ForegroundColor Yellow
}

function Get-PinnedVersion([string]$Package) {
  $pkg = Get-Content (Join-Path $KitDir 'web/package.json') -Raw | ConvertFrom-Json
  return $pkg.devDependencies.$Package
}

# Prettier as pinned by the kit, with prettier-plugin-svelte, run from the web package.
function Invoke-Prettier([switch]$CheckOnly) {
  foreach ($p in 'prettier', 'prettier-plugin-svelte') {
    $want = Get-PinnedVersion $p
    $file = Join-Path $Web "node_modules/$p/package.json"
    $have = if (Test-Path $file) { (Get-Content $file -Raw | ConvertFrom-Json).version } else { $null }
    if ($have -ne $want) {
      Fail "$p $want (pinned by the kit) is required in $($Cfg.WebDir)/node_modules, found $(if ($have) { $have } else { 'none' }); add it as an exact devDependency and run pnpm install --frozen-lockfile"
    }
  }
  $mode = if ($CheckOnly) { '--check' } else { '--write' }
  Push-Location $Web
  try {
    & node 'node_modules/prettier/bin/prettier.cjs' $mode --config (Join-Path $KitDir 'tooling/.prettierrc.json') `
      --plugin prettier-plugin-svelte --no-error-on-unmatched-pattern --log-level warn `
      'src/**/*.{svelte,ts,js,css,json,html}' 'tests/**/*.{svelte,ts,js}' '*.{ts,js,html}' | Out-Host
    $code = $LASTEXITCODE
  } finally { Pop-Location }
  return $code
}

function Get-GoFiles {
  $dirs = go list -f '{{.Dir}}' ./... 2>$null
  foreach ($d in $dirs) { Get-ChildItem -Path $d -Filter '*.go' -File | ForEach-Object { $_.FullName } }
}

function Invoke-Fmt([switch]$CheckOnly) {
  $files = @(Get-GoFiles)
  $bad = @()
  if ($files.Count -gt 0) {
    if ($CheckOnly) { $bad = @(gofmt -s -l @files) } else { Run gofmt -s -w @files }
  }
  $webCode = 0
  if (Test-Path (Join-Path $Web 'package.json')) { $webCode = Invoke-Prettier -CheckOnly:$CheckOnly }
  if ($bad.Count -gt 0) { Write-Host "gofmt: not formatted:`n  $($bad -join "`n  ")" }
  if ($bad.Count -gt 0 -or $webCode -ne 0) { Fail 'formatting differs; run: scripts/dev.ps1 fmt' }
}

function Invoke-Test {
  $race = @()
  if ((go env CGO_ENABLED) -eq '1' -and (Get-Command (go env CC) -ErrorAction SilentlyContinue)) { $race = @('-race') }
  Run go test @race ./...
}

function Invoke-SvelteCheck {
  $o = Get-Content (Join-Path $KitDir 'tooling/svelte-check.config.json') -Raw | ConvertFrom-Json
  $a = @('--tsconfig', $o.tsconfig, '--threshold', $o.threshold)
  if ($o.failOnWarnings) { $a += '--fail-on-warnings' }
  Run pnpm --dir $Web exec svelte-check @a
}

function Invoke-Build {
  Run pnpm --dir $Web run build
  New-Item -ItemType Directory -Force (Join-Path $Root 'bin') | Out-Null
  Run go build -trimpath -tags 'embedweb,webmcpkit_production' -o "bin/$($Cfg.Binary)$Exe" $Cfg.MainPackage
}

# Read-DotEnv loads the app's own settings (<PREFIX>*) from .env into this process.
function Read-DotEnv {
  $file = Join-Path $Root '.env'
  if (-not (Test-Path $file)) { return }
  foreach ($l in Get-Content $file) {
    if ($l -match "^($([regex]::Escape($Cfg.EnvPrefix))[A-Z0-9_]+)=(.*)$") { [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2]) }
  }
}

function Get-Integrity([string]$Package) {
  $lock = Get-Content (Join-Path $Root 'pnpm-lock.yaml')
  for ($i = 0; $i -lt $lock.Count - 1; $i++) {
    if ($lock[$i].Trim() -eq "'$Package':" -and $lock[$i + 1] -match 'integrity: (sha512-[A-Za-z0-9+/=]+)') { return $Matches[1] }
  }
  return $null
}

# Prepare-DockerInputs builds the three offline inputs of the Dockerfile templates under .cache/docker.
function Prepare-DockerInputs {
  $cache = Join-Path $Root '.cache/docker'
  $pnpmDir = Join-Path $cache 'pnpm'
  New-Item -ItemType Directory -Force $pnpmDir | Out-Null
  $pm = (Get-Content (Join-Path $Root 'package.json') -Raw | ConvertFrom-Json).packageManager
  if ($pm -notmatch '^pnpm@(\d+\.\d+\.\d+)$') { Fail "package.json needs \"packageManager\": \"pnpm@<version>\" (found '$pm')" }
  $ver = $Matches[1]
  $pkg = "@pnpm/exe.linux-x64-musl@$ver"
  $want = Get-Integrity $pkg
  if (-not $want) { Fail "pnpm-lock.yaml records no integrity for $pkg; run pnpm install on the host first" }
  $tgz = Join-Path $pnpmDir "pnpm-exe.linux-x64-musl-$ver.tgz"
  if (-not (Test-Path $tgz)) {
    Write-Host "tasks: fetching $pkg from registry.npmjs.org (checked against pnpm-lock.yaml)"
    Run npm pack $pkg --pack-destination $pnpmDir --registry https://registry.npmjs.org/
  }
  $sha = New-Object System.Security.Cryptography.SHA512Managed
  $got = 'sha512-' + [Convert]::ToBase64String($sha.ComputeHash([IO.File]::ReadAllBytes($tgz)))
  if ($got -ne $want) {
    Remove-Item $tgz
    Fail "$tgz does not match the integrity in pnpm-lock.yaml ($got, want $want); the file was removed"
  }
  $vendor = Join-Path $cache 'vendor'
  # go mod vendor, plus cgo modules whose C sources sit outside Go package directories, copied whole from the
  # verified module cache (tooling/vendor.ps1).
  & (Join-Path $KitDir 'tooling/vendor.ps1') -Root $Root -Out $vendor -Packages $Cfg.MainPackage -Tags 'embedweb,webmcpkit_production'
  if ($LASTEXITCODE -ne 0) { Fail "vendoring the Go modules into $vendor failed (exit $LASTEXITCODE)" $LASTEXITCODE }
  $store = "$(pnpm store path)".Trim()
  if (-not (Test-Path $store)) { Fail "pnpm store $store not found; run pnpm install --frozen-lockfile first" }
  return @{ Vendor = $vendor; PnpmExe = $pnpmDir; Store = $store; PnpmVersion = $ver }
}

function Invoke-Docker {
  & (Join-Path $KitDir 'tooling/check-kit.ps1') -Root $Root
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  $in = Prepare-DockerInputs
  $dockerfile = Join-Path $Root '.cache/docker/Dockerfile'
  & (Join-Path $KitDir 'tooling/render.ps1') -Template (Join-Path $KitDir "docker/$($Cfg.Dockerfile)") -Values $cfgPath -Out $dockerfile
  $common = @('buildx', 'build', '--platform', 'linux/amd64', '--load', '-f', $dockerfile,
    '--build-context', "vendor=$($in.Vendor)", '--build-context', "pnpmexe=$($in.PnpmExe)",
    '--build-context', "pnpmstore=$($in.Store)", '--build-arg', "PNPM_VERSION=$($in.PnpmVersion)")
  Run $Docker @common -t "$($Cfg.Slug):local" .
  if ($Rest -contains '-Devidp') { Run $Docker @common --target devidp -t "$($Cfg.Slug)-devidp:local" . }
}

switch ($Target) {
  'all' {
    & (Join-Path $KitDir 'tooling/check-kit.ps1') -Root $Root
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Invoke-Fmt -CheckOnly
    Run golangci-lint run ./...
    Invoke-Test
    Invoke-SvelteCheck
    Run pnpm --dir $Web exec vitest run --passWithNoTests
    Run go run github.com/Nyv3n/webmcp-kit/cmd/designcheck -config design.config.json
  }
  'build' { Invoke-Build }
  'test' { Invoke-Test }
  'bench' {
    New-Item -ItemType Directory -Force (Join-Path $Root 'bin') | Out-Null
    go test '-run=^$' -bench=. -benchmem ./... | Tee-Object -FilePath (Join-Path $Root 'bin/bench.txt')
    if ($LASTEXITCODE -ne 0) { Fail 'benchmarks failed' }
  }
  'lint' { Run golangci-lint run ./... }
  'fmt' { Invoke-Fmt -CheckOnly:($Rest -contains '-Check') }
  'web' { Run pnpm --dir $Web run build }
  'web-check' { Invoke-SvelteCheck }
  'web-test' { Run pnpm --dir $Web exec vitest run --passWithNoTests }
  'serve' {
    Note-OwnTab 'serve'
    Invoke-Build
    Read-DotEnv
    $p = $Cfg.EnvPrefix
    foreach ($pair in @(@("${p}LISTEN_ADDR", "127.0.0.1:$($Cfg.Port)"), @("${p}DATA_DIR", (Join-Path $Root '.data')),
        @("${p}OIDC_CLIENT_SECRET_FILE", (Join-Path $Root 'secrets/oidc_client_secret')),
        @("${p}ADMIN_TOKEN_FILE", (Join-Path $Root 'secrets/admin_token')))) {
      if (-not [Environment]::GetEnvironmentVariable($pair[0]) -and ($pair[0] -notlike '*_FILE' -or (Test-Path $pair[1]))) {
        [Environment]::SetEnvironmentVariable($pair[0], $pair[1])
      }
    }
    Run (Join-Path $Root "bin/$($Cfg.Binary)$Exe") serve
  }
  'devidp' {
    Note-OwnTab 'devidp'
    $prefix = $Cfg.EnvPrefix.TrimEnd('_')
    Run go run github.com/Nyv3n/webmcp-kit/cmd/devidp -prefix $prefix -client "$($Cfg.Slug):dev-secret:http://127.0.0.1:$($Cfg.Port)/auth/callback" @Rest
  }
  'docker' { Invoke-Docker }
  'docker-up' {
    Run $Docker compose -f $Cfg.ComposeFile --env-file .env up -d
    Write-Host "tasks: logs: docker compose -f $($Cfg.ComposeFile) logs -f (in its own terminal tab)"
  }
  'demo' {
    if ($Extra.ContainsKey('demo')) { & (Join-Path $Root $Extra['demo']) @Rest; exit $LASTEXITCODE }
    Write-Host 'no demo'
  }
  'designcheck' { Run go run github.com/Nyv3n/webmcp-kit/cmd/designcheck -config design.config.json }
  'check-kit' {
    & (Join-Path $KitDir 'tooling/check-kit.ps1') -Root $Root
    exit $LASTEXITCODE
  }
  default {
    & (Join-Path $Root $Extra[$Target]) @Rest
    exit $LASTEXITCODE
  }
}
exit 0
