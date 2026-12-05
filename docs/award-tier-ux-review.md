# Award-tier UX/UI evaluation (2026-12-05)

## Scope

A craft review of the native workspace against `DESIGN.md`: identity, hierarchy,
legibility, states and feedback. It is not a feature list or a bug audit. Findings are
ordered by how much they hold the app back, not by implementation cost, and the numbers
stay stable so the suggested order and later reviews can cite them.

## Evidence and limits

- **Current stills.** Light and dark workspace, rendered from the real view by the MyGO
  render plugin (`shell/render_test.go`, `TestRenderScreens`, CPU renderer, 2560x1600 at
  scale 2). Command:
  `cd shell && RENDER_DIR=../tmp/render2 CGO_ENABLED=0 go test -run TestRenderScreens -count=1 .`
  The fixture is one notebook, one tag and two notes updated in the same minute, so it
  shows composition but not list density or long titles.
- **State stills.** Edit, Ask, empty vault, Settings, sync failure, bulk select and narrow
  layouts come from `tmp/cap/*`, generated 2026-11-27 with
  `cd shell && CAPTURE_DIR=../tmp/ui-audit go test -run TestCaptureScreens .`. These captures
  predate parts of the current shell; every observation taken from them was checked
  against the code, and a stale conclusion is noted where it changed.
- **Code.** The search, sync, motion, Settings and type-scale findings were verified
  against `shell/workspace.go`, `shell/native.go`, `shell/settings.go`, `shell/ask.go`
  and `shell/design.go` on this commit.
- **Not observed.** Motion, hover, focus, real-Mac vibrancy, Windows non-client geometry,
  screen-reader output and text scales above 100%. Stills cannot establish those, and a
  simulated Mac frame is not Mac evidence.

## Verdict

The Field Notes palette, the Optima/Avenir pairing, the 700 DIP measure and the 36 DIP
rows already give the app a recognisable identity; this is not a redesign brief. The first
priority is bulk selection: a selected row and its to-do checkbox compete for the same
meaning, and bulk actions can move or delete notes. Next is the small text used to find a
note and trust sync. The empty vault is the cheapest place to make the identity
unmistakable, and the editor — the largest surface — is still unstyled Markdown.

## Status (2026-12-05)

A same-day implementation pass addressed findings 1–3 and 5–9. The mark now has a home in
the empty vault above the one New note invitation; the rail and list share a navigation
backdrop and the editor is a raised paper card; multi-selection is a leading 3 DIP rail
with an unchanged title weight; the top bar labels New note, Ask and Sort, compresses to
icons at enlarged text, and Settings has a gear; metadata is 12 DIP; the footer opens sync
details and keeps retry available for recoverable errors; the clipper token has a copy action; tags follow notebooks; selection
and streamed answers settle with motion; body-only search results show a one-line
excerpt. Finding 4 is partial: MyGO v0.11.1 has no editor with Markdown syntax styling,
so Edit is still plain text; it gained a Markdown insert strip, and the seam turned out to
be the writing column's scroll thumb, hidden so the card stays one surface. Finding 8 is
partial: the selection rail and streamed answers settle, but list insert/remove/reorder
is not animated. The narrow-list tail of finding 9 keeps its compact rows, now on the
shared backdrop with the footer below. The populated-notebook lookup and the 125%/200%
visual pass remain unrun; only the enlarged Settings and toolbar geometry is covered by
tests.

## Findings

### 1. The folded-ribbon J has no home on macOS — High

- Sage is the wash, the selection, the primary button, the focus ring and the ink. In the
  light render the rail, list and editor are three tints of one grey-green; hierarchy comes
  from weight and hairlines, not from contrast or a deliberate accent.
- The folded-ribbon J is the only distinctive asset. On macOS it is drawn only when the
  title bar reports no left inset (`bar.Left == 0` in `shell/workspace.go`), and a
  hidden-inset window reserves that space for the traffic lights, so the brand group is
  absent on the platform's normal layout.
- Fix: give the mark one intentional home outside the title bar, and pair it with the single
  invitation to write the first note (finding 7). The empty vault has the room and the reason.

### 2. The three panes do not separate, especially in dark — High

- **Dark:** the rail, list and editor card sit at nearly the same value, so the editor barely
  lifts off the list and the window reads as a dead surface rather than Field Notes at night.
- **Light:** the rail renders almost white while the list beside it carries a strong green
  wash. The cause is material, not only value: the rail is `glass.Clear` with a 24% paper tint
  (`railPane`), while the list has no surface of its own. `DESIGN.md` already flags the rail's
  material as needing visual review.
- Fix: tune the dark card elevation and wash contrast, then give the rail and list one shared
  backdrop treatment so their seam is a decision rather than a by-product.

### 3. Bulk selection is easy to confuse with to-do completion — High

- Three signals share the row: bulk selection is an 11% violet fill plus a bold title
  (`noteRow`), the open note is a tinted pill with a border (`chosenPill`), and a to-do is a
  real checkbox. In `tmp/cap/08-bulk-select.png` three rows are selected, the open row is a
  bordered white pill, and two checkboxes sit in the same column; with a to-do selected, all
  three compete.
- Bolding the title shifts text width as selection moves, and in light mode the fill reads
  muddy rather than chosen.
- Acceptance: select two open to-dos, identify both selected rows unambiguously, and leave
  both tasks open; bulk delete must still ask for confirmation. The row needs a selection
  indicator that cannot be read as completion — for example a leading check rail or a
  numbered badge, not a heavier title.
- Before changing density, run the lookup task: fill a notebook with similarly titled meeting
  notes from several dates, ask someone to find the meeting where a decision was recorded,
  and count the notes opened. Use the same task to judge date groups, relative times or
  one-line excerpts.

### 4. The editor is a plain text box — High

- Edit mode shows raw Markdown with no syntax styling: `## `, `- [ ]` and `>` are plain ink
  (`docs/screenshots/native-writing.png`). There is no toolbar and no live or split preview;
  the only feedback is the Edit/Preview toggle. The writing surface is where a notes app
  earns its craft.
- A faint vertical edge appears inside the editor card to the right of the writing column in
  the same capture. The card should be one unbroken surface; confirm the seam at 1x and 2x
  before changing code.
- Fix: style Markdown syntax in the editor (MyGO's `code-editor` and `rich-text-editor` docs
  are the place to start), remove the seam, and consider live preview of checklists and
  headings.

### 5. Chrome mixes control styles — Medium

- **Top bar (macOS):** an unlabeled `+` icon, a text `Ask`, and a sliders icon that reads as
  a filter but opens Settings. New note has no visible label, while Ask — the headline
  feature — is the only text action and still has little presence. The list header adds an
  unlabeled sort icon.
- **Editor header:** notebook and tag pills, a 10 DIP mono timestamp, Edit/Preview and `...`
  on one line. The pills use the same glass capsule as toolbar buttons, so context reads as
  actions.
- **Footer:** "Set up sync" is a real button, but the chrome style is transparent at rest, so
  it reads as text. When sync is off the 7 DIP dot is `navyLine`, nearly invisible on paper.
- Fix: one style per role — icon-only with a tooltip, or labelled — a visible Ask entry
  point, and a footer whose status and action read as interactive.

### 6. Metadata type is below comfortable — Medium

- Label 11, mono 11 and mono 10, controls 13 (`shell/design.go`). The hardest text in the 2x
  render is the notebook and tag counts, the inline count after `Notebooks`, and the
  timestamps in rows and the editor header (10 DIP mono). `shell/ui_review.md` already found
  the issue is size, not contrast.
- Ask answers are no longer part of this: the answer body is 15 DIP (`shell/ask_markdown.go`),
  up from the 13 recorded in that earlier review.
- Fix: raise the metadata floor to 12 DIP in a measured pass rather than bumping every token,
  and test at 125% and 200% text scale.

### 7. States are functional, not crafted — Medium

- **Empty vault:** the list says "No notes here yet / Use New note above to start writing."
  and the editor repeats the instruction with a different headline and a one-line sentence
  that has no `MaxWidth`, so it runs across a wide window. The `⌘N` glyph sits alone under
  the button as a third line. (`emptyList` and `emptyEditor`; `tmp/cap/18-empty-vault.png`.)
- **Sync:** the footer now distinguishes disabled, queued, offline, lock, expired lock, busy
  Dropbox, reauthorization and target-too-new (`syncNoticeFor`), and exposes the hint on
  hover. A generic "Sync failed" still carries only a clipped error; check that someone
  seeing it can tell whether to wait, retry or reconnect without hovering.
  [Sync messages](../shell/native.go) · [Footer](../shell/workspace.go)
- **Rail:** Tags is pinned to the bottom below a growing notebook tree, so with two
  notebooks a large empty middle separates the sections and they read as unrelated panels.
- **Settings:** one scrolling dialog with 11–12 DIP metadata and fully filled accent segments
  that outweigh the quiet palette. It offers Off / File system / Joplin Server; Dropbox and S3
  are config-file only, and the dialog says so. That is honest, but it leaves the daily target
  as the one that cannot be connected in-app. The clipper row has an input, a Regenerate
  button and a "paste this into the Web Clipper" note, but no copy action; in the capture the
  field is empty and nothing says a token already exists.
- Fix: one New note invitation with the shortcut beside it; a footer that opens sync details
  with the recovery action; lighter selected segments and tabs or groups in Settings; and a
  copy action plus a "generated on first run" note for the clipper token.

### 8. Motion responds but does not guide — Low

- The shell already has 110 ms hover/press colour transitions, 140–170 ms panel and scrim
  entrances, a 160 ms pane crossfade, a 20 ms-per-row load stagger with a 650 ms flash, and a
  painted crossfade on the selected pill (`shell/design.go`, `noteRow`).
- What is missing is motion that explains change: selection does not travel between rows,
  list insert/remove/reorder is not animated, and streamed Ask text appears without a settle.
  There is no spring anywhere.
- Fix: use `ui.Snappy` and `ui.Smooth` for selection travel, list changes and Ask streaming,
  gated by the existing ReduceMotion check. Keep idle still.

### 9. Search shows no body context — Low

- Titles highlight matching words. When only the body matches, the row shows the same title
  and time as any other, so nothing identifies the passage; `highlightSpans` is applied to
  the title only.
- Try a one-line excerpt around the match for body-only results, then check whether someone
  can identify the right note before opening it. Ordinary browsing can keep the compact rows.
- Narrow layout still works but is bare: a white pill on a flat bar, rows edge to edge, and
  nothing below them.

## What already works and should be kept

- Warm paper and ink with a real light/dark pair; the checkbox reads well in both themes.
- Optima headings, Avenir Next body, a 700 DIP measure and generous document margins.
- Reduce Transparency and High Contrast handled in the design system.
- Reading view is the default for existing notes, and checklists are interactive.
- The bulk bar itself is right: "3 selected" in mono, then Move, Delete and Clear, with a
  confirmation before deletion.
- The render harness (`shell/render_test.go`) regenerates stills from the real UI instead of
  mock-ups.

## Suggested order

1. **Bulk selection (3).** Highest risk of a wrong destructive action and the smallest
   surface. Ship the distinct indicator and the two-to-do acceptance test.
2. **Metadata and sync recovery (5–7).** Raise the 10–11 DIP floor, make the footer status
   lead to the relevant recovery action, and consolidate the empty-vault invitation into one
   New note action.
3. **Pane separation (2).** Tune the dark card and give the rail and list one backdrop
   treatment; re-render both themes at the same viewport.
4. **List research (3, 9).** Run the populated-notebook lookup and a body-only search before
   changing density or adding excerpts.
5. **Identity (1, 7).** Give the folded-ribbon J a home and pair it with the empty vault.
6. **Editor and motion (4, 8).** Confirm the editor seam, then explore Markdown syntax styling
   and action-driven motion.
