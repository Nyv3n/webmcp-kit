#!/bin/sh
# Gate check: the app builds only on a clean webmcp-kit submodule exactly on the tag MANIFEST.md names.
# Same rules and messages as check-kit.ps1. Run from the app root: sh webmcp-kit/tooling/check-kit.sh
# The manifest is MANIFEST.md at the app root, or the relative path in KIT_MANIFEST of tasks.config.sh.
set -u
root=${1:-$(pwd)}
kit="$root/webmcp-kit"

stop() {
  printf 'check-kit: %s\n' "$1" >&2
  exit 1
}

[ -d "$kit" ] || stop "webmcp-kit/ is missing. Add the kit at a tag:
  git submodule add https://github.com/Nyv3n/webmcp-kit.git webmcp-kit
  git -C webmcp-kit checkout <tag>"
[ -e "$kit/.git" ] || stop "webmcp-kit/ is not initialised. Run:
  git submodule update --init webmcp-kit"
dirty=$(git -C "$kit" status --porcelain 2>&1) || stop "webmcp-kit/ is not a readable git checkout: $dirty"
[ -z "$dirty" ] || stop "webmcp-kit/ has local changes; the kit is changed only in its own repository:
$dirty
  git -C webmcp-kit status"
tag=$(git -C "$kit" describe --exact-match --tags HEAD 2>/dev/null) ||
  stop "webmcp-kit/ is not on a tag (apps pin tags only). Check out the tag MANIFEST.md names:
  git -C webmcp-kit checkout <tag>"
commit=$(git -C "$kit" rev-parse HEAD)

problems=''
add() { problems="$problems$1
"; }

manifest=''
if [ -f "$root/tasks.config.sh" ]; then
  manifest=$(
    set +u
    unset KIT_MANIFEST
    . "$root/tasks.config.sh" >/dev/null 2>&1
    printf '%s' "${KIT_MANIFEST:-}"
  )
fi
manifest=${manifest:-MANIFEST.md}
case "/$manifest/" in
  //* | */../* | /[A-Za-z]:*) stop "manifest path '$manifest' in tasks.config.sh (KIT_MANIFEST) must be relative to the app root and stay inside it, e.g. 'requirements/MANIFEST.md'" ;;
esac

row=''
[ -f "$root/$manifest" ] && row=$(grep -E '^\|[[:space:]]*`?webmcp-kit`?[[:space:]]*\|' "$root/$manifest" | head -n 1)
if [ -z "$row" ]; then
  add "$manifest has no row for the kit; add:
  | webmcp-kit | $tag | $commit | shared foundation |"
else
  mtag=$(printf '%s\n' "$row" | awk -F'|' '{ gsub(/[ `\t]/, "", $3); print $3 }')
  mcommit=$(printf '%s\n' "$row" | awk -F'|' '{ gsub(/[ `\t]/, "", $4); print $4 }')
  if [ "$mtag" != "$tag" ] || [ "$mcommit" != "$commit" ]; then
    add "$manifest lists webmcp-kit $mtag $mcommit, but the submodule is at $tag $commit; update the row or check out the listed tag"
  fi
fi

# shared <file> prints the file without the lines between "# app:begin" and "# app:end".
shared() { awk '/^[ \t]*# app:end/ { skip = 0 } !skip { print } /^[ \t]*# app:begin/ { skip = 1 }' "$1"; }
for f in .golangci.yml .editorconfig .gitattributes; do
  theirs="$kit/tooling/$f"
  [ -f "$theirs" ] || continue
  if [ ! -f "$root/$f" ]; then
    add "$f is missing; copy webmcp-kit/tooling/$f to the app root"
    continue
  fi
  if [ "$f" = .golangci.yml ]; then
    a=$(shared "$root/$f" | od -An -c)
    b=$(shared "$theirs" | od -An -c)
    where=' outside the "# app:begin" / "# app:end" block'
  else
    a=$(od -An -c "$root/$f")
    b=$(od -An -c "$theirs")
    where=''
  fi
  [ "$a" = "$b" ] || add "$f differs from webmcp-kit/tooling/$f$where; copy the kit's file and keep app rules inside the app block"
done

[ -z "$problems" ] || stop "$problems"

# Warning only: without the kit commands in go.mod's tool block, go mod vendor leaves them out and the image
# build (-mod=vendor) cannot build devidp.
if [ -f "$root/go.mod" ]; then
  missing=''
  for cmd in designcheck devidp; do
    p="github.com/Nyv3n/webmcp-kit/cmd/$cmd"
    tr -d '\r' <"$root/go.mod" | grep -Eq "^[[:space:]]*(tool[[:space:]]+)?$p[[:space:]]*(//.*)?$" || missing="$missing${missing:+, }$p"
  done
  [ -z "$missing" ] || printf 'check-kit: warning: go.mod has no tool line for %s; without it go mod vendor leaves the command out and the image build (-mod=vendor) fails. Add the block of webmcp-kit/starter/go.mod:\n  tool (\n\tgithub.com/Nyv3n/webmcp-kit/cmd/designcheck\n\tgithub.com/Nyv3n/webmcp-kit/cmd/devidp\n  )\n' "$missing" >&2
fi
echo "check-kit: ok (webmcp-kit $tag, $commit)"
