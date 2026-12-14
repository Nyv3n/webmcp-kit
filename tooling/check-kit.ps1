<#
.SYNOPSIS
Gate check: the app builds only on a clean webmcp-kit submodule exactly on the tag MANIFEST.md names.

.DESCRIPTION
Fails (exit 1, with a fix-it message) when webmcp-kit/ is missing, not initialised, has local changes, is not
exactly on a tag, or the manifest does not list the same tag and commit in its row
"| webmcp-kit | <tag> | <commit> | ... |"; also when .golangci.yml (outside the "# app:begin" /
"# app:end" block), .editorconfig or .gitattributes differ from the kit's copies in webmcp-kit/tooling/.
The manifest is MANIFEST.md at the app root, or the relative path in the key Manifest of
tasks.config.psd1 (e.g. 'requirements/MANIFEST.md').
#>
param([string]$Root = (Get-Location).Path)
# Continue: native commands report through exit codes; with Stop, PowerShell 5.1 turns their stderr into errors.
$ErrorActionPreference = 'Continue'
$kit = Join-Path $Root 'webmcp-kit'
$problems = New-Object System.Collections.Generic.List[string]

function Stop-Gate([string]$Message) {
  Write-Host "check-kit: $Message" -ForegroundColor Red
  exit 1
}

if (-not (Test-Path -PathType Container $kit)) {
  Stop-Gate "webmcp-kit/ is missing. Add the kit at a tag:`n  git submodule add https://github.com/Nyv3n/webmcp-kit.git webmcp-kit`n  git -C webmcp-kit checkout <tag>"
}
if (-not (Test-Path (Join-Path $kit '.git'))) {
  Stop-Gate "webmcp-kit/ is not initialised. Run:`n  git submodule update --init webmcp-kit"
}
$dirty = git -C $kit status --porcelain 2>&1
if ($LASTEXITCODE -ne 0) { Stop-Gate "webmcp-kit/ is not a readable git checkout: $dirty" }
if ($dirty) {
  Stop-Gate "webmcp-kit/ has local changes; the kit is changed only in its own repository:`n$(($dirty | Out-String).TrimEnd())`n  git -C webmcp-kit status"
}
$tag = git -C $kit describe --exact-match --tags HEAD 2>$null
if ($LASTEXITCODE -ne 0 -or -not $tag) {
  Stop-Gate "webmcp-kit/ is not on a tag (apps pin tags only). Check out the tag MANIFEST.md names:`n  git -C webmcp-kit checkout <tag>"
}
$tag = "$tag".Trim()
$commit = "$(git -C $kit rev-parse HEAD)".Trim()

$manifestName = 'MANIFEST.md'
$cfgPath = Join-Path $Root 'tasks.config.psd1'
if (Test-Path $cfgPath) {
  $cfg = Import-PowerShellDataFile $cfgPath
  if ($cfg.Manifest) { $manifestName = "$($cfg.Manifest)".Replace('\', '/') }
}
if ([IO.Path]::IsPathRooted($manifestName) -or $manifestName -match '(^|/)\.\.(/|$)' -or $manifestName -match '^[A-Za-z]:') {
  Stop-Gate "manifest path '$manifestName' in tasks.config.psd1 (Manifest) must be relative to the app root and stay inside it, e.g. 'requirements/MANIFEST.md'"
}
$manifest = Join-Path $Root $manifestName
$row = $null
if (Test-Path $manifest) {
  $row = Get-Content $manifest | Where-Object { $_ -match '^\|\s*`?webmcp-kit`?\s*\|' } | Select-Object -First 1
}
if (-not $row) {
  $problems.Add("$manifestName has no row for the kit; add:`n  | webmcp-kit | $tag | $commit | shared foundation |")
} else {
  $cells = ($row.Trim('|') -split '\|') | ForEach-Object { $_.Trim().Trim('`') }
  if ($cells[1] -ne $tag -or $cells[2] -ne $commit) {
    $problems.Add("$manifestName lists webmcp-kit $($cells[1]) $($cells[2]), but the submodule is at $tag $commit; update the row or check out the listed tag")
  }
}

function Get-Shared([string]$Path, [bool]$StripApp) {
  $text = [IO.File]::ReadAllText($Path)
  if ($StripApp) { $text = [regex]::Replace($text, '(?ms)(^[ \t]*# app:begin[^\n]*\n).*?(^[ \t]*# app:end)', '$1$2') }
  return $text
}
foreach ($f in '.golangci.yml', '.editorconfig', '.gitattributes') {
  $mine = Join-Path $Root $f
  $theirs = Join-Path $kit "tooling/$f"
  if (-not (Test-Path $theirs)) { continue }
  if (-not (Test-Path $mine)) { $problems.Add("$f is missing; copy webmcp-kit/tooling/$f to the app root"); continue }
  $strip = $f -eq '.golangci.yml'
  if ((Get-Shared $mine $strip) -cne (Get-Shared $theirs $strip)) {
    $where = if ($strip) { ' outside the "# app:begin" / "# app:end" block' } else { '' }
    $problems.Add("$f differs from webmcp-kit/tooling/$f$where; copy the kit's file and keep app rules inside the app block")
  }
}

if ($problems.Count -gt 0) { Stop-Gate ($problems -join "`n") }

# Warning only: without the kit commands in go.mod's tool block, go mod vendor leaves them out and the image
# build (-mod=vendor) cannot build devidp.
$goMod = Join-Path $Root 'go.mod'
if (Test-Path $goMod) {
  $text = [IO.File]::ReadAllText($goMod)
  $missing = @('designcheck', 'devidp' | ForEach-Object { "github.com/Nyv3n/webmcp-kit/cmd/$_" } |
      Where-Object { $text -notmatch "(?m)^[ \t]*(tool[ \t]+)?$([regex]::Escape($_))[ \t]*(//.*)?\r?$" })
  if ($missing.Count -gt 0) {
    Write-Host "check-kit: warning: go.mod has no tool line for $($missing -join ', '); without it go mod vendor leaves the command out and the image build (-mod=vendor) fails. Add the block of webmcp-kit/starter/go.mod:`n  tool (`n`tgithub.com/Nyv3n/webmcp-kit/cmd/designcheck`n`tgithub.com/Nyv3n/webmcp-kit/cmd/devidp`n  )" -ForegroundColor Yellow
  }
}
Write-Host "check-kit: ok (webmcp-kit $tag, $commit)"
exit 0
