#!/bin/sh
# Task runner shared by every app on webmcp-kit: tasks.sh <target> [args], run from the app root.
# Apps call it through a thin scripts/dev.sh and describe themselves in tasks.config.sh (KIT_NAME, KIT_SLUG,
# KIT_ENV_PREFIX, KIT_BINARY, KIT_MAIN_PACKAGE, KIT_WEB_DIR, KIT_PORT, KIT_COMPOSE_FILE, KIT_DOCKERFILE,
# KIT_MEM_LIMIT, KIT_GO_MEM_LIMIT, KIT_EXTRA_COPY, KIT_EXTRA_RUNTIME_COPY, KIT_EXTRA_TARGETS with a function
# target_<name> per app target). Same targets and behaviour as tasks.ps1; every target runs offline.
set -u
KIT_DIR=$(cd "$(dirname "$0")/.." && pwd)
ROOT=$(pwd)
TARGET=${1:-}
[ $# -gt 0 ] && shift

KIT_TARGETS='all build test bench lint fmt web web-check web-test serve devidp docker docker-up demo designcheck check-kit'

fail() {
  printf 'tasks: %s\n' "$1" >&2
  exit "${2:-1}"
}

[ -f "$ROOT/tasks.config.sh" ] || fail "no tasks.config.sh in $ROOT (copy it from webmcp-kit/starter)" 2
set -a
# shellcheck disable=SC1091
. "$ROOT/tasks.config.sh"
set +a
for t in ${KIT_EXTRA_TARGETS:-}; do
  for k in $KIT_TARGETS; do
    if [ "$t" = "$k" ] && [ "$t" != demo ]; then
      fail "app target '$t' in tasks.config.sh would replace the kit target of that name; rename it" 2
    fi
  done
done

describe() {
  case $1 in
    all) echo 'check-kit, fmt -Check, lint, test, web-check, web-test, designcheck' ;;
    build) echo 'web, then the Go binary into bin/' ;;
    test) echo 'go test ./... (with -race where cgo and a C compiler are present)' ;;
    bench) echo 'benchmarks, results in bin/bench.txt' ;;
    lint) echo 'golangci-lint with the shared .golangci.yml' ;;
    fmt) echo 'gofmt -s and the pinned Prettier; fmt -Check only reports' ;;
    web) echo 'build the web package' ;;
    web-check) echo 'svelte-check with the shared options' ;;
    web-test) echo 'vitest run' ;;
    serve) echo 'build, then run the binary with .env against devidp (own terminal tab)' ;;
    devidp) echo 'run the development identity provider (own terminal tab)' ;;
    docker) echo 'check-kit, then build the image from pinned bases (-Devidp: also the devidp image)' ;;
    docker-up) echo 'docker compose up -d with the generated compose file (own terminal tab for logs)' ;;
    demo) echo 'app-defined demo data (target_demo); default: no demo' ;;
    designcheck) echo 'the design check with design.config.json' ;;
    check-kit) echo 'gate check: kit submodule clean, on the tag the manifest names, shared config unchanged' ;;
    *) echo 'app target' ;;
  esac
}
show_targets() {
  echo 'usage: scripts/dev.sh <target> [args]'
  echo 'targets:'
  for k in $KIT_TARGETS; do printf '  %-12s %s\n' "$k" "$(describe "$k")"; done
  for k in ${KIT_EXTRA_TARGETS:-}; do [ "$k" = demo ] || printf '  %-12s %s\n' "$k" "$(describe "$k")"; done
}
known=no
for k in $KIT_TARGETS ${KIT_EXTRA_TARGETS:-}; do [ "$k" = "$TARGET" ] && known=yes; done
if [ -z "$TARGET" ] || [ "$known" = no ]; then
  [ -n "$TARGET" ] && echo "tasks: unknown target '$TARGET'"
  show_targets
  exit 2
fi

# Offline build environment for every target.
export GOTOOLCHAIN=local GOPROXY=off
if [ -d "$ROOT/vendor" ]; then export GOFLAGS=-mod=vendor; else export GOFLAGS=-mod=mod; fi
WEB="$ROOT/$KIT_WEB_DIR"
DOCKER=${KIT_DOCKER:-docker}
EXE=''
case "$(uname -s)" in MINGW* | MSYS* | CYGWIN*) EXE='.exe' ;; esac

run() {
  "$@" || fail "$* failed (exit $?)" $?
}
own_tab() { echo "tasks: $1 runs until stopped; start it in its own terminal tab (Ctrl-C stops it)." >&2; }

pinned() { # pinned <package>: the exact version in the kit's web/package.json
  sed -n "s/^ *\"$1\": *\"\([^\"]*\)\".*/\1/p" "$KIT_DIR/web/package.json" | head -n 1
}
installed() { # installed <package>: the version in the app's web node_modules
  f="$WEB/node_modules/$1/package.json"
  [ -f "$f" ] && sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' "$f" | head -n 1
}

prettier() { # prettier --check|--write
  for p in prettier prettier-plugin-svelte; do
    want=$(pinned "$p")
    have=$(installed "$p" || true)
    [ "$have" = "$want" ] || fail "$p $want (pinned by the kit) is required in $KIT_WEB_DIR/node_modules, found ${have:-none}; add it as an exact devDependency and run pnpm install --frozen-lockfile"
  done
  (cd "$WEB" && node node_modules/prettier/bin/prettier.cjs "$1" --config "$KIT_DIR/tooling/.prettierrc.json" \
    --plugin prettier-plugin-svelte --no-error-on-unmatched-pattern --log-level warn \
    'src/**/*.{svelte,ts,js,css,json,html}' 'tests/**/*.{svelte,ts,js}' '*.{ts,js,html}')
}

go_files() {
  go list -f '{{.Dir}}' ./... 2>/dev/null | while IFS= read -r d; do
    for f in "$d"/*.go; do [ -f "$f" ] && printf '%s\n' "$f"; done
  done
}

fmt() { # fmt [-Check]
  files=$(go_files)
  bad=''
  if [ -n "$files" ]; then
    if [ "${1:-}" = -Check ]; then
      # shellcheck disable=SC2086
      bad=$(echo "$files" | tr '\n' '\0' | xargs -0 gofmt -s -l)
    else
      echo "$files" | tr '\n' '\0' | xargs -0 gofmt -s -w || fail 'gofmt failed'
    fi
  fi
  web=0
  if [ -f "$WEB/package.json" ]; then
    if [ "${1:-}" = -Check ]; then prettier --check || web=1; else prettier --write || web=1; fi
  fi
  [ -z "$bad" ] || printf 'gofmt: not formatted:\n%s\n' "$bad"
  if [ -n "$bad" ] || [ "$web" -ne 0 ]; then fail 'formatting differs; run: scripts/dev.sh fmt'; fi
}

go_test() {
  if [ "$(go env CGO_ENABLED)" = 1 ] && command -v "$(go env CC)" >/dev/null 2>&1; then
    run go test -race ./...
  else
    run go test ./...
  fi
}

svelte_check() {
  cfg="$KIT_DIR/tooling/svelte-check.config.json"
  tsconfig=$(sed -n 's/^ *"tsconfig": *"\([^"]*\)".*/\1/p' "$cfg")
  threshold=$(sed -n 's/^ *"threshold": *"\([^"]*\)".*/\1/p' "$cfg")
  set -- --tsconfig "$tsconfig" --threshold "$threshold"
  grep -q '"failOnWarnings": *true' "$cfg" && set -- "$@" --fail-on-warnings
  run pnpm --dir "$WEB" exec svelte-check "$@"
}

build() {
  run pnpm --dir "$WEB" run build
  mkdir -p "$ROOT/bin"
  run go build -trimpath -tags embedweb,webmcpkit_production -o "bin/$KIT_BINARY$EXE" "$KIT_MAIN_PACKAGE"
}

check_kit() { sh "$KIT_DIR/tooling/check-kit.sh" "$ROOT"; }

integrity() { # integrity <package@version>: the sha512 integrity recorded in pnpm-lock.yaml
  awk -v key="  '$1':" '$0 == key { getline; if (match($0, /sha512-[A-Za-z0-9+\/=]+/)) print substr($0, RSTART, RLENGTH); exit }' "$ROOT/pnpm-lock.yaml"
}

docker_inputs() {
  cache="$ROOT/.cache/docker"
  mkdir -p "$cache/pnpm"
  PNPM_VERSION=$(sed -n 's/^ *"packageManager": *"pnpm@\([0-9.]*\)".*/\1/p' "$ROOT/package.json")
  [ -n "$PNPM_VERSION" ] || fail 'package.json needs "packageManager": "pnpm@<version>"'
  pkg="@pnpm/exe.linux-x64-musl@$PNPM_VERSION"
  want=$(integrity "$pkg")
  [ -n "$want" ] || fail "pnpm-lock.yaml records no integrity for $pkg; run pnpm install on the host first"
  tgz="$cache/pnpm/pnpm-exe.linux-x64-musl-$PNPM_VERSION.tgz"
  if [ ! -f "$tgz" ]; then
    echo "tasks: fetching $pkg from registry.npmjs.org (checked against pnpm-lock.yaml)"
    run npm pack "$pkg" --pack-destination "$cache/pnpm" --registry https://registry.npmjs.org/
  fi
  got="sha512-$(openssl dgst -sha512 -binary "$tgz" | base64 | tr -d '\n')"
  if [ "$got" != "$want" ]; then
    rm -f "$tgz"
    fail "$tgz does not match the integrity in pnpm-lock.yaml ($got, want $want); the file was removed"
  fi
  # go mod vendor, plus cgo modules whose C sources sit outside Go package directories, copied whole from the
  # verified module cache (tooling/vendor.sh).
  run sh "$KIT_DIR/tooling/vendor.sh" "$cache/vendor" embedweb,webmcpkit_production "$KIT_MAIN_PACKAGE"
  STORE=$(pnpm store path)
  [ -d "$STORE" ] || fail "pnpm store $STORE not found; run pnpm install --frozen-lockfile first"
}

docker_build() {
  check_kit || exit $?
  docker_inputs
  dockerfile="$ROOT/.cache/docker/Dockerfile"
  sh "$KIT_DIR/tooling/render.sh" "$KIT_DIR/docker/$KIT_DOCKERFILE" "$dockerfile" || fail 'rendering the Dockerfile failed'
  set -- buildx build --platform linux/amd64 --load -f "$dockerfile" \
    --build-context "vendor=$ROOT/.cache/docker/vendor" --build-context "pnpmexe=$ROOT/.cache/docker/pnpm" \
    --build-context "pnpmstore=$STORE" --build-arg "PNPM_VERSION=$PNPM_VERSION"
  run "$DOCKER" "$@" -t "$KIT_SLUG:local" .
  if [ "$WITH_DEVIDP" = yes ]; then run "$DOCKER" "$@" --target devidp -t "$KIT_SLUG-devidp:local" .; fi
}

WITH_DEVIDP=no
for a in "$@"; do [ "$a" = -Devidp ] && WITH_DEVIDP=yes; done

case $TARGET in
  all)
    check_kit || exit $?
    fmt -Check
    run golangci-lint run ./...
    go_test
    svelte_check
    run pnpm --dir "$WEB" exec vitest run --passWithNoTests
    run go run github.com/Nyv3n/webmcp-kit/cmd/designcheck -config design.config.json
    ;;
  build) build ;;
  test) go_test ;;
  bench)
    mkdir -p "$ROOT/bin"
    go test -run='^$' -bench=. -benchmem ./... | tee "$ROOT/bin/bench.txt"
    ;;
  lint) run golangci-lint run ./... ;;
  fmt) fmt "${1:-}" ;;
  web) run pnpm --dir "$WEB" run build ;;
  web-check) svelte_check ;;
  web-test) run pnpm --dir "$WEB" exec vitest run --passWithNoTests ;;
  serve)
    own_tab serve
    build
    if [ -f "$ROOT/.env" ]; then
      while IFS= read -r line; do
        case $line in "$KIT_ENV_PREFIX"*=*) export "${line?}" ;; esac
      done <"$ROOT/.env"
    fi
    : "${KIT_LISTEN:=127.0.0.1:$KIT_PORT}"
    eval "[ -n \"\${${KIT_ENV_PREFIX}LISTEN_ADDR:-}\" ] || export ${KIT_ENV_PREFIX}LISTEN_ADDR=$KIT_LISTEN"
    eval "[ -n \"\${${KIT_ENV_PREFIX}DATA_DIR:-}\" ] || export ${KIT_ENV_PREFIX}DATA_DIR=\"$ROOT/.data\""
    [ -f "$ROOT/secrets/oidc_client_secret" ] && export "${KIT_ENV_PREFIX}OIDC_CLIENT_SECRET_FILE=$ROOT/secrets/oidc_client_secret"
    [ -f "$ROOT/secrets/admin_token" ] && export "${KIT_ENV_PREFIX}ADMIN_TOKEN_FILE=$ROOT/secrets/admin_token"
    exec "$ROOT/bin/$KIT_BINARY$EXE" serve
    ;;
  devidp)
    own_tab devidp
    run go run github.com/Nyv3n/webmcp-kit/cmd/devidp -prefix "${KIT_ENV_PREFIX%_}" \
      -client "$KIT_SLUG:dev-secret:http://127.0.0.1:$KIT_PORT/auth/callback" "$@"
    ;;
  docker) docker_build ;;
  docker-up)
    run "$DOCKER" compose -f "$KIT_COMPOSE_FILE" --env-file .env up -d
    echo "tasks: logs: docker compose -f $KIT_COMPOSE_FILE logs -f (in its own terminal tab)"
    ;;
  demo)
    case " ${KIT_EXTRA_TARGETS:-} " in
      *' demo '*) target_demo "$@" ;;
      *) echo 'no demo' ;;
    esac
    ;;
  designcheck) run go run github.com/Nyv3n/webmcp-kit/cmd/designcheck -config design.config.json ;;
  check-kit) check_kit ;;
  *) "target_$TARGET" "$@" ;;
esac
