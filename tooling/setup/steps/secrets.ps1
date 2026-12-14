# Step secrets: secrets/oidc_client_secret and a generated break-glass token in secrets/admin_token. The
# folder and the files are readable by the current user only; compose mounts them as secret files.
function Invoke-StepSecrets {
  New-Item -ItemType Directory -Force $Secrets | Out-Null
  Protect $Secrets
  $client = Join-Path $Secrets 'oidc_client_secret'
  if ($State.mode -eq 'local-oidc') {
    [IO.File]::WriteAllText($client, "dev-secret`n")
  } elseif (-not (Test-Path $client) -or $Opt.Redo -eq 'secrets') {
    if ($Opt.Yes) { $v = Ask "${P}OIDC_CLIENT_SECRET" 'OAuth client secret' }
    elseif ([Console]::IsInputRedirected) { $v = Ask "${P}OIDC_CLIENT_SECRET" 'OAuth client secret' }
    else {
      $sec = Read-Host -AsSecureString 'OAuth client secret (not shown)'
      $v = [Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($sec))
    }
    if (-not $v) { Fail 'the OAuth client secret is required' }
    [IO.File]::WriteAllText($client, "$v`n")
  }
  $token = Join-Path $Secrets 'admin_token'
  if (-not (Test-Path $token)) {
    $bytes = New-Object byte[] 32
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    [IO.File]::WriteAllText($token, ([Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')) + "`n")
    Write-Host "setup: generated the break-glass token in secrets/admin_token (keep it offline; set ${P}ADMIN_TOKEN_DISABLED=true in .env to turn it off)"
  }
  foreach ($f in $client, $token) { Protect $f }
}
