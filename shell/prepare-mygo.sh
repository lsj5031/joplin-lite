#!/usr/bin/env bash
# Materialize the pinned dependency and apply our tracked upstream patches.
# Never edit the shared Go module cache or overwrite an existing local copy.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$PWD"
version="v0.11.1"
patches=(
  "$root/shell/patches/mygo-list-estimate.patch"
  "$root/shell/patches/mygo-tooltip-modal.patch"
  "$root/shell/patches/mygo-linked-images.patch"
  "$root/shell/patches/mygo-link-underline.patch"
  "$root/shell/patches/mygo-outline-prefix-item.patch"
  "$root/shell/patches/mygo-uicheck-debug.patch"
  "$root/shell/patches/mygo-token-scale.patch"
  "$root/shell/patches/mygo-label-ink-align.patch"
  "$root/shell/patches/mygo-state-scale.patch"
  "$root/shell/patches/mygo-r3-fixes.patch"
  "$root/shell/patches/mygo-r4-textscale.patch"
  "$root/shell/patches/mygo-r5-preview-groups.patch"
  "$root/shell/patches/mygo-r9-menu-recipe.patch"
  "$root/shell/patches/mygo-input-inset.patch"
  "$root/shell/patches/mygo-scroll-append.patch"
  "$root/shell/patches/mygo-glass-chrome.patch"
  "$root/shell/patches/mygo-tooltip-below-clamp.patch"
  "$root/shell/patches/mygo-floating-shadow.patch"
)
dest="$root/tmp/mygo-patched"
stamp="$version:$(git hash-object "${patches[@]}")"
export GOTOOLCHAIN="${GOTOOLCHAIN:-go1.27.3}"

if [ -e "$dest" ]; then
  if [ -f "$dest/.joplin-patch" ] &&
     [ "$(cat "$dest/.joplin-patch")" = "$stamp" ]; then
    ok=1
    check="$(mktemp -d "${TMPDIR:-/tmp}/mygo-check.XXXXXX")"
    cp -R "$dest/." "$check/"
    for ((i = ${#patches[@]} - 1; i >= 0; i--)); do
      git -C "$check" apply --reverse "${patches[$i]}" || ok=0
      [ "$ok" = 1 ] || break
    done
    rm -rf -- "$check"
    [ "$ok" = 1 ] && exit 0
  fi
  echo "MyGO copy is stale or modified: $dest" >&2
  echo "Move it aside, then rerun bash shell/prepare-mygo.sh. It was not overwritten." >&2
  exit 1
fi

go mod download "github.com/egoist/mygo@$version"
source="$(go list -m -f '{{.Dir}}' "github.com/egoist/mygo@$version")"
if [ -z "$source" ]; then
  echo "Cannot locate MyGO $version in the module cache." >&2
  exit 1
fi
mkdir -p "$root/tmp"
stage="$(mktemp -d "$root/tmp/mygo-prepare.XXXXXX")"
trap 'if [ -n "$stage" ]; then rm -rf -- "$stage"; fi' EXIT
cp -R "$source/." "$stage/"
chmod -R u+w "$stage"
git -C "$stage" init -q
for p in "${patches[@]}"; do
  git -C "$stage" apply --check "$p"
  git -C "$stage" apply "$p"
done
printf '%s\n' "$stamp" > "$stage/.joplin-patch"
mv "$stage" "$dest"
stage=""
echo "Prepared MyGO $version with preview row estimates, the modal tooltip fix, inline images, underlined links, the uicheck layout tree export, token-scale controls, ink-centred label icons, the shared state scale, the Round 3 input, Markdown and debug-tree fixes, the Round 4 macOS Text Size preference, the Round 5 preview-group accessibility fix, the input inset clip, the steady scroll extent for appending rows, the below-first height-clamped tooltips, and the one raised shadow on glass menus and tooltips."
