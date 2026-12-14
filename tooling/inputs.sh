# Inputs of the offline image build, sourced by tasks.sh (same behaviour as inputs.ps1). docker_inputs prepares
# under .cache/docker, and sets PNPM_VERSION and STORE:
#   pnpm/pnpm-exe.linux-x64-musl-<version>.tgz   pnpm executable, checked against pnpm-lock.yaml's integrity
#   vendor/                                      Go modules (tooling/vendor.sh: checked against go.sum)
#   STORE                                        pnpm content store: the host's, or .cache/docker/pnpm-store/v11
# Each input comes from the host tool when it is there in the right version (npm; Go of the golang base image;
# pnpm of package.json's packageManager). Otherwise it is prepared in a throwaway container of the Dockerfile
# template's own pinned base image (node, golang), which needs network for that step only: npm pack from
# registry.npmjs.org, go mod download from proxy.golang.org against go.sum, pnpm fetch --frozen-lockfile. The
# image build itself stays offline. CONTAINER_INPUTS=yes (tasks docker -ContainerInputs, or
# KIT_CONTAINER_INPUTS=yes) uses containers even when the host has the tools. On Linux the containers run as
# the invoking user, so a later run on the host can reuse or replace what they wrote.
# Needs from tasks.sh: ROOT KIT_DIR KIT_DOCKERFILE KIT_MAIN_PACKAGE KIT_SLUG DOCKER CONTAINER_INPUTS run fail.

# base_image <name>: the pinned reference of the template's FROM <name>:... line.
base_image() { awk -v n="$1:" '$1 == "FROM" && index($2, n) == 1 { print $2; exit }' "$KIT_DIR/docker/$KIT_DOCKERFILE"; }

# host_tool <name>: on PATH as a tool of this system (under WSL, Windows tools below /mnt do not count).
host_tool() {
  [ "$CONTAINER_INPUTS" = yes ] && return 1
  p=$(command -v "$1" 2>/dev/null) || return 1
  case $p in /mnt/*) return 1 ;; esac
}

# mount_path <dir>: the path docker understands (Windows form under Git Bash).
mount_path() { case "$(uname -s)" in MINGW* | MSYS* | CYGWIN*) cygpath -m "$1" ;; *) printf '%s' "$1" ;; esac; }

# container <docker run arguments...>: a throwaway container; on Linux as the invoking user.
container() {
  user=''
  [ "$(uname -s)" = Linux ] && user="-u $(id -u):$(id -g)"
  # shellcheck disable=SC2086 # $user is empty or "-u <uid>:<gid>"
  run env MSYS_NO_PATHCONV=1 "$DOCKER" run --rm $user -e HOME=/tmp -e npm_config_update_notifier=false "$@"
}

docker_inputs() {
  cache="$ROOT/.cache/docker"
  mkdir -p "$cache/pnpm"
  PNPM_VERSION=$(sed -n 's/^ *"packageManager": *"pnpm@\([0-9.]*\)".*/\1/p' "$ROOT/package.json")
  [ -n "$PNPM_VERSION" ] || fail 'package.json needs "packageManager": "pnpm@<version>"'
  node_image=$(base_image node)
  go_image=$(base_image golang)
  [ -n "$node_image" ] && [ -n "$go_image" ] || fail "docker/$KIT_DOCKERFILE names no node or golang base image"
  go_version=$(printf '%s' "${go_image#golang:}" | sed 's/-.*//')

  # 1. pnpm executable
  pkg="@pnpm/exe.linux-x64-musl@$PNPM_VERSION"
  want=$(awk -v key="  '$pkg':" '$0 == key { getline; if (match($0, /sha512-[A-Za-z0-9+\/=]+/)) print substr($0, RSTART, RLENGTH); exit }' "$ROOT/pnpm-lock.yaml")
  [ -n "$want" ] || fail "pnpm-lock.yaml records no integrity for $pkg; run pnpm install on a development machine first"
  tgz="$cache/pnpm/pnpm-exe.linux-x64-musl-$PNPM_VERSION.tgz"
  if [ -f "$tgz" ]; then
    echo "tasks: pnpm executable: present ($tgz)"
  elif host_tool npm; then
    echo "tasks: pnpm executable: host npm $(npm --version) fetches $pkg from registry.npmjs.org"
    run npm pack "$pkg" --pack-destination "$cache/pnpm" --registry https://registry.npmjs.org/
  else
    echo "tasks: pnpm executable: container ${node_image%%@*} fetches $pkg from registry.npmjs.org"
    container -v "$(mount_path "$cache/pnpm"):/out" -w /out "$node_image" npm pack "$pkg" --registry https://registry.npmjs.org/
  fi
  got="sha512-$(openssl dgst -sha512 -binary "$tgz" | base64 | tr -d '\n')"
  if [ "$got" != "$want" ]; then
    rm -f "$tgz"
    fail "$tgz does not match the integrity in pnpm-lock.yaml ($got, want $want); the file was removed"
  fi

  # 2. Go modules: go mod vendor, plus cgo modules whose C sources sit outside Go package directories, copied
  # whole from the verified module cache (tooling/vendor.sh).
  host_go=''
  host_tool go && host_go=$(go env GOVERSION 2>/dev/null)
  if [ "$host_go" = "go$go_version" ]; then
    echo "tasks: Go modules: host go$go_version vendors from the module cache (offline)"
    run sh "$KIT_DIR/tooling/vendor.sh" "$cache/vendor" embedweb,webmcpkit_production "$KIT_MAIN_PACKAGE"
  else
    why='forced by -ContainerInputs'
    [ "$CONTAINER_INPUTS" = yes ] || why='no go on this machine'
    [ -n "$host_go" ] && why="host go is $host_go, the image builds with go$go_version"
    echo "tasks: Go modules: container ${go_image%%@*} downloads the modules in go.sum, then vendors them ($why)"
    volume="$KIT_SLUG-gomod"
    # The named volume keeps the module cache between runs; it starts out owned by root.
    if [ "$(uname -s)" = Linux ]; then
      run "$DOCKER" run --rm -v "$volume:/gomod" "$go_image" chown "$(id -u):$(id -g)" /gomod
    fi
    # go mod vendor replaces its output directory, so the parent is mounted. The app is read-only.
    container -v "$(mount_path "$ROOT"):/src:ro" -v "$(mount_path "$KIT_DIR"):/kit:ro" -v "$(mount_path "$cache"):/cache" \
      -v "$volume:/gomod" -w /src -e GOMODCACHE=/gomod -e GOCACHE=/tmp/gocache -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod \
      "$go_image" sh -c 'go mod download && GOPROXY=off sh /kit/tooling/vendor.sh /cache/vendor embedweb,webmcpkit_production "$1"' \
      vendor "$KIT_MAIN_PACKAGE"
  fi

  # 3. pnpm store with the website's packages (including the linux-musl bindings, see supportedArchitectures).
  host_pnpm=''
  host_tool pnpm && host_pnpm=$(pnpm --version 2>/dev/null)
  STORE=''
  if [ "$host_pnpm" = "$PNPM_VERSION" ]; then STORE=$(pnpm store path 2>/dev/null); fi
  if [ -n "$STORE" ] && [ -d "$STORE" ]; then
    echo "tasks: website packages: host pnpm $PNPM_VERSION, store $STORE"
  else
    why='forced by -ContainerInputs'
    [ "$CONTAINER_INPUTS" = yes ] || why='no pnpm on this machine'
    [ -n "$host_pnpm" ] && [ "$host_pnpm" != "$PNPM_VERSION" ] && why="host pnpm is $host_pnpm, package.json pins $PNPM_VERSION"
    [ "$host_pnpm" = "$PNPM_VERSION" ] && why='the host pnpm store does not exist'
    echo "tasks: website packages: container ${node_image%%@*} fetches pnpm-lock.yaml into $cache/pnpm-store ($why)"
    mkdir -p "$cache/pnpm-store"
    container -v "$(mount_path "$ROOT"):/src:ro" -v "$(mount_path "$cache/pnpm"):/pnpmexe:ro" \
      -v "$(mount_path "$cache/pnpm-store"):/store" -e CI=true "$node_image" sh -c 'set -e
        mkdir -p /tmp/pnpm /tmp/work
        tar -xzf "/pnpmexe/$1" -C /tmp/pnpm --strip-components=1
        cd /tmp/work
        cp /src/package.json /src/pnpm-lock.yaml /src/pnpm-workspace.yaml .
        if [ -f /src/.npmrc ]; then cp /src/.npmrc .; fi
        /tmp/pnpm/pnpm fetch --frozen-lockfile --store-dir /store
        # Links to the projects that used the store; this one is gone with the container (and BuildKit refuses
        # dangling links in a build context).
        rm -rf /store/v11/projects' fetch "$(basename "$tgz")"
    STORE="$cache/pnpm-store/v11"
    [ -d "$STORE" ] || fail "pnpm fetch did not create $STORE; the Dockerfile templates expect store version v11"
  fi
}
