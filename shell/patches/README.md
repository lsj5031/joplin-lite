# MyGO patches

The shell pins MyGO v0.11.1 and replaces it with `tmp/mygo-patched`.
`bash shell/prepare-mygo.sh` copies that release from the verified Go module
cache and applies `mygo-list-estimate.patch`, `mygo-tooltip-modal.patch`,
`mygo-linked-images.patch`, `mygo-link-underline.patch`,
`mygo-outline-prefix-item.patch`, `mygo-uicheck-debug.patch`,
`mygo-token-scale.patch`, `mygo-label-ink-align.patch`, the Round 5
preview-group patch, `mygo-scroll-append.patch`, `mygo-glass-chrome.patch`,
`mygo-tooltip-below-clamp.patch` and `mygo-floating-shadow.patch`.
`shell/build.sh` runs this step before building.

The directory is a derived copy, not a checkout: do not edit it, and do not
point the `replace` directive at a Git clone. To pick up upstream changes, move
the derived copy aside and rerun the script. Unrelated changes fail `git apply`
instead of being silently overwritten.

## Why these remain

Earlier releases carried fixes this app had previously backported: the
oversized text-layout budget, the hoisted inline-transform scan, and Reduce
Transparency and High Contrast handling in `plugins/glass`. Those are upstream.
The remaining patches add two APIs and a preview fix that upstream does not
have. v0.11.1 added `Options.LinkColor`; `mygo-linked-images.patch` is rebased
onto it and preserves the coloring.

### `mygo-glass-chrome.patch`

Adds `MenuMaterial`, `TooltipMaterial` and `SidebarItemMaterial` to `ui.Theme`
so popup menus, tooltips and the chosen settings sidebar row paint the shared
glass material over their existing background tone. When a glass material is
set, menus and tooltips draw no custom border: MyGO's lit rim is the edge.
The shared floating shadow is applied by `mygo-floating-shadow.patch`. Keeps
sidebar icons on muted ink instead of low-alpha accent, and exports the painted
material's string in the uicheck debug tree so the glass surface rule can read
it.

### `mygo-tooltip-below-clamp.patch`

Places tooltips below their anchor when there is room and flips them above it
when there is not, with a margin on either side. Long tooltip text wraps to a
readable width, a bounded height and a 12-line clamp with an ellipsis.

### `mygo-floating-shadow.patch`

Keeps one ArcMD (0,14,34,-6) shadow on glass menus and tooltips when
`MenuShadow`/`TooltipShadow` is set, so every floating layer shares the same
raised depth. Adds `RoleMenu` to the uicheck debug role names so the glass
surface rule can check floating menu shadows.

### `mygo-scroll-append.patch`

Keeps a List's scroll extent steady on the frame rows are appended and adds
`ScrollState.ViewW`/`ViewH`, the viewport the frame laid out, so a list can
page a couple of screens before its end at any window size. On the frame rows
grow, the extent never shrinks below the previous layout, and an offset that
reached the old extent is treated as a scroll step, not as the end of the new
rows, so the offset is not clamped or jumped while new rows are measured.
When the engine clamps a list's offset after content shrinks, it records the
clamped offset as the list's own write so the next frame does not apply the
clamp again as a user scroll and bounce the content.

### `mygo-list-estimate.patch`

Adds `ui.ListState.EstimatedRowHeight`. The virtualized list assumes rows are as
tall as the largest row it has measured. Markdown paragraphs are cut into
1000-rune chunks, and every chunk shares a block with settings rows and to-dos;
without an estimate, one long paragraph reserves its maximum height for every
chunk and the reading pane scrolls over a large blank area. The list clamps the
estimate to measured bounds and falls back to the tallest measured row when it
is unset.

### `mygo-tooltip-modal.patch`

Adds a `tipped` guard so a tooltip cannot remain above an open modal. v0.11.1
clears the focus behind a dialog, which covers the app's dialogs because their
primary action takes focus; the guard remains for a dialog with nothing
focusable, where a background tip still flickers over it. It keeps background
tips inert in any open modal.

### `mygo-linked-images.patch`

Draws images in the preview instead of their descriptions, in every shape the
web clipper writes. A paragraph whose only content is an image wrapped in a
link, `[![Image](data:…)](…)`, showed `[Image]` text because upstream's
`imagesOnly` rejected the link. An image within a sentence, a heading or a
table cell, and an avatar within a link that also holds its author's name, had
the same fallback because only a paragraph of images alone took the image path.
Images within text are now inline objects, drawn through `Element.DrawObjects`
as math is, and rebuild once their bytes load; images within a link stay in it,
and the link opens as its text would. A figure of its own is no text element,
so it takes the click itself, through the one `openLink` that now decides what
a click on any link does.

What this costs: an image within text is drawn as a text object, as math is, so
a screen reader reads the paragraph without its description, and copying the
paragraph as text yields the image's Markdown rather than its description. A
figure of its own keeps both, as an image element with its description.

### `mygo-outline-prefix-item.patch`

Adds `ui.OutlineRow.Item`, the row's item as the outline's type `K`, so a
`Prefix` acts on the row it builds. An outline builds only the rows in view,
then a focused row out of order, so the rail's gutter could not tell which
notebook a row was by counting the rows it built: scrolled past the first rows,
a click chose another notebook and a double click renamed it.

### `mygo-link-underline.patch`

Adds `markdown.Theme.LinkUnderline`, which draws a link's text with a 1px rule in
the link color. v0.11.1 can color a link but not underline it, so a URL in a note
body read as plain text on the warm paper. The field is off by default; the shell
sets it in `prepareMarkdownOptions`.

### `mygo-token-scale.patch`

Puts the default widgets and Markdown view on the shell's 4px spacing and type
scale. Buttons, text inputs, selects and Markdown padding and gaps use whole
spacing tokens instead of 6/10/14px or em fractions; code labels and Copy buttons
use the window theme's UI type size instead of 0.8em; and `ui.Theme.BorderHover`
keeps the hovered input outline as a palette token instead of blending Text into
Border inline.

### `mygo-label-ink-align.patch`

Makes icons beside labels sit on the label's cap-height ink centre instead of
the line box centre. A line box includes descender room, so its centre is above
the capital letters' ink; a centred icon reads 3–4px high. The patch exposes
`Font.CapHeight` / `text.System.CapHeight` (CoreText, DirectWrite and a 0.72em
fallback), adds `ui.LabelIcon(c, icon, size, labelSize, ink)` which centres the
SVG's painted ink on the calibrated cap centre with a two-sided margin, and uses
it in MyGO's sidebar item, search field, code Copy button and alert title. It
also extends the uicheck debug tree with `IconInkTop/Bottom` (rasterised SVG ink
bounds) and `TextInkTop/Bottom`/`InkText` (cap-height ink of labels and input
placeholders) so the harness can measure real ink.

## Upstreamed in v0.9.1

`markdown.Options.OnTask` is now upstream. v0.9.1 changed it from a byte-offset
callback to a line-based one: the callback receives the task item's line in the
view's source, from 1, and the state asked for. `shell/preview.go` maps that
line back through the virtualized chunk to the original Markdown bytes, so
task checkboxes keep their save semantics. The old task-checkbox patch is
deleted rather than rebased.

## Validation

```sh
bash shell/prepare-mygo.sh
cd shell && CGO_ENABLED=0 go test ./...
CAPTURE_DIR=../tmp/ui-audit CGO_ENABLED=0 go test -run TestCaptureScreens .
RENDER_DIR=../tmp/render CGO_ENABLED=0 go test -run 'TestRenderScreens|TestRenderFilm' .
```

Review the captured screens for clipping, blank rows, and tooltip/modal
overlap, and review the rendered still/film for layout or font drift. The
preview task tests in the shell cover the line-to-source mapping and its save
failure path.

## Upstream status

Checked 2026-12-05 against v0.11.1. `EstimatedRowHeight`, the tooltip modal
guard and linked-image rendering are still absent upstream; `Options.OnTask` is
present. If a later release adds one, delete that patch and its entry from
`shell/prepare-mygo.sh`.

### `mygo-r5-preview-groups.patch`

Adds `ui.ListState.RowsAsGroups`. A long note's preview is built from virtual
chunks in a `List`, and by default MyGO exposes a `List` as an `AXTable` whose
rows are `AXRow` items. VoiceOver announced the preview as "table, No
selection", and each row bundled fifty lines of prose. With `RowsAsGroups` set
and the preview list labelled as a group, each chunk is an `AXGroup` holding
its Markdown elements in reading order. Other lists keep their table rows.
