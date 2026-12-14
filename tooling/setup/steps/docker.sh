# Step docker: Docker and Docker Compose are installed and the engine is running.
step_docker() {
  docker_cmd version --format '{{.Server.Version}}' || fail 'Docker is not running or not installed; start Docker and run the setup again'
  docker_cmd compose version || fail 'Docker Compose v2 is missing; install the compose plugin'
}
