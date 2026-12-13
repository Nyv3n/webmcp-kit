# Step start: docker compose up -d, wait until the app is ready, print the sign-in address.
function Invoke-StepStart {
  & $Docker compose -f $Compose --env-file $EnvFile up -d
  if ($LASTEXITCODE -ne 0) { Fail 'docker compose up failed (see above)' }
  $ready = $false
  for ($i = 0; $i -lt 45 -and -not $ready; $i++) {
    & $Docker compose -f $Compose --env-file $EnvFile exec -T app "/app/$($Cfg.Binary)" healthcheck -ready | Out-Null
    if ($LASTEXITCODE -eq 0) { $ready = $true } else { Start-Sleep -Seconds 2 }
  }
  if (-not $ready) { Fail "the app did not become ready; see: docker compose -f $($Cfg.ComposeFile) logs app" }
  $url = (Read-DotEnv)["${P}PUBLIC_URL"]
  Write-Host "setup: $($Cfg.Name) is running. Sign in at $url/" -ForegroundColor Green
  if ($State.mode -eq 'local-oidc') { Write-Host 'setup: test people: alice (admin), bob, carol; mallory has no verified email' }
}
