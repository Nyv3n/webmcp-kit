<#
.SYNOPSIS
Resumable setup of an app on webmcp-kit: settings, secrets, image and start, in one command.

.DESCRIPTION
Apps wrap it as scripts/setup.ps1. Steps, in order: kit (gate check), docker, settings, secrets, images,
check, start. Each finished step is recorded in .setup-state.json (git-ignored) and skipped next time.

  --mode local-oidc   this machine only: loopback URL, the development identity provider, test people
  --mode team         a real OpenID Connect provider and one of the TLS modes acme, own-cert, own-proxy
                      (or localhost for a single machine)
  --status            show the state of each step
  --redo <step>       run one step again (e.g. --redo settings)
  --reset             after confirmation remove .env, secrets/, the generated deploy files and the state;
                      data volumes are never touched
  --yes               no questions: values come from the environment under the names .env uses
                      (<PREFIX>PUBLIC_URL, <PREFIX>OIDC_ISSUER, <PREFIX>OIDC_CLIENT_ID, <PREFIX>OIDC_CLIENT_SECRET,
                      <PREFIX>ADMIN_EMAILS, <PREFIX>TRUSTED_PROXIES, CADDY_TLS_MODE, CADDY_CERT_FILE,
                      CADDY_KEY_FILE, PUBLISH_ADDR)
  --root <dir>        the app root (default: the current folder)
  --container-inputs  build the image inputs in containers of the pinned base images even when Go, npm and
                      pnpm are on this machine (without them, or in other versions, containers are used anyway)
#>
# Continue: native tools report through exit codes; with Stop, PowerShell 5.1 turns their stderr into errors.
$ErrorActionPreference = 'Continue'
$KitDir = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$Steps = 'kit', 'docker', 'settings', 'secrets', 'images', 'check', 'start'

$Opt = @{ Root = (Get-Location).Path; Mode = $null; Status = $false; Redo = $null; Reset = $false; Yes = $false }
for ($i = 0; $i -lt $args.Count; $i++) {
  switch ($args[$i]) {
    '--mode' { $Opt.Mode = $args[++$i] }
    '--status' { $Opt.Status = $true }
    '--redo' { $Opt.Redo = $args[++$i] }
    '--reset' { $Opt.Reset = $true }
    '--yes' { $Opt.Yes = $true }
    '--root' { $Opt.Root = $args[++$i] }
    '--container-inputs' { $env:KIT_CONTAINER_INPUTS = 'yes' }
    default { Write-Host "setup: unknown option '$($args[$i])' (see the help at the top of setup.ps1)"; exit 2 }
  }
}
$Root = (Resolve-Path $Opt.Root).Path

function Fail([string]$Message) {
  Write-Host "setup: $Message" -ForegroundColor Red
  exit 1
}
foreach ($f in 'tasks.config.psd1', 'setup.config.psd1') {
  if (-not (Test-Path (Join-Path $Root $f))) { Fail "$f is missing in $Root (copy it from webmcp-kit/starter)" }
}
$Cfg = Import-PowerShellDataFile (Join-Path $Root 'tasks.config.psd1')
$SetupCfg = Import-PowerShellDataFile (Join-Path $Root 'setup.config.psd1')
$P = $Cfg.EnvPrefix
$Docker = if ($env:KIT_DOCKER) { $env:KIT_DOCKER } else { 'docker' }
$Tasks = if ($env:KIT_TASKS) { $env:KIT_TASKS } else { Join-Path $KitDir 'tooling/tasks.ps1' }
$StateFile = Join-Path $Root '.setup-state.json'
$EnvFile = Join-Path $Root '.env'
$Secrets = Join-Path $Root 'secrets'
$Compose = Join-Path $Root $Cfg.ComposeFile
$DeployDir = Split-Path -Parent $Compose

function Read-State {
  $s = @{ mode = $null; steps = @{}; settings_sha256 = $null }
  if (Test-Path $StateFile) {
    $j = Get-Content $StateFile -Raw | ConvertFrom-Json
    $s.mode = $j.mode
    $s.settings_sha256 = $j.settings_sha256
    foreach ($p in $j.steps.PSObject.Properties) { $s.steps[$p.Name] = $p.Value }
  }
  return $s
}
function Save-State($s) {
  $stepMap = [ordered]@{}
  foreach ($st in $Steps) { $stepMap[$st] = if ($s.steps[$st]) { $s.steps[$st] } else { 'pending' } }
  $j = [ordered]@{ mode = $s.mode; steps = $stepMap; settings_sha256 = $s.settings_sha256 } | ConvertTo-Json
  [IO.File]::WriteAllText($StateFile, $j.Replace("`r`n", "`n") + "`n")
}

# Ask returns the value from the environment (--yes) or from a question with a default.
function Ask([string]$Name, [string]$Question, [string]$Default = '') {
  if ($Opt.Yes) {
    $v = [Environment]::GetEnvironmentVariable($Name)
    if ($v) { return $v }
    if ($Default) { return $Default }
    Fail "--yes needs $Name in the environment ($Question)"
  }
  $suffix = if ($Default) { " [$Default]" } else { '' }
  Write-Host "$Question$suffix`: " -NoNewline
  $v = [Console]::In.ReadLine()
  if ($null -eq $v) { $v = '' }
  $v = $v.Trim()
  if (-not $v) { $v = $Default }
  if (-not $v) { Fail "$Name is required" }
  return $v
}

# Protect limits a file or folder to the current user (secrets and settings).
function Protect([string]$Path) {
  if ($env:OS -eq 'Windows_NT') {
    $grant = if (Test-Path -PathType Container $Path) { "${env:USERNAME}:(OI)(CI)F" } else { "${env:USERNAME}:F" }
    icacls $Path /inheritance:r /grant:r $grant | Out-Null
  } elseif (Test-Path -PathType Container $Path) { chmod 700 $Path } else { chmod 600 $Path }
}

function Render([string]$Template, [string]$Out, [hashtable]$Set) {
  & (Join-Path $KitDir 'tooling/render.ps1') -Template (Join-Path $KitDir "docker/$Template") -Values (Join-Path $Root 'tasks.config.psd1') -Set $Set -Out $Out
}

function Read-DotEnv {
  $h = @{}
  if (Test-Path $EnvFile) { foreach ($l in Get-Content $EnvFile) { if ($l -match '^([A-Z][A-Z0-9_]*)=(.*)$') { $h[$Matches[1]] = $Matches[2] } } }
  return $h
}

foreach ($f in Get-ChildItem (Join-Path $PSScriptRoot 'steps') -Filter '*.ps1') { . $f.FullName }

$State = Read-State

if ($Opt.Status) {
  Write-Host "mode: $(if ($State.mode) { $State.mode } else { '(not chosen)' })"
  foreach ($st in $Steps) { Write-Host ('  {0,-9} {1}' -f $st, $(if ($State.steps[$st] -eq 'done') { 'done' } else { 'pending' })) }
  exit 0
}

if ($Opt.Reset) {
  if (-not $Opt.Yes) {
    Write-Host 'Remove .env, secrets/, the generated deploy files and the setup state? Data volumes stay. [y/N]: ' -NoNewline
    $answer = [Console]::In.ReadLine()
    if ("$answer".Trim() -notmatch '^(y|yes)$') { Write-Host 'setup: nothing removed'; exit 0 }
  }
  foreach ($p in $EnvFile, $Secrets, $StateFile, $Compose, (Join-Path $DeployDir 'Caddyfile')) {
    if (Test-Path $p) { Remove-Item -Recurse -Force $p }
  }
  Write-Host 'setup: reset done; data volumes were not touched'
  exit 0
}

if ($Opt.Mode) {
  if ($Opt.Mode -notin 'local-oidc', 'team') { Fail "--mode must be local-oidc or team, not '$($Opt.Mode)'" }
  $State.mode = $Opt.Mode
}
if (-not $State.mode) {
  if ($Opt.Yes) { Fail '--yes needs --mode local-oidc or --mode team on the first run' }
  $State.mode = Ask 'MODE' 'Mode: local-oidc (this machine, test people) or team (real provider)' 'local-oidc'
  if ($State.mode -notin 'local-oidc', 'team') { Fail "mode must be local-oidc or team, not '$($State.mode)'" }
}

$run = if ($Opt.Redo) {
  if ($Opt.Redo -notin $Steps) { Fail "--redo takes one of: $($Steps -join ', ')" }
  @($Opt.Redo)
} else { $Steps }
foreach ($st in $run) {
  if (-not $Opt.Redo -and $State.steps[$st] -eq 'done' -and $st -notin 'kit', 'check') {
    Write-Host "== step $st (done)"
    continue
  }
  Write-Host "== step $st" -ForegroundColor Cyan
  $State.steps[$st] = 'pending'
  & "Invoke-Step$((Get-Culture).TextInfo.ToTitleCase($st))"
  $State.steps[$st] = 'done'
  if ($st -eq 'settings') { $State.settings_sha256 = (Get-FileHash $EnvFile -Algorithm SHA256).Hash.ToLowerInvariant() }
  Save-State $State
}
exit 0
