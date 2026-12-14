# Step start: docker compose up -d, wait until the app is ready, print the sign-in address.
step_start() {
  docker_cmd compose -f "$COMPOSE" --env-file "$ENV_FILE" up -d || fail 'docker compose up failed (see above)'
  i=0
  until docker_cmd compose -f "$COMPOSE" --env-file "$ENV_FILE" exec -T app "/app/$KIT_BINARY" healthcheck -ready >/dev/null 2>&1; do
    i=$((i + 1))
    [ "$i" -lt 45 ] || fail "the app did not become ready; see: docker compose -f $KIT_COMPOSE_FILE logs app"
    sleep 2
  done
  echo "setup: $KIT_NAME is running. Sign in at $(env_value "${P}PUBLIC_URL")/"
  [ "$STATE_MODE" = local-oidc ] && echo 'setup: test people: alice (admin), bob, carol; mallory has no verified email'
  return 0
}
