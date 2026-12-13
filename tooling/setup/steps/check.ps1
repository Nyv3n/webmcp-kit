# Step check: the app's check-config in the image with the written settings; in own-cert mode the
# certificate and key files must exist and be readable; Caddy validates the rendered Caddyfile.
function Invoke-StepCheck {
  $e = Read-DotEnv
  $tls = $e['CADDY_TLS_MODE']
  $mounts = @()
  if ($tls -eq 'own-cert') {
    foreach ($k in 'CADDY_CERT_FILE', 'CADDY_KEY_FILE') {
      $f = $e[$k]
      if (-not $f -or -not (Test-Path -PathType Leaf $f)) { Fail "$k names '$f', which does not exist; fix it with --redo settings" }
      try { [IO.File]::OpenRead($f).Close() } catch { Fail "$k names '$f', which cannot be read: $($_.Exception.Message)" }
    }
    $mounts = @('-v', "$($e['CADDY_CERT_FILE']):/certs/cert.pem:ro", '-v', "$($e['CADDY_KEY_FILE']):/certs/key.pem:ro")
  }
  & $Docker compose -f $Compose --env-file $EnvFile run --rm --no-deps app check-config
  if ($LASTEXITCODE -ne 0) { Fail 'the configuration check failed (see above); fix it with --redo settings or --redo secrets' }
  if ($tls -in 'acme', 'own-cert') {
    $image = (Select-String -Path $Compose -Pattern 'image: (caddy:\S+@sha256:[0-9a-f]{64})').Matches[0].Groups[1].Value
    & $Docker run --rm -v "$(Join-Path $DeployDir 'Caddyfile'):/etc/caddy/Caddyfile:ro" @mounts $image caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
    if ($LASTEXITCODE -ne 0) { Fail 'Caddy rejected the generated Caddyfile (see above)' }
  }
}
