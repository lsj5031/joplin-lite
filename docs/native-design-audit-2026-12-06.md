# Native design system audit · 6 December 2026

The tables below record the original findings. The fixes now keep the active palette result visible, expose menu selection and validation errors to assistive technology, wrap scope and sync choices at enlarged text sizes, and reflow the shortcut list. Bulk actions and Markdown tools use named Remix Icon controls. The selection count, sync status, and destructive confirmation retain visible text.

At 1024 × 600 DIP with the widest sidebar preferences, the writing area now measures 310 DIP. At 1200 × 700 DIP, opening Ask yields the notebook rail and leaves the question field accessible. The save-error strip grows with its message and the sync footer uses a second line when needed. The narrow macOS drawer heading clears the reported traffic-light reserve.

## Button changes verified

| Surface | Result |
| --- | --- |
| Workspace toolbar | New note uses the primary fill and Ask uses a secondary treatment. Both collapse to named icon buttons in the compact list toolbar. |
| Delete confirmations | The Delete label now has 5.07:1 contrast at rest, 6.39:1 on hover, and 8.01:1 when pressed in both themes. |
| Sync footer | Set up sync and Details use standard secondary-button feedback. Sampling Set up sync in the native renderer showed distinct rest, hover, and press fills. |
| Saved searches | Apply and Save current search use the shared menu row. Hover uses the sunken surface color, press uses the stronger divider color, and the separate delete action keeps its own target. |
| Markdown toolbar | Heading, bullet, to-do, and quote have at least 28 × 28 DIP hit areas with 4 DIP between them. |

## Inputs, selection, and keyboard feedback

| Priority | Reproduction and impact | Recommended change |
| --- | --- | --- |
| High | At 200% text size in the 320 DIP Ask pane, the three scope labels abbreviate to “This…”, “Not…” and “All n…”. The Settings sync target similarly truncates “File system” and “Joplin Server”. | Let [segmented controls](../shell/design.go) switch to stacked choices or a selector showing the full current value when labels no longer fit. Verify keyboard selection in each layout. |
| High | With 18 notes in the [command palette](../shell/workspace.go), pressing Down 13 times selected “New Notebook…” while the result list still showed the first notes. Enter could invoke the invisible result. | Scroll keyboard selection into view and expose the current result to assistive technology while focus stays in the search input. |
| Medium | Keyboard opening of Sort leaves focus on its trigger. Down does not move to a choice. Tab reaches “Updated (newest) ✓” as a generic button. Tags also convey checked state with a printed tick. | Expose mutually exclusive sort choices and independently checked tags with the appropriate menu roles and states. Focus the current choice on keyboard open and restore the trigger on dismissal. |
| Medium | Submitting an empty tag shows “Give the tag a name.” The field reports no invalid state, error description, or announcement. Other creation and connection forms use similar inline text. | Associate errors with the relevant [form fields](../shell/native.go) and announce failed submissions once. Use a form-level message for connection failures that apply to several fields. |

## Margins, spacing, and responsive layout

| Priority | Reproduction and impact | Recommended change |
| --- | --- | --- |
| High | At 1200 × 700 DIP with the rail open, opening Ask switches to single-pane mode with the notebook drawer covering the question field. Closing the rail first allows a 400 DIP Ask pane beside the editor at the same width. | Decide whether the rail should yield before choosing the layout and constraining the Ask width. Retain the user's preferred width when space returns. |
| High | At 1024 × 600 DIP, a 380 DIP rail and 460 DIP list leave 162 DIP for the editor. Two 48 DIP margins leave just 66 DIP for writing. Note actions begins beyond the window at x=1083.5. | Reserve editor space during splitter drags and window resizing. Choose document padding from the editor's available width and collapse secondary metadata before essential actions. |
| High | With three notes selected at 200% text, Clear starts at x=345 in a 300 DIP list. Clicking its displayed area hits the neighboring pane. | Reflow the selection count and actions onto separate lines, or use a named bulk actions menu when the row cannot fit. Test pointer activation with both 240 and 300 DIP lists. |
| Medium | At 200% text, the 28 DIP save-error strip clips its message vertically. In a 240 DIP list, “Local only” gets 44 DIP and displays as “Lo…” next to Set up sync. | Let error text determine the strip height. Stack the footer state and action when both labels cannot fit side by side. |
| Medium | Keyboard shortcuts keeps two columns in a 900 DIP window at 200% text, leaving only 130 DIP for “Rename notebook or tag”. | Select the existing one-column layout when an action and its shortcut cannot both fit. |
| Platform check | In the narrow macOS fixture, the notebook drawer heading begins at (14, 7), inside the reported 76 × 46 DIP traffic-light reserve. | Apply the reported title-bar inset to the drawer header and check the result in a live Mac window. |

At ordinary widths, Edit and Preview share a leading edge and a 700 DIP maximum reading measure. Preserve that alignment and the intentional trailing space in wide windows. Tags also belong in the same scroll surface as notebooks.

## Verification scope

The macOS headless native shell suite passed with `CGO_ENABLED=0 go test ./... -count=1` from `shell/`. Capture and interaction probes exercised the workspace, forms, menus, and dialogs at normal and enlarged text sizes. Glass search, the sunken Ask composer, and the borderless writing surface have different jobs. Their distinct treatments fit the [design specification](../DESIGN.md).

The simulated Windows header fit its actions at 900, 1024, and 1280 DIP in the checked configurations. At 900 DIP, the first Escape now dismisses a focused tooltip and the second dismisses the keyboard-opened drawer at both 100% and 200% text. Live OS chrome and pointer behavior still need verification on Windows.
