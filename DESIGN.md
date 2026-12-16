# Field Notes — Humanist

A quiet place to write: sage binding, warm paper, green ink, and a small folded-ribbon J mark.
Keep the workspace spacious and useful. Paper is expressed through color, typography, and
measure rather than texture or artificial folds. The three native workspace panes are
cards on a flat window base: one corner radius and one gap, lifted in three steps that
also step the edge strength.

## Palette

| Role | Light | Dark |
| --- | --- | --- |
| Window base | `#DEE6D8` | `#07070A` |
| Paper | `#F9FAF5` | `#1A1B1E` |
| Editor panel | `#FCFCF8` | `#202225` |
| Binding / navigation | `#E9EEE3` | `#111214` |
| Ink | `#344238` | `#EEF0F4` |
| Secondary ink | `#566450` | `#B0B4BC` |
| Hairline | `#DCE3D6` | `#2C2E33` |
| Strong hairline | `#A8B69F` | `#5C6068` |
| Accent / focus | `#566C4A` | `#C1D2AD` |

Selection uses a light sage tint and a clear edge. Red remains reserved for destructive
actions, conflicts, and errors; amber indicates warnings. Status always includes text.
The native shell supports the light and dark palettes. Dark glass panes use
Clarity 0.85 (light keeps 0.35) so the shader's dark lift does not turn the
near-black fills gray; the rendered dark panes stay neutral charcoal: window
base `#07070A`, rail `#202023`, list `#212125`, editor card `#292A2F`, search
field `#333438`, settings/palette sheet `#313335`, and field `#454649`.

Secondary ink is `#566450` so 12 DIP metadata clears AA where it is most often read:
5.2:1 on the navigation tint and 6.0:1 on paper. The dark token is unchanged.
Focus uses the full accent color rather than a translucent tint, so the two-pixel ring
keeps at least 3:1 against paper.

## Typography

- **Optima** for the editorial wordmark and empty-vault welcome heading, in regular weight.
- **Avenir Next** for note titles and body text. Titles start at 24 DIP and body text
  at 17 DIP with 1.6 line height. Controls use 13–14 DIP. Section labels, timestamps, counts and helper
  text never fall below 12 DIP. These are baseline sizes subject to OS accessibility
  text scaling, not fixed physical pixels.
- **CJK** glyphs missing from the reading, heading or code font use the platform's
  language-aware fallback so shared Han characters take their regional forms.
- Preview headings use 600 weight at every level; size, not weight, carries the
  hierarchy.
- **Overpass Mono** for code and compact machine data such as timestamps and counts.
- Labels use sentence case. Avoid heavy, widely spaced uppercase navigation.

Optima and Avenir Next are requested from installed system fonts; Apple font files are never
redistributed. Native builds fall back to bundled Overpass when those families are absent.
Native controls and chrome use the platform UI font (default theme size 14 DIP on Windows,
13 DIP on macOS); the Windows header uses that font too. OS scaling must preserve
reachable controls and readable text.

## Workspace

### Windows

Windows keeps the README's Field Notes light/dark palettes: sage navigation,
warm paper, forest-green accents, and the bundled humanist reading families.
Controls and window chrome use the system UI font. On supported Windows 11
systems, Mica sits beneath the window's opaque base while the editor stays opaque for
ClearType text rendering.

Use one integrated 48 DIP toolbar, following the
[Kero chrome pattern](https://github.com/egoist/kero/blob/main/platform.go).
MyGO owns the caption buttons; reserve their reported title-bar insets, keep
drag space around interactive controls, and expose menus through Alt or F10
instead of a permanent menu row. Older Windows versions use an opaque Field Notes
background. Search and navigation surfaces share the MyGO glass treatment across platforms.
The integrated Windows chrome changes the window structure, not the product theme.

### Shared workspace and platform exceptions

Keep the same palette roles, action hierarchy, humanist content families and reading
measure across native platforms. Native note rows are compact and title-only, with a
day heading at the head of each day's run of rows — not a date on every row — and a
to-do control where applicable. Only the updated orders keep a day's notes together;
under the title and created orders a day's notes are scattered, so there every row
carries its own date and no day heading claims a grouping the order does not have. Selection must remain clear without relying on color
alone: the open note is a tinted bordered pill, while multi-selection is a leading
3 DIP rail and a light tint, never a heavier title or a checkbox. Only the pane that
holds the keyboard draws the strong pill; the other keeps a quiet tonal "current"
row, so two rows never compete for the same emphasis. The rail, the list and the
editor are three cards of one shape: the same 12 DIP corner, the same 8 DIP gap to
the window edge and to each other, and an edge of one ink at a strength for each
level: 6% ink over the window base for the rail, 7% for the list and 8% for the editor (a
hairline in the dark, the rail's drawn at 75%). No pane is flush to the edge.
When a search matches only a note's body, its row adds a one-line excerpt
around the match; ordinary rows stay title-only.

The rail scrolls as one surface: tags follow the notebook tree instead of pinning to
the bottom of a growing pane. Editor context (notebook and tags) is a quiet text
control alongside the header actions; structural actions stay behind the
overflow menu. Above the writing surface, a quiet Markdown strip inserts a heading,
bullet, to-do or quote at the caret, and the writing column shares the editor surface
with no inner scrollbar seam. The rail and the note list close with a short fade at
their bottom edge when their content overflows, so a row cut off there reads as
"more below"; a pane whose content fits shows no fade, and neither shows a
persistent scrollbar. The list's header names its scope and count on one line and
keeps sort behind its overflow menu. An empty note list states where writing starts;
only the narrow layout offers its own New note action.

Native writing and preview content share a 700 DIP maximum measure, shrinking with the
pane and responsive side padding. A maximum is a ceiling, not a required width. Favor
space around the document over increasing line length in wide windows.

The note card uses one shared surface inset: top, right, bottom and left all use 24 DIP
in a compact editor and 48 DIP in a wide one. The meta bar, title and body sit on that
spine, so the gap from the toolbar to the title equals the side inset. The writing body
carries no extra inset of its own: its text starts on the card content box below the
Markdown strip, so writing never doubles the top inset. Fixed-height list rows and dense
controls keep their own compact insets; `space/inset-symmetry` lists those exceptions
explicitly instead of loosening the rule, and `space/surface-padding` locks the audited
surface table (note card and reading spine, note and rail rows, search field, settings
sheets, menus and command palette).

Note and rail rows share one 8 DIP row radius and a 12 DIP side choice inset; their
height supplies the vertical air. Menus and palette rows use one equal 8 DIP inset on
panel, heading and row, with an 8 DIP palette search box around the 8/8 input. Settings
sheets use a 24 DIP dialog inset, a 4 DIP top/bottom page inset, an 8 DIP flat nav, 8/12
DIP fields and 8/16 DIP action buttons. General anchors an app identity block (mark,
name, version and one quiet sync/E2EE state line) to the bottom of its page instead of
leaving a hollow body under Appearance.

Use a 4px spacing rhythm: compact gaps 4–8, control/panel padding 12–16, and larger
document margins 24–48, adjusted for available width and text scaling. Keep type,
spacing and material decisions in `shell/design.go`.

The native list begins at 300 DIP and can be resized. macOS puts search/actions in the
list-local header and reserves traffic-light space; its wide inset layout currently
omits the brand group.
Windows has the global integrated header described above, with logo/name first,
then the notebook action. Both preserve the same primary
actions. New note, Sort, Edit, and Preview use Remix Icons. Compact layouts retain
the tooltip and shortcut. Keep system menus, caption controls, Cmd/Ctrl conventions
and native font rasterization. Mica and macOS sidebar vibrancy are platform backdrops, not shared
shader glass. Native corner rendering can differ with the platform renderer.

Notebooks and tags open on demand. Native desktop exposes a temporary inline notebook panel
so dragging notes remains possible. Narrow native windows show the list or editor with an
explicit Back action and a notebook drawer.
Management, search, and recovery controls must remain reachable at compact heights.

### Material roles

Use small radii for controls and tonal surfaces. The workspace is a set of cards of
one shape — the shared 12 DIP corner, an 8 DIP gap to the window edge and between
neighbours — on the flat window base. What differs is only how far each is lifted:
- **Rail.** The lowest: binding tone in the dark, paper in the light where the sage
  tone is too close to the window base to read, a softer 6% edge and no shadow.
- **Note list.** Paper with a fine edge and two soft shadows, a touch taller.
- **Editor.** The strongest, because it holds the focus: the raised paper, a top-lit
  edge in the dark and a two-layer ambient shadow. Its edge stays the same tone as
  the list's; lift, not a heavier border, says which surface is nearest.
The gaps are the resize handles, so no pane draws a divider line. Windows surfaces
stay opaque for ClearType.
Menus and popovers use opaque raised paper, one hairline and one soft shadow.
Quiet note rows have a straight separator. Settings groups use tonal backgrounds,
and selected segments use a fill and border.

Use a solid accent for the primary action and a solid danger fill for destructive
confirmation. Use the shared 6 DIP corner radius for action buttons, including
their hover layers. Secondary toolbar buttons use flat hover and pressed fills. Use the existing Remix Icon
line set for familiar actions such as formatting, moving, and deleting. Each
icon button has an accessible name and a tooltip. Keep visible words for sync
states and confirmation actions.

The [MyGO Glass guide](https://mygo.run/docs/plugins/glass)
assigns Regular glass to readable bars/buttons/panels and Clear to content that brings
its own contrast. Use glass for controls, selection and transient/navigation surfaces,
not document text. The current native rail uses Clear; contrast in the light and dark
palettes still needs visual review before changing its material. Extra app shadows are an
application treatment: the guide's glass rim itself is shadowless. Adding more glass
does not establish platform consistency. `Glass{Native: true}` samples a webview on
supported Macs. This workspace draws its controls with MyGO's cross-platform
renderer on macOS, Windows, and Linux.

The [Native UI index](https://github.com/egoist/mygo/blob/main/docs/ui/README.md)
defines the native widget, focus, overlay and accessibility contracts. Consult the
actual pinned/patched dependency before adopting current-guide APIs. The app retains
MyGO v0.11.1, whose glass carries the Reduce Transparency behavior this design needs:
Reduce Transparency reaches UI and Painter, Regular and interactive glass becomes
opaque theme Surface (an interactive tint survives), Clear becomes opaque theme
Background, and Blur plus soft/hard ScrollEdge becomes opaque theme Background.
High Contrast strengthens the glass rim and adds an opaque theme Border to
reduced-transparency glass. App cards and the window base are opaque fills.

The pinned platform backends read macOS Reduce Transparency and Windows' transparency
setting; Linux does not populate this preference. CPU pixel tests cover all six materials in light and dark; they do not verify
live OS preference toggles, Mica/vibrancy behavior or actual macOS rendering. Native
backdrop requests are unchanged. See `shell/patches/README.md` for maintained patch details.

The footer shows sync status in text. On failure, Details opens the error or the
Dropbox reconnection instructions. Sync now stays available for retryable failures.

## Mark and assets

The mark is a folded-ribbon J monogram in sage, formed from a few flat polygons. Keep it small
beside the wordmark (editorial font where used, system UI font in the Windows header).
The empty vault gives the mark a second home above one New note invitation, where the
platform's traffic-light inset leaves the title bar without it.
Platform application icons place the same mark on paper for legibility.
Keep PNG, ICO, ICNS, and Windows executable resources consistent.

## Interaction and accessibility

Preserve keyboard navigation, visible focus, dialog dismissal/return, explicit destructive
confirmation, save errors, and no-sync operation. Deleting a note, notebook, or tag confirms
first. Cmd/Ctrl+K searches the notes, while Cmd/Ctrl+F finds within the open note
through MyGO's `FindBar`. Typography and layout changes must not
change note persistence or hide controls. Test both writing and reading, empty/error states,
notebook management, and compact windows using rendered screens.
Event-driven motion may settle a state into place, and state entrances settle
immediately when Reduce Motion is on.
No idle animation or new runtime dependency is needed for this visual language.

Compare native platforms using the same commit, disposable notes, theme, viewport
in DIPs and scale. Simulated macOS screenshots are presentation fixtures, not live Mac
evidence. Headless app-content images cannot prove Windows non-client geometry or OS
caption removal; retain separate hidden-HWND checks.

## Reviews

[`docs/award-tier-ux-review.md`](docs/award-tier-ux-review.md) is the dated visual and UX
evaluation, rendered from the real workspace with the MyGO render plugin
(`shell/render_test.go`). Read it before changing materials, the note list, the editor, or
empty and error states. It is a snapshot whose evidence and limits are stated inside it,
not a second specification: when a finding changes a rule here, update this file in the
same change. Its status section records which findings the implementation pass closed.
