# Step secrets: secrets/oidc_client_secret and a generated break-glass token in secrets/admin_token. The
# folder is private to the current user (0700); the files are 0644 inside it, because compose mounts them
# into the container, whose non-root user must read them.
step_secrets() {
  mkdir -p "$SECRETS"
  chmod 700 "$SECRETS"
  client="$SECRETS/oidc_client_secret"
  if [ "$STATE_MODE" = local-oidc ]; then
    printf 'dev-secret\n' >"$client"
  elif [ ! -f "$client" ] || [ "$OPT_REDO" = secrets ]; then
    if [ "$OPT_YES" = yes ]; then
      v=$(ask "${P}OIDC_CLIENT_SECRET" 'OAuth client secret') || exit 1
    else
      printf 'OAuth client secret (not shown): ' >&2
      stty -echo 2>/dev/null || true
      IFS= read -r v || v=''
      stty echo 2>/dev/null || true
      printf '\n' >&2
    fi
    [ -n "$v" ] || fail 'the OAuth client secret is required'
    printf '%s\n' "$v" >"$client"
  fi
  token="$SECRETS/admin_token"
  if [ ! -f "$token" ]; then
    head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' >"$token"
    printf '\n' >>"$token"
    echo "setup: generated the break-glass token in secrets/admin_token (keep it offline; set ${P}ADMIN_TOKEN_DISABLED=true in .env to turn it off)"
  fi
  chmod 644 "$client" "$token"
}
