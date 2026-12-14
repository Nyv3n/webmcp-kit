<#
.SYNOPSIS
Creates a new app from the webmcp-kit starter.

.DESCRIPTION
Copies webmcp-kit/starter to -Target (which must not exist or be empty) and replaces every placeholder:
"App Name" (display name), "appslug" (slug: module, binary, image, cookie, client id), "APP_" (settings
prefix) and the token prefixes "ap?_" (two letters). Optionally copies a logo in the kit's icon format.
A final scan fails if any placeholder is left. The kit itself is not copied: add it as a submodule (the
script prints the commands).

.EXAMPLE
webmcp-kit/tooling/new-app.ps1 -Name 'Demo Board' -Slug demo -Prefix DEMO -Tokens dm -Target ../demo
#>
param(
  [Parameter(Mandatory)][string]$Name,
  [Parameter(Mandatory)][string]$Slug,
  [Parameter(Mandatory)][string]$Prefix,
  [Parameter(Mandatory)][string]$Tokens,
  [Parameter(Mandatory)][string]$Target,
  [string]$Logo = ''
)
$ErrorActionPreference = 'Stop'
$kit = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$starter = Join-Path $kit 'starter'

function Fail([string]$Message) {
  [Console]::Error.WriteLine("new-app: $Message")
  exit 1
}

$problems = @()
if ($Name -notmatch '^[^\r\n"`$\\]{1,60}$' -or $Name.Trim() -ne $Name) {
  $problems += "-Name '$Name' must be 1-60 characters without quotes, backslashes or surrounding spaces (e.g. 'Demo Board')"
}
if ($Slug -cnotmatch '^[a-z][a-z0-9-]{0,30}$') {
  $problems += "-Slug '$Slug' must be lower-case letters, digits and '-', starting with a letter (e.g. demo-board)"
}
if ($Prefix -cnotmatch '^[A-Z][A-Z0-9]{0,15}$') {
  $problems += "-Prefix '$Prefix' must be upper-case letters and digits, starting with a letter (e.g. DEMO); settings become DEMO_PUBLIC_URL, ..."
}
if ($Tokens -cnotmatch '^[a-z]{2}$') {
  $problems += "-Tokens '$Tokens' must be exactly two lower-case letters (e.g. dm); credentials become dms_..., dma_..., ..."
}
$logoText = $null
if ($Logo) {
  if (-not (Test-Path -LiteralPath $Logo -PathType Leaf)) {
    $problems += "-Logo '$Logo' does not exist"
  } else {
    $logoText = [IO.File]::ReadAllText((Resolve-Path -LiteralPath $Logo).Path)
    try { $shapes = ConvertFrom-Json $logoText } catch { $shapes = $null }
    $allowed = 'path', 'circle', 'rect', 'line', 'polyline', 'polygon', 'ellipse'
    $okLogo = $null -ne $shapes -and @($shapes).Count -gt 0
    foreach ($shape in @($shapes)) {
      $tag = @($shape)[0]
      $attrs = @($shape)[1]
      if (@($shape).Count -ne 2 -or $tag -cnotin $allowed -or $null -eq $attrs) { $okLogo = $false; continue }
      foreach ($p in $attrs.PSObject.Properties) {
        if ($p.Name -match '^on' -or $p.Name -eq 'href' -or $p.Name -eq 'style' -or "$($p.Value)" -match '[<>]|url\(|javascript:') { $okLogo = $false }
      }
    }
    if (-not $okLogo) {
      $problems += "-Logo '$Logo' must be the kit's icon format: [[`"<tag>`", {attributes}], ...] with tags $($allowed -join ', ') and no event handlers, href, style or markup (e.g. [[`"circle`", {`"cx`": `"12`", `"cy`": `"12`", `"r`": `"9`"}]])"
    }
  }
}
if (Test-Path -LiteralPath $Target) {
  if (@(Get-ChildItem -Force -LiteralPath $Target).Count -gt 0) { $problems += "-Target '$Target' exists and is not empty; choose a new folder" }
}
if ($problems.Count -gt 0) { Fail ($problems -join "`n  ") }

# Copy the starter without build output, local state, secrets or the kit itself.
$skipDirs = 'node_modules', 'dist', 'bin', '.cache', 'secrets', 'webmcp-kit', 'coverage', 'tests'
$skipFiles = '.env', '.setup-state.json'
New-Item -ItemType Directory -Force -Path $Target | Out-Null
$targetPath = (Resolve-Path -LiteralPath $Target).Path
function Copy-Tree([string]$From, [string]$To) {
  foreach ($item in Get-ChildItem -Force -LiteralPath $From) {
    if ($item.PSIsContainer) {
      if ($item.Name -in $skipDirs) { continue }
      New-Item -ItemType Directory -Force -Path (Join-Path $To $item.Name) | Out-Null
      Copy-Tree $item.FullName (Join-Path $To $item.Name)
    } elseif ($item.Name -notin $skipFiles) {
      Copy-Item -LiteralPath $item.FullName -Destination (Join-Path $To $item.Name)
    }
  }
}
Copy-Tree $starter $targetPath

# Replace the placeholders in every text file (binary files are left alone).
$utf8 = New-Object System.Text.UTF8Encoding($false)
foreach ($f in Get-ChildItem -Recurse -File -Force -LiteralPath $targetPath) {
  $bytes = [IO.File]::ReadAllBytes($f.FullName)
  if ($bytes -contains 0) { continue }
  $text = $utf8.GetString($bytes)
  $new = $text.Replace('App Name', $Name).Replace('appslug', $Slug)
  $new = [regex]::Replace($new, '(?<![A-Za-z0-9])APP_', "$($Prefix)_")
  $new = [regex]::Replace($new, '(?<![A-Za-z0-9])ap([a-z])_', "$($Tokens)`$1_")
  if ($new -cne $text) { [IO.File]::WriteAllText($f.FullName, $new, $utf8) }
}
if ($null -ne $logoText) { [IO.File]::WriteAllText((Join-Path $targetPath 'web\logo.json'), $logoText.TrimEnd() + "`n", $utf8) }

# Nothing of the starter's placeholders may survive.
$left = @()
foreach ($f in Get-ChildItem -Recurse -File -Force -LiteralPath $targetPath) {
  if ($f.Name -cmatch 'App Name|appslug') { $left += $f.FullName.Substring($targetPath.Length + 1) }
  $bytes = [IO.File]::ReadAllBytes($f.FullName)
  if ($bytes -contains 0) { continue }
  if ($utf8.GetString($bytes) -cmatch 'App Name|appslug|(?<![A-Za-z0-9])APP_|(?<![A-Za-z0-9])ap[a-z]_') {
    $left += $f.FullName.Substring($targetPath.Length + 1)
  }
}
if ($left.Count -gt 0) { Fail ("placeholders left in: " + ($left -join ', ') + "; report this as a kit bug") }

# Record the kit pin when the kit is on a tag (git writes to stderr when it is not).
$ErrorActionPreference = 'Continue'
$tag = (& git -C $kit describe --tags --exact-match 2>$null)
$onTag = $LASTEXITCODE -eq 0 -and $tag
$commit = (& git -C $kit rev-parse HEAD 2>$null)
if ($onTag) {
  $manifest = Join-Path $targetPath 'MANIFEST.md'
  $m = [IO.File]::ReadAllText($manifest).Replace('| webmcp-kit | vX.Y.Z | 0000000000000000000000000000000000000000 |', "| webmcp-kit | $tag | $commit |")
  [IO.File]::WriteAllText($manifest, $m, $utf8)
} else {
  $tag = '<tag>'
}

Write-Output "new-app: created $Name in $targetPath"
Write-Output ''
Write-Output 'Next steps:'
Write-Output "  cd $targetPath"
Write-Output '  git init'
Write-Output "  git submodule add https://github.com/Nyv3n/webmcp-kit.git webmcp-kit"
Write-Output "  git -C webmcp-kit checkout $tag        # then record tag and commit in MANIFEST.md"
Write-Output '  scripts/setup.ps1 --mode local-oidc     # or: sh scripts/setup.sh --mode local-oidc'
Write-Output '  Replace the lead sentence in internal/app/wire.go and web/src/App.svelte, and the logo in web/logo.json.'
exit 0
