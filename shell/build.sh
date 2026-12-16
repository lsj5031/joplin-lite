#!/usr/bin/env bash
# Builds the native desktop app. There is no frontend build step and no
# embedded SPA: the window is drawn by mygo/ui.
set -euo pipefail
cd "$(dirname "$0")/.."

bash shell/prepare-mygo.sh
cd shell

# A desktop app must not open a console window when it is double-clicked. The
# icon and version block come from rsrc_windows_amd64.syso, which go build
# embeds automatically; regenerate it with shell/winres.sh after changing the
# icon or the version.
VERSION="${VERSION:-0.8.0}"
LDFLAGS="-s -w -X github.com/egoist/mygo.production=1 -X main.appVersion=$VERSION"
if [ "$(go env GOOS)" = "windows" ]; then
  LDFLAGS="-H=windowsgui $LDFLAGS"
fi

CGO_ENABLED=0 GOTOOLCHAIN="${GOTOOLCHAIN:-go1.27.3}" go build -trimpath -tags "mygo_noinspector s3" \
  -ldflags="$LDFLAGS" -o "${OUT:-../tmp/Joplin Lite.exe}" .
