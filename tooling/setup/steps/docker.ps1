# Step docker: Docker and Docker Compose are installed and the engine is running.
function Invoke-StepDocker {
  & $Docker version --format '{{.Server.Version}}' | Out-Host
  if ($LASTEXITCODE -ne 0) { Fail 'Docker is not running or not installed; start Docker (Desktop) and run the setup again' }
  & $Docker compose version | Out-Host
  if ($LASTEXITCODE -ne 0) { Fail 'Docker Compose v2 is missing; install the compose plugin' }
}
