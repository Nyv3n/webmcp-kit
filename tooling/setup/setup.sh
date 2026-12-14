#!/bin/sh
# Resumable setup of an app on webmcp-kit (POSIX shell; same steps, flags and files as setup.ps1).
# Apps wrap it as scripts/setup.sh. Steps: kit docker settings secrets images check start, recorded in
# .setup-state.json (git-ignored) and skipped once done.
#   --mode local-oidc | team   --status   --redo <step>   --reset   --yes   --root <dir>   --container-inputs
# The images step uses Go, npm and pnpm of this machine when they are there in the pinned versions, otherwise
# throwaway containers of the pinned base images (a machine with only Docker is enough); --container-inputs
# always uses the containers.
# With --yes the values come from the environment under the names .env uses (<PREFIX>PUBLIC_URL,
# <PREFIX>OIDC_ISSUER, <PREFIX>OIDC_CLIENT_ID, <PREFIX>OIDC_CLIENT_SECRET, <PREFIX>ADMIN_EMAILS,
# <PREFIX>TRUSTED_PROXIES, CADDY_TLS_MODE, CADDY_CERT_FILE, CADDY_KEY_FILE, PUBLISH_ADDR).
set -u
KIT_DIR=$(cd "$(dirname "$0")/../.." && pwd)
STEPS='kit docker settings secrets images check start'

ROOT=$(pwd)
OPT_MODE=''
OPT_STATUS=no
OPT_REDO=''
OPT_RESET=no
OPT_YES=no
while [ $# -gt 0 ]; do
  case $1 in
    --mode) OPT_MODE=$2; shift ;;
    --status) OPT_STATUS=yes ;;
    --redo) OPT_REDO=$2; shift ;;
    --reset) OPT_RESET=yes ;;
    --yes) OPT_YES=yes ;;
    --root) ROOT=$2; shift ;;
    --container-inputs) export KIT_CONTAINER_INPUTS=yes ;;
    *) echo "setup: unknown option '$1' (see the header of setup.sh)"; exit 2 ;;
  esac
  shift
done
ROOT=$(cd "$ROOT" && pwd)

fail() {
  printf 'setup: %s\n' "$1" >&2
  exit 1
}
for f in tasks.config.sh setup.config.sh; do
  [ -f "$ROOT/$f" ] || fail "$f is missing in $ROOT (copy it from webmcp-kit/starter)"
done
set -a
# shellcheck disable=SC1091
. "$ROOT/tasks.config.sh"
# shellcheck disable=SC1091
. "$ROOT/setup.config.sh"
set +a
P=$KIT_ENV_PREFIX
STATE_FILE="$ROOT/.setup-state.json"
ENV_FILE="$ROOT/.env"
SECRETS="$ROOT/secrets"
COMPOSE="$ROOT/$KIT_COMPOSE_FILE"
DEPLOY_DIR=$(dirname "$COMPOSE")

docker_cmd() { if [ -n "${KIT_DOCKER:-}" ]; then sh "$KIT_DOCKER" "$@"; else docker "$@"; fi; }
tasks_cmd() { if [ -n "${KIT_TASKS:-}" ]; then sh "$KIT_TASKS" "$@"; else (cd "$ROOT" && sh "$KIT_DIR/tooling/tasks.sh" "$@"); fi; }

# State: one line per key in a small JSON file.
state_get() { [ -f "$STATE_FILE" ] && sed -n "s/^ *\"$1\": *\"\([^\"]*\)\".*/\1/p" "$STATE_FILE" | head -n 1; }
STATE_MODE=$(state_get mode || true)
STATE_HASH=$(state_get settings_sha256 || true)
for st in $STEPS; do eval "STATE_$st=\$(state_get $st || true)"; done
state_save() {
  {
    printf '{\n  "mode": "%s",\n  "steps": {\n' "$STATE_MODE"
    n=0
    for st in $STEPS; do
      n=$((n + 1))
      eval "v=\${STATE_$st:-pending}"
      [ -n "$v" ] || v=pending
      if [ "$n" -lt 7 ]; then printf '    "%s": "%s",\n' "$st" "$v"; else printf '    "%s": "%s"\n' "$st" "$v"; fi
    done
    printf '  },\n  "settings_sha256": "%s"\n}\n' "$STATE_HASH"
  } >"$STATE_FILE"
}

# ask <NAME> <question> [default]: from the environment with --yes, else a question.
ask() {
  if [ "$OPT_YES" = yes ]; then
    eval "v=\${$1:-}"
    [ -n "$v" ] || v=${3:-}
    [ -n "$v" ] || fail "--yes needs $1 in the environment ($2)"
    printf '%s' "$v"
    return
  fi
  if [ -n "${3:-}" ]; then printf '%s [%s]: ' "$2" "$3" >&2; else printf '%s: ' "$2" >&2; fi
  IFS= read -r v || v=''
  [ -n "$v" ] || v=${3:-}
  [ -n "$v" ] || fail "$1 is required"
  printf '%s' "$v"
}

render() { # render <template> <out> with KIT_* values exported
  sh "$KIT_DIR/tooling/render.sh" "$KIT_DIR/docker/$1" "$2" || fail "rendering $1 failed"
}

env_value() { [ -f "$ENV_FILE" ] && sed -n "s/^$1=//p" "$ENV_FILE" | head -n 1; }

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

for f in "$KIT_DIR"/tooling/setup/steps/*.sh; do
  # shellcheck disable=SC1090
  . "$f"
done

if [ "$OPT_STATUS" = yes ]; then
  echo "mode: ${STATE_MODE:-(not chosen)}"
  for st in $STEPS; do
    eval "v=\${STATE_$st:-}"
    [ "$v" = done ] || v=pending
    printf '  %-9s %s\n' "$st" "$v"
  done
  exit 0
fi

if [ "$OPT_RESET" = yes ]; then
  if [ "$OPT_YES" != yes ]; then
    printf 'Remove .env, secrets/, the generated deploy files and the setup state? Data volumes stay. [y/N]: '
    IFS= read -r answer || answer=''
    case $answer in y | Y | yes) ;; *) echo 'setup: nothing removed'; exit 0 ;; esac
  fi
  rm -rf "$ENV_FILE" "$SECRETS" "$STATE_FILE" "$COMPOSE" "$DEPLOY_DIR/Caddyfile"
  echo 'setup: reset done; data volumes were not touched'
  exit 0
fi

if [ -n "$OPT_MODE" ]; then
  case $OPT_MODE in local-oidc | team) STATE_MODE=$OPT_MODE ;; *) fail "--mode must be local-oidc or team, not '$OPT_MODE'" ;; esac
fi
if [ -z "$STATE_MODE" ]; then
  [ "$OPT_YES" = yes ] && fail '--yes needs --mode local-oidc or --mode team on the first run'
  STATE_MODE=$(ask MODE 'Mode: local-oidc (this machine, test people) or team (real provider)' local-oidc)
  case $STATE_MODE in local-oidc | team) ;; *) fail "mode must be local-oidc or team, not '$STATE_MODE'" ;; esac
fi

RUN=$STEPS
if [ -n "$OPT_REDO" ]; then
  case " $STEPS " in *" $OPT_REDO "*) RUN=$OPT_REDO ;; *) fail "--redo takes one of: $STEPS" ;; esac
fi
for st in $RUN; do
  eval "v=\${STATE_$st:-}"
  if [ -z "$OPT_REDO" ] && [ "$v" = done ] && [ "$st" != kit ] && [ "$st" != check ]; then
    echo "== step $st (done)"
    continue
  fi
  echo "== step $st"
  "step_$st"
  eval "STATE_$st=done"
  [ "$st" = settings ] && STATE_HASH=$(sha256 "$ENV_FILE")
  state_save
done
exit 0
