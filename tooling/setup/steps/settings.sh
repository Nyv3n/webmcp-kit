# Step settings: asks for the required settings and the TLS mode, writes .env and renders the compose
# file (and the Caddyfile for acme and own-cert). TLS settings are Caddy's (CADDY_*), never the app's.
# Ports the app publishes on this machine's loopback (the app port in localhost mode, also the development
# provider's in local-oidc mode) must be free: each app on one machine needs its own.

# port_busy <port>: true when something on this machine listens on TCP <port>. Uses the first of ss, lsof,
# nc and netstat that exists; with none of them the port is not checked.
port_busy() {
  if command -v ss >/dev/null 2>&1; then
    ss -Hltn "sport = :$1" 2>/dev/null | grep -q .
  elif command -v lsof >/dev/null 2>&1; then
    lsof -nP -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
  elif command -v nc >/dev/null 2>&1; then
    nc -z 127.0.0.1 "$1" >/dev/null 2>&1
  elif command -v netstat >/dev/null 2>&1; then
    netstat -an 2>/dev/null | grep -Eq "[.:]$1[[:space:]].*LISTEN"
  else
    return 1
  fi
}

# port_free <port> <setting>: stops the setup when <port> is in use, naming the setting to change.
port_free() {
  port_busy "$1" || return 0
  rm -f "$ENV_FILE.tmp"
  fail "port $1 ($2) is already in use on 127.0.0.1. Each app on this machine needs its own ports: set $2 to a free port and run the setup again. If this app's own stack holds it, stop it first: docker compose -f $KIT_COMPOSE_FILE down"
}

step_settings() {
  if [ "$STATE_MODE" = local-oidc ]; then
    port_free "$KIT_PORT" "KIT_PORT in tasks.config.sh"
    port_free "$KIT_DEVIDP_PORT" "KIT_DEVIDP_PORT in setup.config.sh"
  fi
  devidp=no
  tmp="$ENV_FILE.tmp"
  (umask 077 && : >"$tmp")
  echo "# Written by the setup script (mode $STATE_MODE). Secrets live in secrets/, not here." >>"$tmp"
  if [ "$STATE_MODE" = local-oidc ]; then
    tls=localhost
    devidp=yes
    url="http://127.0.0.1:$KIT_PORT"
    {
      echo "${P}PUBLIC_URL=$url"
      echo "${P}OIDC_ISSUER=http://127.0.0.1:$KIT_DEVIDP_PORT"
      echo "${P}OIDC_CLIENT_ID=$KIT_SLUG"
      echo "${P}ADMIN_EMAILS=alice@example.test"
    } >>"$tmp"
  else
    tls=$(ask CADDY_TLS_MODE 'TLS mode: acme (automatic certificates), own-cert (your certificate files), own-proxy (your reverse proxy), localhost (this machine only)' acme) || exit 1
    case $tls in acme | own-cert | own-proxy | localhost) ;; *) rm -f "$tmp"; fail "CADDY_TLS_MODE must be acme, own-cert, own-proxy or localhost, not '$tls'" ;; esac
    if [ "$tls" = localhost ]; then port_free "$KIT_PORT" "KIT_PORT in tasks.config.sh"; fi
    default=''
    [ "$tls" = localhost ] && default="http://127.0.0.1:$KIT_PORT"
    url=$(ask "${P}PUBLIC_URL" 'Address people open (e.g. https://app.example.com)' "$default") || exit 1
    if [ "$tls" != localhost ]; then
      case $url in https://*/*) fail "${P}PUBLIC_URL must be https://<host> without a path, not '$url'" ;; https://?*) ;; *) fail "${P}PUBLIC_URL must be https://<host> in TLS mode $tls, not '$url'" ;; esac
    fi
    echo "${P}PUBLIC_URL=$url" >>"$tmp"
    echo "${P}OIDC_ISSUER=$(ask "${P}OIDC_ISSUER" 'OpenID Connect issuer' https://accounts.google.com)" >>"$tmp" || exit 1
    v=$(ask "${P}OIDC_CLIENT_ID" "OAuth client id (register the redirect URI $url/auth/callback)") || exit 1
    echo "${P}OIDC_CLIENT_ID=$v" >>"$tmp"
    v=$(ask "${P}ADMIN_EMAILS" 'Admin emails, comma-separated') || exit 1
    echo "${P}ADMIN_EMAILS=$v" >>"$tmp"
    if [ -n "${KIT_SETTINGS:-}" ]; then
      printf '%s\n' "$KIT_SETTINGS" | while IFS='|' read -r name question def; do
        [ -n "$name" ] || continue
        v=$(ask "$name" "$question" "$def") || exit 1
        echo "$name=$v" >>"$tmp"
      done || exit 1
    fi
    if [ "$tls" = own-cert ]; then
      v=$(ask CADDY_CERT_FILE 'Certificate file (PEM, full chain)') || exit 1
      echo "CADDY_CERT_FILE=$v" >>"$tmp"
      v=$(ask CADDY_KEY_FILE 'Private key file (PEM)') || exit 1
      echo "CADDY_KEY_FILE=$v" >>"$tmp"
    fi
    if [ "$tls" = own-proxy ]; then
      v=$(ask "${P}TRUSTED_PROXIES" 'Addresses of your reverse proxy (comma-separated IPs or CIDRs)') || exit 1
      echo "${P}TRUSTED_PROXIES=$v" >>"$tmp"
      v=$(ask PUBLISH_ADDR 'Host address the app port is published on for the proxy' 127.0.0.1) || exit 1
      echo "PUBLISH_ADDR=$v" >>"$tmp"
    fi
  fi
  echo "${P}ADMIN_TOKEN_DISABLED=false" >>"$tmp"
  echo "CADDY_TLS_MODE=$tls" >>"$tmp"
  mv "$tmp" "$ENV_FILE"
  chmod 600 "$ENV_FILE"

  host=${url#*://}
  host=${host%%/*}
  host=${host%:*}
  export KIT_TLS_MODE="$tls" KIT_HOST="$host" KIT_DEVIDP="$devidp"
  render compose.fragment.yaml "$COMPOSE"
  case $tls in
    acme | own-cert) render Caddyfile.tmpl "$DEPLOY_DIR/Caddyfile" ;;
    *) rm -f "$DEPLOY_DIR/Caddyfile" ;;
  esac
  echo "setup: wrote .env and $KIT_COMPOSE_FILE (TLS mode $tls)"
}
