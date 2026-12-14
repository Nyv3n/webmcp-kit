# Step settings: asks for the required settings and the TLS mode, writes .env and renders the compose
# file (and the Caddyfile for acme and own-cert). TLS settings are Caddy's (CADDY_*), never the app's.
# Ports the app publishes on this machine's loopback (the app port in localhost mode, also the development
# provider's in local-oidc mode) must be free: each app on one machine needs its own.

# Test-PortBusy is true when something on this machine already accepts or holds 127.0.0.1:<port>.
function Test-PortBusy([int]$Port) {
  $c = New-Object Net.Sockets.TcpClient
  try {
    if ($c.ConnectAsync('127.0.0.1', $Port).Wait(500) -and $c.Connected) { return $true }
  } catch { } finally { $c.Dispose() }
  $l = New-Object Net.Sockets.TcpListener ([Net.IPAddress]::Loopback, $Port)
  try { $l.Start(); return $false } catch { return $true } finally { try { $l.Stop() } catch { } }
}

function Assert-PortFree([int]$Port, [string]$Setting) {
  if (-not (Test-PortBusy $Port)) { return }
  Fail ("port $Port ($Setting) is already in use on 127.0.0.1. Each app on this machine needs its own ports: " +
    "set $Setting to a free port and run the setup again. If this app's own stack holds it, stop it first: " +
    "$Docker compose -f $($Cfg.ComposeFile) down")
}

function Invoke-StepSettings {
  $lines = New-Object System.Collections.Generic.List[string]
  $lines.Add("# Written by the setup script (mode $($State.mode)). Secrets live in secrets/, not here.")
  $devidp = 'no'
  if ($State.mode -eq 'local-oidc') {
    Assert-PortFree $Cfg.Port 'Port in tasks.config.psd1'
    Assert-PortFree $SetupCfg.DevidpPort 'DevidpPort in setup.config.psd1'
    $tls = 'localhost'
    $devidp = 'yes'
    $url = "http://127.0.0.1:$($Cfg.Port)"
    $lines.Add("${P}PUBLIC_URL=$url")
    $lines.Add("${P}OIDC_ISSUER=http://127.0.0.1:$($SetupCfg.DevidpPort)")
    $lines.Add("${P}OIDC_CLIENT_ID=$($Cfg.Slug)")
    $lines.Add("${P}ADMIN_EMAILS=alice@example.test")
  } else {
    $tls = Ask 'CADDY_TLS_MODE' 'TLS mode: acme (automatic certificates), own-cert (your certificate files), own-proxy (your reverse proxy), localhost (this machine only)' 'acme'
    if ($tls -notin 'acme', 'own-cert', 'own-proxy', 'localhost') { Fail "CADDY_TLS_MODE must be acme, own-cert, own-proxy or localhost, not '$tls'" }
    if ($tls -eq 'localhost') { Assert-PortFree $Cfg.Port 'Port in tasks.config.psd1' }
    $default = if ($tls -eq 'localhost') { "http://127.0.0.1:$($Cfg.Port)" } else { '' }
    $url = Ask "${P}PUBLIC_URL" 'Address people open (e.g. https://app.example.com)' $default
    if ($tls -ne 'localhost' -and $url -notmatch '^https://[^/]+$') { Fail "${P}PUBLIC_URL must be https://<host> without a path in TLS mode $tls, not '$url'" }
    $lines.Add("${P}PUBLIC_URL=$url")
    $lines.Add("${P}OIDC_ISSUER=$(Ask "${P}OIDC_ISSUER" 'OpenID Connect issuer' 'https://accounts.google.com')")
    $lines.Add("${P}OIDC_CLIENT_ID=$(Ask "${P}OIDC_CLIENT_ID" "OAuth client id (register the redirect URI $url/auth/callback)")")
    $lines.Add("${P}ADMIN_EMAILS=$(Ask "${P}ADMIN_EMAILS" 'Admin emails, comma-separated')")
    foreach ($s in @($SetupCfg.Settings)) {
      if ($s) { $lines.Add("$($s.Name)=$(Ask $s.Name $s.Prompt $s.Default)") }
    }
    if ($tls -eq 'own-cert') {
      $lines.Add("CADDY_CERT_FILE=$(Ask 'CADDY_CERT_FILE' 'Certificate file (PEM, full chain)')")
      $lines.Add("CADDY_KEY_FILE=$(Ask 'CADDY_KEY_FILE' 'Private key file (PEM)')")
    }
    if ($tls -eq 'own-proxy') {
      $lines.Add("${P}TRUSTED_PROXIES=$(Ask "${P}TRUSTED_PROXIES" 'Addresses of your reverse proxy (comma-separated IPs or CIDRs)')")
      $lines.Add("PUBLISH_ADDR=$(Ask 'PUBLISH_ADDR' 'Host address the app port is published on for the proxy' '127.0.0.1')")
    }
  }
  $lines.Add("${P}ADMIN_TOKEN_DISABLED=false")
  $lines.Add("CADDY_TLS_MODE=$tls")
  [IO.File]::WriteAllText($EnvFile, ($lines -join "`n") + "`n")
  Protect $EnvFile

  $hostName = ([Uri]$url).Host
  $set = @{ TLS_MODE = $tls; HOST = $hostName; DEVIDP = $devidp; PROXY_SUBNET = $SetupCfg.ProxySubnet; DEVIDP_PORT = "$($SetupCfg.DevidpPort)"; MAX_BODY = $SetupCfg.MaxBody }
  Render 'compose.fragment.yaml' $Compose $set
  $caddyfile = Join-Path $DeployDir 'Caddyfile'
  if ($tls -in 'acme', 'own-cert') { Render 'Caddyfile.tmpl' $caddyfile $set } elseif (Test-Path $caddyfile) { Remove-Item $caddyfile }
  Write-Host "setup: wrote .env and $($Cfg.ComposeFile) (TLS mode $tls)"
}
