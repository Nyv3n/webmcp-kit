#!/bin/sh
# Renders a webmcp-kit template: render.sh <template> [<out>] (stdout without <out>).
# Same syntax and result as render.ps1:
#   {{KEY}}                       value of the environment variable KIT_<KEY> (an error when unset)
#   {{#if KEY=a,b}} ... {{/if}}   lines kept only when KIT_<KEY> equals one of the values; blocks nest
# The app's tasks.config.sh defines the KIT_* values; export them (set -a) before calling.
set -eu
[ $# -ge 1 ] || {
  echo "usage: render.sh <template> [<out>]" >&2
  exit 2
}
tmpl=$1
out=${2:-}
name=$(basename "$tmpl")

result=$(awk -v name="$name" '
function fail(msg) { print name ":" NR ": " msg > "/dev/stderr"; bad = 1; exit 1 }
function value(key) {
  if (!(("KIT_" key) in ENVIRON)) fail("no value for " key " (set KIT_" key ")")
  return ENVIRON["KIT_" key]
}
BEGIN { depth = 0; active = 1; bad = 0 }
{
  line = $0
  sub(/\r$/, "", line)
  if (line ~ /^[ \t]*\{\{#if [A-Z][A-Z0-9_]*=[^}]+\}\}[ \t]*$/) {
    s = line
    sub(/^[ \t]*\{\{#if /, "", s)
    sub(/\}\}[ \t]*$/, "", s)
    eq = index(s, "=")
    v = value(substr(s, 1, eq - 1))
    n = split(substr(s, eq + 1), list, ",")
    hit = 0
    for (i = 1; i <= n; i++) if (list[i] == v) hit = 1
    stack[++depth] = active
    active = active && hit
    next
  }
  if (line ~ /^[ \t]*\{\{\/if\}\}[ \t]*$/) {
    if (depth == 0) fail("{{/if}} without {{#if}}")
    active = stack[depth--]
    next
  }
  if (!active) next
  res = ""
  while (match(line, /\{\{[A-Z][A-Z0-9_]*\}\}/)) {
    res = res substr(line, 1, RSTART - 1) value(substr(line, RSTART + 2, RLENGTH - 4))
    line = substr(line, RSTART + RLENGTH)
  }
  print res line
}
END {
  if (bad) exit 1
  if (depth > 0) { print name ": {{#if}} without {{/if}}" > "/dev/stderr"; exit 1 }
}' "$tmpl")

case $result in
  *'{{'*)
    echo "$name: the rendered output still contains '{{'" >&2
    exit 1
    ;;
esac

if [ -n "$out" ]; then
  mkdir -p "$(dirname "$out")"
  printf '%s\n' "$result" >"$out"
else
  printf '%s\n' "$result"
fi
