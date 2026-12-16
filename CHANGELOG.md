# Changelog

## 0.9.0

**A new look in both themes.** Rows are flat, the header and menus use glass pills, and the dark theme is a neutral charcoal that is easier on the eyes. The note list, editor and sidebar share one spacing scale, and the glass panes have a calm, even tone.

**Settings has four clear pages.** General, Sync, Security and Clipper sit in a fixed sidebar. Each page shows only what it needs, so the sync form and its buttons stay on screen at every window size. The footer keeps only the status and the Save and Cancel buttons.

**Encryption state is clear.** The Security page says when encryption is off, when it is on, and when the master password comes from Joplin's keychain. The General page shows the app version and one line for the current sync and encryption state.

**The note list loads as you scroll.** More notes appear two screens before the end. The Load more button is gone, and the list keeps its place while new rows arrive.

**Search is easier to read.** Matched words are highlighted in the note list, results sit at the top of the list, and a snippet that ends in an ellipsis shows the full matched passage when you hover over it.

**Note history and first-run help.** Every save, move, delete and sync keeps the version it replaced, up to 50 per note. **Restore this version** writes an old version back, and the version it replaced is kept too. A new install shows the welcome card with three ways in and the Quick Tour for the sample notebook. Both stay on this computer; note history is not part of sync.

**Smaller fixes.** Menus share one spacing and type scale, dialogs keep a single shadow and edge, the conflict status is a plain label, the note timestamp is plain metadata instead of a button, and keyboard focus rings stay visible on the Settings buttons and the command palette.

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
