<#
.SYNOPSIS
Vendors the Go modules of an app for the offline image build: vendor.ps1 -Root <app> -Out <dir> [-Packages <pkg>...] [-Tags <tags>].

.DESCRIPTION
Runs `go mod vendor -o <dir>`, then completes cgo modules for the image's platform (linux/amd64): go mod vendor
copies only the directories of Go packages, so a cgo package that includes C sources or headers from directories
without Go files (e.g. tree-sitter grammars: src/parser.c, src/tree_sitter/api.h) cannot build from vendor/. Every
module that provides a cgo package to -Packages (built with -Tags) and has a C, C++, assembly or header file that
vendor/ lacks is copied whole from the module cache into vendor/, after `go mod verify` has checked the module
cache against go.sum. Files are copied writable. Nothing is fetched: GOPROXY stays as the caller set it (off in
the task runner), so every module must already be in the module cache. tasks docker calls it; vendor.sh is the
POSIX shell version.
#>
param(
  [string]$Root = (Get-Location).Path,
  [Parameter(Mandatory = $true)][string]$Out,
  [string[]]$Packages = @('./...'),
  [string]$Tags = ''
)
# Continue: native tools report through exit codes; with Stop, PowerShell 5.1 turns their stderr into errors.
$ErrorActionPreference = 'Continue'

function Fail([string]$Message) {
  Write-Host "vendor: $Message" -ForegroundColor Red
  exit 1
}

# Runs in the caller's session when invoked with &: the location and GOFLAGS are restored on the way out.
$savedFlags = $env:GOFLAGS
Push-Location $Root
try {
  # The module cache is the source of truth here, also when the app has its own vendor/.
  $env:GOFLAGS = '-mod=mod'
  $out = [IO.Path]::GetFullPath($(if ([IO.Path]::IsPathRooted($Out)) { $Out } else { Join-Path $Root $Out }))

  & go mod vendor -o $out
  if ($LASTEXITCODE -ne 0) { Fail "go mod vendor -o $out failed (exit $LASTEXITCODE)" }

  # Modules (other than the app) that provide a cgo package to the image build, as "<path> <dir>".
  $saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
  $env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '1'
  $tagArgs = if ($Tags) { @('-tags', $Tags) } else { @() }
  $listed = & go list -e -deps @tagArgs -f '{{if and .CgoFiles .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Dir}}{{end}}{{end}}' @Packages
  $code = $LASTEXITCODE
  foreach ($k in $saved.Keys) { [Environment]::SetEnvironmentVariable($k, $saved[$k]) }
  if ($code -ne 0) { Fail "go list -deps $($Packages -join ' ') failed (exit $code)" }

  $cExt = '.c', '.cc', '.cpp', '.cxx', '.h', '.hh', '.hpp', '.hxx', '.inc', '.m', '.s', '.sx', '.f', '.for', '.f90', '.syso'
  $whole = [ordered]@{}
  foreach ($line in ($listed | Where-Object { $_ } | Sort-Object -Unique)) {
    $path, $dir = $line -split ' ', 2
    if (-not $dir -or -not (Test-Path -PathType Container $dir)) { Fail "module $path has no directory in the module cache; run go mod download on the host" }
    $dst = Join-Path $out $path
    $missing = Get-ChildItem -Recurse -File $dir | Where-Object { $cExt -contains $_.Extension.ToLowerInvariant() } |
      Where-Object { -not (Test-Path -PathType Leaf (Join-Path $dst $_.FullName.Substring($dir.Length).TrimStart('\', '/'))) } |
      Select-Object -First 1
    if ($missing) { $whole[$path] = $dir }
  }
  if ($whole.Count -eq 0) { exit 0 }

  $verify = & go mod verify 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) {
    Fail "go mod verify failed: the module cache does not match go.sum, nothing was copied.`n$($verify.TrimEnd())`n  Fix: go clean -modcache, then go mod download (checked against go.sum)"
  }
  foreach ($path in $whole.Keys) {
    $dir = $whole[$path]
    $dst = Join-Path $out $path
    foreach ($f in Get-ChildItem -Recurse -File $dir) {
      $target = Join-Path $dst $f.FullName.Substring($dir.Length).TrimStart('\', '/')
      New-Item -ItemType Directory -Force (Split-Path $target) | Out-Null
      if (Test-Path $target) { (Get-Item $target).IsReadOnly = $false }
      [IO.File]::Copy($f.FullName, $target, $true)
      (Get-Item $target).IsReadOnly = $false
    }
    Write-Host "vendor: copied $path whole from the module cache (cgo sources outside its Go package directories)"
  }
  exit 0
} finally {
  Pop-Location
  $env:GOFLAGS = $savedFlags
}
