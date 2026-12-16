# Joplin Lite — promo film

A 39.8 s, 1920x1080, 30 fps, silent motion-graphics promo for Joplin Lite, built with
[fframes](https://github.com/dmtrKovalenko/fframes) 1.4.4 and rendered with the Skia (Metal)
backend. It is a designed animation, not a screen recording: real screenshots of the current
app sit inside a calm dark stage, with the product's own light Field Notes tokens.

## Beats

| # | scene | starts | what happens |
| --- | --- | --- | --- |
| 1 | Opening | 0.0 s | `Joplin Lite`, one-line description, real workspace capture. Frame 0 is composed and holds. |
| 2 | Writing | 4.47 s | Raw Markdown types into a token-accurate note (`Sunday plans`); `⌘E` switches from source to the typeset preview. |
| 3 | Finding | 12.27 s | Real search capture (`sync`), `⌘K` keycap, ring on the first result, gentle push in. |
| 4 | History | 17.67 s | Real Note history capture; rings on the chosen version and `Restore this version`; `Earlier → Restored` chips. |
| 5 | Sync | 23.27 s | Real settings capture (`File system` target, master password card); ring on the E2EE block; `End-to-end encryption / Master password stays here.` |
| 6 | Appearance | 30.47 s | Real light and dark Settings captures, joined by a soft wipe; `Light` / `Dark` chips. |
| 7 | Closing | 34.27 s | `Joplin Lite`, tagline and `https://github.com/lsj5031/joplin-lite`, held clean to the end. |

Scenes crossfade over 0.35 s; total 1194 frames (39.80 s). Silent (`AudioMap::none()`).

## Design tokens

- Stage (homepage `site/style.css`): `#101410` base, `#151B14` sunken, `#20271F` card,
  `#E8ECDF` ink, `#AFBAA5` soft, `#364130` line, `#67765C` line strong, `#C1D2AD` accent.
- App cards (Field Notes light tokens from `shell/design.go`): `#DEE6D8` window,
  `#F9FAF5` paper, `#FCFCF8` paper card, `#E9EEE3` sunken, `#344238` ink, `#566450` soft,
  `#DCE3D6` hairline, `#566C4A` route blue, `#276B43` moss.
- Type: `Overpass` and `Overpass Mono`, copied from `shell/fonts/`.

## Media

All images are real captures of the current build (Round 10), 1600x943 PNG:

| file | source |
| --- | --- |
| `media/workspace.png` | converted from `site/img/workspace.webp` (Round 10) |
| `media/note-history.png` | converted from `site/img/note-history.webp` (Round 10) |
| `media/search.png` | fresh capture of the current app: query `sync`, 3 results |
| `media/settings-sync.png` | fresh capture: Sync target `File system`, Master password (E2EE) card |
| `media/settings-light.png` | fresh capture: Settings, Light appearance |
| `media/settings-dark.png` | fresh capture: Settings, Dark appearance |

The note in the Writing beat is drawn from code with the app's light tokens because the app
toggles editor/preview with `⌘E` rather than showing a split live preview.

## Build and render

On this machine use Rust 1.98.1 (`cargo +1.98.1`); the default 1.95 toolchain fails to compile
`fframes-media`. fframes 1.4.4's bundled ffmpeg has no VP9 encoder here (its `vpx` feature
falls back to an ffmpeg source build whose configure rejects libvpx), so fframes renders the
H.264 master and Homebrew ffmpeg encodes the VP9 WebM from it.

```sh
cargo +1.98.1 build --release

# H.264 MP4 (libx264, crf 20, preset medium, tune animation) via fframes
./target/release/promo render -o out/joplin-lite-promo.mp4

# Strip the empty audio track fframes writes and move the MP4 index to the front
ffmpeg -y -i out/joplin-lite-promo.mp4 -c:v copy -an -movflags +faststart /tmp/joplin-lite-promo.mp4
mv /tmp/joplin-lite-promo.mp4 out/joplin-lite-promo.mp4

# VP9 WebM (libvpx-vp9, crf 30, b 0, row-mt 1, cpu-used 2, video only)
ffmpeg -y -i out/joplin-lite-promo.mp4 -c:v libvpx-vp9 -crf 30 -b:v 0 -row-mt 1 \
  -deadline good -cpu-used 2 -threads 8 -an out/joplin-lite-promo.webm

# checks
./target/release/promo timeline
./target/release/promo inspect --all-frames --fail-on warning
./target/release/promo frame 0,50%,end -o frames
```

## Review files

- `out/joplin-lite-promo.mp4` — H.264 MP4
- `out/joplin-lite-promo.webm` — VP9 WebM
- `out/stills/01-opening.png` … `out/stills/08-closing.png` — settled stills for each beat
  (Writing has both raw and preview stills)
- `out/contact-sheet.jpg` — labelled contact sheet of the stills

## Notes

Nothing here changes the homepage media, the app, or the release/version. The rendered videos
and stills are review artifacts; source, fonts and screenshots live in this folder so the film
can be re-rendered later.
