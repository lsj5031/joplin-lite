# Desktop app (native)

A native window drawn by MyGO `ui` over `service/`, with the clipper/Data API
running **in the same process**. There is no embedded SPA, no WebView2 process,
no Node runtime at run time, and no localhost port contract between the UI and
the API: the shell binds the configured address before opening the window and
calls `service/` directly.

## Build

Requirements: Go 1.27+ (the module pins `go1.27.3`; `GOTOOLCHAIN=auto` fetches
it). No frontend toolchain is needed for the app.

```sh
bash shell/build.sh              # -> tmp/Joplin Lite.exe
```

The script first prepares our pinned, patched MyGO copy (see
[`patches/README.md`](patches/README.md)), then runs `go build` with
`-trimpath`, `-s -w`, `mygo_noinspector`, and MyGO's production flag, plus
`-H=windowsgui` when the target is Windows so double-clicking the executable
does not open a console window. There is no `npm` step and nothing is staged
for `go:embed`. `OUT` overrides the build output path; relative paths are
resolved from `shell/`. Packaging scripts use that same output path.

Before running Go commands directly in the separate shell module:

```sh
bash shell/prepare-mygo.sh       # from the repository root; requires Git
cd shell
CGO_ENABLED=0 go test ./...
```

### macOS app bundle

```sh
bash shell/bundle.sh    # -> tmp/Joplin Lite.app
```

This wraps the same binary with an `Info.plist` (`com.joplinlite.desktop`),
`app-icon.icns`, and `LICENSE`/`NOTICE`/`OFL.txt` under `Contents/Resources/licenses/`.
The bundle is the package and supplies the icon; the Go code no longer calls
`Dock.SetIcon`.

### UI check

The UI check runs the rules of `uicheck-rules.md` over the app's own layout
tree, not over guesses from pixels. It lays out every screen the harness can
reach at three sizes and two themes, reads each frame as a tree of boxes,
padding, type, colours and clipping, and reports every failure with the rule
id, the screen, the size, the theme, the node, the measured value and the
threshold. `space/inset-symmetry` checks top-vs-side inner padding and leading
text on the side inset, with explicit allowlisted list rows and dense controls.
`space/surface-padding` locks the measured padding table of the note card, note
and rail rows, reading column, meta bar, search field, settings sheets, menus
and command palette.
`scroll/paged-no-button` and `scroll/paged-live` cover the paged note list: no
Load more button or loading row, an early preload, a held top row and an extent
that never shrinks on append.

```sh
bash shell/uicheck.sh            # report, one image per state, sheets, diffs
bash shell/uicheck.sh --fast     # the layout tree only, no images, under 10s
bash shell/uicheck.sh --update   # accept the current images as the baseline
```

Output goes to `tmp/uicheck/`: `report.md` with a count per rule, one image per
state at `<size>/<theme>/<state>.png`, a contact sheet per size, and `diff/`
with the pixel differences against the accepted baseline. A rule of severity
E stops the build: the script exits 1 when one fails.

MyGO exports the tree only under the `uicheck` build tag, through
`shell/patches/mygo-uicheck-debug.patch`, so the app is unchanged. The report's
`unmeasured` rows are rules this first version cannot check from one frame;
each says in one line what is missing.

### Windows packaging

```sh
bash shell/package-windows.sh   # -> tmp/Joplin-Lite-0.8.0-windows-amd64.zip
```

The zip holds `Joplin Lite.exe` (GUI subsystem: double-clicking opens no
console), `LICENSE`, `NOTICE`, `OFL.txt` and a short `README.txt`. The executable's icon
and version block come from `shell/rsrc_windows_amd64.syso`, which `go build`
embeds automatically; the icon is the same 512 px artwork the macOS bundle
uses, and it is resource `#1` because MyGO loads that for the
window class (title bar and taskbar). `bash shell/winres.sh` (go-winres
v0.3.3, `VERSION` defaults to `0.8.0`) rebuilds it in two steps:
`go run ./tools/icongen` writes `assets/icons/app-icon.ico` with a 16, 32, 48
and 256 pixel entry from the 512 px PNG — one image per size Windows asks for,
rather than letting Windows scale a single 256 px image — and go-winres packs
that icon plus the version block into the `.syso`. Commit both files after
changing the artwork or the version. There is no manifest on purpose: the app
sets per-monitor-v2 DPI awareness itself, and a manifest declaring a DPI mode
would override that and blur the window on a scaled display.

The zip is the intended Windows package: the app is portable by decision, with
no installer and no uninstaller. Nothing is written next to the executable —
the vault lives in `%USERPROFILE%\.local\share\gojoplin`. The only registry
write is the per-user `joplin://` association above, made on every start.
Without an explicit config, remembered launch selection, `GOJOPLIN_CONFIG_PATH`,
or an existing `~/.config/go-joplin/config.yaml`, the app creates its own
empty `{}` config at `os.UserConfigDir()/joplin-lite/config.json`
(`%AppData%\joplin-lite\config.json` on Windows). Official Joplin's
`settings.json` is selected only explicitly with `-config` or a remembered
launch selection; it is no longer imported implicitly.

For a stable per-user Windows location, put the portable package in
`%LOCALAPPDATA%\Programs\Joplin Lite` and create a shortcut to `Joplin Lite.exe`
under `%APPDATA%\Microsoft\Windows\Start Menu\Programs`. This requires no
administrator permissions and leaves the existing vault and settings untouched.

## Run

macOS retains its existing configuration defaults: an existing
`~/.config/go-joplin/config.yaml`, otherwise official Joplin's
`~/.config/joplin-desktop/settings.json`. Explicit config, environment and
remembered launch selections keep their previous precedence.

```sh
"./tmp/Joplin Lite.exe" -config tmp/try-config.yaml -no-sync
```

In PowerShell, use `& ".\tmp\Joplin Lite.exe" -config tmp/try-config.yaml -no-sync`.

The app logs to `<data dir>/desktop.log` (the data dir is
`%USERPROFILE%\.local\share\gojoplin` by default) as well as to stderr, and
rotates it to `desktop.log.1` at the next launch once it passes 1 MiB. That
file is the only record of a startup failure or a failing sync pass in a
packaged build, which has no console to print to; `showFatal` still shows the
same reason in a native dialog.

| Flag | |
|---|---|
| `-config` | explicitly select a config file instead of remembered launch settings |
| `-data-dir` | override the database directory, retaining ordinary config defaults |
| `-no-sync` | local-only: no remote, no background sync |
| `-addr` | override the API listen address |
| `-smoke` | development check: capture `tmp/native-smoke.png` after the first frames, then quit |
| `-smoke-after` | how long to let the window render before the capture (default 6s) |

### External links (joplin://)

Joplin's external links — the form Joplin copies for other apps — open the
note they name:

```
joplin://x-callback-url/openNote?id=bca23b7573e156f6c428fb9a9f0d0fc7
```

The macOS bundle declares the `joplin` scheme (`CFBundleURLTypes`) and claims it
on startup, so clicking such a link in another app brings Joplin Lite forward,
switches to the note's notebook and selects the note; a link that has to start
the app works too. A link whose note has not synced to this device shows a
status message instead of opening.

Only `openNote` is handled: `openFolder`, `openTag`, `createNote` and
`x-success`/`x-error` callback parameters are ignored.

Windows is not registry-free: on every start the app writes a per-user `HKCU`
association for `joplin://`, so clicking such a link starts Joplin Lite too. On
Linux it writes a hidden desktop entry the same way. Neither needs an installer
or administrator rights, and both follow the executable when it moves. Remove
the association in the OS Default Apps page if you delete the app.

### Remembered native startup

Finder launches read `joplin-lite/launch.json` inside Go's `os.UserConfigDir()`:
`~/Library/Application Support/joplin-lite/launch.json` on macOS,
`$XDG_CONFIG_HOME/joplin-lite/launch.json` (or `~/.config/joplin-lite/launch.json`)
on Linux, and `%AppData%\joplin-lite\launch.json` on Windows. Create this file
explicitly; the app never grants official credential reuse automatically.
Without this file, explicit config and environment selections still apply,
then existing Go Joplin YAML if present, otherwise Lite's own empty JSON
config, with the usual Lite data directory default. Official Joplin's
settings.json is not imported implicitly.
A malformed or unreadable existing launch file fails startup when selected.
The file is one JSON object
with exactly these supported fields (paths must be absolute; `~` is not expanded):

```json
{
  "config": "/Users/YOU/.config/joplin-desktop/settings.json",
  "profile": "/Users/YOU/.config/joplin-desktop",
  "addr": "127.0.0.1:41185",
  "reuse_official_keychain": true,
  "dropbox_block_deletes": true
}
```

`config` and `profile` are required. `addr` is optional (otherwise the loaded
config's API address applies) and must stay in 41184–41193, the range the Web
Clipper scans for the clipper service; both booleans default to false. This
file contains no credentials. Prefer a private directory and mode `0600` for the file.
The app does not write it or rewrite official `settings.json`.

Explicit `-config`, `-data-dir`, `-addr`, or `-no-sync` flags select an independent
launch and bypass this file, including its credential permissions and deletion
guard. `GOJOPLIN_CONFIG_PATH` does the same. `-data-dir` alone continues to use
ordinary config defaults. Other config/environment behavior follows the existing
config loader. Development-only smoke flags do not change profile selection.

With `reuse_official_keychain: true`, only Dropbox target 7 is accepted. The
selected profile must already contain `database.sqlite`, SQLite setting
`sync.7.auth`, and encrypted key-value entry
`KeychainServiceDriver.secureStore.setting.encryption.masterPassword`.
The shell reads these from that profile and asks macOS Keychain for service
`Joplin Safe Storage`, account `Joplin Key`; macOS may prompt for access.
Only the supported Base64 `v10` AES-CBC format is accepted, using
PBKDF2-HMAC-SHA1 (`saltysalt`, 1003 iterations, 16-byte key), a 16-space IV,
and PKCS7 padding. The public production Dropbox app key is supplied when
absent from the config. Missing credentials, denied Keychain access, unsupported
ciphertext, or conflicting saved native target/password settings stop startup.

Recovered credentials stay in memory: no FIFO, argv/env secrets, new plaintext
credential files, or token-cache reads/writes in this mode. Settings receives
an empty master-password field, even with **Show passwords** enabled. Saving
Settings keeps the recovered password in memory and stores an empty password
field; changing the protected target or entering a master password is rejected.
To change those choices, edit the launch settings explicitly. The deletion guard
is applied before creating each Dropbox backend, including after Settings saves.
It blocks outgoing remote deletions; it does not disable local editing.

Last successful sync time is stored in the selected profile's local `key_values`
as `desktop.sync.last_success.<SHA-256 of effective target identity/config>`,
with an RFC3339Nano UTC value. It is restored before the initial pass, remains
visible through failures, and is never advanced by a failed pass. Another target,
location, or account gets its own status. Dropbox uses the effective token's
account ID (or refresh/bearer token when no ID exists), so a token change without
an account ID conservatively starts with no recorded success. No credential
values are stored in the timestamp key/value. A retiring engine cannot publish
its old target's result in the replacement engine's footer.

`-no-sync` is needed for a config without a sync target: the YAML loader
defaults an omitted `sync.target` to S3 (target 8) and validation then asks
for a bucket. With a configured target the shell runs the same initial sync
+ 10-minute/triggered loop as `serve`.

To use an existing official Joplin profile, close official Joplin, back up the
profile, and pass its directory with `-data-dir`. Lite opens `database.sqlite`
directly and uses the adjacent `resources` directory; edits change that original
database. New Lite profiles still use `gojoplin.sqlite`. A directory containing
both filenames is rejected rather than silently choosing one. Lite adds its
own local history/search tables to existing profiles. Keep `-no-sync` for
local-only startup; this does not import official Joplin's sync configuration.

Dropbox accepts an existing official `sync.7.auth` bearer token as well as
Lite's JSON token set. A usable existing token does not require a new OAuth
app; refreshing a token still requires its original app key. Normal Lite setups
renew short-lived tokens automatically and replace their private
`dropbox_token.json` cache. If authorization is missing, expired without a
refresh token, or revoked, run `gojoplin dropbox-auth` with the same Lite
config and data directory, then restart the shell. When explicitly reusing
official Keychain credentials, reconnect Dropbox in official Joplin instead;
the shell still never reads or writes a token cache in that mode. Encrypted targets
refuse uploads and queued deletions until the active encryption key is unlocked,
and unreadable encryption metadata stops sync instead of allowing plaintext.

Dropbox rate limits and server errors can schedule an earlier retry, shown in
the footer. YAML `sync.dropbox.push_workers` sets upload concurrency (default
three, maximum six); the driver spaces writes after rate limiting.

The API token comes from the config or from a token saved in **Settings**.
Without one the shell mints an ephemeral token for the session; it is not
persisted or logged until the dialog is saved. Closing the window shuts the
HTTP server down, waits for the last sync pass, and closes SQLite
(`backend.Close` is idempotent).

## Workspace

The window has a notebook tree with create/rename/delete, a keyset-paged note
list with search, **Saved** searches and a **Sort** menu (updated, created or
title; either direction), tags with create/rename/delete, filtering and
per-note assignment (with an inline filter and **New tag…** inside the note
**Tags** popover), a Conflicts view whose rail row appears only while a conflict
exists (with a live count) and **Resolve conflict** (keep this version on the
original, or preserve it as a regular note if the original was deleted), a title
and Markdown body editor
that starts at the top of the note and autosaves after 500 ms, a rendered
preview, new note, todo toggle, move to another notebook (with inline notebook
filtering), delete with confirmation, and Back/Forward through visited notes.
Sorting pages with the same keyset cursor, so a deep page never scans the rows
before it. Saved searches name the active query, apply it with one click and
live in `key_values` (`desktop.saved_searches`), so they are per-device and
never synced. Reusing a name requires an explicit **Replace saved search**
action; deleting a saved search asks for confirmation. Destructive dialogs
initially focus **Cancel**, so Enter alone does not delete work.

Markdown task checkboxes (`- [ ]` / `- [x]`) also work in the rendered preview:
click a box or focus it and press Space. Changes use normal autosave, preserve
the original Markdown outside the marker, and keep long-note scroll position.

A ` ```mermaid ` fence draws as its chart rather than as code. The preview hands
the source to [pele-go](https://github.com/Broderick-Westrope/pele-go) (MIT), a
pure-Go port of Pele, the renderer Obsidian ships, which follows Mermaid 1.10.0.
Every diagram type Mermaid has — flowcharts, sequence, class, state, ER, gantt,
pie, mindmap and the rest — is drawn, so the supported list follows the library
rather than a subset of this app's own. There is no browser, no JavaScript
runtime and no second process. The result is SVG that MyGO draws as a vector
image, so a diagram stays sharp at any width; the colors the library leaves to
the page's stylesheet are written from the app's palette, so charts follow both
appearances. A block still being typed keeps its code until the closing fence
arrives, a source the library cannot parse keeps its code too, and a diagram is
rendered once per source and appearance rather than on every frame.

Search shows up to 500 matches. FTS5 ranks indexed terms by BM25, giving
more weight to titles. Bare words are ANDed, the last word matches prefixes,
`"quoted text"` matches a phrase, `-word` excludes a term, and `title:` limits
a term to titles. Typing pauses for 120 ms before the results update. Search
starts inside the chosen notebook or tag. The scope button in the list header
switches to all notes.

Chinese, Japanese and Korean terms of three or more characters use a trigram
index. Shorter terms use a substring scan and can require reading the whole
vault. Searches made up entirely of short CJK terms show the newest matches
first. Exclusions use the same matching rules as included terms.

An active search with no matches keeps the open note in the reading pane; the
list shows the empty result set until the query changes or the user chooses
another note. The note list is multi-select (Cmd/Ctrl-click adds a row,
Shift-click a range, Cmd/Ctrl+A all): a bar above the list shows the count and
moves every chosen note to a notebook or deletes them after confirmation.
Rows carry the updated time in mono at the right and a hairline rule
underneath; a to-do gets a real
checkbox that completes the task without opening the note. The choice is pruned
whenever the rows change, so it never counts a hidden note; pending edits to a
note that is being deleted are dropped instead of written back.

Each row reveals a grip at its left edge on hover: dragging it onto a notebook
moves that note there, or the whole selection when the dragged row is part of
it. The grip, not the row, is the drag source so a click still chooses rows,
and it stays mounted during the drag so leaving the row does not cancel it.

The sidebar footer shows sync state, a **Sync now** button and **Settings**;
when a pass finishes, rows and notebooks reload and an idle open note picks up
pulled changes (unsaved edits are never overwritten). The state is spelled out
rather than folded into one error line: **Local only** with a hint that notes
stay on this computer (and **Set up sync** in place of the unusable **Sync
now**), **Sync paused · another device is syncing** when the target's lock is
held, **Offline · sync paused** when the target cannot be reached, **Sync
stopped · target needs a newer Joplin** for an unsupported format, and
**Sync failed** with the reason for everything else, including local file
permission/write errors (which do not trigger the short offline retry).
A lock or a lost connection is retried by the loop itself (45 s and 30 s), and the footer says
when ("retrying at 15:05"); failures that need the user wait for the ten-minute
pass or **Sync now**.

**Settings** groups **Appearance** (`Light` or `Dark`) above **Synchronization**. Its
**Sync target** is a list of all seven targets, in a fixed order — Off, File
system, Joplin Server, WebDAV, Nextcloud, Dropbox and S3 — so a target is never
hidden; the closed control always reads the one in effect. Below it sit that
target's fields: a folder for File system, URL/email/password for Joplin Server,
folder URL/username/password for WebDAV and Nextcloud, app key/app secret plus
the browser sign-in for Dropbox, and endpoint/region/bucket/keys/path-style for
S3. WebDAV and Nextcloud share one
folder and one set of credentials; a Nextcloud profile also shows the URL shape
and points at an app password. Then comes the clipper
API token (**Regenerate** mints a new one). The E2EE master-password card appears
once a sync target is set, since a local-only vault has nothing to encrypt. Values are stored in the vault's local
`key_values` table — never in the config file, which may be Joplin desktop's
`settings.json` — and are applied on save: the clipper accepts only the new
token at once, and the sync loop is replaced after its current pass ends.
Outside official Keychain reuse mode, the master password is stored locally and
unencrypted; use the explicit Keychain reuse launch mode above to keep recovered
passwords out of storage. Server and master passwords are masked
when Settings opens; **Show passwords** reveals them for the current dialog
when the encryption card is shown.
**Connect** on a Dropbox profile opens the Dropbox sign-in page in the default
browser and waits for its answer on `127.0.0.1:41723`; the card then reads
**Connected as** with the account name, and **Disconnect** forgets the token.
The token is written to `<data dir>/dropbox_token.json`, the file the backend
already reads, so it never reaches the config file. Closing the dialog or
pressing Cancel stops a sign-in that is still waiting.

Shortcuts: Cmd/Ctrl+N new note, Cmd/Ctrl+Shift+N new notebook, Cmd/Ctrl+Shift+T
new tag, Cmd/Ctrl+K search, Cmd/Ctrl+F find in the open note, Cmd/Ctrl+P command and
note palette,
Cmd/Ctrl+\ toggle notebooks rail, Cmd/Ctrl+, settings, Cmd/Ctrl+S save now,
Cmd/Ctrl+E edit/preview, Cmd/Ctrl+Shift+D mark as to-do, Cmd/Ctrl+Shift+Backspace
delete (it yields the key to the editor while typing and always asks first),
Cmd/Ctrl+R sync now, and Cmd/Ctrl+/ or F1 for the full
platform-labeled reference. Inline rename is F2 (or Return on macOS), and
back/forward is Alt+Left/Right, or Cmd+[ / Cmd+] on macOS, where the focused
editor keeps Alt and an arrow for word movement. Edits are flushed when
switching notes, leaving the editor and closing the window.

Measured as one process at **92–101 MB** working set on windows/amd64
depending on window visibility and GC timing (94,668 KB on the final sample)
with no `msedgewebview2.exe` child, versus 7 processes and ~453 MB for the
former webview shell. The same build on macOS 27/arm64 (17.50 MiB binary) is
one process at **120 MiB RSS with a 5-note vault and 130 MiB with 1000 notes**
(~60 MB of the platform's dirty-page footprint), of which a bare MyGO window
with no data already costs 101 MiB and the headless backend alone 21 MiB —
see the macOS re-measurement in `docs/native-ui-migration.md`. `go test ./...` in this directory includes headless
`ui.NewTester` tests that type, autosave, preview, search, move, delete and
save settings through the real view.

`CAPTURE_DIR=../tmp/ui-audit go test -run TestCaptureScreens ./` renders every
screen — panes, filters, menus, dialogs, the narrow drawer and the sync/progress
states — through the same view and writes 41 PNGs for design review against
`DESIGN.md`; it is skipped without `CAPTURE_DIR`.

`RENDER_DIR=../tmp/render CGO_ENABLED=0 go test -run 'TestRenderScreens|TestRenderFilm' ./`
draws the workspace through MyGO's render plugin instead of the tester: a 2x
still of each review state (workspace, long title, deep nesting, empty notebook,
no search results, sync error, many notes, narrow) in light and dark, plus a
1.2 s H.264 film with an animated Field Notes caption, written to `RENDER_DIR`.
The CPU renderer keeps the stills repeatable;
the film uses the platform's media encoder, or GStreamer on Linux, and the test
skips where no H.264 encoder is available. Both are opt-in and skipped without
`RENDER_DIR`.

`CAPTURE_DIR=../tmp/ui-audit go test -run TestCaptureReadme ./` refreshes the
public screenshots with synthetic everyday notes in light, dark, writing and
narrow views. Copy the four `native-*.png` files to `docs/screenshots/`.

`CAPTURE_DIR=../tmp/ui-audit go test -run TestCaptureDemo ./` drives the same
view through a short product tour — preview, search, writing a note, the tag
menu, settings, the narrow drawer, conflict comparison and dark mode — and writes a
PNG per frame at 30 fps (about 26 s). Cut the clip from them with:

```sh
ffmpeg -y -framerate 30 -i ../tmp/ui-audit/demo/%04d.png \
  -c:v libx264 -pix_fmt yuv420p -crf 20 -movflags +faststart \
  ../tmp/ui-audit/native-workspace.mp4
```

`CAPTURE_DIR=../tmp/promo go test -run TestCapturePromo ./` renders the
promotional tour instead: reading, writing, and the command palette at 2x, with
beat boundaries for `qa/promo`, which cuts the launch film. See
[`qa/promo/README.md`](../qa/promo/README.md).

## Backup: JEX export and import

The File menu writes and reads Joplin's own JEX format, so an archive stays
exchangeable with official Joplin:

- **File ▸ Export All Notes (JEX)…** writes every note, notebook, attachment,
  tag and tag link to a dated `.jex` file (suggested beside your other
  backups). The archive is built beside the target and renamed only when
  complete, so an interrupted export never leaves a truncated file.
- **File ▸ Import JEX Archive…** reads the archive first and shows what it
  contains; nothing is written until you confirm. Imported items get new ids,
  so importing twice adds a second copy instead of overwriting anything.

Both actions run off the UI thread and report progress at the bottom of the
window. The same work is available headlessly:

```sh
./tmp/gojoplin.exe export jex ~/backups/all_notebooks.jex --data-dir ~/.config/joplin-desktop
./tmp/gojoplin.exe import jex ~/backups/all_notebooks.jex --dry-run --data-dir /tmp/try-notes
./tmp/gojoplin.exe import jex ~/backups/all_notebooks.jex --data-dir /tmp/try-notes
```

`--notebook <id>` imports every note into one existing notebook instead of
recreating the archive's notebook tree. `--force` overwrites an existing
export target.

A JEX archive is an uncompressed tar of `<id>.md` item files plus
`resources/<id>.<extension>` blobs. It is **plain text**: note bodies and
attachment bytes are readable without a password, exactly as in official
Joplin. Fields that Joplin keeps but this client does not model (`is_locked`,
`extracted_resource_ids`, and resource OCR metadata) are omitted on export;
Joplin treats the missing values as defaults on import.

## Visual contract and capture scope

[DESIGN.md](../DESIGN.md) describes Field Notes palette roles, spacing and platform
exceptions. Note titles and body text use installed Avenir Next with bundled
Overpass as the fallback. Titles start at 24 DIP and body text at 17 DIP with
1.6 line height. OS accessibility text scaling adjusts these
baselines. Writing and preview share a 700 DIP maximum content measure with
responsive padding. Compact native rows show titles, with a day label on the first
row of each day's run under the updated sorts; the title and created sorts scatter a
day's notes, so every row there carries its own date. The rail, note list and editor
are cards of one shape: the shared 12 DIP corner, an 8 DIP gap to the window edge
and between neighbours, and an edge of one ink that steps with the lift: 6% ink over
the window base for the rail, 7% for the list and 8% for the editor (a hairline in the dark).
The rail rests one step lower (no shadow, softer edge), the list is
softly raised and the editor is the strongest, as it holds the writing. Windows
surfaces stay opaque for ClearType. Platform
caption controls, menus and Cmd/Ctrl conventions remain native.

The pinned MyGO accessibility backport carries Reduce Transparency from platform
preferences to UI/Painter and makes glass opaque theme Surface, with a theme Border
under High Contrast; blur/scroll edges use opaque theme Background. Custom cards and
the window base are opaque fills. Dark glass panes use Clarity 0.85 (light 0.35) so
the shader's dark lift lands on neutral charcoal; the Settings footer keeps only its
status and action, and General's identity block keeps only name, version and one
state line (`copy/settings-quiet`). The existing macOS and Windows backends read the
preference; Linux does not populate it. CPU material pixel tests cover light/dark
fills and backdrop independence. Live OS toggling and actual native Mica/vibrancy
behavior remain unverified; the native backdrop requests are unchanged. See
[`patches/README.md`](patches/README.md) for patch scope and validation.

`TestCaptureScreens` renders host-platform content and reserves its title-bar
insets. `TestCaptureReadme` also follows the host layout: Windows captures reserve
caption insets without inventing native controls; the Mac presentation fixture
composites traffic lights, corners and shadow. Promo captures still explicitly
simulate macOS layout on any host. These are design fixtures, not live macOS
captures or proof of Windows caption removal. Native
HWND geometry/hit-test checks and actual platform smoke tests are separate;
rendered captures must be inspected before claiming visual sign-off.

## Validation limits

- Windows is packaged and portable by decision (no installer). See each
  release's notes for which packaged binaries were runtime-tested.
- Lock and offline states were exercised headlessly and against a fake
  engine, not by pulling a real network cable or contending with a second
  device on a live target.
- Real-target gates: clipper pairing has a native Accept/Reject dialog, but it
  has not been exercised with the actual browser extension yet. Dropbox has
  real encrypted-library dogfooding on macOS and Windows; other targets retain
  the integration-test evidence described in the root README.
