#!/usr/bin/env bash
# Runs the UI check: the rules of uicheck-rules.md over the app's own layout
# tree, at 3 sizes x 2 themes x every state the harness can reach.
#
#   bash shell/uicheck.sh            # full sweep: report, images, sheets, diffs
#   bash shell/uicheck.sh --fast     # layout tree only, no images, under 10s
#   bash shell/uicheck.sh --update   # accept the current images as the baseline
#
# Writes tmp/uicheck/report.md, tmp/uicheck/<size>/<theme>/<state>.png,
# tmp/uicheck/sheet-<size>.png and tmp/uicheck/diff/.
# A rule of severity E stops the build: the script exits 1 when one fails.
set -euo pipefail
cd "$(dirname "$0")/.."

fast=0
update=0
for arg in "$@"; do
  case "$arg" in
    --fast) fast=1 ;;
    --update) update=1 ;;
    -h|--help) sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

out="${UICHECK_DIR:-$PWD/tmp/uicheck}"
rm -rf "$out/diff"
mkdir -p "$out"
export UICHECK_DIR="$out" UICHECK_FAST="$fast" UICHECK_UPDATE="$update"

bash shell/prepare-mygo.sh

start=$(date +%s)
set +e
( cd shell && go test -tags uicheck -run TestUICheck -count=1 -v . ) 2>&1 | grep -E "^(=== RUN|--- (PASS|FAIL)|    [a-z_]+_test\.go|ok|FAIL|panic)" | grep -v "=== RUN" | tail -30
status=${PIPESTATUS[0]}
set -e
elapsed=$(( $(date +%s) - start ))

if [ ! -f "$out/summary.txt" ]; then
  echo "uicheck: the harness did not write $out/summary.txt (exit $status)" >&2
  exit 1
fi
summary=$(cat "$out/summary.txt")
echo "uicheck: $summary (${elapsed}s)"
echo "report: $out/report.md"
[ "$fast" = 1 ] || echo "sheets: $out/sheet-*.png   diffs: $out/diff/"

e=$(sed -n 's/^E=\([0-9]*\).*/\1/p' "$out/summary.txt")
if [ "$status" -ne 0 ]; then
  echo "uicheck: the harness failed" >&2
  exit "$status"
fi
if [ "${e:-0}" -gt 0 ]; then
  echo "uicheck: $e rule failures of severity E stop the build" >&2
  exit 1
fi
