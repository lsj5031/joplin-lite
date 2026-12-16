# UI audit — v0.8.0, from `tmp/uicheck/report.md`


## Shadow, highlight and state scale (2026-12-15)

### Inventory before the change

The audit covered every surface that draws depth or state. Values below are
the light / dark values found on `main` at `bb29f27`.

| Surface | Shadow (x, y, blur, spread, colour) | Border and fill | Hover / pressed | Selected / focus / disabled |
|---|---|---|---|---|
| Action and dialog buttons (`actionButton`, `ui.Button`) | none | 1px `outlineControl`; `paperRaised` | MyGO theme fill: hover `paperSunken`, pressed `hairline`; `motionPress` | no selected; theme focus ring 2px `routeBlue` offset 1; MyGO disabled 0.5 dim |
| Primary buttons (`+`, Save, Restore) | none | accent fill `routeBlue` / `routeBlueDeep` hover / `routeBlueDown` pressed; `AccentText` paper (dark `paperSunken`) | same accent transition | no selected; theme focus ring; disabled 0.5 dim |
| Chrome/icon buttons (gear, toolbar, status, clear, kbd hint) | none | transparent, transparent border | hover `navyLine` (#DCE3D6 light, #364130 dark), pressed `hairlineStrong` (#A8B69F, #67765C); `motionPress` | theme focus ring; busy sync button `Disabled` 0.5 dim |
| Rail and notebook rows | none | `chosenPill`: rest transparent; error drop target `routeBlue` 0.20 + border | unchosen hover `RGBA(15,29,20,.055)` / `RGBA(232,236,223,.06)`, pressed `RGBA(15,29,20,.10)` / `RGBA(232,236,223,.10)` | strong chosen light `violet .24` + `.38` edge, dark `.34` + `.62`; quiet chosen light ink `.07`, dark `tintChosen .05`; hover/pressed variants; pressed passed `false`; theme focus ring |
| Note list rows | none | same `chosenPill`; separator `hairline .7` | unchosen hover/pressed from `chosenPill`; bulk selected `violet .10 + .04 hovered`; load flash `violet .18 * pulse` | current row strong/quiet `chosenPill`; todo checkbox 18 wrapper, 15 square radius 3, fill `paperRaised`, border `outlineControl`, done `violet`, check `paperRaised`; no checkbox hover border; default ring around wrapper; pressed `false` |
| Segmented control | none | track `paperSunken`, 1px `outlineControl`, radius 8 | hover `paperRaised .65` inkNavy; pressed `violet .30` | active `violet .16` + 1px `violet` border, bold; `motionPress` colours; base theme ring |
| Search field | focused glow `0,0,0,3.5` spread `routeBlue .28`, animated from 0 | rest no border, `fieldFill` (`paperRaised .24` / light ink `.06`) glass, radius 12; focused border 1px `routeBlue .70`; inner input focus transparent | clear/saved buttons `chromeButton`; kbd hint hover `paperSunken .75` | custom glow instead of shared ring; no selected; disabled n/a |
| Dialogs and sheets (`modal`, welcome, settings, conflict, backup, shortcuts) | dialog `0,10,30,0` `shadowPopover`: light `RGBA(15,29,45,.22)`, dark pure black `.45`; max size window − 40 | panel `paperRaised`, 1px `hairline`, radius 9; welcome `paperSunken .55` border `hairline` radius 9; settings cards `paperSunken .55` radius 6 no border; conflict cards `paperSunken` border `hairline` radius 6 | buttons `actionButton`; drawer scrim `inkNavy .24` light/dark | modal scrim `inkNavy .30` in both themes (washes the dark window grey); theme focus ring; disabled 0.5 dim |
| Command palette | dialog panel above; input row none | input row `paperSunken`, 1px `outlineControl`, radius 6, inner `TextInput` still draws its own `outlineControl` border (double border) | rows `chosenPill` strong with pressed passed `true` | theme focus ring; disabled n/a |
| Note-history dialog | dialog panel above; preview card none | preview card `paperSunken`, border `hairline`, radius 6 | rows `chosenPill` strong, hover/pressed passed | selected row always strong (`strong=true`); theme focus ring |
| Menus and sync-target popup | menu `elevateSurface`: `0,6,16,0` `shadowPopover`; sync picker `0,10,30,0` `shadowPopover` | menu `paperRaised`, border `hairline`, radius 9; sync picker `paperRaised`, border `hairlineStrong`, radius 6 | `menuRow`: hover `paperSunken`, pressed `hairline`, chosen `violet .12` + violet text; sync item hover/highlight `violet .16` | theme focus ring; no per-row shadow |
| Toolbars (top bar, editor header, writing tools, bulk bar) | none | transparent icon buttons 28×28 via `chromeButton`; plain mode button min-height 28; no container shadow | `chromeButton` navyLine/hairlineStrong; `contextPill` hover/pressed `navigationTint .55` light / `tintHover` dark, no distinct pressed | `+` primary accent; theme focus ring; busy/disabled 0.5 dim |
| Status bar | none | transparent, top border `hairline .65`, min height 32 | `footerAction` = action button + `outlineControl`; sync `iconButton` | busy `Disabled(true)` 0.5 dim; theme focus ring |
| Attachment and PDF preview rows | none | row `paperSunken`, border `hairline`, radius 6; row buttons raw `ui.Button` | raw button theme hover `paperSunken`, pressed `hairline`; no `motionPress` transition | theme focus ring; disabled 0.5 dim |
| Checkboxes: standard (`ui.Checkbox`) | none | box 16 radius 4, fill `windowBase` (`t.Background`), border `outlineControlHover`; checked `violet`, check `AccentText` | hover border `violet`; no pressed fill | row `FocusRing(false)`, box draws theme ring 2px `routeBlue` offset 1; disabled 0.5 dim |
| Checkboxes: todo row | none | 18 wrapper, 15 square radius 3, fill `paperRaised`, border `outlineControl`; done `violet`, check `paperRaised` | hover only row pill; box border/ fill static | default ring around 18 wrapper, not the 15 box; disabled 0.5 dim |
| Checkboxes: Markdown preview | none | 16.15px box, radius 3, 2px `th.Muted` (`inkSoft`); checked `routeBlue`, check hardcoded `RGB(255,255,255)` | no hover/press | default box ring; interactive via `OnTask` |

**Where similar controls disagreed.** Dialogs used `0,10,30` while menus used
`0,6,16`; panels had three radii/borders and pure black shadows in dark; the
search field drew its own blue glow and suppressed the theme ring while every
other control used the 2px `routeBlue` ring; the command palette input painted
two borders; settings cards, welcome card and conflict/history/attachment cards
used three different inset treatments; menu hover went darker in dark mode and
pressed was not a consistent step; dark `SurfaceHover` darkened (`paperSunken`)
while dark `SurfacePressed` lightened (`hairline`), opposite of the light
theme; chrome buttons used opaque `navyLine`/`hairlineStrong` instead of the
row hover tint; three checkbox families used different sizes, borders, check
colours and hover/focus treatments; attachment/PDF buttons skipped the shared
transition.

### Scale applied

The scale lives in `shell/design.go`; MyGO's theme state helpers
(`SurfaceHover`, `SurfacePressed`, `BorderHover`, `AccentHover`,
`AccentPressed`, `Focus`, `FocusRingWidth = 2`, `FocusRingOffset = 1`, default
disabled auto-dim 0.5) carry it into standard widgets. MyGO has no elevation
helper, so the two shadow recipes are hand-built tokens and helpers with a
single source of truth.

| Role | Light | Dark |
|---|---|---|
| Raised shadow: `0, 2, 6, 0` | `RGBA(15,29,20,.10)` | `RGBA(5,10,7,.28)` |
| Floating shadow: `0, 8, 22, 0` | `RGBA(15,29,20,.18)` | `RGBA(5,10,7,.40)` |
| Floating/raised edge (`elevatedEdge`) | `hairline` | `RGBA(232,236,223,.20)` brighter edge |
| Scrim (`scrim`) | `RGBA(15,29,20,.30)` | `RGBA(5,10,7,.58)` |
| Hover tint (`tintHover`) | `RGBA(15,29,20,.055)` | `RGBA(232,236,223,.07)` |
| Pressed tint (`tintPressed`) | `RGBA(15,29,20,.10)` | `RGBA(5,10,7,.18)` |
| Quiet selected (`tintChosen`) | ink `alpha .07` | light ink `alpha .10` |
| Quiet selected hover / pressed | `.10` / `.13` | `.16` / `.12` |
| Strong selected fill | `violet .24` / hover `.34` / pressed `.38` | `violet .34` / hover `.46` / pressed `.40` |
| Strong selected edge | `violet .38` / `.52` / `.56` | `violet .62` / `.78` / `.70` |
| Preset / focus ring | `Focus = routeBlue #566C4A`, 2px, offset 1 | `Focus = routeBlue #C1D2AD`, 2px, offset 1 |

Hover is a light tint on the surface and stays weaker than selected; selected
keeps its strong and quiet tints; pressed is darker than hover in both
palettes (in dark, pressed uses a dark green tint instead of a light ink
tint). Shadows and scrims are tinted from Field Notes ink, never pure black.
In dark, the brighter `elevatedEdge` and top-lit editor gradient carry the
lift while shadows stay light.

### What changed per control group

- **Buttons and toolbars.** `chromeButton` now uses `tintHover`/`tintPressed`;
  `actionButton` and `dialogPrimary` inherit the theme `SurfaceHover`/
  `SurfacePressed` tokens; `dangerTheme` uses dark-aware `signalRed*` tokens
  instead of hard-coded light hex values; attachment and PDF buttons use
  `actionButton` so they share `motionPress`.
- **Panes.** `railCard` stays flat; `listCard` and `editorCard` share
  `applyRaisedShadow`. The editor keeps its stronger paper and dark top-lit
  edge so the three-step material hierarchy remains, without a third shadow
  level.
- **Rail and note rows.** `chosenPill` uses the shared selection tokens and
  `tintHover`/`tintPressed`; bulk selection uses quiet selected tokens; todo
  checkboxes are 16px radius 4 boxes inside the 18px hit area with border
  hover and themed focus ring.
- **Segmented control.** Its track keeps `paperSunken` + `outlineControl`;
  hover and pressed use the shared neutral tokens; the active segment uses the
  strong selected fill/edge on hover and press.
- **Search field.** Rest edge is 1px `fieldEdge`; the custom glow shadow is
  gone; the field uses the shared theme ring through `FocusRingWithin`; the
  inner input turns its own ring off; the kbd hint uses neutral hover/pressed
  tints.
- **Dialogs, menus, palette, sync picker and history.** All floating surfaces
  use `floatingSurface` (radius 9, `elevatedEdge`, floating shadow) and the
  shared scrim; dialogs keep `floatingMargin = 32` around them so the shadow
  fits inside the window. The palette input row uses one border and
  `FocusRingWithin`; the sync picker popup uses the same floating panel radius
  and shadow; its items use `chosenPill`.
- **Cards, attachment rows and checkboxes.** Settings cards, conflict cards,
  history preview, attachment rows and welcome card use `wellCard`
  (`paperSunken .55`, 1px `hairline`, radius 6; welcome keeps radius 9).
  Standard `ui.Checkbox` stays on the theme; todo rows match it; MyGO's
  Markdown task checkbox patch uses the theme border/`Accent`/`AccentText`
  with 1px border, 16px box, radius 4 and hover/press states.
- **Focus rings.** MyGO now paints the theme ring for text inputs and
  `FocusRingWithin(true)` compound boxes (search field, palette input row,
  clipped note-title box); the note body uses an inward offset inside the
  clipped editor card. The palette row no longer draws two borders.

### Checks added

`shell/patches/mygo-state-scale.patch` exports painted shadows (`Shadows`),
clip flags (`Clips`), and the painted focus ring (`Ring`, `RingColour`,
`RingWidth`, `RingOffset`) in the uicheck debug tree, and adds
`FocusRingWithin` plus the theme-driven Markdown checkbox.

| Rule | Severity | What it measures |
|---|---|---|
| `elevation/scale` | E | Every painted shadow is one of the two theme recipes (geometry and colour), not stacked, never pure black; dialogs use the floating recipe. |
| `layout/shadow-clip` | E | Every shadow's conservative MyGO reach stays inside the window and inside every clipping ancestor. |
| `state/hover-scale` | E | Per palette contrast over the surface: hover < quiet selected < strong selected, and pressed is darker than hover for neutral, quiet selected and strong selected fills. |
| `state/focus-ring` | E | Every focus stop paints a ring with the theme colour and width; the offset matches the theme unless the control sits inside a clipping ancestor and rings inward. |

Synthetic tests in `shell/uicheck_rules_test.go` prove each new rule fires on
a broken tree or probe and passes the real tokens. The full sweep is 26 states
× 3 sizes × 2 themes = 156 trees, live focus walk (832 stops), hover/press
walk, all dialogs, menus and probes: `E=0 W=0 I=0 unmeasured=0`.

### Deliberate exceptions kept

- **Three-step pane material contract** (`DESIGN.md`): the rail remains flat
  with no shadow; the list and editor share the one raised shadow while the
  editor keeps its stronger paper and top-lit dark edge. Forcing the rail to
  cast a shadow or giving the editor a third shadow would fight the deliberate
  material hierarchy.
- **Flat secondary and toolbar buttons** (`DESIGN.md`): ordinary, chrome and
  toolbar buttons stay flat at rest (fill + outline + hover/press tint only),
  with no raised shadow.
- **Immediate row selection**: the virtualized note list and rail rows select
  when pressed, so a held `pressed` flag is not passed to `chosenPill` there;
  the pressed state is the selected state. Menu, palette, history, sync-picker
  and context-pill rows do show the pressed step.
- **Compound field rings**: the search field, palette input row and clipped
  note title ring the whole field box with the shared theme ring rather than
  ringing the inner input; this keeps the ring visible around the control and
  inside the title's clip.
- **Disabled controls**: MyGO's automatic 0.5 dimming is kept as the single
  disabled contrast treatment; no separate disabled palette was added.

Homepage media was not re-shot; the bundle is ready for review first.

## Ink-centre icon alignment (2026-12-15)

`align/icon-text` now compares painted ink, not layout boxes. MyGO exports
`IconInkTop`/`IconInkBottom` (rasterised SVG artwork bounds) and
`TextInkTop`/`TextInkBottom` with `InkText` (the cap-height ink bounds of a
label or an input's placeholder/value) in the debug tree. The rule pairs each
icon cell with the nearest side-by-side label cell in the same parent, across
single-purpose wrapper columns, and flags a difference of more than 1px
between the icon ink centre and the label cap-height ink centre. Its entry in
the harness rule list (`uiRules` in `shell/uicheck_types.go`) reads:
`align/icon-text` — W — `more than 1px off (icon ink vs label cap ink)`.

Toolkit: `shell/patches/mygo-label-ink-align.patch` adds `Font.CapHeight` /
`text.System.CapHeight` (CoreText, DirectWrite, 0.72em fallback) and
`ui.LabelIcon(c, icon, size, labelSize, ink)`. The helper centres the SVG's
ink on the label's cap-height ink centre using the inherited font family and
weight. The shell's `iconOnCap` delegates to it, and MyGO's `SidebarItem`,
search-field magnifier, Markdown `CopyButton` and alert title use it too. The
app and MyGO previously centred the icon in a line box with descender room,
which put the icon about 3–4px above the label's visual centre.

Sweep: 26 states × 3 sizes (900×600, 1280×800, 1600×1000) × 2 themes
(light, dark), 156 trees; `align/icon-text` has 0 findings after the fixes.

Deliberate exception: the editor attachment row
(`shell/attachment_preview.go`) centres its 20px file-type icon on the whole
two-line filename + size row, not on the filename's cap-height centre.

Read-only pass. Nothing in `shell/` was changed; the numbers come from
`bash shell/uicheck.sh` on `main` at `95d6e29`.

Sweep: 24 states × 3 sizes (900×600, 1280×800, 1600×1000) × 2 themes
(light, dark) = 144 trees, 16,685 findings.

The rules file has 58 rule ids in 9 groups. The groups below are by **cause**,
not by rule: one fix removes every failure in its row.
"Failures per line" is the count divided by the places a fix touches.

| # | Cause | Failures | Lines | Per line |
|---|---|---|---|---|
| 1 | The spacing rhythm is 6/10/14, not 4/8/12 | 10,272 | 127 | 81 |
| 2 | Hairline tokens are too close to their surface | 1,617 | 4 | 404 |
| 3 | Note rows and two headers carry asymmetric padding | 1,224 | 3 | 408 |
| 4 | `space/row-height` compares children of any container | 964 | 1 (rule) | 964 |
| 5 | Note titles use line height 1.25 on 13pt text | 636 | 2 | 318 |
| 6 | Icons sit about 3px below the cap height | 508 | 4 | 127 |
| 7 | Colours are written inline, outside the theme | 504 | 6 | 84 |
| 8 | Icon buttons keep 0px of padding inside the border | 292 | 3 | 97 |
| 9 | `layout/empty-state` reads only direct children | 266 | 1 (rule) | 266 |
| 10 | Note titles are cut with no tooltip | 108 | 1 | 108 |
| 11 | The splitter is 8px wide | 96 | 1 | 96 |
| 12 | `target/cursor` cannot name the resize cursor | 96 | 1 (harness) | 96 |
| 13 | Code block label and Copy chip are 13.6pt | 56 | 2 | 28 |
| 14 | `layout/spill` cannot see a scroll area | 20 | 1 (rule) | 20 |
| 15 | Control heights differ by under 0.6px | 12 | 1 (rule) | 12 |
| 16 | Three small leftovers | 14 | — | — |

---

## 1. The spacing rhythm is 6/10/14, not 4/8/12 — 10,272 failures

**Cause.** The app lays out on a 2px rhythm of 4, 6, 10, 14, 20; the rules
expect one 4px grid and a 4/8/12/16/24/32/48 scale. Every gap and padding that
uses 6, 10, 14 or 20 fails both rules. It starts at `shell/design.go:179-180`
(`rowHeight = 36`, `cardGap = 8`) and then lives in the call sites.

**Rules.** `grid/4px` 5,734 and `grid/scale` 4,538.

**Example.** `grid/4px . command-palette . 1280x800 . dark . 6186453b… . x 17, y 179, right 299, bottom 215`. The values that repeat most: `gap 6` (840 boxes), `x 17` (722), `pad right 10` (598), `right 299` (488).

**Places.** 127 call sites: `shell/workspace.go` 65, `shell/native.go` 29, `shell/design.go` 15, `shell/history.go` 6, `shell/preview.go` 3, `shell/searches.go` 3, `shell/onboarding.go` 3, `shell/shortcuts.go` 2, `shell/attachment_preview.go` 1.

**On screen.** Gaps of 6 become 8, paddings of 10 and 14 become 8 and 12, and
a few rows grow 2–4px. Nothing moves far, but every screen shifts slightly and
the panes get roomier.

**Verdict.** A deliberate look, and only a rule being strict. The design has a
consistent 2px rhythm; it is not on the 4px grid the rules measure. Fix only if
you want the 4px grid as a project rule.

## 2. Hairline tokens are too close to their surface — 1,617 failures

**Cause.** Two tokens carry every separator and most control outlines:
`hairline` `#DCE3D6` and `hairlineStrong` `#A8B69F` in the light palette
(`shell/design.go:39-40`), `#364130` and `#67765C` in the dark
(`shell/design.go:76-77`). Against paper they measure 1.2:1 and 2.2:1; the
rule wants 3:1 for anything that is not decoration.

**Rules.** `contrast/nontext` 1,617.

**Example.** `contrast/nontext . command-palette . 1280x800 . dark . auto#1568… . border 1.53:1 #364130 on #1A211A`. The pairs that repeat most: `#364130 on #20271F` (361), `#DCE3D6 on #F9FAF5` (289), `#A8B69F on #F9FAF5` (87).

**Places.** 4 lines (two tokens, two palettes). The callers that use
`hairlineStrong` for a control edge are the ones that matter: trees, fields,
dialog buttons.

**On screen.** Separators get darker (about 3:1) and control outlines get a
clearer edge. The window reads slightly stronger; the quiet look that the
hairline rule is for gets less quiet.

**Verdict.** Split. Separators are decoration and exempt — a deliberate look.
Field and button outlines are not decoration — a real WCAG 1.4.11 issue. The
cheap fix is a third token, `hairlineControl`, for outlines only.

## 3. Note rows and two headers carry asymmetric padding — 1,224 failures

**Cause.** Three call sites pad left and right, or top and bottom, by different
amounts. The big one is the note row: `shell/workspace.go:1816`
`.Padding(0, 10, 0, 12)` — 10 on the right, 12 on the left. Then
`shell/workspace.go:769` `.Padding(4, 8, 6, 8)` (rail scroll) and
`shell/workspace.go:1438` `.Padding(2, 12, 6, 12)` (bulk bar).

**Rules.** `space/padding-symmetry` 1,224 (800 left/right, 424 top/bottom).

**Example.** `space/padding-symmetry . command-palette . 1280x800 . dark . 6186453b… . pad left 12, right 10`.

**Places.** 3 lines.

**On screen.** Every note row's text starts 11px from each edge instead of 12
and 10. The row looks centred. Nothing else changes.

**Verdict.** A real bug by the design's own rule. It is the cheapest visible
fix in the list.

## 4. `space/row-height` compares children of any container — 964 failures

**Cause.** Not the app. The rule (`shell/uicheck_rules_ae.go:320`) groups the
children of every container with three or more children and expects one height.
In a dialog, a column of label, field and button rows is not a list, so a
correct layout fails.

**Rules.** `space/row-height` 964.

**Example.** `space/row-height . dropbox-connected . 1280x800 . dark . … . row height 29.31, others 142.02`.

**Places.** 1 function: only compare children of a node whose role is `list`,
or rows that share a key prefix.

**On screen.** Nothing — the app is not wrong here.

**Verdict.** Only a rule being strict. It should be fixed in the harness before
the number is trusted.

## 5. Note titles use line height 1.25 on 13pt text — 636 failures

**Cause.** `shell/workspace.go:1890` and `:1892` set `.LineHeight(1.25)` on the
note title and the note row's title. 13 × 1.25 = 16.25px: not a multiple of 4,
and under 1.3 × the size.

**Rules.** `type/line-height` 636 (606 of them on this one text style).

**Example.** `type/line-height . command-palette . 1280x800 . dark . … . line height 16.25 is not a multiple of 4, line height 16.25 is under 1.3 x 13`.

**Places.** 2 lines. A 1.3 multiplier (or 20px fixed) fixes both.

**On screen.** Note titles sit about 4px taller; the list rows grow 4px each,
so six rows fill a screen instead of seven.

**Verdict.** A real bug by the rule, a deliberate look by intent — the tight
line height keeps the dense list compact. Choose one.

## 6. Icons sit about 3px below the cap height — 508 failures

**Cause.** Icon rows centre a 13–15px icon in a 28px box while the label's cap
centre is higher. It starts in `shell/design.go:405` (`iconButton`), `:412`
(`iconButtonInk`) and `:429` (`toolbarIconButton`), and the same centring shows
in the palette rows and menu rows.

**Rules.** `align/icon-text` 508, every one at the same 2.97px offset.

**Example.** `align/icon-text . command-palette . 1280x800 . dark . auto#1077… . icon middle 277.31, cap middle 274.34`.

**Places.** 4 lines to shift the icon by its own baseline, in the three button
helpers and `menuRow`.

**On screen.** Icons move down about 1.5px to sit level with the letters. The
change is small; it is the difference between "drawn" and "placed".

**Verdict.** A real polish bug. It is the classic optical-centre miss the rule
exists for.

## 7. Colours are written inline, outside the theme — 504 failures

**Cause.** Six literals bypass the palette:
`ui.RGBA(15, 29, 20, 0.13)` and `ui.RGBA(255, 255, 255, 0.06/0.14)` in
`shell/workspace.go:469-472`, the card edges `ui.RGBA(15, 29, 20, 0.06/0.07/0.08)`
in `shell/design.go:453`, `:465` and `:485`, which produce the alpha forms
`#0F1D1412`, `#0F1D1421` and `#0F1D1414`, and the white tints `#FFFFFF0F` and
`#FFFFFF24` from the dark-mode row tints (`shell/design.go:578`, `:622`).

**Rules.** `color/token-only` 360 and `color/pure-black-white` 144.

**Example.** `color/token-only . command-palette . 1280x800 . dark . … . background #FFFFFF0F is not a token`.

**Places.** 6 lines, then two named tokens (`edgeCard`, `tintRow`).

**On screen.** Nothing, if the tokens carry the same values. This is a
maintenance fix: one place to change the edge and the tint.

**Verdict.** A real bug by the design's own rule ("the theme is the only place
colour changes"). Deliberate values, wrong home.

## 8. Icon buttons keep 0px of padding inside the border — 292 failures

**Cause.** `shell/design.go:405`: `chromeButton(...).Size(28, 28).Padding(0)`.
The rule asks for about 12px inside a bordered control and fails under 8.

**Rules.** `target/padding-bezel` 292 (information only).

**Example.** `target/padding-bezel . settings-sync . 1280x800 . light . … . bordered control, smallest inset 0`.

**Places.** 3 lines (the three icon button helpers). A 28px box with a 15px icon
has 6.5px a side by geometry; the rule counts the padding property.

**On screen.** Nothing if the box stays 28px. Making it 32px would space the
toolbars.

**Verdict.** A deliberate look (Apple's 28×28), and the rule reads the property
rather than the drawn room. Information only.

## 9. `layout/empty-state` reads only direct children — 266 failures

**Cause.** Not the app. The rule (`shell/uicheck_rules_fi.go:315`) calls a list
box blank when it holds no text *directly*; the app's list items keep their text
one level deeper, so populated lists fail.

**Rules.** `layout/empty-state` 266.

**Example.** `layout/empty-state . command-palette . 1280x800 . dark . note-list . 298x618 with no text` — the note list is full.

**Places.** 1 function: look through descendants.

**On screen.** Nothing.

**Verdict.** Only a rule being strict.

## 10. Note titles are cut with no tooltip — 108 failures

**Cause.** The notebook tree is MyGO's `Outline`, which cuts a long name with
`SingleLine` and sets no tooltip; the app adds no tooltip either
(`shell/workspace.go:1003` `notebookOutlineRow`, reached from `:817`). A 200-character
notebook name cannot be read anywhere.

**Rules.** `type/truncate-not-clip` 36, `layout/long-text` 36,
`layout/min-window` 12 (24 more under `type/wrap-height` are a rule artifact —
the box is one line by design).

**Example.** `type/truncate-not-clip . note-list-long-titles . 1280x800 . dark . auto "A long notebook title that keeps…" . … is cut with no ellipsis`.

**Places.** 1 line: a `Tooltip(nb.Title)` on the row.

**On screen.** Hovering a cut notebook name shows the full name. Nothing else.

**Verdict.** A real bug (silent cut), small fix.

## 11. The splitter is 8px wide — 96 failures

**Cause.** `shell/workspace.go:303`: the splitter is the 8px card gap
(`Width(cardGap)`), so its hit box is 8 × 610.

**Rules.** `target/macos-min` 96.

**Example.** `target/macos-min . command-palette . 1280x800 . dark . splitter:list . 8 x 618`.

**Places.** 1 line: a wider invisible hit box around the 8px column.

**On screen.** Nothing visible; the gap becomes easier to grab.

**Verdict.** A deliberate look (the gap is the handle) with a real target-size
risk. WCAG 2.5.8 has an exception for draggable handles, so it is
information-worthy, not urgent.

## 12. `target/cursor` cannot name the resize cursor — 96 failures

**Cause.** Not the app. The splitter sets `Cursor(ui.CursorResizeColumn)`
(`shell/workspace.go:304`), but the debug export's `cursorName` in the MyGO
patch has no case for `CursorResizeColumn`, so the tree says `default` and the
rule fails a control that is correct.

**Rules.** `target/cursor` 96.

**Example.** `target/cursor . command-palette . 1280x800 . dark . splitter:list . default . pointer for a click`.

**Places.** 1 line in `shell/patches/mygo-uicheck-debug.patch`.

**On screen.** Nothing.

**Verdict.** A harness defect. It must be fixed before this rule is believed.

## 13. Code block label and Copy chip are 13.6pt — 56 failures

**Cause.** MyGO's Markdown code block draws its language label and its Copy
chip at `th.em(0.8)` (`ui/markdown/code.go:104` and `:143`), which is
0.8 × 17 = 13.6 — a size between the 13pt and 17pt tokens.

**Rules.** `type/token-size` 56.

**Example.** `type/token-size . command-palette . 1280x800 . dark . auto "Copy" . 13.6pt`.

**Places.** 2 lines in the MyGO patch, or one line in the app's Markdown theme
if MyGO grows a label size.

**On screen.** The label and the chip become 13pt or 12pt — a half-pixel step
nobody will see.

**Verdict.** A real token break, a very small one. It is MyGO's number, not
the app's.

## 14. `layout/spill` cannot see a scroll area — 20 failures

**Cause.** Not the app. The palette's results list reports a child 444px past
its box; the list scrolls, so this is intended. The rule's scroll test looks
for a `Scroll` role on the container, which the palette list does not carry.

**Rules.** `layout/spill` 20.

**Example.** `layout/spill . command-palette . 1280x800 . dark . auto#3506… . escapes palette-results bottom by 444.65`.

**Places.** 1 function.

**On screen.** Nothing.

**Verdict.** Only a rule being strict.

## 15. Control heights differ by under 0.6px — 12 failures

**Cause.** Not the app. Two palette rows measure 31.82 and 31.31 because their
text wraps to different sub-pixel heights. The rule wants one height to the
pixel.

**Rules.** `space/control-height` 12.

**Example.** `space/control-height . command-palette . 1280x800 . dark . palette:note:5b4a… . height 31.82, variant auto 0 6 bordered uses 31.31`.

**Places.** 1 function: a 1px tolerance on height groups.

**On screen.** Nothing.

**Verdict.** Only a rule being strict.

## 16. Three small leftovers — 14 failures

- `state/error-place` 6: the sync error shows only in the footer at y=766 of
  800. By design — the footer has **Details…**, and the dialog names the error.
- `type/measure` 6: about 102 characters per line at 125% text in the note list.
  The rule estimates 0.5 × size per character; the list is narrow by design.
  Only a rule being strict.
- `motion/first-paint` 2: at 900×600 the first frame has two panes, not three.
  That is the narrow layout, by design.

---

## The 13 unmeasured rules

| rule | what it needs |
|---|---|
| `space/section-rhythm` | a heading role in the tree; a 12pt soft label is not distinguishable from other metadata |
| `color/theme-parity` | the token list split by palette and keyed, not one flat list |
| `color/state-distinct` | two frames of the same control, one hovered and one chosen |
| `layout/scrollbar` | whether a bar is painted, not only that a box scrolls |
| `state/interactive-full` | each control hovered, focused and pressed in turn |
| `state/focus-visible` | the keyboard focus walked through every control |
| `state/dialog-modal` | a press on the content behind an open dialog |
| `state/dialog-stack` | a second dialog asked for while one is open |
| `state/confirm-destructive` | each destructive action pressed, to see what it asks first |
| `state/busy` | a backend slow enough to watch for 300ms |
| `state/busy-fighters` | a press on the sync trigger while a pass runs |
| `state/menu-item` | a menu open, each item hovered |
| `state/menu-anchor` | a menu whose anchor is taken away |
| `state/menu-dialog` | a dialog opened over an open menu |
| `state/persist` | a restart with the saved settings read back |
| `motion/no-shift` | two frames around a press |
| `feedback/action-ack` | a frame 100ms after a committed action |

## What to fix first

In order of failures removed per line changed:

1. `shell/workspace.go:1816` — the note row's 12/10 padding. 800 failures, one line.
2. `shell/design.go:39-40` and `:76-77` — a control-edge token at 3:1. 1,617
   failures, four lines (or two if separators stay quiet).
3. `shell/workspace.go:1890-1892` — line height 1.3 on the note title. 636
   failures, two lines.

Then fix the harness rules before trusting the rest: `space/row-height`
(964), `layout/empty-state` (266), and `cursorName` for `target/cursor` (96).

## The polish pass (2026-12-15)

Six states a person can reach and the audit could not see, and six words that
said the same thing twice.

| Item | What changed | Rule that now sees it |
|---|---|---|
| C1 | A palette row is a `ButtonBase`, so it takes a press. A held row darkens, and a chosen row keeps its violet tint under the pointer. | `state/interactive-full` (chosen rows are in the walk now) |
| C2 | The row under the pointer is styled from its own hover and press, chosen or not. The chosen row no longer loses its hover to its tint. | `state/interactive-full` |
| C3 | The preview no longer forces an underline: a link reads by colour and weight at rest, underlines on hover, and keeps the toolkit's focus ring. | `state/interactive-full` (link) |
| C4 | A history row uses the note list's pill: hover, press and chosen, in both themes. | `state/interactive-full` |
| C5 | While a sync runs the footer trigger says "Syncing" in the quiet ink and is disabled, Save settings is disabled with a hint, and `syncNow` returns before the flush. Typing is untouched. | `state/busy` |
| C6 | A destructive confirm has its own open flag: a press outside closes that flag and nothing else, so the question stays. Escape reads the key and closes it. Every other dialog still dismisses on a miss. | `state/confirm-outside` (new) |
| D1 | The five "Command" subtitles name the notebook the action lands in. | `copy/sentence-case` unchanged |
| D2 | The "Theme" label is gone; the Appearance heading and the Light \| Dark control carry it. | — |
| D3 | Show passwords shares the Synchronization heading's line, above every field it reveals, and appears once. | — |
| D4 | The palette has no Toggle Dark Mode entry. The View menu item and the settings control stay. | — |
| D5 | "saving signs out any old token" moved from the clipper helper to Regenerate's tooltip. | — |
| D6 | One row, "Find in Note", shown only while a note is open. | — |

The harness changed with the code:

- `uiProbeControls` no longer skips a chosen control. Hover and press are
  measured over a selection tint, which is where C1 and C2 lived.
- `state/confirm-outside` is a new rule: a press outside a destructive confirm
  must leave it open, and Escape must close it.
- The confirm dialogs built themselves on every frame until this pass (the
  `wasOpen` guard); that scrim took the pointer from the whole window. Fixing
  it is why the hover findings fell.

Counts: E 7648 → 7638, W 3620 → 3580, I 292 → 292, unmeasured 0. The states
group alone took E to 7630 (the scrim's 12 hover findings and 40 warnings
left); the cuts moved the live walk's twelve probed controls, so the total
came back up by 8 with no new rule failing. Nothing was removed except the
`c.Checked` skip, and `state/confirm-outside` is new: it reports 0 findings.

Screen wording: "Find in Note" lost its second title, the clipper helper lost
its token clause, and the palette subtitles name a notebook. No other sentence
changed.

## Making the checker tell the truth

Every number above comes from the harness, so this pass fixed the harness
first.

**1. The twelve palette-row hover findings.** The rows do repaint on hover;
the measure was wrong. `uiProbeControls` hovered controls that cannot take the
pointer: rows scrolled past the edge of their list (`Clipped` covers a box
clipped by its parent, not by the viewport) and content behind an open dialog.
It now skips a clipped control, skips a control whose overlay state does not
match whether a dialog is open, and skips a node whose box is outside any
scroll ancestor (`uiOnScreen`). No separate pixel probe was needed. The rule
stayed: `color/state-distinct` and the hover half of `state/interactive-full`
went 12 → 0. E 7638 → 7610, W 3580 → 3556.

**2. Menus.** Two states (`note-menu`, `menu-under-dialog`) and a probe that
opens a menu, hovers each item, takes the anchor away, then opens Settings over
the menu. Three rules: `state/menu-item` (an item answers the pointer; a
disabled item does not paint a hover frame), `state/menu-anchor` (a menu closes
when its anchor goes) and `state/menu-dialog` (the menu is gone, a press behind
the dialog changes nothing, Escape closes the dialog). They report 0, 0 and 0.
E 7610 → 8357, W 3556 → 3944, I 292 → 300, trees 144 → 156: the rise is the
two new screens and the menu items the walk now reaches.

**3. The 4px cap.** `uiFiCap` was 40 findings per rule per tree, and every
screen hit it, so `grid/4px`'s 5756 was a floor. The cap is now 4000 and no
screen reaches it: the honest count is 6236. Nothing under the cap was a new
kind of fault — the extra 480 are the same padding values already listed
(7, 10, 6.8, 10.2), now counted instead of truncated. Two runs of one screen
also disagreed by up to 16 findings: notes made in one loop share a timestamp,
so the database returned them in any order, the chosen row sat at a different
place and a different set of rows was in view. `uiStableNotes` and
`uiStableSample` put the list in one order before a tree is captured. A
residual wobble of ±4 remains in `sample-notebook` row heights; it is not
fixed and it is why the totals below are quoted as a range.

**4. What the last piece fixed.** `state/confirm-outside` (a miss leaves a
destructive confirm open) and the press half of `state/interactive-full` were
already measured. `state/busy-fighters` is new: it presses the footer's sync
trigger while a pass runs and checks that nothing is queued. The first version
read the node's `Disabled` flag and reported a fault; the app was right and the
measure was wrong — the flag lives on the element, not on the node the tree
shows, and the press is ignored. The rule presses instead. A link's underline
is still unmeasured: `DebugNode` has no underline field, so no rule can tell an
underlined link from a plain one, and none claims to.

Counts for the piece: E 7638 → 8349, W 3580 → 4004, I 292 → 300, unmeasured
0 (15 with `--fast`). The rise is the two new screens, the menu items the walk
now reaches, and the 4px cap no longer truncating; no screen's look changed.
## The findings, grouped

One line per rule and screen, sorted by count. The kind is what a person
would have to change, not where the number came from.

| count | rule | screen | kind |
|---:|---|---|---|
| 240 | `grid/4px` | command-palette | an off-grid spacing value or box position |
| 240 | `grid/4px` | conflict-notebook | an off-grid spacing value or box position |
| 240 | `grid/4px` | delete-confirm | an off-grid spacing value or box position |
| 240 | `grid/4px` | dropbox-connected | an off-grid spacing value or box position |
| 240 | `grid/4px` | editor-code-image-table | an off-grid spacing value or box position |
| 240 | `grid/4px` | empty-search | an off-grid spacing value or box position |
| 240 | `grid/4px` | error-footer | an off-grid spacing value or box position |
| 240 | `grid/4px` | first-paint | an off-grid spacing value or box position |
| 240 | `grid/4px` | history-selected | an off-grid spacing value or box position |
| 240 | `grid/4px` | markdown-import | an off-grid spacing value or box position |
| 240 | `grid/4px` | menu-under-dialog | an off-grid spacing value or box position |
| 240 | `grid/4px` | note-history | an off-grid spacing value or box position |
| 240 | `grid/4px` | note-list-long-titles | an off-grid spacing value or box position |
| 240 | `grid/4px` | note-menu | an off-grid spacing value or box position |
| 240 | `grid/4px` | quick-tour-1 | an off-grid spacing value or box position |
| 240 | `grid/4px` | quick-tour-2 | an off-grid spacing value or box position |
| 240 | `grid/4px` | quick-tour-3 | an off-grid spacing value or box position |
| 240 | `grid/4px` | quick-tour-4 | an off-grid spacing value or box position |
| 240 | `grid/4px` | sample-notebook | an off-grid spacing value or box position |
| 240 | `grid/4px` | search-results | an off-grid spacing value or box position |
| 240 | `grid/4px` | settings-sync | an off-grid spacing value or box position |
| 240 | `grid/4px` | sync-target-form | an off-grid spacing value or box position |
| 240 | `grid/4px` | tag-panel | an off-grid spacing value or box position |
| 240 | `grid/4px` | workspace-text-125 | an off-grid spacing value or box position |
| 240 | `grid/scale` | command-palette | an off-grid gap or padding value |
| 240 | `grid/scale` | dropbox-connected | an off-grid gap or padding value |
| 240 | `grid/scale` | sync-target-form | an off-grid gap or padding value |
| 240 | `target/padding-bezel` | command-palette | bezel padding off the grid |
| 238 | `grid/4px` | empty-library | an off-grid spacing value or box position |
| 238 | `grid/4px` | welcome-card | an off-grid spacing value or box position |
| 232 | `grid/scale` | menu-under-dialog | an off-grid gap or padding value |
| 212 | `grid/scale` | settings-sync | an off-grid gap or padding value |
| 164 | `grid/scale` | history-selected | an off-grid gap or padding value |
| 140 | `grid/scale` | note-history | an off-grid gap or padding value |
| 128 | `grid/scale` | delete-confirm | an off-grid gap or padding value |
| 104 | `grid/scale` | editor-code-image-table | an off-grid gap or padding value |
| 104 | `grid/scale` | first-paint | an off-grid gap or padding value |
| 104 | `grid/scale` | note-menu | an off-grid gap or padding value |
| 104 | `grid/scale` | quick-tour-2 | an off-grid gap or padding value |
| 104 | `grid/scale` | quick-tour-4 | an off-grid gap or padding value |
| 104 | `grid/scale` | tag-panel | an off-grid gap or padding value |
| 104 | `grid/scale` | workspace-text-125 | an off-grid gap or padding value |
| 102 | `contrast/nontext` | menu-under-dialog | a contrast miss on a border or icon |
| 92 | `grid/scale` | quick-tour-1 | an off-grid gap or padding value |
| 92 | `grid/scale` | quick-tour-3 | an off-grid gap or padding value |
| 84 | `contrast/nontext` | history-selected | a contrast miss on a border or icon |
| 78 | `grid/scale` | empty-search | an off-grid gap or padding value |
| 76 | `grid/scale` | conflict-notebook | an off-grid gap or padding value |
| 72 | `contrast/nontext` | command-palette | a contrast miss on a border or icon |
| 72 | `contrast/nontext` | delete-confirm | a contrast miss on a border or icon |
| 72 | `contrast/nontext` | note-history | a contrast miss on a border or icon |
| 72 | `grid/scale` | search-results | an off-grid gap or padding value |
| 68 | `contrast/nontext` | note-menu | a contrast miss on a border or icon |
| 68 | `grid/scale` | markdown-import | an off-grid gap or padding value |
| 64 | `contrast/nontext` | dropbox-connected | a contrast miss on a border or icon |
| 64 | `contrast/nontext` | settings-sync | a contrast miss on a border or icon |
| 64 | `contrast/nontext` | sync-target-form | a contrast miss on a border or icon |
| 62 | `grid/scale` | empty-library | an off-grid gap or padding value |
| 62 | `grid/scale` | error-footer | an off-grid gap or padding value |
| 62 | `grid/scale` | welcome-card | an off-grid gap or padding value |
| 60 | `contrast/nontext` | editor-code-image-table | a contrast miss on a border or icon |
| 60 | `contrast/nontext` | first-paint | a contrast miss on a border or icon |
| 60 | `contrast/nontext` | tag-panel | a contrast miss on a border or icon |
| 60 | `contrast/nontext` | workspace-text-125 | a contrast miss on a border or icon |
| 60 | `type/line-height` | dropbox-connected | an off-grid line height |
| 60 | `type/line-height` | error-footer | an off-grid line height |
| 60 | `type/line-height` | settings-sync | an off-grid line height |
| 60 | `type/line-height` | sync-target-form | an off-grid line height |
| 56 | `grid/scale` | note-list-long-titles | an off-grid gap or padding value |
| 56 | `grid/scale` | sample-notebook | an off-grid gap or padding value |
| 54 | `type/line-height` | note-list-long-titles | an off-grid line height |
| 36 | `layout/long-text` | note-list-long-titles | long text that overflows |
| 36 | `type/truncate-not-clip` | note-list-long-titles | text clipped instead of truncated |
| 36 | `type/line-height` | quick-tour-1 | an off-grid line height |
| 36 | `type/line-height` | quick-tour-2 | an off-grid line height |
| 36 | `type/line-height` | quick-tour-3 | an off-grid line height |
| 36 | `type/line-height` | quick-tour-4 | an off-grid line height |
| 36 | `type/line-height` | sample-notebook | an off-grid line height |
| 34 | `contrast/nontext` | markdown-import | a contrast miss on a border or icon |
| 34 | `contrast/nontext` | quick-tour-1 | a contrast miss on a border or icon |
| 34 | `contrast/nontext` | quick-tour-2 | a contrast miss on a border or icon |
| 34 | `contrast/nontext` | quick-tour-3 | a contrast miss on a border or icon |
| 34 | `contrast/nontext` | quick-tour-4 | a contrast miss on a border or icon |
| 30 | `type/line-height` | history-selected | an off-grid line height |
| 28 | `space/padding-symmetry` | command-palette | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | delete-confirm | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | editor-code-image-table | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | first-paint | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | history-selected | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | menu-under-dialog | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | note-history | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | note-menu | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | tag-panel | a wrong margin between two named things |
| 28 | `space/padding-symmetry` | workspace-text-125 | a wrong margin between two named things |
| 26 | `contrast/nontext` | empty-library | a contrast miss on a border or icon |
| 26 | `contrast/nontext` | empty-search | a contrast miss on a border or icon |
| 26 | `contrast/nontext` | welcome-card | a contrast miss on a border or icon |
| 24 | `type/wrap-height` | note-list-long-titles | wrapped text measured as one line |
| 22 | `contrast/nontext` | conflict-notebook | a contrast miss on a border or icon |
| 22 | `contrast/nontext` | error-footer | a contrast miss on a border or icon |
| 22 | `contrast/nontext` | note-list-long-titles | a contrast miss on a border or icon |
| 22 | `contrast/nontext` | sample-notebook | a contrast miss on a border or icon |
| 22 | `contrast/nontext` | search-results | a contrast miss on a border or icon |
| 18 | `type/line-height` | command-palette | an off-grid line height |
| 18 | `type/line-height` | delete-confirm | an off-grid line height |
| 18 | `type/line-height` | editor-code-image-table | an off-grid line height |
| 18 | `type/line-height` | first-paint | an off-grid line height |
| 18 | `type/line-height` | menu-under-dialog | an off-grid line height |
| 18 | `type/line-height` | note-history | an off-grid line height |
| 18 | `type/line-height` | note-menu | an off-grid line height |
| 18 | `type/line-height` | workspace-text-125 | an off-grid line height |
| 16 | `space/padding-symmetry` | conflict-notebook | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | dropbox-connected | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | error-footer | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | markdown-import | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | note-list-long-titles | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | quick-tour-1 | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | quick-tour-2 | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | quick-tour-3 | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | quick-tour-4 | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | sample-notebook | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | search-results | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | settings-sync | a wrong margin between two named things |
| 16 | `space/padding-symmetry` | sync-target-form | a wrong margin between two named things |
| 16 | `target/padding-bezel` | history-selected | bezel padding off the grid |
| 16 | `target/padding-bezel` | note-history | bezel padding off the grid |
| 12 | `color/token-only` | dropbox-connected | a colour that is not from the palette |
| 12 | `color/token-only` | menu-under-dialog | a colour that is not from the palette |
| 12 | `color/token-only` | settings-sync | a colour that is not from the palette |
| 12 | `color/token-only` | sync-target-form | a colour that is not from the palette |
| 12 | `layout/min-window` | note-list-long-titles |  |
| 8 | `space/padding-symmetry` | empty-library | a wrong margin between two named things |
| 8 | `space/padding-symmetry` | empty-search | a wrong margin between two named things |
| 8 | `space/padding-symmetry` | welcome-card | a wrong margin between two named things |
| 8 | `type/token-size` | command-palette | a type size that is not a token |
| 8 | `type/token-size` | delete-confirm | a type size that is not a token |
| 8 | `type/token-size` | editor-code-image-table | a type size that is not a token |
| 8 | `type/token-size` | first-paint | a type size that is not a token |
| 8 | `type/token-size` | history-selected | a type size that is not a token |
| 8 | `type/token-size` | menu-under-dialog | a type size that is not a token |
| 8 | `type/token-size` | note-history | a type size that is not a token |
| 8 | `type/token-size` | note-menu | a type size that is not a token |
| 8 | `type/token-size` | tag-panel | a type size that is not a token |
| 6 | `color/pure-black-white` | command-palette | pure black or pure white |
| 6 | `color/pure-black-white` | conflict-notebook | pure black or pure white |
| 6 | `color/pure-black-white` | delete-confirm | pure black or pure white |
| 6 | `color/pure-black-white` | dropbox-connected | pure black or pure white |
| 6 | `color/pure-black-white` | editor-code-image-table | pure black or pure white |
| 6 | `color/pure-black-white` | empty-library | pure black or pure white |
| 6 | `color/pure-black-white` | empty-search | pure black or pure white |
| 6 | `color/pure-black-white` | error-footer | pure black or pure white |
| 6 | `color/pure-black-white` | first-paint | pure black or pure white |
| 6 | `color/pure-black-white` | history-selected | pure black or pure white |
| 6 | `color/pure-black-white` | markdown-import | pure black or pure white |
| 6 | `color/pure-black-white` | menu-under-dialog | pure black or pure white |
| 6 | `color/pure-black-white` | note-history | pure black or pure white |
| 6 | `color/pure-black-white` | note-list-long-titles | pure black or pure white |
| 6 | `color/pure-black-white` | note-menu | pure black or pure white |
| 6 | `color/pure-black-white` | quick-tour-1 | pure black or pure white |
| 6 | `color/pure-black-white` | quick-tour-2 | pure black or pure white |
| 6 | `color/pure-black-white` | quick-tour-3 | pure black or pure white |
| 6 | `color/pure-black-white` | quick-tour-4 | pure black or pure white |
| 6 | `color/pure-black-white` | sample-notebook | pure black or pure white |
| 6 | `color/pure-black-white` | search-results | pure black or pure white |
| 6 | `color/pure-black-white` | settings-sync | pure black or pure white |
| 6 | `color/pure-black-white` | sync-target-form | pure black or pure white |
| 6 | `color/pure-black-white` | tag-panel | pure black or pure white |
| 6 | `color/pure-black-white` | welcome-card | pure black or pure white |
| 6 | `color/pure-black-white` | workspace-text-125 | pure black or pure white |
| 6 | `state/error-place` | error-footer |  |
| 6 | `type/line-height` | conflict-notebook | an off-grid line height |
| 6 | `type/line-height` | markdown-import | an off-grid line height |
| 6 | `type/line-height` | search-results | an off-grid line height |
| 6 | `type/line-height` | tag-panel | an off-grid line height |
| 6 | `type/measure` | workspace-text-125 | a line longer than a comfortable measure |
| 4 | `target/macos-min` | command-palette | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | conflict-notebook | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | delete-confirm | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | dropbox-connected | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | editor-code-image-table | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | empty-library | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | empty-search | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | error-footer | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | first-paint | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | history-selected | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | markdown-import | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | menu-under-dialog | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | note-history | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | note-list-long-titles | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | note-menu | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | quick-tour-1 | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | quick-tour-2 | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | quick-tour-3 | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | quick-tour-4 | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | sample-notebook | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | search-results | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | settings-sync | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | sync-target-form | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | tag-panel | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | welcome-card | a target smaller than the macOS minimum |
| 4 | `target/macos-min` | workspace-text-125 | a target smaller than the macOS minimum |
| 4 | `align/icon-text` | command-palette | an icon and its text not aligned |
| 4 | `align/icon-text` | delete-confirm | an icon and its text not aligned |
| 4 | `align/icon-text` | editor-code-image-table | an icon and its text not aligned |
| 4 | `align/icon-text` | first-paint | an icon and its text not aligned |
| 4 | `align/icon-text` | history-selected | an icon and its text not aligned |
| 4 | `align/icon-text` | menu-under-dialog | an icon and its text not aligned |
| 4 | `align/icon-text` | note-history | an icon and its text not aligned |
| 4 | `align/icon-text` | note-menu | an icon and its text not aligned |
| 4 | `align/icon-text` | tag-panel | an icon and its text not aligned |
| 4 | `align/icon-text` | workspace-text-125 | an icon and its text not aligned |
| 4 | `target/padding-bezel` | delete-confirm | bezel padding off the grid |
| 4 | `target/padding-bezel` | editor-code-image-table | bezel padding off the grid |
| 4 | `target/padding-bezel` | first-paint | bezel padding off the grid |
| 4 | `target/padding-bezel` | menu-under-dialog | bezel padding off the grid |
| 4 | `target/padding-bezel` | note-menu | bezel padding off the grid |
| 4 | `target/padding-bezel` | tag-panel | bezel padding off the grid |
| 4 | `target/padding-bezel` | workspace-text-125 | bezel padding off the grid |
| 2 | `motion/first-paint` | first-paint |  |
| 1 | `state/menu-dialog` | note-menu |  |
| 1 | `state/busy` | sync-busy |  |
| 1 | `state/dialog-stack` | settings-sync |  |

### How much of it is one rounding

`grid/4px` is 6,236 of the 8,341 errors: three quarters of the number.
5,084 of those 6,236 are box positions off the 4px grid (`x 17, y 145`),
not padding values, and they come from the same line height repeated on
every row. The padding and gap values add 1,152 more, in 244 distinct
values, and the top eight values cover only 18.5% of them. So it is not
one value repeated: it is one line height and one 6.8/10.2 pair repeated
across every screen. 8,341 is not 8,341 problems.

### W carries ±12

The warning total moves by 12 between two runs of the same code. One screen
shows one more or one fewer code-block chunk, because MyGO breaks the same
text into lines a little differently in two processes. It is not the sample
data: the note order and the selected row are the same, and the node count is
the same. Quote E as a fixed number; quote W as ±12.

### Reasons beside the rules

A rule that fires on a decision now says so in the report, in a `why` column
next to the rule. Eight rules carry a reason: `grid/4px` and `grid/scale` (the
0.85 compact scale and the 27.2 line height), `space/padding-symmetry` (a row
pads 12 above and 4 below on purpose), `type/line-height` (1.7 x 16 for
reading), `contrast/nontext` (the hairline separators divide, they do not
outline), `color/token-only` (a blended border the rule cannot see),
`color/state-distinct` (a chosen row's tint is a state) and
`target/padding-bezel` (the compact scale again).

### The splitter's grab area

`target/macos-min` reported 104 findings, and all 104 were one control: the
note-list splitter, drawn 8px wide against a 20px minimum.

The splitter has a 20px column with a -6px margin on each side. The gap
stays 8px wide. MyGO includes the left edge of a rectangle and excludes
its right edge. A pointer sweep of the list splitter at 1280×800 reached
all 20 positions from x=302 through x=321. The old probe also tested
x=322, the first pixel outside the splitter.

The live check now probes all 20 positions on each axis. The layout and
pointer tests both use the same 20px minimum.

## Rule scope and checker fixes (2026-12-15)

The UI check is now clean because the layout moved onto the 4px token scale
and because the checker stopped reporting things outside its rules' purpose.
Every exemption below still leaves the real check active; none hides an app
defect found in the sweep.

### Rule-scope exemptions

- **`contrast/nontext`** (WCAG 1.4.11). The rule checks borders and icons of
  clickable controls, focus rings, and icons. It does not check borders on
  non-interactive surfaces: hairline separators, pane and card edges, menu
  and dialog edges, code-block frames, quote bars and input-track edges are
  decoration. WCAG 1.4.11 covers visual information needed to identify UI
  components and states, not separators between surfaces. Real control edges
  that failed were fixed instead: `search-kbd`, the segmented-control track
  and its chosen segment, and the sync-target picker trigger now use
  `outlineControl` or the solid accent at 3:1 or better. A filled control
  whose border matches its fill is measured by its fill against the surface
  behind it, not by the border against itself.
- **`state/error-place`**. The `error-footer` view is out of scope: by design
  the sync failure sits in the footer status line, whose **Details** control
  opens the dialog that names the error. Other views keep the rule active.
- **`target/padding-bezel`**. Inline links in prose (`role=link`, text,
  borderless) are exempt under WCAG 2.5.8's inline-target exception: padding
  them would break the sentence's line flow. Other borderless controls still
  need the 8px bezel.
- **`grid/4px`**. The rule checks spacing tokens and borders: padding, gaps,
  line heights and border widths must sit on the 4px grid (1px and 2px
  borders are allowed). Absolute box edges are not spacing tokens: positions
  and sizes follow text metrics, auto layout and centring, so they can be
  fractional even when every spacing value is on the grid. The two remaining
  off-grid border widths were fixed instead of exempted: MyGO's task checkbox
  uses a 2px border and the Markdown quote bar is 4px wide.

### Checker false-failure fixes

- **`space/row-height`** skips rows with wrapped or truncated text using the
  laid-out line count (`TextLines`) exported by MyGO's debug tree, plus a
  line-height/font-size fallback. A two-line wrapped row is now skipped, not
  only rows over 2.2 x line height.
- **`type/measure`** measures the painted text's widest line (`TextWidth`),
  not the stretched box of a single-line label in a grown row.
- **`align/icon-text`** measures the painted SVG ink centre against the
  label's cap-height ink centre (from real font metrics and exported ink
  bounds), including icon and label cells inside single-purpose wrapper
  descendants; it no longer estimates cap middle from the line box.
- **`motion/first-paint`** expects two large panes below the narrow breakpoint
  (1024px), where the rail is hidden, and three panes above it.
- **Live disabled state**: MyGO's debug tree exports the element's effective
  `Disabled` state (including inherited `Disabled(true)`), not only its static
  accessibility flag. The `state/busy` probe counts keyed disabled controls,
  so the disabled sync trigger is visible to the probe.

---

## Round 2 screen-by-screen review (2026-12-15)

### Method and capture corpus

The running macOS app was reviewed screen by screen and state by state at
1280×754 logical (2×, 2560×1508 px) and at about the minimum window width
(900 logical, 1800 px wide) in light and dark themes. States covered the
welcome and quick tour, workspace and rail, note list (default, many, long
titles, empty, search, scoped, bulk selection, hover), editor (empty, short,
long, scrolled, Markdown source, preview, image and attachment fences, PDF,
focused title and body), palette (default, filtered, no match, long list),
find bar, history (unselected and selected), settings (top, scrolled, bottom,
every sync target, picker open, error, long URLs), shortcuts, sync states
(busy, synced, auth error, offline, details), save error, all menus and
confirmation dialogs, and native context menus.

Final proofs are in `tmp/review/r2/{2x,narrow}/{light,dark}/`: 80 states × 4
combinations = 320 PNGs. Page states came from the in-app capture harness
(`CapturePage`) and the interactive states (hover, editor focus, scroll,
open picker, context menus) were driven with real pointer and keyboard input.
Native `NSMenu` context menus were captured with OS `screencapture`, because
a page capture cannot see the OS menu window.

### Defects found and fixed

14 defects in 5 groups; all are fixed in the commits below.

| Group | Count | Screen / state | What was wrong | Why it matters | Fix |
|---|---|---|---|---|---|
| Layout and layering | 4 | Narrow workspace with drawer and open dialog | Notebook drawer painted above settings, history and confirmation dialogs | A dialog could be hidden behind the drawer while still taking input | Drawer overlay ordered before dialogs in `shell/workspace.go` |
| | | Settings, narrow and 2× (all targets) | Long form clipped fields at the card edge with no cue that it scrolls | Hidden sync fields looked missing | Wrapped field scroll plus bottom fade shown only while content continues below (`shell/native.go`) |
| | | Shortcuts, narrow | Bottom of the shortcut list clipped with no cue | Users could not tell more shortcuts exist | Wrapped scroll plus bottom fade (`shell/shortcuts.go`) |
| | | Editor PDF preview | Page controls detached at the top of the window, away from the PDF block | The control read as belonging to the preview pane, not the PDF | PDF block rendered as a fence with its own title and page controls (`shell/attachment_preview.go`, `shell/preview.go`, `shell/preview_source.go`, `shell/native.go`) |
| Alignment and chrome | 2 | Saved-searches menu | Header and hint text cramped and misaligned with menu rows | Menu looked broken and the hint was hard to parse | Row padding matched to the menu rows (`shell/searches.go`) |
| | | Sync details dialog | Close button stretched across the dialog width | Destructive-looking primary action for a simple dismiss | Close placed in an end-justified row (`shell/workspace.go`) |
| Typography | 1 | Note history, selected snapshot | Preview body used the mono face | Long prose read like code and was slower to scan | Sans `sizeUI` at `gridLineHeight(sizeUI)` (`shell/history.go`) |
| Copy and plurals | 4 | Delete notebook confirmation | `note(s)` placeholder | Uncounted placeholder reads as unfinished copy | `1 note` / `N notes` via plural helper (`shell/native.go`) |
| | | Conflict resolve dialog | `1 lines` | Wrong singular looked careless | `1 line` / `N lines` (`shell/native.go`, `shell/native_test.go`) |
| | | Import, export, backup results | `Imported 1 notes into 1 notebooks` | Same plural error on every one-item result | Count helper used for notes, notebooks and counts (`service/mdimport.go`, `shell/backup.go`) |
| | | Quick tour steps | Text named left, middle and right columns that do not exist at narrow width | Instructions described a layout the reader did not have | Layout-agnostic wording (`shell/onboarding.go`) |
| Markdown and search rendering | 3 | Search results list | Snippets leaked raw Markdown markers and cut words mid-word | Results were hard to read and looked corrupted | Markdown stripped in `noteSnippet` and partial edges trimmed on a token boundary (`internal/store/summaries.go`, `internal/store/search_test.go`) |
| | | Note history snapshot list | Preview line leaked `##` headings and link syntax, including on later lines | List rows showed source instead of content | `historyPreview` renders Markdown to plain words (`shell/history.go`, `shell/history_test.go`) |
| | | Find bar in preview | Active match was not highlighted | Find could not show which match was current | Active match marked and drawn with the theme `Mark` colour (`shell/preview.go`, `shell/native.go`) |

### Deliberate design decisions (exceptions)

Round 1 exceptions still hold: flat rail without shadow, list and editor as
cards, flat buttons, immediate row selection, compound field rings, and the
MyGO 0.5 disabled dim.

New notes for this round:

- **Settings has no tabs by design.** It is one scroll form of grouped cards.
  All groups and all seven sync targets were captured scrolled to the bottom
  and with the picker open; the fade plus scroll is the accepted cue.
- **Quick tour is a compact four-step dialog**, not a spotlight overlay over
  the workspace. Step text now describes controls, not fixed columns.
- **Native context menus and OS popup menus** are OS-drawn `NSMenu` windows.
  They are reviewed in OS `screencapture` proofs; the page capture cannot see
  them.
- **Palette command titles** use the existing menu title-case convention.

### Checks added

- **`copy/plural` (E)** in `shell/uicheck_types.go` and
  `shell/uicheck_rules_fi.go`: flags `(s)` placeholders and `1 notes`, `1
  lines`, `1 words`, `1 files`, `1 items`, `1 days`, `1 attachments`, `1
  notebooks` or `1 tags`. Synthetic firing test
  `TestUICopyPluralRuleFires` in `shell/uicheck_rules_test.go`. The rule
  caught the Markdown import plural defect, which was fixed.
- **Unit tests**:
  `TestSearchSnippetCleansMarkdownAndCutWords` in
  `internal/store/search_test.go` and `TestHistoryPreviewStripsMarkdown` in
  `shell/history_test.go`; PDF preview source and conflict singular tests
  updated.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...`: exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...`:
  exit 0.
- `bash shell/build.sh` and `bash shell/bundle.sh`: exit 0.
- Full UI check `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh`: exit 0,
  `uicheck: E=0 W=0 I=0 unmeasured=0 trees=156`.
- All 80 states were recaptured at both widths and themes (320 PNGs) after
  the fixes; the proofs listed above show the fixed states.

---

## Round 3 numbers, stress and interaction review (2026-12-16)

### Method and capture corpus

Round 3 attacked four angles that Round 2 did not cover: measured numbers,
real content stress, interaction and window behaviour, and a fresh design
read. The evidence is the debug tree and captures, not impressions.

The full UI check is now 29 states × 3 window sizes (900×600, 1280×800 and
1600×1000) × 2 themes = 174 trees. Every painted text node, styled span,
placeholder, icon and shape was walked in all 174 trees; the trees carry
2,510 styled spans. The content stress corpus was 15 real notes in one
notebook plus 200 extra notebooks (201 in the rail), captured at 1280 and
900 in light and dark: a 3,000-line note, an 8-column 450-word table, a long
code block, 6-level nested lists, a 400-character bare URL, huge/tall/wide
short images, an image-only note, a saved empty note, 1-character,
200-character, emoji, CJK and mixed RTL titles, 20 tags and no tags. Captures
are in `tmp/review/r3/{1280,900}/{light,dark}/`; the sweep proofs are in
`tmp/uicheck/`.

### Measured numbers

**Contrast.** Ratios are foreground over its composited background in WCAG
2.x, light / dark. The lowest non-disabled body pair is the dark chosen row
in hover, 4.68:1; the lowest control edge is 3.40:1 (dark control edge on the
editor card). Disabled values are raw / after MyGO's 0.5 dim.

| Pair | Light | Dark |
|---|---|---|
| Primary ink on paper | 10.10:1 | 12.76:1 |
| Secondary ink on paper | 6.00:1 | 7.58:1 |
| Placeholder, search field | 5.17:1 | 8.10:1 |
| Placeholder, dialog field | 6.00:1 | 7.58:1 |
| Placeholder, palette | 5.34:1 | 8.67:1 |
| Chosen row primary, rest | 7.28:1 | 6.03:1 |
| Chosen row primary, hover | 6.22:1 | 4.68:1 |
| Chosen row primary, pressed | 5.82:1 | 5.18:1 |
| Chosen row secondary (before fix) | 4.33:1 | 3.22:1 |
| List header count (before fix) | 3.13:1 | 4.48:1 |
| Syntax comment (before fix) | 4.05:1 | 5.41:1 |
| Control edge on paper / card | 3.78 / 3.85:1 | 3.72 / 3.40:1 |
| Disabled text | 10.10 → 2.62:1 | 12.76 → 4.30:1 |
| Disabled icon | 2.03 → 1.39:1 | 3.15 → 1.76:1 |

**Type.** The app now uses 11 distinct sizes across every state and zoom:
12, 13, 15, 17, 20, 24 at 100%; 15, 16.25, 21.25, 25, 30 at 125%; plus the
fluid 19.2 clipper-token field. The 100% scale is 12/13/15/17/20/24. There
are three weights (400 regular, 600 semibold, 700 bold) and six line heights:
20 and 24 (UI), 27.2 and 34 (body), 18.85 and 23.56 (code at 1.45). Before
the fixes the tree used 15 sizes, including Markdown headings at 25.5, 22.1,
19.72, 17.85, 17 and 15.98, Markdown code at 14.62, and the brand wordmark at
19, 20 and 18 with gaps of 4, 6 and 12 DIP.

**Radii, borders and padding.** Seven radii remain: 1.5 (selection rail),
3.5 (small ticks), 4 (checkbox), 6 (controls, cards, Markdown table, image,
code block and copy), 8 (floating surfaces), 9 (dialog) and 12 (panes). Ten
were used before: the Markdown surfaces added 5.0, 5.1 and 8 and the copy
button 5. Border widths are 1 DIP (11,346 painted edges) and 4 DIP (40, the
Markdown quote bar). Border colours are 21 values across both palettes (11
light, 10 dark), each a role (hairline, control, field, selection edge or
semantic state), not drift on comparable components. Paddings are 0, 4, 8,
12, 16, 24 and 48 DIP only; no 1-2 DIP padding drift remains.

**Alignment.** Measured in the 1280×800 light tree; coordinates are DIP.

| Pane or card | Element | x | Shared column x | Offset |
|---|---|---|---|---|
| Editor card (x=316) | Header controls, title field, preview body | 365 | 365 | 0 |
| Editor card | Title field right edge (w=858) | 1223 | 1223 | 0 |
| List card (x=8) | Search field | 20 | 20 | 0 |
| List card | Header label | 21 | 20 | +1 (border inset) |
| List card | Row pill / row title | 17 / 41 | 20 | −3 / +21 (pill gutter; 20 DIP rail) |
| Settings dialog (x=375) | Card (w=480) | 400 | 400 | 0 |
| Settings card | Heading and field (w=462) | 409 | 409 | 0 |
| Settings card, before | Card width 476 / field width 454 | — | 480 / 462 | −4 / −8 |

### Defects found and fixed

11 defects in 5 groups; all are fixed in the commits below. Interaction and
window checks found no app defect (one probe needed a settle after a wheel
scroll; see below).

| Group | Count | Screen / state | What was wrong | Measured value | Why it matters | Fix |
|---|---|---|---|---|---|---|
| Contrast | 4 | Markdown code block, light | Default syntax comment grey failed body contrast | 4.05:1 | Comments were the hardest code text to read | `editor.TokenComment` set to `inkSoft` (`shell/native.go`); now 5.62:1 light, 8.24:1 dark |
| | | Note list header, both themes | Count was drawn at 70% secondary ink | 3.13:1 light, 4.48:1 dark | The count is metadata a reader uses to trust a filter | Full `inkSoft` (`shell/workspace.go`); 6.00 / 7.58:1 |
| | | Search results, chosen row with a body snippet | Snippet stayed secondary ink on the chosen tint | 4.33:1 light, 3.22:1 dark | A selected result showed unreadable context | Chosen snippet uses `inkNavy` (`shell/workspace.go`); 7.28 / 6.03:1 |
| | | Chosen row, dark hover | Hover tint at 46% alpha dropped primary ink below body contrast | 4.01:1 | Hovering the open note made its title fail AA | Dark selection tints 30/40/36% rest/hover/pressed (`shell/design.go`); hover 4.68:1, pressed 5.18:1 |
| Type scale | 2 | Top bar, rail header, narrow header | Wordmark used 19/20/18 DIP with gaps of 4/6/12 DIP | 3 sizes, 3 gaps | The same lockup changed shape with the window | One `brandLockup` at 20 DIP, 8 DIP gap (`shell/design.go`, `shell/workspace.go`) |
| | | Markdown preview | Heading and code sizes were factor one-offs | 25.5, 22.1, 19.72, 17.85, 15.98, code 14.62 | The document hierarchy did not belong to the app scale | Heading tokens 24/20/17/15/13/12 and code 13 (`shell/native.go`) |
| Radii | 1 | Markdown table, image, code block, copy button | Comparable surfaces used 5.0, 5.1, 8 and 5 DIP | 4 radii | Rounded corners looked unsettled next to one another | Theme radii `CodeBlockRadius`, `CodeCopyRadius`, `TableRadius`, `ImageRadius` all 6 (`shell/patches/mygo-r3-fixes.patch`, `shell/native.go`) |
| Alignment | 1 | Settings dialog cards and fields | Cards were 4 DIP short of the content column; fields 8 DIP short | 476 vs 480, 454 vs 462 | Form text and controls did not share one edge | Cards 480, fields 462 (`shell/design.go`, `shell/native.go`); 0 DIP offset |
| Content stress | 3 | Editor title, 200-character title | Long title clipped at the field edge with no ellipsis or tooltip | 0 DIP ellipsis, no tooltip | The reader could not see that the title continued | `Ellipsis("…")` and `Tooltip(a.title)` (`shell/workspace.go`); full title reachable |
| | | Editor title, mixed RTL title | RTL paragraph aligned to the left | left edge | Mixed Arabic/English title read from the wrong side | Paragraph direction alignment in unfocused single-line inputs (`shell/patches/mygo-r3-fixes.patch`) |
| | | Wide Markdown table | Table clipped at the right edge with no scrollbar | no bar, columns cut at x=1065 | A cut column looked like the table ended there | `.KeepScrollbars(true)` on table scroll (`shell/patches/mygo-r3-fixes.patch`) |

### Content stress results

- **3,000-line note**: top, middle and end rendered; the end view reached
  `3000. Line 3000 of the long stress note` at both themes and contains 1,196
  debug nodes. Row heights stayed 36 DIP throughout. At 900 the panes stack,
  so the centre-of-window wheel scrolls the list; the probe's `reached=false`
  there is that stack, not a lost scroll.
- **Wide table**: 8 columns, 450 words; the table scrolls sideways in its own
  container, the page does not scroll sideways, and the persistent bar shows
  in the permanent `wide-table` state. In the tall 30-row stress table the bar
  sits at the table's bottom, below the fold; see exceptions.
- **Long code block**: wrapped inside the code surface, no horizontal overflow,
  comments now 5.62:1 light / 8.24:1 dark.
- **Nested lists**: six levels fit the measure with no clipping.
- **Long URL**: a 400-character bare URL wraps inside the 700 DIP measure; no
  sideways page scroll.
- **Images**: huge, tall (400×3200) and wide short images clamp to the 700
  measure; the tall image scrolls vertically and causes no sideways scroll.
  Image-only and saved empty notes render without an empty-box flash.
- **Titles**: 1 character, emoji, CJK and mixed RTL all render; the
  200-character title shows an ellipsis in the title field and full text in
  its tooltip; rows stay 36 DIP.
- **Notebooks and tags**: 200 extra notebooks plus the stress notebook show
  `Notebooks 201` in a scrolling rail; 20 tags show `# tag-01 +19`; no-tags
  and no-tag notes show the uncluttered header.
- **Search and rows**: no mid-word ellipsis in search snippets (Round 2 trim),
  no row height change across hover, selection, long titles or CJK.

### Interaction and window results

`TestUIInteractionStress` in `shell/uicheck_interact_test.go` drives the real
window:

- **Rapid switching**: 6 clicks in sequence; the final click's note is
  selected and open.
- **Hover, leave mid-animation**: after 80 ms hover and 300 ms settle the row
  pixels return to rest and `Hovered` is false.
- **Drag across rows**: 21 note rows, release on row 3; every row stays 36 DIP.
- **Dialog over a scrolled list**: list at 500 DIP before Settings, still 500
  after Escape; no scroll jump.
- **Resize**: 1600×1000 gives list 300 / editor 1276; 900×600 and 900×400 give
  list 884 / editor 884 with no negative or collapsed box; the narrow window
  keeps its stacked list/editor panes and 36 DIP rows.
- **Keyboard-only**: 40 Tab presses, 14 distinct focus stops, every stop shows
  a ring, no trap (4 repeated stops was the fail threshold).
- **Menus and palette**: Down/Enter chooses and closes the list menu, Escape
  closes the note menu; Cmd+P, type "settings", Down, Enter opens Settings.
- **Scrolled content under a header**: the preview's 18 DIP edge fade stays
  over content at the top of the preview; the list keeps its own header.
- One probe read `listScroll.Y` before the wheel had settled, which made the
  dialog check report 0 → 500; settling 200 ms before the reading shows the
  list at 500 both before and after. This was a probe timing fix, not an app
  change.

### Fresh design read

- **Type hierarchy**: title 24, H2 20, body 17 now has a clear 1.2× step from
  title to section and 1.18× from section to body, and the 12/13 metadata
  never competes. At 125% the 30/25/21.25 line holds.
- **Optical centring**: the brand mark and 20 DIP wordmark share an 8 DIP gap
  and vertically centred row; header controls, title and body share x=365 in
  the editor; list header sits on the search field column and rows outdent by
  3 DIP for the hover pill. That outdent and the 1 DIP card-border inset are
  deliberate (below).
- **Icon weight**: painted icon inks are 12–15 DIP (15 for most controls, 14
  for the notebook, 13 for the small chevron, 12 for the inline search glyph),
  all in `inkNavy` or `inkSoft`; no icon reads heavier than its neighbours.
- **Quietness**: making the list count full secondary ink and moving the
  chosen snippet to primary ink removed the two “faded metadata” spots. The
  palette, settings cards and Markdown blocks now read as one family. What
  still reads slightly plain is the empty editor card (by design: one line of
  guidance) and the tall table's bottom scrollbar (below).

### Deliberate design decisions (exceptions)

Round 1 and Round 2 exceptions still hold (flat rail, cards, flat buttons,
immediate selection, compound rings, MyGO 0.5 disabled dim, settings as one
scroll form, compact quick tour, OS menus, title-case palette commands).

New notes for this round:

- **Disabled text and icons use MyGO's 0.5 dim** and therefore fail contrast
  on purpose: light text 10.10 → 2.62:1, icon 2.03 → 1.39:1; dark text
  12.76 → 4.30:1, icon 3.15 → 1.76:1. Inactive controls are exempt under
  WCAG 1.4.3; the undimmed colour meets AA, and the state is never the only
  cue (a disabled control is also non-interactive).
- **List header label sits at x=21, search field at x=20.** The 1 DIP is the
  notes pane's own 1 DIP border: the label is aligned to the inside edge of
  the card, the search field to the outside row padding. Snapping it would
  need an off-scale 11 DIP padding.
- **List row pills outdent by 3 DIP** (x=17 vs search field x=20, title
  x=41): the pill gutter uses the card's 8 DIP inner padding plus the 1 DIP
  border; text still aligns at 41 DIP inside the 20 DIP rail. This is the
  hover/selection surface, not a text column.
- **The 19.2 DIP clipper token field is fluid** to fit its monospace value at
  the 462 DIP card content width; it is not a UI text size.
- **Markdown inline-code pills keep their proportional 3.25 DIP radius**
  (13 px × 0.25); the 6 DIP control radius would turn a 13 DIP pill into a
  capsule and make inline code look like a button.
- **Code line height stays 1.45×** (18.85 at 13 DIP, 23.56 at 16.25 DIP),
  not a UI line height; code needs more air for descenders and selection.
- **Tall wide tables keep their horizontal scrollbar at the table's bottom.**
  Pinning a bar to the viewport would either add a nested vertical scroll
  region or overlay cells and hide the last column; the table itself scrolls
  sideways and the page never does. The short wide-table state proves the bar.
- **Scrollbars, drag handles and native OS menus** are OS-drawn; their
  colours follow the platform, not our palette.
- **The brand wordmark ellipsizes only at 200% text in the compact list
  toolbar** (240 DIP list minimum) so the Settings button stays inside the
  pane; at 100% and 125% the lockup is always full.
- **Editor title can ellipsize inside a word** at very narrow widths; the
  tooltip carries the full 200-character value. Search snippets still cut on
  token boundaries (Round 2).

### Checks added

- **`uicheck_types.go` / `uicheck_test.go`**: tree scale, exported styled
  spans (`Spans`), placeholder text, horizontal and vertical overflow, three
  new states (`wide-table`, `long-title`, `rtl-title`), and the tokens
  `sizeBrand`, `sizeMarkdownH4`.
- **`uicheck_rules_ae.go`**: `type/token-size` (including spans),
  `radius/scale`, `border/width`, `space/pad-scale`, `align/dialog-card`,
  `align/card-field`, `layout/overflow-cue`, `contrast/span`,
  `contrast/placeholder`.
- **`uicheck_rules_fi.go`**: `uiSidewaysScroll` skips a container that shows
  a `Scrollbar`.
- **Firing and contrast tests** in `shell/uicheck_rules_test.go`:
  `TestUIRulesFireOnABrokenTree` now fires all 13 rules, including the new
  contrast, radius, border, padding, overflow and alignment rules;
  `TestUICodeCommentContrast` measures 5.62:1 light / 8.24:1 dark;
  `TestUISelectionContrast` measures rest/hover/pressed ink at 7.28/6.22/5.82
  light and 6.03/4.68/5.18 dark.
- **`TestUIInteractionStress`** in `shell/uicheck_interact_test.go`: rapid
  switching, hover leave, drag, dialog over scrolled list, three resize sizes,
  keyboard-only pass and menu/palette keys.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...`: exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...`:
  exit 0.
- `bash shell/build.sh` and `bash shell/bundle.sh`: exit 0.
- Full UI check `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh`: exit 0,
  `uicheck: E=0 W=0 I=0 unmeasured=0 trees=174`.
- `TestUIInteractionStress`: PASS (0.84 s).
- All post-fix states and the stress corpus were recaptured; the proofs are
  `tmp/uicheck/` (174 trees and images) and `tmp/review/r3/` (88 stress
  captures: 40 at 1280, 48 at 900 including narrow editor views).

## Round 4 — the real window

Round 4 ran the bundled app in a real macOS window, not a headless capture.
The pointer and keyboard were driven with `cliclick`, Swift mouse and scroll
helpers, and AppleScript. Captures are 2× window shots at 1280×800 and at the
900×634 minimum, in light and dark. The proofs are in `tmp/review/r4/`
(71 live captures).

### What read correctly in the live window

- **Contrast and type in situ.** Body, muted metadata, links, headings and
  code comments kept their measured ratios at 2×. The 20 pt system text state
  (AX1, 182%) held its hierarchy at 1280 and at 900 wide; the narrow editor
  scrolls rather than clipping.
- **Wide table scrollbar.** The bar sits at the table's bottom, appears on
  hover and scrolls the table sideways. The page never scrolls sideways.
- **Long and RTL titles.** The long title ellipsizes in the header and the
  tooltip carries the full value. The RTL title reads right to left and keeps
  its punctuation.
- **Disabled states.** Back and Forward are dimmed when there is no history;
  Restore this version is dimmed until a version is picked. The dim is the
  documented 0.5 MyGO state, not a second colour.
- **Dark theme after the fix.** The Markdown body is light ink on the dark
  card; headings, links, code and tables read in the same palette.
- **Native chrome.** Traffic lights sit at the standard inset; the title bar
  is 44 DIP; the window clamps at 900×634 including the title bar (900×600
  content). The resize edge and scrollbars are the OS's own.
- **Cursors.** The text I-beam appears over the search field and editor, the
  pointing hand over buttons and links, and the arrow over rows and images.
  Window captures do not include the pointer, so this is a live observation.

### Defects, measured

1. **Dark preview stayed dark-on-dark after a live toggle.** The first dark
   frame built the Markdown theme after `workspace.view` had applied the old
   light palette, then cached it. Body ink measured about 1.4:1 on the dark
   card. Fixed by applying the palette in `prepareMarkdownOptions` before the
   theme is built; `r4-dark-preview-fixed-2x.png`.
2. **History preview showed raw Markdown.** A selected version read
   `**Delete this notebook:**` and `##` markers. Fixed with `historyBody`,
   which strips inline and block markers but keeps paragraphs;
   `history-selected-2x.png`.
3. **First-run and tour copy named the wrong keys and the wrong verbs.**
   The card said “Connect a sync target” and “Import a folder of Markdown
   files”; the tour and empty state said “Ctrl+N / ⌘N”, “Ctrl+E / ⌘E” and
   “Ctrl+K / ⌘K” on macOS. Now “Choose a sync target”, “Import Markdown
   folder”, and the platform's own chord; `first-run-fresh-2x.png`,
   `tour-step1-fixed-2x.png`, `tour-step3-fixed-2x.png`.
4. **File menu offered actions that could not work.** “Remove Sample
   Notebook…” was enabled with no sample, and “Sync Now” was enabled with the
   target off. Both now follow the state; `file-menu-fixed-2x.png`.
5. **Validation and empty states used the wrong voice.** Settings errors were
   lower-case fragments (“enter the WebDAV folder URL”); they are now
   sentences (“Enter the WebDAV folder URL.”). The conflicts empty state no
   longer claims agreement, the history hint only asks for a version when
   versions exist, and the search hint says “title: for titles”;
   `settings-validation-error-2x.png`.
6. **The modal probe compared node IDs, not visible text.** A virtualized
   list rebuilt its rows with new IDs on a repaint, so four dark settings
   states failed with identical text. The probe now compares the visible
   text and label multiset; the rule still catches a real change.

### Motion, measured at 60 fps

- Hover in and out: 83–100 ms. Press: 100 ms. Release: 83 ms.
- Tooltip delay: exactly 600 ms; it hides on pointer move.
- Palette and settings scrim open: 83–100 ms.
- Palette and settings close: 16 ms, one frame. This is a snap, not a fade.
- Rail pane toggle at 1280: one frame, no tween.
- Narrow drawer at 900: 220 ms slide.

The close snap and the rail toggle are recorded as exceptions: both are
native surface changes, and a tween would add latency to a dismissal or a
layout change that already reads as immediate. The drawer is the one place a
slide is the right cue.

### Exceptions

- **200% system text.** macOS's Text Size slider stops at 20 pt (AX1, 182%).
  AX2 (24 pt, about 218%) is stored in the protected
  `com.apple.universalaccess` preference; the write was refused and the
  approval prompt timed out. The app maps AX2 in
  `TestTextScaleForCategory`, and the live AX1 state proves the system read
  and the layout at 182%. AX2 remains unverified in the window.
- **Tooltip at the minimum width.** “Choose a sync target” ends at the right
  window edge (x=899 of 900). The text is not clipped, but the bubble has no
  outer margin. This is MyGO's tooltip placement; changing it would move
  every tooltip in the app.
- **No visible resize grip.** macOS draws no grip in this window; the edge
  resizes and the minimum clamps at 900×634. This is the platform's chrome.
- **Brand lockup absent on macOS.** The traffic lights occupy the rail
  header; the homepage media matches this state.
- **Scrollbars and menus are OS-drawn.** Their colour and thickness follow
  the platform, not the Field Notes palette.
- **Wide table bar stays at the table's bottom.** Pinning it to the viewport
  would overlay the last row or add a nested scroll region.

### Checks added

- `TestPreviewThemeUsesTheNewPaletteWhenDarkChangesMidFrame` builds the first
  dark frame from the dark tokens.
- `TestSyncNowMenuIsDisabledWithTargetOff` and
  `TestRemoveSampleMenuFollowsTheSampleNotebook` keep menu state tied to what
  the app can do.
- `TestTourUsesThePlatformShortcut` rejects a macOS tour that names Ctrl.
- `TestHistoryBodyStripsMarkdown` and
  `TestSettingsValidationMessagesAreSentences` cover the copy fixes.
- MyGO `TestTextScaleForCategory` covers the AX1–AX5 mapping.
- `uiModalBackground` now compares visible text and labels, not node IDs.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...`: exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...`:
  exit 0.
- `bash shell/build.sh` and `bash shell/bundle.sh`: exit 0.
- `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh`: exit 0,
  `uicheck: E=0 W=0 I=0 unmeasured=0 trees=174`.
- Code commit: `2a4ca5e`. This document is the follow-up docs commit.


## Round 5 — live re-theme, accessibility, editing and longer strings

Round 5 ran the bundled app on `main` in a real macOS window at 1280×800 and
at the 900×634 minimum, in light and dark. Theme switches were made live with
the new **View ▸ Toggle Dark Appearance** shortcut (`⇧⌘D`) while each surface
stayed open. Proofs are under `tmp/review/r5/`.

### 1. Live re-theme

Captured before, during and after the switch: welcome and tour (mid-step), the
editor, preview with a table and code, settings with a validation error, the
history dialog with a version selected, the command palette with a query, the
open note menu, search results, a hovered/selected row, the narrow drawer
layout, a visible tooltip, and the long-note stress vault. No stale surface
colour, border, shadow, scrollbar or cached image survived the switch. The
light tooltip bubble in dark theme is the intentional inverse token
(`Theme.Inverse = inkNavy`, `InverseText = paper`), not a cache leak.

**Defect 5.1 — the theme could not be switched with an overlay open.** Every
menu action went through `menuAction`, which beeps and returns while
`modalOpen()` is true, and no keyboard shortcut existed. With the palette,
settings, history, tour or any modal open, View ▸ Toggle Dark Appearance did
nothing, so the live re-theme test could not even start on those surfaces.
Fixed by adding `menuActionAlways` for actions that change no vault state and
binding `CmdOrCtrl+Shift+D` to Toggle Dark Appearance. The action now works
with dialogs, menus and the palette open and leaves them open.
Proof: `palette-light-2x.png`, `palette-dark-2x.png`, `tour-light-2x.png`,
`history-dark-2x.png`, `settings-error-dark-2x.png`, `menu-light-after-2x.png`,
`search-light-2x.png`, `tooltip-hover-light-min-2x.png`.

**Defect 5.2 — the selected-row pill still animated under Reduce Motion.**
`pillFrost.PaintMaterial` cached its start and target colours and always ran
the 110 ms fade, ignoring `Preferences().ReduceMotion`. Fixed by snapping to
the target and skipping the frame request when Reduce Motion is on.
Checked by `TestChosenPillRespectsReduceMotion`; live proofs
`a11y-contrast-transparency-motion-dark-2x.png` and `…-light-2x.png`.

**Defect 5.3 — sample notes named both Ctrl and Command on macOS.** The
Getting started notebook still read `Ctrl+K / ⌘K`, `Ctrl+F / ⌘F` and
`Ctrl+Shift+T / ⇧⌘T` on a Mac. Fixed with `sampleBody`, which rewrites the
sample copy through the platform shortcut helpers. Existing vaults keep their
old copy (the sample is only written on first run); fresh vaults are correct
(`fresh-find-things-light-2x.png`, `fresh-sample-light-2x.png`).
Checked by `TestSampleNotesUseThePlatformShortcut`.

### 2. Accessibility

macOS **Increase Contrast**, **Reduce Transparency** and **Reduce Motion**
were enabled in System Settings and the app was inspected in both themes at
2×; all three settings were restored off afterwards. High-contrast borders and
opaque cards read correctly, and no state relied on an animation to be
understood. **VoiceOver** was turned on and the main flow walked: sidebar,
note list rows, search field, title field, editor, preview, formatting
buttons, settings, history and dialogs. Every control exposed a useful name
and role; the macOS traffic-light buttons are unnamed `AXButton`s as the OS
provides them. The editor is an `AXTextArea` named **Note body**; the preview
is a group named **Note preview**. Icons are not announced as file names.

**Defect 5.4 — a long note's preview was announced as a table of 50-line
rows.** The virtualized preview used a `ui.List`, which MyGO exposes as an
`AXTable` of `AXRow`s. VoiceOver said “table, No selection” when entering the
preview, and a single row bundled fifty lines. Fixed with the MyGO patch
`mygo-r5-preview-groups.patch` (`ListState.RowsAsGroups`) plus
`.Role(ui.RoleGroup)` on the preview list; each chunk is now an `AXGroup` and
Markdown headings/lists stay in reading order. Checked by
`TestLongPreviewReadsAsDocumentNotTable`. Bullet lists themselves still map to
`AXTable` because MyGO maps `RoleList` to `AXTable` on macOS; that is the
platform mapping for every list in the app, recorded as an exception.

**Defect 5.5 — settings overflowing with an error showed clipped buttons
without a scrollbar.** At 1280×800 with a WebDAV error line, the form
overflowed and the Copy/Regenerate row was cut in half with no visible
indicator that the pane scrolled. Fixed with `KeepScrollbars(true)` on the
`settings-fields` scroll container. Proof: `settings-error-dark-2x.png`.

### 3. Real editing

Exercised in the live editor: fast typing, clipboard paste, CJK text, a
3,000-line Markdown block (221,545 bytes, 3,081 newlines), image paste
(`![pasted-image.png](:/…)` inserted), 20 undo steps and 20 redo steps, and
returning to the editor after closing settings. Undo/redo returned the exact
body; typing after the dialog closed went into the editor (no focus loss);
the 3,000-line note stayed responsive and the caret followed the pasted end.
CJK text pasted correctly from a UTF-16 macOS clipboard; an earlier `pbcopy`
run under `LC_CTYPE=C` had already produced MacRoman mojibake in the
clipboard itself, which the app faithfully preserved — not an app defect.
Proofs: `edit-fast-light-2x.png`, `edit-cjk-applescript-2x.png`,
`edit-huge-paste-2x.png`, `edit-undo-before-2x.png`, `edit-undo-20-2x.png`,
`edit-redo-20-2x.png`, `edit-image-paste-2x.png`,
`edit-after-dialog-2x.png`.

### 4. Content fit — 40% longer strings

A temporary stress build lengthened the visible footer status
(“Saved on this computer only”), the sync action (“Set up sync account”),
the settings title (“Application settings”) and the search placeholder
(“Search all notes and notebooks…”). The settings dialog and its action row
held the longer title and labels; the search placeholder clipped its last two
characters behind the `⌘K` badge, with the message still understandable and
the field tooltip carrying the full meaning (recorded as an exception).

**Defect 5.6 — a longer footer action clipped the status line.** The footer
decided whether to stack its two rows by measuring the hard-coded English
string `"Set up sync"` instead of the label it went on to draw. With a longer
label the status truncated to “Saved on this com…” instead of stacking.
Fixed by measuring and rendering one `setupLabel` value; the footer now
stacks when the real action is wider. Proof: `long-strings-main-2x.png`.

### Exceptions

- **Tooltip inverse colours.** The light bubble in dark theme is the designed
  inverse token, not a stale theme.
- **Bullet lists as `AXTable`.** MyGO maps every `RoleList` to `AXTable` on
  macOS; changing that would move every list in the app. The preview itself
  no longer uses a table.
- **Search placeholder at +40%.** It clips the final two characters behind
  the shortcut badge; the field keeps its tooltip and accessible label.
- **Existing sample notebooks keep old copy.** The sample notebook is user
  data after first run, so the shortcut copy fix applies to fresh vaults
  only; rewriting existing sample notes would alter a vault the user may
  have edited.
- **File drag onto the editor** is covered by the existing drag harness and
  was not repeated with a Finder drag in this round.

### Checks added

- `TestToggleDarkMenuWorksWithDialogOpen` — the theme menu item changes the
  theme with a dialog open and carries a keyboard accelerator.
- `TestChosenPillRespectsReduceMotion` — the chosen-row glass paint snaps and
  settles under Reduce Motion.
- `TestSampleNotesUseThePlatformShortcut` — no macOS sample note names Ctrl.
- `TestLongPreviewReadsAsDocumentNotTable` — a long preview is a group of
  groups, never an `AXTable`.
- MyGO `ListState.RowsAsGroups` patch plus its use in `previewContent`.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...`.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...`.
- `bash shell/build.sh`, `bash shell/bundle.sh`.
- `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh`: exit 0,
  `uicheck: E=0 W=0 I=0 unmeasured=0 trees=174`.
- Captures: `tmp/review/r5/`.

## Round 6 — real data, sync targets, destructive paths and speed (2026-12-16)

Round 6 ran the bundled app on `main` in a real macOS window at 1280×800
(2× captures) with throwaway vaults under `/tmp` and real files. It covered
clean first run and relaunch, all seven sync targets and their forms/states,
conflicts, note/notebook/sample deletion, Markdown import with linked files,
attachments, Finder drags, JEX export/re-import, note history, and speed.
Every finding below has before/after captures in `tmp/review/r6/`.

### 1. Destructive actions and real files

**Defect 6.1 — deleting a note left its attachment rows and files behind.**
Captures `71-delete-attached-note-confirm.png`,
`72-delete-attached-note-after.png`. The note disappeared, but its exclusive
PDF and image resources stayed in the database and `data/resources/`.
`DeleteNoteWithDraft` now finds `:/id` references in the stored note and any
pending draft, deletes resources that no other live note references, records
their deletions for sync, and removes their files and rows after commit.
Shared resources remain. Checked by `TestDeleteNote_RemovesOwnedAttachmentsOnly`
and `TestDeleteNote_QueuesRemoteDeletion`. Live: vault E imported a note with two images;
after deleting it, its exclusive image row/file was gone while the image still
referenced by Deep Note remained (`resources` 2 → 1, one file left), with a
success toast (`112-fixed-delete-note-toast.png`).

**Defect 6.2 — delete confirmations omitted attachments and permanence, and
deletion gave no confirmation.** Note/notebook dialogs only said the note was
removed and queued for sync. The note, bulk and notebook dialogs now say that
attachments used only by the notes are deleted too and that there is no trash,
so this cannot be undone (`111-fixed-delete-confirm-wording.png`). Deleting a
note, several notes or a notebook queues a success toast; bulk and notebook
copy account for counts. History restore now shows
`Restored version from Today 04:46. The replaced text is in note history.`
(`121-fixed-history-restore-toast.png`).

**Defect 6.3 — Markdown import ignored relative linked images/files and made an
empty `assets` notebook.** Captures `60-md-import-result.png`,
`61-md-import-broken-image.png`: the result said files stayed where they were,
images rendered broken, and `assets/` became a notebook. The importer now
copies linked local files (including `%20`, unicode and balanced parentheses),
caches duplicates, rewrites links to `:/id`, and skips asset-only folders as
notebooks. The result and dialog report notes, attachments and notebooks
(`Imported 3 notes and 2 attachments into 2 notebooks, skipped 0.`); the
Markdown result copy now says linked images/files were copied and missing links
are left unchanged. Checked by `TestImportMarkdownFolderCopiesRelativeLinkedFiles`
and `TestMarkdownImportDialogReportsTheCounts`. Live in fresh vault E
(`107-fixed-md-import-result.png`, `108-fixed-md-import-folders.png`):
notebooks are only `R6 Folder` and `Sub` (no `assets`), 2 resources exist, and
the imported relative links render both images (`109-fixed-md-import-note.png`),
including the shared Unicode-named image.

**Defect 6.4 — dropping files on the note list did nothing.** Captures
`87-drag-to-list-after.png` and `88-drag-to-editor-after.png`: the editor drop
attached, the list drop was ignored. The note list now accepts dropped files,
highlights while dragging with `Drop files to attach to the open note`, creates
a note if none is open, and shows `Attached N file(s) to “title”`. Checked by
`TestDroppingFileOnNoteListAttachesToOpenNote`.

**Defect 6.5 — clicking an inline image did nothing and long attachment names
had no tooltip.** Image attachments now resolve to a clickable preview kind;
standalone Markdown images are wrapped in a self-link to `:/id` so the existing
link handler opens the original file, while authored links keep their
destination. Attachment rows show the full file name as tooltip when
ellipsised. Checked by `TestPreviewSourceWrapsImageInSelfLink` and
`TestPreviewAttachmentKeepsPDFAndImages`. The imported images render live
(`109-fixed-md-import-note.png`); the click itself is covered by the link
handler test rather than launching an external viewer during the live run.

### 2. Sync, conflicts and errors

**Defect 6.6 — a resolved conflict came back on the next sync.** Captures
`84-conflict-reappeared.png`, `85-resolve-then-sync.png`,
`86-resolve-sync-result.png`. Pull applied a stale remote put for an item whose
delete was still pending locally, recreating the conflict. Pull now skips
remote puts/blobs for items with a pending local deletion for the active scope.
The conflict resolver now queues a sync immediately and confirms the result
(`Kept this version. The conflict was resolved and will sync.` /
`Kept the original note. The conflict copy was deleted.`), reopening the
surviving note when it is in the current list. `TestConflictNoteOnDoubleEdit`
was extended to delete the conflict copy, force a stale delta and assert no
resurrection and removal on the target; conflict toast assertions were added to
shell tests. Live: seeded conflict resolved with toast
(`117-fixed-conflict-toast.png`), DB conflicts `1 → 0`, notes `3` with no
conflict row.

**Defect 6.7 — conflict previews clipped text mid-line.** Capture
`52-conflict-resolve-dialog.png` showed fixed 130px side-by-side boxes cutting
bodies. Both previews are now 240px high and the comparison row is 522 DIPs so
the two 255px cards plus the 12px gap no longer spill 2px
(`116-fixed-conflict-dialog.png`). The harness now measures this with
`layout/conflict-preview`.

**Defect 6.8 — WebDAV/Nextcloud wrong URL or offline showed misleading errors,
auth errors exposed no raw cause, and failure details had no next action.**
Captures `15-webdav-fail-footer.png`, `16-webdav-fail-footer2.png`,
`17-webdav-fail-details.png`, `20-webdav-connect-fail.png`,
`21-webdav-connect-fail-details.png`, `23-launch-no-network-details.png`,
`36-server-fail-footer.png`, `37-server-fail-details.png`,
`41-nextcloud-wrong.png`, `42-nextcloud-fail-footer.png`. WebDAV transport
errors dropped their network cause because the URL could hold credentials; the
backend now keeps only a real `net.OpError`/`net.DNSError` cause (sanitized) and
still hides URL-bearing non-network causes. `wrapAuthError` no longer labels
network failures as `authentication failed` and no longer doubles an existing
prefix. The footer now shows `Details…` for every failed state (including
offline and auth/target failures), and the details dialog shows the cause (plus
retry timing for offline) with `Open settings` and `Try again` actions
(`124-fixed-offline-details-readable.png`: `WebDAV PROPFIND
http://127.0.0.1:9/notes/: request failed: dial tcp 127.0.0.1:9: connect:
connection refused`, buttons Open settings / Try again / Close). Checked by
`TestSyncDetailsAndRetry`, `TestSyncDetailsOffersNextActionForFailedSync`,
`TestWrapAuthErrorLeavesNetworkCauseReadable` and the WebDAV transport tests.

**Defect 6.9 — the footer stayed `Synced 04:16` after local edits, and Sync Now
stayed enabled during a pass.** Local saves did not queue a pass until the
ten-minute ticker; the File menu item remained live while syncing. Saving,
attaching, deleting, resolving a conflict and restoring history now request a
sync when a target is enabled, and the menu item disables while a pass is
pending/running. Live: after editing Organise, the local-folder target file
`e3500cf152e910e700c1041d68b647e0.md` contained `LOCALEDIT` and the footer
showed Synced (`125-fixed-sync-start.png`, `126-fixed-local-edit-synced.png`)
without pressing Sync Now. Existing `TestSyncNowMenuIsDisabledWithTargetOff`
and footer state tests still pass.

### 3. Clean run, export/import, history, speed

- Fresh first run, welcome card, sample tour, relaunch and clean state behaved
  as expected (`01`–`04`, `89`). JEX export/re-import was lossless: the
  confirmation said `5 notes, 4 notebooks and 5 attachments`, explicitly
  nothing overwritten; after import counts matched, all attachment SHA-256
  hashes matched, folder tree/tags/Unicode titles were preserved, and the
  toast reported the same counts (`82`, `83`, `90`, `91`). History restore
  kept the replaced text in history (`92`–`96`) and now shows the restore
  toast (`121`).
- Speed on `/tmp/r6-vault-d` (200 notebooks, 2,000 notes, one 3,000-line note,
  `JOPLIN_METRICS=verbose`): startup wall to window visible 289 ms, `op.boot`
  2.13 ms; long note `op.show_note` max 0.207 ms, `ui.markdown_preview` max
  4.8 ms, `ui.frame` max 9.0 ms; notebook switch `op.reload_notes` p95 4.385
  ms/max 5.241 ms, rail pane max 6.251 ms; search as you type `zephyr` (40
  results) `op.reload_notes` max 5.241 ms. No span above 100 ms after startup
  (`97`–`105`).

### Exceptions

- **Real Dropbox/S3/Nextcloud/Joplin Server connected sync was not run** — no
  accounts/credentials were available. Forms, validation, wrong URL, offline,
  paused and failure states were exercised (`05`–`42`); the same backend and
  error paths are covered by root tests.
- **No Trash or undo-delete exists.** Deletion is immediate and now states
  that plainly in every confirmation; building a Trash feature was out of
  scope for this UI audit.
- **Finder drop onto the note list was not repeated live after the fix** —
  the pre-fix miss is captured (`87`) and the fix is covered by
  `TestDroppingFileOnNoteListAttachesToOpenNote`; the note-list drop path uses
  the same tested `attachDroppedFiles` helper as the editor drop.
- **Inline image click was not fired live after the fix** to avoid opening an
  external viewer; the self-link rewrite and image preview kind are covered by
  `TestPreviewSourceWrapsImageInSelfLink` and the live preview paints both
  imported images (`109`).
- **Auth/target failure details still hide the raw text when the product has a
  dedicated recovery hint** (e.g. Dropbox reauthorization keeps the
  `gojoplin dropbox-auth` hint); other failures show the sanitized cause.

### Checks added

- `shell/uicheck_rules_fi.go`: `layout/conflict-preview` (both conflict
  preview scroll areas at least 200 DIPs high), `state/error-details` (footer
  offers Details and the dialog shows cause + Try again + Open settings),
  `state/confirm-permanence` (delete dialog states cannot be undone and
  attachments go too). Overlap measurement now clips text boxes to their
  clipping/scroll ancestors, so a scrolled preview is compared by visible ink.
  New views `conflict-dialog` and `sync-error-details`.
- `TestDeleteNote_RemovesOwnedAttachmentsOnly` — exclusive attachments and
  files go with their note, shared ones stay, pending drafts are covered.
- `TestConflictNoteOnDoubleEdit` (extended) — resolved conflicts are not
  resurrected by a stale pull and the remote copy is removed.
- `TestImportMarkdownFolderCopiesRelativeLinkedFiles` — linked local images and
  files are copied, rewritten and counted; asset-only folders are not notebooks.
- `TestDroppingFileOnNoteListAttachesToOpenNote` — note-list drop attaches to
  the open note (and creates one when needed).
- `TestSyncDetailsOffersNextActionForFailedSync`,
  `TestWrapAuthErrorLeavesNetworkCauseReadable` — offline classification,
  readable network cause, cause and next-action buttons in details.
- `TestPreviewSourceWrapsImageInSelfLink` — standalone images become clickable
  self-links, authored links keep their destination.
- Conflict resolution and history restore toast assertions added to existing
  shell tests.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...` — exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...` — exit 0.
- `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh` — exit 0,
  `E=0 W=0 I=0 unmeasured=0 trees=186`.
- `bash shell/build.sh` and `bash shell/bundle.sh` — exit 0.
- Captures: `tmp/review/r6/` (01–105 pre-fix, 106–126 post-fix live).

## Round 7 — close-out, tightened rules and homepage media (2026-12-16)

Round 7 ran the final `main` bundle through the full sweep and the live window
at 2× and minimum width, fixed what the live pass found, tightened the Round 6
state rules, and re-shot the homepage media from that build.

### Part A — findings and fixes

The live window at 1280×800 and minimum width covered the six homepage screens
and the Round 4–6 states (theme switch with overlays open, settings with an
error, delete confirm, sync error details, conflict dialog and import result
toast). It found three defects:

- **Theme shortcut while Settings was open left the draft stale.** Pressing
  the theme shortcut with the Settings dialog open changed the live theme but
  left `a.settings.Dark` on the old choice, so Appearance showed the old value
  and Save reverted the theme. `toggleDark()` now updates the draft when
  `a.settingsOpen`; `TestToggleDarkMenuWorksWithDialogOpen` covers it.
- **A note already open did not reopen after resizing into the narrow list.**
  In narrow layout clicking the current row produced no `List.Changed`, so the
  editor stayed hidden. `noteRow` now calls `RowClicked()` and opens the editor
  for the current note when in narrow list mode
  (`TestNarrowResizeKeepsOpenNote`).
- **A toast overlapped the footer `Set up sync` control with the rail open.**
  App toasts now use `toastViewport(c)` in `shell/design.go` with the shared
  toast base and `MarginBottom(space5*2+space1)` lift; empty toast space adds no
  layout padding. `layout/toast-clearance` and the new `toast` state (192 trees
  total) cover it.

Rules that passed for the wrong reason were tightened in
`shell/uicheck_rules_fi.go`:

- `state/confirm-permanence` reads only visible text inside the dialog overlay
  (`uiInDialog`), not background decoys.
- `state/error-details` requires the footer Details control to be a styled
  control box and the details dialog to contain cause text plus styled action
  controls.
- `state/conflict-preview` counts only overlay dialog scroll boxes at least
  200 DIPs high with distinct X positions (side-by-side).
- Added `uiControlBox`, `uiInListChrome`, `layout/toast-clearance`, and
  `TestUIStateRulesIgnoreBackgroundDecoys` (plus toast clearance assertions).

Part A verification: root tests `GOTOOLCHAIN=go1.27.3 go test ./...` exit 0;
shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...`
exit 0; `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh` exit 0 with
`E=0 W=0 I=0 unmeasured=0 trees=192`; `shell/build.sh` and `shell/bundle.sh`
exit 0 (bundle `SOURCE.txt` points at `a049267`). The three live fixes were
re-checked in a throwaway vault with the rebuilt bundle.

### Part B — homepage media from the final build

All six files were re-shot from the final bundle in a real 1280×800 window at
(0, 33), light theme, real macOS traffic lights, fresh sample notes, real
markdown preview/history content, and no debug chrome. Stills were captured
from the real 1280×754 outer window (2560×1508 at 2×) and resized to
1600×943; the poster was captured from the 1280×800 window (2560×1600) and
resized to 1600×1000. The demo was recorded window-only (`screencapture -v -l`
on the app window, so the desktop overlay outside the window was excluded) and
encoded from the first 59.000 s at 1280×800, 30 fps, yuv420p, no audio.

| File | Dimensions | Format / frames / duration | Bytes |
| --- | --- | --- | ---: |
| `site/img/workspace.webp` | 1600×943 | WebP VP8 | 44,836 |
| `site/img/getting-started.webp` | 1600×943 | WebP VP8 | 45,716 |
| `site/img/note-history.webp` | 1600×943 | WebP VP8 | 57,494 |
| `site/img/demo-poster.webp` | 1600×1000 | WebP VP8 | 46,692 |
| `site/demo.mp4` | 1280×800 | H.264 High, 30/1 fps, 1770 frames, 59.000000 s, yuv420p, no audio | 680,895 |
| `site/demo.webm` | 1280×800 | VP9 Profile 0, 30/1 fps, 1770 frames, 59.000000 s, yuv420p, no audio | 783,643 |

Encoded checks: `ffprobe -count_frames` reports 1770 decoded frames for both
videos and the MP4 `nb_frames=1770`; packet counts are 1770 (first PTS 0.0,
last 58.933333 for MP4 and 58.967 for WebM); container duration is 59.000000 s
for both; each has exactly one video stream and no audio. `signalstats` over
all frames gives YAVG 206.99–227.94 (MP4) and 206.99–227.93 (WebM), YDIF max
19.06/19.03, so there are no blank frames; a 30-frame contact sheet (one every
2 s) shows every beat and the final `Sunday plans` note state, with no stale
or overlay frames. The stills show real traffic lights, no overlay or debug
chrome, and the existing ink check (`align/icon-text`) measures 0 findings in
the final sweep across all 192 trees (light and dark, including the workspace,
note-history and history-selected states).

Live Pages check: workflow run `49601178171` deployed `ad4902b` successfully.
`https://lsj5031.github.io/joplin-lite/` returned HTTP 200, showed the same
version label `v0.8.0` twice (no version or tag change), and all six files
returned HTTP 200 with the expected Content-Type and SHA-256 matching the
local files:

- `img/workspace.webp` 44,836 B `image/webp`
- `img/getting-started.webp` 45,716 B `image/webp`
- `img/note-history.webp` 57,494 B `image/webp`
- `img/demo-poster.webp` 46,692 B `image/webp`
- `demo.mp4` 680,895 B `video/mp4`
- `demo.webm` 783,643 B `video/webm`

Part A and media commits: `e291811`, `069dbab`, `a049267`, `ad4902b`.

## Round 8 — flat selected rail row and refreshed homepage media (2026-12-16)

Round 8 removed the stacked highlight on the chosen notebook row in the left
rail. The selected rail row now draws one flat tinted fill, the same
`chosenPill` style as the selected note-list row.

### Layers found on the chosen rail row

| Layer | Before | Source |
|---|---|---|
| Outer band | Full row fill `railSurface()`: light `#E9EEE3`, dark `#151B14`, radius 6, x=17 w=242 h=32 including the 20px tree-arrow gutter | MyGO `Outline` row wrapper, `List.SelectionColor = railSurface()`, `Checked=true` |
| Inner pill fill | Strong `selectionFill` (`violet .24` light `#566C4A3D`, dark `.30` `#C1D2AD4D`); quiet `tintChosen` (`ink .07` light `#34423812`, dark `rgba(232,236,223,.10)`); x=37 w=222 h=32, radius 6 | `notebookOutlineRow` via `chosenPill` |
| Inner border | 1px `selectionEdge` (`violet .38` light `#566C4A61`, dark `.62` `#C1D2AD9E`) on strong rows | `pillFrost.PaintMaterial` via `chosenPill` |
| Frost | Glass blur radius 2 on strong chosen rows | `pillFrost.PaintMaterial` via `chosenPill` |
| Shadow | No MyGO box shadow (`Shadows=[]`); the perceived shadow/glow was the outer band plus the 1px edge and frost | `Outline` wrapper and `chosenPill` |
| Hover | Wrapper `SurfaceHover` on unchecked rows; inner `selectionFillHover` / `selectionEdgeHover` or `tintChosenHover` | MyGO `Outline` and `chosenPill` |
| Focus ring | 2px theme ring `routeBlue` (`#566C4A` light, `#C1D2AD` dark), offset 1, on keyboard focus | Row `Focusable()`, MyGO theme ring |

The note-list row already used `chosenPill` under `listTheme`, which made the
`ui.List` wrapper transparent, so the list row drew one flat fill.

### Fix

- `shell/design.go`: `listTheme` now also sets `SurfacePressed = Transparent`.
  It covers `ui.List` and `ui.Outline` row wrappers without a rail-specific
  color. Removed `pillLook` and `pillFrost` (glass blur and border stroke).
  `chosenPill` now uses `pillFill`, a paint-only material that draws one
  `FillRadii` call with no blur and no stroke. It still keeps the paint-only
  fade (`PaintMaterial` + `p.After`) so selecting a note repaints without
  rebuilding the Markdown preview (`TestNoteSelectionFadeOnlyRepaints`), and
  keeps the direct `Background` path for Reduce Motion. A transparent 1px
  border remains only to preserve the existing 1px content inset.
- `shell/workspace.go`: `notebookOutline` builds `ui.Outline` under the shared
  `listTheme`, sets `KeepAccent = true` on the outline list, and removes
  `SelectionColor = railSurface()`. No outer band is painted on any notebook
  row, selected or hovered.
- Chosen rows now draw one flat rounded tint: the same `selectionFill` /
  `tintChosen` token family and hover/pressed steps as the note list. There is
  no border stroke, no frost and no shadow. The focus ring is unchanged and
  still clearly visible around the row. Hover stays visibly lighter than
  selected through the existing `state/hover-scale` tokens.
- Exposing the chosen fill to the debug tree also let `contrast/text` measure
  secondary text on chosen rows. History metadata and command-palette
  subtitles/shortcuts now use primary ink `inkNavy` when chosen (the note-list
  snippet and timestamp already did). The note-list conflict `!` uses
  `inkNavy` when the row is current because `signalRed` falls below 4.5:1 on
  the dark chosen fill (`3.82:1` on `#343B32`); the red mark stays on
  unselected rows and the editor conflict banner.

### Rule and tests

- No existing uicheck rule required extra elevation on selected rail rows.
- Added `state/chosen-flat` (severity E) in `shell/uicheck_types.go` and
  `shell/uicheck_rules_state.go`. For every chosen fill node it fails on a
  visible border, any outer shadow, or an ancestor the size of the row that
  paints a second background band. Segmented-control radios are exempt
  because their tracked edge is a control, not a row. `TestUIChosenFlatRule`
  in `shell/uicheck_rules_test.go` proves the rule fires on an outer band,
  border and shadow, passes a clean chosen row, and ignores a segmented radio.
- `TestChosenPillRespectsReduceMotion`, `TestControlColorFeedback` and
  `TestNoteSelectionFadeOnlyRepaints` still cover the fade and reduce-motion
  behavior.

### Deliberate trade-offs

- The selected notebook row fill starts after the 20px tree-arrow gutter
  (`x=37 w=222 h=32`), the same inner pill geometry as before. Filling the
  gutter would put the arrow and tree spine on the fill and widen the row
  beyond the note-list row shape; the wrapper band that used to fill it is
  gone.
- Strong (rail focused) and quiet (list focused) chosen states remain, as in
  the note list. Both use one flat fill with no border or shadow.
- Secondary text and the current-row conflict mark switch to primary ink on
  chosen fills, trading some secondary color contrast for the 4.5:1 text
  floor. The mark remains red elsewhere.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...` — exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...` —
  exit 0.
- `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh` — exit 0,
  `E=0 W=0 I=0 unmeasured=0 trees=192`.
- Headless renders at 1x and 2x in light and dark checked selected,
  selected+hover and selected+focus: one flat fill, no band, border or
  shadow; hover visibly lighter than selected; 2px focus ring visible.
- `bash shell/build.sh` and `bash shell/bundle.sh` — exit 0; bundle
  `SOURCE.txt` points at `3d88fea`.

### Homepage media from the fixed build

All six files were re-shot from the rebuilt bundle in a real 1280×800 window
at (0, 33), light theme, real macOS traffic lights, fresh sample notebook with
real Markdown preview and two-entry note history. Stills were captured from
the real 1280×754 outer window (2560×1508 at 2×) and resized to 1600×943; the
poster was captured from the 1280×800 window (2560×1600) and resized to
1600×1000. The demo was recorded window-only (`screencapture -x -o -v -V62 -l`)
and encoded from the first 59.000 s at 1280×800, 30 fps, yuv420p, no audio.

| File | Dimensions | Format / frames / duration | Bytes |
| --- | --- | --- | ---: |
| `site/img/workspace.webp` | 1600×943 | WebP VP8 | 45,618 |
| `site/img/getting-started.webp` | 1600×943 | WebP VP8 | 46,540 |
| `site/img/note-history.webp` | 1600×943 | WebP VP8 | 58,386 |
| `site/img/demo-poster.webp` | 1600×1000 | WebP VP8 | 43,960 |
| `site/demo.mp4` | 1280×800 | H.264 High, 30/1 fps, 1770 frames, 59.000000 s, yuv420p, no audio | 725,295 |
| `site/demo.webm` | 1280×800 | VP9 Profile 0, 30/1 fps, 1770 decoded frames, 59.000000 s, yuv420p, no audio | 946,428 |

Encoded checks: `ffprobe -count_frames` reports 1770 decoded frames for both
videos; packets are 1770 each (first PTS 0.000000, last 58.933333 MP4 and
58.967000 WebM); container duration is 59.000000 s for both; each has exactly
one video stream and no audio. `signalstats` over all frames gives YAVG
207.208–228.006 (MP4) and 207.197–228.011 (WebM), YDIF max 19.8289/19.6979,
so there are no blank frames. A 30-frame contact sheet and the final frames of
both encodings show the clean flat rail and the final `Sunday plans` note, with
no stale or desktop overlay frames. The stills show the fixed chosen rail row
with one flat tint in all scenes.

Live Pages check: the push-triggered run `49632311243` failed because
`deploy-pages` saw zero artifacts right after the upload; a rerun then saw two
artifacts. A fresh `workflow_dispatch` run `49632682311` on `4996ada` succeeded.
`https://lsj5031.github.io/joplin-lite/` returned HTTP 200 with version label
`v0.8.0` (no version or tag change), and all six files returned HTTP 200 with
the expected Content-Type and SHA-256 matching the local files:

- `img/workspace.webp` 45,618 B `image/webp`
- `img/getting-started.webp` 46,540 B `image/webp`
- `img/note-history.webp` 58,386 B `image/webp`
- `img/demo-poster.webp` 43,960 B `image/webp`
- `demo.mp4` 725,295 B `video/mp4`
- `demo.webm` 946,428 B `video/webm`

Code and media commits: `3d88fea`, `4996ada`.

## Round 9 — shared note-list inset, meta pills and one menu recipe (2026-12-16)

Round 9 turned the six look-pass findings into shared recipes: one boundary per
surface in Settings and cards, one left inset for the note-list pane, one meta
pill recipe aligned with the note title, and one popup-menu recipe for every
app-drawn menu including context menus.

### 1. One boundary per surface

`wellCard` is now a border-only hairline card with no tonal fill, so a card no
longer adds both a border and a fill behind its contents. The segmented control
track and the selected pill use fills only and no borders. The settings
Appearance card now has one boundary (its card hairline), the track has none,
and the selected `Light` / `Dark` pill has none; selection reads through its
fill and bold label. Focus rings, light and dark themes, text fields, drop-down
boundaries and buttons keep their single control boundary. The sweep covered
the shared card/control recipes, dialog chrome and field rows; no other
nested card-plus-control border stack was found.

Deliberate exception: decorative section card hairlines remain; they are the
one boundary for that surface, and removing them would lose the settings card
grouping.

### 2. Note-list inset

`noteListInset = space3` (12 DIP) is now one shared left and right inset for
the search field, the notebook header row, the list rows and their pills/hover
fills, and the footer (`Local only` and `Set up sync`). The row controls keep
their boxes aligned on the shared inset; the row text/icon ink stays inset
inside its own button/pill. This is deliberate: the clickable row/pill box is
the aligned box, while ink is padded inside it like the rest of the list.
The shortcut badge stays inside the search field, and the 900×600 narrow
window keeps the inset without clipping.

### 3. Editor meta bar

The editor meta bar uses one 28-DIP `metaPill` recipe: `Pad 4/8`, radius 6,
gap 4, no border, `paperSunken` fill. The notebook chip, the timestamp, `Edit`
and the overflow `…` button use the same geometry and fill. The timestamp is
a non-interactive pill (`metaPillText`) so it reads as separate from the
buttons without pretending to be clickable. The active to-do state uses the
selection fill. The bar's left content starts on the same left edge as the
note title and body; long notebook names truncate inside the chip, tags stay
in their own pill, and dark mode and narrow windows use the same recipe.

### 4–6. One shared menu recipe

The menu spacing and typography recipe now lives in shared constants and
styles in `shell/design.go`, and `SetMenuPresentation(ui.PopoverMenus)` is
enabled. The MyGO patch `shell/patches/mygo-r9-menu-recipe.patch` adds
`MenuBorder` and `MenuShadow` theme fields and draws panels with pad 8, gap 4,
radius 9; rows with minimum height 36, pad 8/12, radius 6, gap 8; a quiet
`SurfaceHover` highlight; separators with no extra margin; and the adjusted
submenu offset. The recipe applies to the sort menu, the note-list header
menu, the note `…` menu, saved-search menus, the sync-target picker, the
command palette, dialogs, and all app-drawn context menus (including the new
`note-context-menu` uicheck state). Plain app menu rows keep the default
button role; an earlier `RoleMenuItem` change was removed because it broke
the live note-menu probe. The sort menu's `Sort by` header now has its own
inset and gap, rows have horizontal inset and breathing room, and a divider
separates the selected sort from the rest.

### Rules and tests

- Added E rules in `shell/uicheck_rules_ae.go` and registered them in
  `shell/uicheck_types.go`: `align/note-list-inset` (search field, header,
  rows/pills and footer share the inset on both edges),
  `align/editor-meta-bar` (pill geometry and title/body left alignment), and
  `space/menu-spacing` (menu panel padding, header gap, row height/inset,
  row gap, separators).
- `ruleMenuSpacing` also recognizes keyless toolkit-drawn menus by panel and
  row shape, so context menus and the sync picker are covered; separator
  detection handles keyless drawn separators. Synthetic drift and drawn-menu
  tests live in `shell/uicheck_rules_test.go`.
- Added the `note-context-menu` state in `shell/uicheck_test.go`. No separate
  sort-menu state was added because at 900×600 its floating shadow reaches
  9 px past the window edge; that is existing popover placement, unrelated to
  this look pass.

### Deliberate exceptions

- The shared note-list inset aligns control and pill boxes, not the text/icon
  ink inside list rows; ink stays inset inside its button/pill.
- The segmented control has no track border and stays readable through the
  selected pill fill and bold label.
- The meta-bar timestamp is a non-interactive pill, not a button.
- Decorative section card hairlines remain as the one boundary of those
  surfaces.
- The system menu bar and Dock stay system-rendered; app menus follow the
  shared recipe.
- The sort-menu uicheck state is not added because of the pre-existing 900×600
  popover shadow overflow; the spacing rule still measures the popup itself.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...` — exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...` —
  exit 0.
- `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh` — exit 0,
  `E=0 W=0 I=0 unmeasured=0 trees=198` (33 states × 3 sizes × 2 themes).
- `bash shell/build.sh` and `bash shell/bundle.sh` — exit 0; bundle
  `SOURCE.txt` points at `47c57a0a0b8a4792565f2bda159bbbfbde8c7393`.
- Real-window checks covered Settings Appearance, the note-list header and
  search inset, the editor meta bar, the note `…` menu and sort menu,
  context menus, the command palette, and normal and narrow windows.

### Homepage media from the fixed build

All six files were re-shot from the final bundle in a real 1280-wide window
at (0, 33), light theme, real macOS traffic lights, fresh sample notebook with
real Markdown preview and two-entry note history. Stills were captured from
the real 1280×754 outer window (2560×1508 at 2×) and resized to 1600×943;
the poster was captured from the 1280×800 window (2560×1600 at 2×) and resized
to 1600×1000 to keep the 16:10 video frame. The demo was recorded window-only
(`screencapture -x -o -v -V63 -l`) and encoded from the first 59.000 s at
1280×800, 30 fps, yuv420p, no audio.

| File | Dimensions | Format / frames / duration | Bytes | SHA-256 |
| --- | --- | --- | ---: | --- |
| `site/img/workspace.webp` | 1600×943 | WebP VP8 | 40,526 | `add840fb0378913cf5f1bff62f1016b78d72d6449b190e141748643a3376459d` |
| `site/img/getting-started.webp` | 1600×943 | WebP VP8 | 41,200 | `6e591fa05ae348a4afeb7cdc2adb82db5a9a20dedef9cd88423f7cfb1bcdcb90` |
| `site/img/note-history.webp` | 1600×943 | WebP VP8 | 52,370 | `b505ef713c9ddc5880c361a40175f1a27a5cf4bb918a968771f1d5a8b73a2364` |
| `site/img/demo-poster.webp` | 1600×1000 | WebP VP8 | 27,348 | `9c8a1418657917da13e2cbd3ebae30fa2b997f0ff4f3e2d9026a7bbbb3ae753d` |
| `site/demo.mp4` | 1280×800 | H.264 High, 30/1 fps, 1770 frames, 59.000000 s, yuv420p, no audio | 562,050 | `0ff141cd06092318a442feced737c8e7cef815effca3a4216b1a8504af335152` |
| `site/demo.webm` | 1280×800 | VP9 Profile 0, 30/1 fps, 1770 decoded frames, 59.000000 s, yuv420p, no audio | 697,150 | `5ea13c10686fe29fa631ef3d12ed1a16b98e3543209fddbecef3cf2cc1afd9d9` |

Encoded checks: `ffprobe -count_frames` reports 1770 decoded frames for both
videos; MP4 `nb_frames=1770`, both container durations are 59.000000 s, each
has one video stream and no audio. `signalstats` gives YAVG 210.407–227.846
(MP4) and 210.484–227.850 (WebM), YDIF max 18.0442/18.062, so there are no
blank frames. The demo shows the real interactions in order: Getting started,
new `Sunday plans` note written and previewed, search for `waterfront`,
Settings Appearance (borderless segmented control), and return to the
`Sunday plans` note; the final frames hold that clean state. The stills show
the shared inset, meta pills and menu-ready build with no overlay or debug
chrome.

Live Pages check: the first media push run `49645717660` on `96f3a05`
succeeded, and the poster-aspect correction run `49646007091` on `b37892a`
succeeded. `https://lsj5031.github.io/joplin-lite/` returned HTTP 200 with the
version label `v0.8.0` twice (no version or tag change); all six files
returned HTTP 200 with the expected Content-Type, dimensions and SHA-256
matching the local files:

- `img/workspace.webp` 40,526 B 1600×943 `image/webp`
- `img/getting-started.webp` 41,200 B 1600×943 `image/webp`
- `img/note-history.webp` 52,370 B 1600×943 `image/webp`
- `img/demo-poster.webp` 27,348 B 1600×1000 `image/webp`
- `demo.mp4` 562,050 B `video/mp4`
- `demo.webm` 697,150 B `video/webm`

Code and media commits: `47c57a0`, `96f3a05`, `b37892a`. No release, tag or
version bump.

## Round 10 — label semantics, conflict status and rail edge (2026-12-16)

Round 10 reviewed the real window again in light and dark across the whole
app: welcome/empty, the sample notebook, long notes and attachments, preview,
search, command palette, every Settings tab, sync setup, note history, delete
confirm, sort menu, note `…` menu, context menu, conflicts notebook, toast,
and the narrow window (the real minimum clamps to 900×634). Hover, focus,
selected, pressed, disabled and empty states were checked as well.

### What changed

- Editor meta-bar timestamp: `metaPillText` keeps the 28-DIP geometry,
padding and alignment, but paints no fill or border. The timestamp no longer
reads as a button next to `Edit`; it is plain metadata. `align/editor-meta-bar`
is updated to require `hdr-meta` to be non-clickable with no fill and no
border.
- Conflict status: the outlined red chip read like a third button. It is now
a plain red alert icon and `Conflict` label aligned on the note-title spine,
with no border or fill. New rule: `align/conflict-status`.
- Rail labels: the tag `#` now occupies the shared 13-DIP icon slot
(`rail-flag`), so All notes, Conflicts and tag labels start on one edge.
Notebook tree rows keep their arrow-gutter indent. New rule:
`align/rail-labels`.
- Search focus: the search field border changes to `routeBlue` when focused
by click or `⌘K`, not only the caret. Verified in real light and dark
captures.
- Plain-text attachments: a text file with no named language now gets the
`text` label in its code-block header beside `Copy`, instead of an empty
header. Verified visually in light and dark.

### Kept and why

- The conflict mark still uses `inkNavy` when selected: red fails contrast on
the selected fills (measured: dark red `#F06A63` on strong dark `#505A4A`
2.39:1, ink `#E8ECDF` 6.03:1; light red `#C8322B` on light strong `#D2D8CC`
3.66:1, ink 7.28:1). Deliberate.
- The segmented control keeps no track border; it still reads cleanly through
the selected pill fill and bold label. Deliberate.
- Attachment filename link styling, MyGO code-block header height, the welcome
`Skip` quiet button and the narrow note-list layout were left unchanged.
- The time metadata remains non-interactive; only its paint changed from a
filled pill to plain metadata.

### Rules and tests

- Updated `align/editor-meta-bar` and added `align/conflict-status` and
`align/rail-labels` in `shell/uicheck_rules_ae.go`, registered in
`shell/uicheck_types.go`.
- Synthetic drift and mutation tests for meta metadata fill, conflict status
and rail label drift were added to `shell/uicheck_rules_test.go` and pass with
`-tags uicheck`.

### Verification

- Root tests `GOTOOLCHAIN=go1.27.3 go test ./...` — exit 0.
- Shell tests `cd shell && CGO_ENABLED=0 GOTOOLCHAIN=go1.27.3 go test ./...` —
exit 0.
- `GOTOOLCHAIN=go1.27.3 bash shell/uicheck.sh` — exit 0,
`E=0 W=0 I=0 unmeasured=0 trees=198` (33 states × 3 sizes × 2 themes).
- `bash shell/build.sh` and `bash shell/bundle.sh` — exit 0; real-window
captures used the rebuilt bundle.
- Fixed captures verified the plain timestamp, icon-plus-label conflict
status, aligned rail labels, `routeBlue` search focus border and plain-text
attachment header in light and dark.

### Homepage media from the Round 10 build

All six files were re-shot because the visible look changed: the old stills,
poster and demo showed the filled timestamp pill. They now show the plain
timestamp and the other Round 10 fixes.

The stills were captured from the rebuilt bundle in a real 1280×754 window at
(0, 33), light theme, with a fresh sample notebook and a real two-entry note
history on the Welcome note. Raw 2560×1508 captures were resized to 1600×943.
The poster was captured from the 1280×800 window (2560×1600 raw) and resized to
1600×1000 to keep the 16:10 frame. The demo was recorded window-only
(`screencapture -x -o -v -V63 -l`) and encoded from the first 59.000 s at
1280×800, 30 fps, yuv420p, no audio. The homepage alt text was updated to
match the real list order and the All notes scene.

| File | Dimensions | Format / frames / duration | Bytes | SHA-256 |
| --- | --- | --- | ---: | --- |
| `site/img/workspace.webp` | 1600×943 | WebP | 42,866 | `839ff9fe1e0435b2c5cd3035f831f19af9c46cf3e878b5b516679e388c355989` |
| `site/img/getting-started.webp` | 1600×943 | WebP | 43,758 | `ae120616cf16a7d02a1fd83b2556393df1741bc46968c42fab2e36c12ab69a6a` |
| `site/img/note-history.webp` | 1600×943 | WebP | 55,562 | `852ac65a462271b3c95e1d5d825150067ea9c3acbab42736f63d1fa46eafa8fe` |
| `site/img/demo-poster.webp` | 1600×1000 | WebP | 27,920 | `ee7e21a3f56ad3cc3b9a03fae5051cae198fd5411ef6f36d466313ac8e1a79a8` |
| `site/demo.mp4` | 1280×800 | H.264 High, 30/1 fps, 1770 decoded frames, 59.000000 s, yuv420p, no audio | 764,841 | `6890d92280d5175c83e459cf6bd579cd9298ccc48a2b287d97a230813f2b49b7` |
| `site/demo.webm` | 1280×800 | VP9 Profile 0, 30/1 fps, 1770 decoded frames, 59.000000 s, yuv420p, no audio | 811,430 | `292b0cfe64550b89fc042d6bf2dcf5de9aec9e424443932e56de6ca80d4c43ec` |

Encoded checks: `ffprobe -count_frames` reports 1770 decoded frames for both
videos, both container durations are 59.000000 s, and each has one video
stream and no audio. The demo shows the real interactions in order: browse the
six sample notes, open the command palette, write and preview `Sunday plans`,
search for `waterfront`, show Settings Appearance, and return to the clean
`Sunday plans` preview; the final frames hold that state.

Live Pages check: the Pages run `49682191722` on `f307005` succeeded.
`https://lsj5031.github.io/joplin-lite/` returned HTTP 200 with version label
`v0.8.0` (no version or tag change), and all six files returned HTTP 200 with
the expected Content-Type, bytes and SHA-256 matching the local files:

- `img/workspace.webp` 42,866 B 1600×943 `image/webp`
- `img/getting-started.webp` 43,758 B 1600×943 `image/webp`
- `img/note-history.webp` 55,562 B 1600×943 `image/webp`
- `img/demo-poster.webp` 27,920 B 1600×1000 `image/webp`
- `demo.mp4` 764,841 B `video/mp4`
- `demo.webm` 811,430 B `video/webm`

Code and media commits: `c8a0552`, `f307005`. No release, tag or version
bump.
