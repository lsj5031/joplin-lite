#!/usr/bin/env bash
# Run from the repository root with at least two commits of history.
set -euo pipefail
workflow=.github/workflows/release.yml
# Exercise the workflow's Bash directly, without invoking any release commands.
step() {
  awk -v name="$1" '
    index($0, name) { found=1 }
    found && /run: \|/ { body=1; next }
    body && !/^          / { exit }
    body { sub(/\r$/, ""); print substr($0, 11) }
  ' "$workflow"
}
resolve=$(step 'id: resolve')
guard=$(step 'name: Verify release tag')
[[ -n "$resolve" && -n "$guard" ]]
[[ $(grep -Fc 'ref: ${{ needs.meta.outputs.commit }}' "$workflow") == 2 ]]

main=$(git rev-parse HEAD)
source_commit=$(git rev-parse HEAD^)
objects=$(git rev-parse --git-path objects)
fixture=$(mktemp -d .github/release-test.XXXXXX)
trap 'rm -rf "$fixture"' EXIT
git init -q --bare "$fixture"
export GIT_DIR="$fixture" GITHUB_OUTPUT="$fixture/output"
export GIT_ALTERNATE_OBJECT_DIRECTORIES="$(cd "$objects" && pwd -P)"
git update-ref refs/remotes/origin/main "$main"
git update-ref refs/tags/v1.2.3 "$source_commit"
git update-ref HEAD "$source_commit"
export VERSION=1.2.3 REQUESTED_REF='' GITHUB_EVENT_NAME=workflow_dispatch
bash -ec "$resolve"
grep -qx "commit=$source_commit" "$GITHUB_OUTPUT"
REQUESTED_REF="$source_commit" bash -ec "$resolve"
if REQUESTED_REF=main bash -ec "$resolve" &>/dev/null; then exit 1; fi
if VERSION=missing bash -ec "$resolve" &>/dev/null; then exit 1; fi
GITHUB_EVENT_NAME=push GITHUB_REF_NAME=v1.2.3 GITHUB_SHA="$source_commit" bash -ec "$resolve"
export BUILD_COMMIT="$source_commit"
bash -ec "$guard"
git update-ref HEAD "$main"
if bash -ec "$guard" &>/dev/null; then exit 1; fi
echo 'Release revision checks passed'
