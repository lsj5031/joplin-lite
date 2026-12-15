# Could this be simpler?

Read as a stranger: code plus the rendered dialog, judged by what the screen
shows. The hard rules hold: nothing a person needs to set up sync is cut here,
and the sync targets and their fields are left exactly as they are.

## The three cuts I am surest of

1. **The palette puts “Command” in the subtitle of five of its twelve command rows.** It
   repeats the only thing the row already shows, and it takes the column that
   gives a note's notebook. Cut the word, keep the column.
2. **The settings screen names its theme choice three times: card heading
   “Appearance”, label “Theme”, control “Light | Dark”.** Cut two of the three.
   Nobody loses a choice; both values stay on screen.
3. **“Show passwords” sits in the Master password card, but it reveals the server,
   WebDAV, Dropbox and S3 password fields in the card above it.** Move it once,
   to the top of the Synchronization card, or let each password field reveal
   itself.

---

## Command palette

**The job:** go to a note, or run a command. **Decisions: 2** — which kind of
thing you are looking for, then which row. With a visible split between notes and
commands it would be **1**.

**What earns its place:** the one input; a note row's title plus its notebook;
the shortcut badge; the “No matching notes or commands” line; the placeholder,
which says both jobs out loud.

**What is there because it was easy to add**, and what I would do:

- **Cut the “Command” subtitle** (five rows). Cost: none. The word says what the
  icon and the action already say.
- **Cut “Toggle Dark Mode” from the list.** Theme already has three ways in:
  this row, the menu item, and the settings control. Cost: the palette loses one
  path. The other two stay, and the menu item is the one people find.
- **Merge the Find row's two titles.** It reads “Find in Note” when a note is
  open and “Search Notes…” when none is, so one key means two jobs decided by a
  condition nobody can see. Keep “Find in Note” and hide the row with no note
  open. Cost: with no note open, Cmd+F no longer lands in the vault search; the
  person uses Cmd+K, which has its own key and field.
- **Keep “Sort Notes By…” but know what it is:** the only row that does not
  finish the job — it opens another menu. It is also the keyboard path to sort,
  so cutting it costs keyboard users sorting. Leave it; do not add more rows
  like it.
- **Default:** an empty query shows recent notes and every command in one list.
  A “Commands” header would make the first screen scannable. Cost: one more line
  of chrome, and it pushes notes down by that line.

**A second way on this screen?** One: a note's row and the vault search reach the
same note. That overlap is the point of a palette, so it stays.

---

## Settings

**The job:** set up sync. **Decisions: 3** — the target, its credentials, Save.
**4** if you count “encrypt or not”, which is a real choice with a real cost.
**6** on the screen as it stands, because the theme and the clipper token ask for
attention that sync does not need.

**What earns its place:** one target picker for seven targets, with the fields
that target really needs; the “Notes stay on this device” line when sync is off;
the E2EE card appearing only when something leaves the device; the error line
above the buttons; Cancel and Save.

**What is there because it was easy to add**, and what I would do:

- **Cut the double theme naming** (see the top three). Keep “Light | Dark” under
  the card heading, and use “Theme” only as the control's accessible name. Cost:
  none.
- **Cut the sentence “saving signs out any old token”** from the clipper helper
  and put it beside Regenerate. Cost: the warning is one click deeper, but it
  only concerns the person who presses Regenerate.
- **Cut the helper-line swap to “Copied to the clipboard.”** Let the button read
  “Copied” for a moment. Cost: none; one state instead of two strings.
- **Merge “Show passwords”** into the sync card (top three). Cost: either one
  row above the fields, or a reveal button on each password field.
- **Merge the theme's two outcomes.** It applies live and Save/Cancel decides
  whether it stays, so one control has two paths. Let the theme save on click and
  leave Cancel for sync. Cost: a theme change has no undo inside the dialog; the
  menu toggle still reverses it.
- **Default:** the clipper card matters only to someone who uses the clipper.
  Fold it to a one-line row until opened. Cost: one click for the few who need
  it; the token stays one click away, not gone.

**A second way on this screen?** The theme, three times over (this control, the
palette row, the menu item). Settings opens five ways: two menu items, the shortcut, the palette
row and the footer link. Two identical menu items is the one that looks like an
accident; the rest is normal reach.

**Things I would not touch here:** the seven targets, their order, and every
field each target shows. They match real server settings, and “Path-style
addressing” and the Nextcloud app-password line are correct costs of those
servers, not clutter.
