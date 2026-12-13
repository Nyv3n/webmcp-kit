# Step check: the app's check-config in the image with the written settings; in own-cert mode the
# certificate and key files must exist and be readable; Caddy validates the rendered Caddyfile.
step_check() {
  tls=$(env_value CADDY_TLS_MODE)
  set --
  if [ "$tls" = own-cert ]; then
    for k in CADDY_CERT_FILE CADDY_KEY_FILE; do
      f=$(env_value "$k")
      [ -n "$f" ] && [ -f "$f" ] || fail "$k names '$f', which does not exist; fix it with --redo settings"
      [ -r "$f" ] || fail "$k names '$f', which cannot be read"
    done
    set -- -v "$(env_value CADDY_CERT_FILE):/certs/cert.pem:ro" -v "$(env_value CADDY_KEY_FILE):/certs/key.pem:ro"
  fi
  docker_cmd compose -f "$COMPOSE" --env-file "$ENV_FILE" run --rm --no-deps app check-config ||
    fail 'the configuration check failed (see above); fix it with --redo settings or --redo secrets'
  case $tls in
    acme | own-cert)
      image=$(sed -n 's/^ *image: \(caddy:[^ ]*@sha256:[0-9a-f]*\).*/\1/p' "$COMPOSE" | head -n 1)
      docker_cmd run --rm -v "$DEPLOY_DIR/Caddyfile:/etc/caddy/Caddyfile:ro" "$@" "$image" caddy validate \
        --config /etc/caddy/Caddyfile --adapter caddyfile || fail 'Caddy rejected the generated Caddyfile (see above)'
      ;;
  esac
}
