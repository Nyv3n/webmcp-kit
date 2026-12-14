#!/bin/sh
# Vendors the Go modules of an app for the offline image build: vendor.sh <out-dir> <tags> [package...],
# run from the app root (<tags> may be empty; packages default to ./...). Same behaviour as vendor.ps1:
# `go mod vendor -o <out-dir>`, then every module that provides a cgo package (linux/amd64) and has a C, C++,
# assembly or header file that vendor/ lacks (go mod vendor drops directories without Go files) is copied whole
# from the module cache, after `go mod verify` has checked the cache against go.sum. Nothing is fetched.
set -u
[ $# -ge 2 ] || { echo 'usage: vendor.sh <out-dir> <tags> [package...]' >&2; exit 2; }
out=$1
tags=$2
shift 2
[ $# -gt 0 ] || set -- ./...

fail() {
  printf 'vendor: %s\n' "$1" >&2
  exit 1
}

# The module cache is the source of truth here, also when the app has its own vendor/.
export GOFLAGS=-mod=mod
go mod vendor -o "$out" || fail "go mod vendor -o $out failed"

# posix <dir>: Windows drive paths from a Windows go binary as forward-slash paths.
posix() { case $1 in [A-Za-z]:\\*) printf '%s' "$1" | tr '\\' '/' ;; *) printf '%s' "$1" ;; esac; }

# Modules (other than the app) that provide a cgo package to the image build, as "<path> <dir>".
fmt='{{if and .CgoFiles .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Dir}}{{end}}{{end}}'
listed=$(GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go list -e -deps ${tags:+-tags "$tags"} -f "$fmt" "$@") ||
  fail "go list -deps $* failed"
whole=$(printf '%s\n' "$listed" | sed '/^$/d' | sort -u | while IFS=' ' read -r path dir; do
  dir=$(posix "$dir")
  if [ ! -d "$dir" ]; then
    printf '!%s\n' "$path"
    continue
  fi
  missing=$(cd "$dir" && find . -type f \( -iname '*.c' -o -iname '*.cc' -o -iname '*.cpp' -o -iname '*.cxx' \
    -o -iname '*.h' -o -iname '*.hh' -o -iname '*.hpp' -o -iname '*.hxx' -o -iname '*.inc' -o -iname '*.m' \
    -o -iname '*.s' -o -iname '*.sx' -o -iname '*.f' -o -iname '*.for' -o -iname '*.f90' -o -iname '*.syso' \) |
    while IFS= read -r f; do [ -f "$out/$path/$f" ] || { echo "$f"; break; }; done)
  if [ -n "$missing" ]; then printf '%s %s\n' "$path" "$dir"; fi
done)
nodir=$(printf '%s\n' "$whole" | sed -n 's/^!//p' | head -n 1)
[ -z "$nodir" ] || fail "module $nodir has no directory in the module cache; run go mod download on the host"
[ -n "$whole" ] || exit 0

verify=$(go mod verify 2>&1) || fail "go mod verify failed: the module cache does not match go.sum, nothing was copied.
$verify
  Fix: go clean -modcache, then go mod download (checked against go.sum)"
printf '%s\n' "$whole" | while IFS=' ' read -r path dir; do
  mkdir -p "$out/$path" && chmod -R u+w "$out/$path" && cp -R "$dir/." "$out/$path/" && chmod -R u+w "$out/$path" || exit 1
  echo "vendor: copied $path whole from the module cache (cgo sources outside its Go package directories)"
done || fail 'copying from the module cache failed'
exit 0
