# Inputs of the offline image build, dot-sourced by tasks.ps1 (same behaviour as inputs.sh). Prepare-DockerInputs
# prepares under .cache/docker and returns @{ Vendor; PnpmExe; Store; PnpmVersion }:
#   pnpm/pnpm-exe.linux-x64-musl-<version>.tgz   pnpm executable, checked against pnpm-lock.yaml's integrity
#   vendor/                                      Go modules (tooling/vendor.ps1: checked against go.sum)
#   Store                                        pnpm content store: the host's, or .cache/docker/pnpm-store/v11
# Each input comes from the host tool when it is there in the right version (npm; Go of the golang base image;
# pnpm of package.json's packageManager). Otherwise it is prepared in a throwaway container of the Dockerfile
# template's own pinned base image (node, golang), which needs network for that step only: npm pack from
# registry.npmjs.org, go mod download from proxy.golang.org against go.sum, pnpm fetch --frozen-lockfile. The
# image build itself stays offline. -ContainerInputs (or KIT_CONTAINER_INPUTS=yes) uses containers even when the
# host has the tools. On Linux the containers run as the invoking user.
# Needs from tasks.ps1: $Root $KitDir $Cfg (Dockerfile, MainPackage, Slug) $Docker $ContainerInputs Run Fail.

# Get-BaseImage returns the pinned reference of the template's FROM <name>:... line.
function Get-BaseImage([string]$Name) {
  foreach ($line in Get-Content (Join-Path $KitDir "docker/$($Cfg.Dockerfile)")) {
    if ($line -match "^FROM\s+($Name`:\S+)") { return $Matches[1] }
  }
  return $null
}

# Test-HostTool: the command is on PATH as a program of this machine (and containers are not forced).
function Test-HostTool([string]$Name) {
  if ($ContainerInputs) { return $false }
  return [bool](Get-Command $Name -CommandType Application -ErrorAction SilentlyContinue)
}

# Invoke-Container runs a throwaway container; on Linux as the invoking user.
function Invoke-Container {
  $user = @()
  if ($IsLinux) { $user = @('-u', "$(& id -u):$(& id -g)") }
  Run $Docker run --rm @user -e HOME=/tmp -e npm_config_update_notifier=false @args
}

# Invoke-HostVendor vendors with Go of this machine (tooling/vendor.ps1).
function Invoke-HostVendor([string]$Out) {
  & (Join-Path $KitDir 'tooling/vendor.ps1') -Root $Root -Out $Out -Packages $Cfg.MainPackage -Tags 'embedweb,webmcpkit_production'
  if ($LASTEXITCODE -ne 0) { Fail "vendoring the Go modules into $Out failed (exit $LASTEXITCODE)" $LASTEXITCODE }
}

function Get-HostVersion([string]$Name, [string[]]$VersionArgs) {
  if (-not (Test-HostTool $Name)) { return '' }
  $v = & $Name @VersionArgs 2>$null
  return "$v".Trim()
}

function Prepare-DockerInputs {
  $cache = Join-Path $Root '.cache/docker'
  $pnpmDir = Join-Path $cache 'pnpm'
  New-Item -ItemType Directory -Force $pnpmDir | Out-Null
  $pm = (Get-Content (Join-Path $Root 'package.json') -Raw | ConvertFrom-Json).packageManager
  if ($pm -notmatch '^pnpm@(\d+\.\d+\.\d+)$') { Fail "package.json needs `"packageManager`": `"pnpm@<version>`" (found '$pm')" }
  $ver = $Matches[1]
  $nodeImage = Get-BaseImage 'node'
  $goImage = Get-BaseImage 'golang'
  if (-not $nodeImage -or -not $goImage) { Fail "docker/$($Cfg.Dockerfile) names no node or golang base image" }
  $nodeName = $nodeImage.Split('@')[0]
  $goName = $goImage.Split('@')[0]
  $goVersion = ($goName -replace '^golang:', '') -replace '-.*$', ''

  # 1. pnpm executable
  $pkg = "@pnpm/exe.linux-x64-musl@$ver"
  $want = $null
  $lock = Get-Content (Join-Path $Root 'pnpm-lock.yaml')
  for ($i = 0; $i -lt $lock.Count - 1; $i++) {
    if ($lock[$i].Trim() -eq "'$pkg':" -and $lock[$i + 1] -match 'integrity: (sha512-[A-Za-z0-9+/=]+)') { $want = $Matches[1]; break }
  }
  if (-not $want) { Fail "pnpm-lock.yaml records no integrity for $pkg; run pnpm install on a development machine first" }
  $tgzName = "pnpm-exe.linux-x64-musl-$ver.tgz"
  $tgz = Join-Path $pnpmDir $tgzName
  if (Test-Path $tgz) {
    Write-Host "tasks: pnpm executable: present ($tgz)"
  } elseif (Test-HostTool 'npm') {
    Write-Host "tasks: pnpm executable: host npm $(Get-HostVersion 'npm' @('--version')) fetches $pkg from registry.npmjs.org"
    Run npm pack $pkg --pack-destination $pnpmDir --registry https://registry.npmjs.org/
  } else {
    Write-Host "tasks: pnpm executable: container $nodeName fetches $pkg from registry.npmjs.org"
    Invoke-Container -v "${pnpmDir}:/out" -w /out $nodeImage npm pack $pkg --registry https://registry.npmjs.org/
  }
  $sha = New-Object System.Security.Cryptography.SHA512Managed
  $got = 'sha512-' + [Convert]::ToBase64String($sha.ComputeHash([IO.File]::ReadAllBytes($tgz)))
  if ($got -ne $want) {
    Remove-Item $tgz
    Fail "$tgz does not match the integrity in pnpm-lock.yaml ($got, want $want); the file was removed"
  }

  # 2. Go modules: go mod vendor, plus cgo modules whose C sources sit outside Go package directories, copied
  # whole from the verified module cache (tooling/vendor.ps1, or vendor.sh in the container).
  $vendor = Join-Path $cache 'vendor'
  $hostGo = Get-HostVersion 'go' @('env', 'GOVERSION')
  if ($hostGo -eq "go$goVersion") {
    Write-Host "tasks: Go modules: host go$goVersion vendors from the module cache (offline)"
    Invoke-HostVendor $vendor
  } else {
    $why = if ($hostGo) { "host go is $hostGo, the image builds with go$goVersion" } elseif ($ContainerInputs) { 'forced by -ContainerInputs' } else { 'no go on this machine' }
    Write-Host "tasks: Go modules: container $goName downloads the modules in go.sum, then vendors them ($why)"
    $volume = "$($Cfg.Slug)-gomod"
    # The named volume keeps the module cache between runs; it starts out owned by root.
    if ($IsLinux) { Run $Docker run --rm -v "${volume}:/gomod" $goImage chown "$(& id -u):$(& id -g)" /gomod }
    # go mod vendor replaces its output directory, so the parent is mounted. The app is read-only.
    Invoke-Container -v "${Root}:/src:ro" -v "${KitDir}:/kit:ro" -v "${cache}:/cache" -v "${volume}:/gomod" -w /src `
      -e GOMODCACHE=/gomod -e GOCACHE=/tmp/gocache -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod $goImage sh -c `
      'go mod download && GOPROXY=off sh /kit/tooling/vendor.sh /cache/vendor embedweb,webmcpkit_production "$1"' vendor $Cfg.MainPackage
  }

  # 3. pnpm store with the website's packages (including the linux-musl bindings, see supportedArchitectures).
  $hostPnpm = Get-HostVersion 'pnpm' @('--version')
  $store = ''
  if ($hostPnpm -eq $ver) { $store = "$(& pnpm store path 2>$null)".Trim() }
  if ($store -and (Test-Path $store)) {
    Write-Host "tasks: website packages: host pnpm $ver, store $store"
  } else {
    $why = if ($hostPnpm -eq $ver) { 'the host pnpm store does not exist' } elseif ($hostPnpm) { "host pnpm is $hostPnpm, package.json pins $ver" } elseif ($ContainerInputs) { 'forced by -ContainerInputs' } else { 'no pnpm on this machine' }
    $storeRoot = Join-Path $cache 'pnpm-store'
    Write-Host "tasks: website packages: container $nodeName fetches pnpm-lock.yaml into $storeRoot ($why)"
    New-Item -ItemType Directory -Force $storeRoot | Out-Null
    $script = 'set -e; mkdir -p /tmp/pnpm /tmp/work; tar -xzf "/pnpmexe/$1" -C /tmp/pnpm --strip-components=1; cd /tmp/work; ' +
      'cp /src/package.json /src/pnpm-lock.yaml /src/pnpm-workspace.yaml .; if [ -f /src/.npmrc ]; then cp /src/.npmrc .; fi; ' +
      '/tmp/pnpm/pnpm fetch --frozen-lockfile --store-dir /store; rm -rf /store/v11/projects'
    Invoke-Container -v "${Root}:/src:ro" -v "${pnpmDir}:/pnpmexe:ro" -v "${storeRoot}:/store" -e CI=true $nodeImage sh -c $script fetch $tgzName
    # (rm -rf projects: links to the projects that used the store; this one is gone with the container, and
    # BuildKit refuses dangling links in a build context.)
    $store = Join-Path $storeRoot 'v11'
    if (-not (Test-Path $store)) { Fail "pnpm fetch did not create $store; the Dockerfile templates expect store version v11" }
  }
  return @{ Vendor = $vendor; PnpmExe = $pnpmDir; Store = $store; PnpmVersion = $ver }
}
