<#
.SYNOPSIS
Renders a webmcp-kit template (docker/*.tmpl, docker/compose.fragment.yaml).

.DESCRIPTION
Template syntax:
  {{KEY}}                 replaced by the value of KEY (an error when KEY has no value)
  {{#if KEY=a,b}} ... {{/if}}
                          lines kept only when KEY equals one of the listed values; blocks nest and
                          each marker stands on its own line
Values come from a .psd1 file (usually the app's tasks.config.psd1) whose keys are converted from
PascalCase to UPPER_SNAKE (MainPackage -> MAIN_PACKAGE), plus -Set, which wins. The output must not
contain "{{" afterwards. Output lines end in LF.

.EXAMPLE
tooling/render.ps1 -Template webmcp-kit/docker/Caddyfile.tmpl -Values tasks.config.psd1 -Set @{ TLS_MODE = 'acme'; HOST = 'app.example.com' } -Out deploy/Caddyfile
#>
param(
  [Parameter(Mandatory)][string]$Template,
  [Parameter(Mandatory)]$Values,
  [hashtable]$Set = @{},
  [string]$Out
)
$ErrorActionPreference = 'Stop'

function ConvertTo-TemplateKey([string]$Name) { ($Name -creplace '([a-z0-9])([A-Z])', '$1_$2').ToUpperInvariant() }

$vals = @{}
$src = if ($Values -is [hashtable]) { $Values } else { Import-PowerShellDataFile -Path $Values }
foreach ($k in $src.Keys) {
  $v = $src[$k]
  if ($v -is [hashtable] -or $v -is [array]) { continue }
  $vals[(ConvertTo-TemplateKey $k)] = "$v"
}
foreach ($k in $Set.Keys) { $vals[$k] = "$($Set[$k])" }

$name = Split-Path -Leaf $Template
$lines = [IO.File]::ReadAllText((Resolve-Path $Template).Path) -split "`r?`n"
$outLines = New-Object System.Collections.Generic.List[string]
$stack = New-Object System.Collections.Stack
$active = $true
$n = 0
foreach ($line in $lines) {
  $n++
  if ($line -match '^\s*\{\{#if ([A-Z][A-Z0-9_]*)=([^}]+)\}\}\s*$') {
    $key = $Matches[1]
    if (-not $vals.ContainsKey($key)) { throw "$name`:$n`: no value for $key (set it in the values file or with -Set)" }
    $stack.Push($active)
    $active = $active -and (($Matches[2] -split ',') -contains $vals[$key])
    continue
  }
  if ($line -match '^\s*\{\{/if\}\}\s*$') {
    if ($stack.Count -eq 0) { throw "$name`:$n`: {{/if}} without {{#if}}" }
    $active = $stack.Pop()
    continue
  }
  if (-not $active) { continue }
  foreach ($m in [regex]::Matches($line, '\{\{([A-Z][A-Z0-9_]*)\}\}')) {
    if (-not $vals.ContainsKey($m.Groups[1].Value)) { throw "$name`:$n`: no value for $($m.Groups[1].Value) (set it in the values file or with -Set)" }
  }
  $outLines.Add([regex]::Replace($line, '\{\{([A-Z][A-Z0-9_]*)\}\}', { param($m) $vals[$m.Groups[1].Value] }))
}
if ($stack.Count -gt 0) { throw "$name`: {{#if}} without {{/if}}" }
$text = $outLines -join "`n"
if ($text.Contains('{{')) { throw "$name`: the rendered output still contains '{{'" }

if ($Out) {
  $dir = Split-Path -Parent $Out
  if ($dir -and -not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
  [IO.File]::WriteAllText($Out, $text, (New-Object System.Text.UTF8Encoding $false))
} else {
  $text
}
