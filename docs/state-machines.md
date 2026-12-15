# Implicit state machines

Behaviour in this app is often decided by a set of booleans, strings and nils
rather than by one mode field. Some combinations are harmless. A few cost
something. This page lists every one I found, in the order they matter.

Scope: `shell/` (`native.go`, `workspace.go`, `design.go`, `history.go`,
`searches.go`, `find.go`, `settings.go`, `onboarding.go`, `backup.go`) plus the
toolkit's modal and Escape rules in `tmp/mygo-patched/ui`. Claims marked
**observed** come from a headless run of the real view (`ui.NewTester` at
1280x800); everything else is read from the code.

Nothing here is fixed. This is the list to choose from.

---

## 1. States that cost something

**A. Deleting an open note throws away an unsaved draft, and history does not
keep it.** `deleteNote` (`native.go:1958`) and `deleteNoteByID`
(`native.go:1973`) discard pending edits on purpose, and `snapshotBeforeDelete`
(`native.go:1994`) stores `a.note.Body` — the last *saved* body — not the
dirty `a.body`. The confirm (`workspace.go:231`) says only that the note
leaves the device. Type in a note, press Cmd+Shift+Backspace, confirm within
the 500 ms save window: the typed text is gone and Note history cannot bring it
back. A failed save widens the window to unlimited.

**B. A menu stays open under a dialog or the palette, so two panels show at
once.** *Observed.* Open the note's `…` menu, then press Cmd+P or Cmd+,: both
surfaces are up. The menu is not dimmed by the scrim, so it looks usable, but
a press on it is eaten by the scrim. Escape closes the **menu** first and the
dialog stays; the surface that opened last is not the one Escape closes, because
Escape goes to the overlay built last (`ui/scope.go:220`) and dialogs are built
before panes (`workspace.go:136-230`). This is the shape of the bug Leo named.

**C. An inline rename survives a dialog, then renames the wrong row.** Start an
F2 rename, then open a dialog: the modal takes focus, the row keeps
`inlineRenameKind`/`inlineRenameID`/`inlineRenameTitle`
(`native.go:250-253`), and closing the dialog returns to a row still in edit
mode. If that row disappears (reload, sync, notebook deleted elsewhere) nothing
draws the field but the flags stay, and the next F2 renames whatever row is now
selected — silently. The half-typed name is also dropped by any click outside
the field, with no commit and no warning (`workspace.go:1084` handles Escape
only).

**D. A click inside the search debounce can be undone.** `query` and
`searchApplied` are two strings on purpose (rows stay consistent for 120 ms,
`native.go:53`, `workspace.go:495-515`). Pick a row in that window and the
pending reload runs afterwards: if the new query does not contain that note,
`reloadNotes` (`native.go:856`) falls back to `idx = 0` and `loadNote()` opens
the first new match. Typed text is safe (`showNote` flushes first), but the
choice is lost.

**E. A history restore writes over a changed title without asking.** The draft
question tests the body only: `if a.dirty && a.body != a.note.Body`
(`history.go:174`). Rename the note while saves fail, open Note history, choose
Restore: the new title is replaced with no question, because the body check
passes.

**F. A failed save retries on every frame.** `flush` keeps `dirty` when the
store refuses (`native.go:1243-1246`) and `tick` (`native.go:1198`) runs each
frame while `saveDue` is past. The app then attempts an update, a read and a
snapshot per frame for as long as the failure lasts. History does not flood
(`SnapshotNote` dedupes), but the vault is hammered and the only sign is the
status strip.

**G. The bulk delete can delete fewer notes than it names.** The dialog text
reads `a.selection.Len()` each frame (`workspace.go:237-241`); the action calls
`selectedIDs()` at click time, which returns only rows that are still loaded.
A reload in between (sync, filter) silently shrinks the batch. It cannot delete
a note you did not select, but the count you agreed to is not the count applied.

**H. A saved-search delete failure is reported on the note-save line.**
`deleteSavedSearch` writes `a.saveErr` (`searches.go:105`), the status strip
that means "this note did not save". A failed delete of a saved search reads as
a note problem.

---

## 2. Can a menu, the palette and a dialog be open together?

Driven headlessly, one order per line. "Menu" is the note header's `…` menu.

| Started with | Then | Both open? | First Escape closes |
| --- | --- | --- | --- |
| Settings | Cmd+P | no | settings |
| Palette | Cmd+, | no | palette |
| Note menu | Cmd+P | **yes** | the **menu** |
| Note menu | Cmd+, | **yes** | the **menu** |
| Note menu | List options | no — the second menu replaces the first | the sort menu |
| Delete confirm | Cmd+P | no | the confirm, nothing deleted |
| Shortcuts dialog | Cmd+P | no | the dialog |
| Delete confirm | press on the scrim | confirm closes, nothing deleted | — |

Three surfaces at once: not reachable. A second dialog cannot join, because the
toolkit drops shortcuts behind a modal overlay (`ui/context.go:757`,
`ui/scope.go:183`) and every dialog entry point is outside it. The native menu
bar is gated too: `menuAction` refuses while `modalOpen()` is true
(`native.go:3506`).

**The palette does not open over Settings in this tree.** I tried it both ways
and both were refused; the earlier sighting does not reproduce here. What *is*
reachable is a menu under a palette or a dialog, which looks like the same bug
from the outside: two live-looking panels, one of them not dimmed.

Escape with a stack: the menu always wins the first press, whatever was opened
last (`workspace.go:2450` for popovers, `ui/base.go:703` for dialogs). With one
surface, one Escape closes it; a choice menu also returns focus to its opener
(`workspace.go:2443-2455`). An outside press on a dialog closes it with no
choice — that is the second bug Leo named, and it is the toolkit's
`DialogBase`, not app code.

The gate that should list every modal, `modalOpen()` (`native.go:3498`), does
not list `confirmRestoreDraft`, `moveOpen`, `bulkMoveOpen`, `noteMenuOpen`,
`tagMenuOpen`, `sortOpen` or `savedMenuOpen`. So File-menu actions run behind
the restore-over-draft question, and behind any open menu.

---

## 3. The machines

Each entry: where it lives, the fields, the states reachable today, which are
bugs, and the explicit version. "M" numbers are for reference only.

### M1. Command palette
`native.go:309-315`; `openPalette` `native.go:3428`; drawn `workspace.go:228`.

Fields: `paletteOpen bool`, `paletteQuery string`, `paletteEntries
[]paletteEntry`, `paletteResultsQuery string`, `paletteIndex int`,
`paletteFocus bool`.

States: closed; open with an empty query (recent notes plus commands); open with
a query; `paletteIndex` past the end (clamped with a scroll next frame);
`paletteEntries` stale if the library changed while it sat open, because
`paletteResultsQuery` tracks only the query (`workspace.go:2809`), so a note
deleted by sync can still be chosen until the next keystroke; `paletteFocus`
set after a programmatic open and never cleared (harmless latch).

Bugs: (B) it can sit over a menu. Stale entries are a wrong result, not a loss:
the action re-reads and fails quietly. Harmless otherwise; its own commands
clear `paletteOpen` before acting (`workspace.go:2760`).

Explicit: `mode ∈ {Closed, Choosing{query, index}}`; events `open`, `type`,
`move`, `run`, `escape`; `Choosing` captures the entry list at open and
revalidates on run. It can never be `Choosing` while a menu or dialog is up,
because opening either cancels this one.

### M2. Settings dialog
Fields `native.go:195-216`; `openSettings` `native.go:2195`; `settingsDialog`
`native.go:2497`.

Fields: `settingsOpen bool`, `settings desktopSettings` (the draft),
`settingsErr string`, `dark`/`savedDark bool`, `settingsReveal`,
`settingsCopied bool`, `settingsDropboxConnected/Account/Err/Busy`,
`settingsDropboxCancel`, the two sign-in channels, `settingsDropboxHeld
*jsync.DropboxToken`, `settingsHeldKnown`, `settingsSaved bool`.

States: closed; open clean; open dirty; open with `settingsErr` (submit
refused, stays open); open with a theme change applied live but not saved
(`native.go:2517`), reverted on cancel from `savedDark`; open with a sign-in in
flight; open after a sign-in finished and then cancelled, where the held token
is put back. `openSettings` never checks `settingsOpen`, so a second open would
silently discard the typed draft — unreachable today, gated at both entry
points, but not by the function itself.

Bugs: none today. (B) applies: a menu can stay under it.

Explicit: `settings ∈ {Closed, Editing{saved, draft, busy}}`; events `open`,
`change`, `save`, `cancel`, `signIn`, `signInDone`; `open` while `Editing` is
ignored by construction.

### M3. Sync details dialog
`syncDetailsOpen` `native.go:196`; opened from the footer on an error
(`workspace.go:639`); body rebuilt each frame (`workspace.go:206`).

States: closed; open on an error; open after sync recovered, where the same
dialog now reports success. Harmless; the surface quietly changes meaning.

Explicit: `syncDetails ∈ {Closed, Open{notice}}`, notice captured at open.

### M4. Shortcuts reference
`shortcutsOpen` `native.go:318`; `shortcuts.go:103`.

States: closed, open. Done and Escape both close it. No odd state.

Explicit: the boolean is already a mode.

### M5. First-run card and tour
`welcomeOpen`, `welcomeSettings`, `tourOpen`, `tourStep` (`native.go:320-335`);
`welcomeCheck` `onboarding.go:62`; `tourOfferCheck` `onboarding.go:85`;
`tourDialog` `onboarding.go:554`.

States: card shown; card dismissed with the setting written, or with the write
failed and the card still closed (`onboarding.go:96-108`); tour closed; tour at
a step out of range (clamped, so a stale index shows the last step); tour
offered while a dialog is up — `tourOfferCheck` gates on `tourOpen` and
`welcomeOpen` only, and runs before the dialogs are built (`workspace.go:128`),
so a first run can drop the tour on top of an open dialog.

Bugs: the tour over a dialog is reachable, narrow (needs a pending first-run
tour and a dialog opened in the same session). Same two-panel class as (B).

Explicit: `onboarding ∈ {None, Welcome, Tour{step}}`, and the tour waits for
`modalOpen()` to be false.

### M6. Toasts, including move undo
`pendingToasts` `native.go:130-133`; drained at `workspace.go:131`; undo at
`native.go:2874-2895`.

Fields: `pendingToasts []ui.Toast`, `undoMove []movedNote`, `undoSeq int`,
`moveNotice string`.

States: no toast; one queued; one shown; a toast whose Undo is pressed after
another move (guarded by `undoSeq`); a toast shown over a dialog, because
toasts are a window viewport built after the view, and `modalOpen()` does not
know about them. So a vault change can be undone from behind a dialog, or the
toast can expire unseen.

Bugs: none that lose data; the sequence check is sound. The rule is unwritten:
a toast action is a vault action and does not wait for a dialog.

Explicit: toasts are not a mode; write the rule, or park `OnAction` while
`modalOpen()`.

### M7. Note delete confirm
`confirmDelete` `native.go:188`; set at `workspace.go:1806`, `workspace.go:2376`,
`shortcuts.go:115`; the action calls `deleteNote()` (`native.go:1958`).

States: closed; open for the open note; open with `note == nil` (Delete is a
no-op, harmless); open for a note that a background sync removed (the action
then no-ops). The dialog names no note, so the user cannot check it.

Bugs: (A) it discards a draft, including from history. Also the outside-press
close (harmless: nothing is deleted, Cancel is the safe answer).

Explicit: `confirm{kind: note, id, title, hasDraft}` captured at open; the
draft is snapshotted from `a.body`/`a.title` before the row goes, so a delete
can never outrun a save.

### M8. Bulk delete confirm
`confirmBulkDelete` `native.go:87`; `workspace.go:237`.

States: closed; open with N selected; open with the selection pruned to 0
("The 0 selected notes…" and a no-op); open with N shown and fewer deleted
(G).

Bugs: (G) count and effect can differ. Harmless: no wrong-note delete, because
`selectedIDs()` is the loaded selection, not an index.

Explicit: same `confirm` record, with `ids []string` captured at open.

### M9. Tag delete confirm
`confirmDeleteTag` `native.go:234`; dialog `native.go:743`; action
`deleteTag()` `native.go:693` reads `selectedTag` at click.

States: closed; open naming nothing (`Delete tag?`); open for a tag that sync
removed (the delete turns into a status error). No data loss.

Explicit: `confirm{kind: tag, id, title}`.

### M10. Notebook delete confirm
`confirmDeleteNotebook` `native.go:246`; title recomputed each frame
(`native.go:1516`); `notebookDialogs` converts it to `notebookBlocked` when
children appear (`native.go:1452`).

States: closed; open for the selected notebook; open naming only a count; two
delete requests in one frame (one field, the second wins); open for a notebook
that no longer exists (`deleteNotebook` with `""` no-ops).

Bugs: deleting a notebook deletes every note in it and the dialog never names
it. Reachable state change under the dialog (sync adds a child) turns Delete
into "not empty" with no explanation.

Explicit: `confirm{kind: notebook, id, title, noteCount}` plus
`notebookBlocked` folded into the same record as its reason.

### M11. Import dialogs
`confirmImport`/`importPath`/`importPlan` `native.go:176-180`; `backup.go:240`.
`mdImportOpen`/`mdImportResult` `native.go:184-185`.

States: closed; JEX confirm with a plan; confirm with `importPlan == nil` (no
dialog drawn but `modalOpen()` stays true, so every menu item beeps at
nothing — unreachable today, unchecked); Markdown result with no result (same
shape); JEX running (`backupBusy`) with the dialog already closed.

Bugs: none reachable. The invariant "flag implies plan" is held only by call
order.

Explicit: `import ∈ {None, Confirm{plan}, Running, Result{result}, Error{err}}`,
one field.

### M12. Restore-over-draft confirm
`confirmRestoreDraft`/`draftRestore` `native.go:265-269`; `history.go:256`.

States: closed; open with a pending restore; open with `draftRestore == nil`
(the dialog no-ops); open but missing from `modalOpen()`, so menu-bar actions
run behind it.

Bugs: (E) the draft test is body-only, so a title-only draft never asks.
Also the gate (see §2).

Explicit: `restore ∈ {None, Browsing, ConfirmDraft{snapshot, title, body}}`,
where the snapshot is the whole draft.

### M13. Sort menu
`sortOpen` `native.go:101`; `workspace.go:1425`.

States: closed; open from a click (chosen row focused); open from the palette
command (no focused row, arrow keys do nothing, only a click or Escape);
open under a dialog (B).

Bugs: the palette path leaves a keyboard menu that the keyboard cannot use.

Explicit: `listMenu ∈ {Closed, Sort{focus}}`; the palette path opens it with
focus on the current value.

### M14. Saved-search menu
`savedMenuOpen` `native.go:104`; anchor built only if `query != "" ||
len(savedSearches) > 0` (`workspace.go:544`).

States: closed; open; open after the query was cleared elsewhere, so the anchor
is gone and the flag stays true — the menu re-appears the next time the anchor
renders. With the menu open, a click on ✕ "Clear search" is consumed by the
popover, so the click is lost and the query survives.

Bugs: the resurrecting menu; the lost click.

Explicit: `savedMenu ∈ {Closed, Open{anchor}}`, closed whenever its anchor is
not drawn, and a press outside is delivered to the surface under it if that
surface is not a menu.

### M15. Save-search dialog and its delete
`savedOpen`/`savedName`/`savedErr`/`savedDelete` `native.go:105-108`;
`searches.go:47-123`.

States: closed; naming; naming with an error; replacing an existing name; a
delete confirm stacked in the same function as the name dialog (`searches.go:114`),
so two dialogs could paint together if both flags were true (not reachable by a
user path); delete failing and writing the note status line (H).

Bugs: (H). The name dialog dropping typed text on Escape or an outside press is
normal dialog behaviour, not a bug.

Explicit: `savedSearchDialog ∈ {None, Name{value, err}, ConfirmDelete{name}}` —
one field, so the two can never paint at once.

### M16. Tag menu
`tagMenuOpen`/`tagFilter` `native.go:227-228`; `workspace.go:2494`.

States: closed; open, staying open to toggle several tags; `tagFilter` kept
after close, so reopening shows a filter nobody typed.

Bugs: none. Surprising, not wrong.

Explicit: `tagMenu ∈ {Closed, Open{filter}}`, filter cleared on close.

### M17. Tag dialog
`tagOpen`/`tagRename`/`tagAttachNote` `native.go:229-232`; `native.go:629-653`.

States: closed; create; create-and-attach; rename; rename with the tag gone
("That tag no longer exists", reachable if another device deletes it); rename
with attach set (unreachable from the UI, nothing prevents it).

Bugs: none that lose data. Two booleans stand for three modes.

Explicit: `tagDialog ∈ {None, Create{attach}, Rename{id}}`.

### M18. Notebook dialog
`notebookOpen`/`notebookRename`/`notebookParent`/`notebookCandidateParent`/
`notebookBlocked` `native.go:240-246`; `notebookDialogs` `native.go:1340`.

States: closed; create at a parent; rename; move; blocked delete, reached by
mutating state during render (`native.go:1452`), a transition with no event.
In rename mode `notebookParent` holds the current parent while
`notebookCandidateParent` is empty, so a cancel can leave them disagreeing
(nothing reads it afterwards).

Bugs: none. The create/rename/move distinction is two booleans plus a parent
string, and the blocked state is a fourth mode hidden in a render path.

Explicit: `notebookDialog ∈ {None, Create{parent}, Rename{id}, Move{id, parent},
Blocked{id, reason}}`.

### M19. Inline rename
`inlineRenameKind`/`ID`/`Title`/`Focus` `native.go:250-253`;
`workspace.go:1069-1087`, start/cancel/commit `workspace.go:3376-3395`.

States: none; renaming a row; renaming behind a dialog (C); renaming a row that
no longer exists, with the flags left set; a name typed and then abandoned by a
click outside the field.

Bugs: (C). Also no outside-click commit, so a typed name can be dropped
without a word — which is at least consistent with Escape, but the click does
not look like a cancel.

Explicit: `rename ∈ {None, Row{kind, id, draft}}` with events `begin`, `submit`,
`cancel`, and `any dialog opens → cancel` written as one rule.

### M20. Note actions and move menus
`noteMenuOpen`, `moveOpen`, `bulkMoveOpen`, `moveFilter` `native.go:86-90`;
`workspace.go:1430`, `1441`, `2230`, `2298`.

States: closed; open; open while the note changes underneath (a palette jump
does not close `moveOpen`), so the menu's target silently becomes the new note;
`bulkMoveOpen` left true after the bulk bar disappears (it renders only with
more than one row selected), so the next two-note selection shows the menu
unasked; two of them open at once (keyboard only).

Bugs: a move menu that moves a different note than the one it was opened for is
the risky one; the bulk menu re-appearing is cosmetic.

Explicit: `menu ∈ {None, NoteActions{noteID}, Move{noteID}, BulkMove{ids}}`;
opening any cancels the others, and a note switch cancels the ones scoped to it.

### M21. Editor mode
`editing`, `note`, `title`, `body`, `dirty`, `focusBody` `native.go:110-114`;
`toggleEdit` `native.go:2011`; pane cascade `workspace.go:1975`.

States: empty (`note == nil`); preview; write; `editing` with `note == nil`
(reachable: `newNote` sets it before the row loads `native.go:1298`, and
`deleteNoteByID` clears the note but not `editing` — the pane draws the empty
sheet, so nothing wrong shows); `dirty` with `editing == false` (a title edited
in preview, normal); `focusBody` with no body field (narrow layout, list
showing) — it waits and steals focus later; write with a dirty draft when
another note is clicked (blocked by `flushBeforeTransition`,
`native.go:1205`).

Bugs: none that lose text. The stale `editing` after a delete is undocumented
but harmless: the next `showNote` resets it.

Explicit: `editor ∈ {Empty, Preview{noteID}, Write{noteID, title, body, dirty}}`;
`focusBody` becomes an event, not a latch.

### M22. Autosave
`dirty`/`saveDue`/`saveTimer`/`saveErr`/`savedAt` `native.go:134-141`;
`tick` `native.go:1198`; `flush` `native.go:1225`.

States: clean; dirty before due; dirty and due (normal); dirty with a failed
save (stays, retried per frame — F); dirty with `note == nil` (cannot persist,
`flush` returns early); clean with `saveErr` (cleared by the next success).

Bugs: (F), and (A) by interaction with delete. The save itself is sound: it
snapshots the text it replaces before writing.

Explicit: `save ∈ {Clean, Pending{due}, Failed{err, backoff}, NoNote}`; a retry
waits on a backoff, and a delete moves a pending draft into history first.

### M23. Find bar
`findOpen`, `findQuery`, `findMatch`, `findShown`, `findTarget`,
`findPreview`, `findPreviewRow`, `findAnchor*` `native.go:154-175`;
`find.go`; `startFind` `workspace.go:896`.

States: closed; open on a note; open with no note (force-closed,
`find.go:33`); open across a note switch (the bar keeps its query and shows
0 of 0); `findMatch` past the list (clamped each frame); `findPreview` in edit
mode (set only when previewing).

Bugs: none. Note the split meaning of Cmd+F: with no note, or in the narrow
list view, it focuses the vault search instead (`workspace.go:899`).

Explicit: `find ∈ {Closed, Open{noteID, query, match}}`, closed by `switch` and
by `noteDeleted`; the no-note case becomes a distinct event.

### M24. Note history dialog
`historyOpen`/`historyItems`/`historyPick`/`historyBaseBody`/
`historyBaseParent`/`historyBaseSet`/`confirmRestoreDraft`/`draftRestore`/
`historyErr` `native.go:250-272`; `history.go`.

States: closed; browsing; browsing with `historyBaseSet == false` (only when
reached without `openHistory`; repaired at `history.go:165`); open over a dirty
editor (a failed save keeps it dirty); open when the note changed since open
(Restore is refused with a message, `history.go:358`); pick pointing at another
note (guarded).

Bugs: (E). The base check is otherwise good: it runs twice, against the stored
row.

Explicit: `history ∈ {Closed, Browsing{noteID, base}, ConfirmDraft{draft,
snapshot}}`, base as a version token, and the draft question covering title and
body.

### M25. Back and forward history
`history []string`, `histPos int`, `restoring bool` `native.go:272-275`;
`goHistory` `native.go:1140`.

States: empty; at a position; `restoring` while reloading; a position that
points at a note deleted since (`deleteNoteByID` does not prune the list; only
`deleteNote` clears it whole), so Back consumes a step and shows nothing.

Bugs: the dead entry. Small, but a pressed key does nothing.

Explicit: a stack of `{noteID, notebookID}` pruned on delete; `restoring` as a
transition, not a flag.

### M26. Search state and scope
`query`/`searchApplied`/`searchDue`/`searchHighlight`/`searchAllNotes`
`native.go:89-99`; `workspace.go:495-515`, `native.go:856`.

States: idle; typing before the debounce (rows for the old query); applied;
applied with a highlight; search scoped to the notebook, or lifted to all
notes (`searchAllNotes`, reset to false by `reloadNotes` when the query
becomes empty); a click inside the debounce window replaced afterwards (D); a
query that matches nothing with a note still open (kept open on purpose,
`native.go:880`).

Bugs: (D). The two-string split is otherwise a good design and should be kept.

Explicit: `search ∈ {Idle, Pending{query, due, applied}, Applied{query}}` with
a generation number, and a click applies the pending query before it acts.

### M27. Narrow layout
`narrow`/`narrowEditor`/`railOpen` `native.go:296-300`; `workspace.go:44`,
`260-284`, `1589`, `2122`.

States: wide with the rail open (the normal desktop); wide with the rail closed;
narrow showing the list; narrow showing the editor; narrow with the slide-over
rail on top; `narrowEditor` set while wide (kept, unread); widening on the
editor and narrowing again, which returns to the editor rather than the list.

Bugs: none. `narrow` is derived every frame, so the two panes cannot both
render.

Explicit: `layout ∈ {Wide{railOpen}, Narrow{view ∈ {List, Note, Rail}}}`,
with `view` chosen from the selection when the window crosses the breakpoint.

### M28. The modal gate
`modalOpen()` `native.go:3498`.

Fields: a hand-written disjunction of 18 booleans, plus `savedDelete != ""`.

States: true or false. It is the only thing that stops the native menu bar from
changing the vault behind a dialog, and it does not list `confirmRestoreDraft`,
the three menu flags or `savedMenuOpen`. Every new dialog must remember to add
itself.

Bugs: the restore-over-draft gap (see §2). Also the maintenance hazard: a dialog
added without a line here works from the keyboard and not from the menu bar.

Explicit: derive it — `mode != ModeNone` on the one mode field each dialog
would own, or keep an explicit registry whose test fails when a new dialog is
not registered.

---

## 4. What one mode field would fix

Every entry above has the same shape: a flag that says "this surface is up", a
payload (which note, which tag, which plan) that is re-read at action time, and
a gate list that must be kept in step. The fix that covers (A) to (H) in one
move is:

- one `uiMode` field on `nativeApp`, holding at most one surface and its
  captured subject (`modeConfirmDelete{id, title, draft}`);
- openers that refuse when the field is not `ModeNone`, and that clear the
  menus first, so two panels are impossible by construction;
- actions that read the captured subject, not the live selection, so what the
  dialog said is what happens;
- `modalOpen()` as `mode != ModeNone`, so the menu bar and the keyboard agree;
- Escape routed to `mode` instead of to build order.

That is the shape to choose if Leo wants one change rather than 28.
