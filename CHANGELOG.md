# Changelog

## 0.9.0

**A calmer new look in light and dark.** Notebook rows and notes sit flat without boxes around them. The header and menus use soft, rounded controls. The dark theme is now a neutral charcoal that is easier on the eyes. The note list, editor and sidebar use the same spacing.

**Settings is easier to use.** Settings now has four pages in one sidebar: General, Sync, Security and Clipper. Each page shows only what it needs. The sync form and its buttons fit on screen at every window size. Save and Cancel stay at the bottom.

**Encryption status is clear.** The Security page says when encryption is off, when it is on, and when the master password comes from Joplin's keychain. The General page shows the app version and one short line for the current sync and encryption state.

**Long note lists load as you scroll.** More notes appear before you reach the end. The Load more button is gone. The list keeps its place while new notes arrive.

**Search is easier to read.** Matched words are highlighted in the note list. Search results appear at the top of the list. When a result ends in "...", hover over it to read the full matched text.

**Note history and first-run help.** Every save, move, delete and sync keeps the version it replaced, up to 50 per note. **Restore this version** writes an old version back and keeps the version it replaced, so you can undo a restore. A new install shows a welcome card with three ways to start and a short Quick Tour for the sample notebook. Both stay on this computer; note history is not part of sync.

**Smaller fixes.** Menus share one spacing and text size. Dialogs have one shadow and edge. The conflict status is plain text instead of a badge. The note time is plain text instead of a button. Keyboard focus rings stay visible on Settings buttons and in the command palette.

## 0.8.0

**Note history.** Every save, move, delete and sync keeps the version it replaced, up to 50 per note. Open a note, then choose **⋯ ▸ Note history**, or run **Note History…** from the command palette. **Restore this version** writes an old version back, and the version it replaced is kept too, so a restore can be undone. These versions stay on this computer; they are not part of sync.

**Import a folder of Markdown files.** **File ▸ Import Markdown Folder…** reads the `.md` and `.markdown` files in the folder you pick. The folder becomes a notebook and each subfolder a child notebook. A leading `# heading` becomes the note's title, and YAML front matter's `title`, `created`, `updated` and `tags` are read when they are there. Import the same folder twice and a note whose title is already in its notebook is skipped.

**A first-run card, a sample notebook and a tour.** A new install shows three ways in: connect a sync target, import a folder of Markdown files, or start with the sample notebook. The sample notebook has six short notes about the app, and **File ▸ Remove Sample Notebook…** deletes it and its notes. Taking the sample opens the **Quick Tour** once, and **Help ▸ Quick Tour** opens it at any time.

**Six fixes from the review.**

- Removing the sample notebook no longer brings it back, and no longer takes a note you wrote in it.
- Restoring an old version no longer loses newer text that arrived before the restore.
- **Disconnect** on Dropbox stays off: the app starts local-only, and the footer says **Not synced yet** instead of an old failure.
- Settings written by an earlier build no longer keep the window from opening.
- Markdown import keeps more of the file: an indented code block is not read as a title, a document that starts with a horizontal rule keeps the text before it, and a folder imported twice does not make a second copy of a note whose title only differs in how the accents are encoded.
- While note history, the Markdown import result or the Quick Tour is open, a menu item such as Delete note or Import does nothing and the app plays the alert sound.

**A homepage.** [lsj5031.github.io/joplin-lite](https://lsj5031.github.io/joplin-lite/) has screenshots, the first-run steps and the honest list of what the app does not do.

## Downloads

| Platform | File | How to run |
| --- | --- | --- |
| macOS (Apple silicon) | `Joplin-Lite-0.9.0-macos-arm64.zip` | Unzip and drag **Joplin Lite.app** to **Applications** |
| Windows (64-bit, portable) | `Joplin-Lite-0.9.0-windows-amd64.zip` | Extract the whole folder and run **Joplin Lite.exe** |

The Windows download has no installer: your notes and settings live in your user profile, not in the folder. The macOS app is ad-hoc signed, so Gatekeeper may ask you to confirm the first open.

Check your download against `SHA256SUMS.txt`.
