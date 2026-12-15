<img src="assets/icons/app-icon-192.png" alt="Joplin Lite folded-ribbon J" width="72" />

# Joplin Lite

Joplin Lite is a small desktop app for your Joplin notes. It shows your notebooks, notes, tags and attachments in one window, and it keeps them in sync with the sync target you already use: a WebDAV or Nextcloud folder, Dropbox, S3, a Joplin Server, or a folder on this computer.

**[Download v0.8.0](https://github.com/lsj5031/joplin-lite/releases/latest)** — Windows (portable) and macOS (Apple silicon).

**[Homepage](https://lsj5031.github.io/joplin-lite/)** — screenshots, the first-run steps and the honest list of what the app does not do.

[![The Joplin Lite window with the Write and save note open](site/img/demo-poster.webp)](site/demo.mp4)

*Fifty-nine seconds: open a note, write a new one, search for a note, open the settings from the command palette, and return to the list. No sound.*

## What you need

- **One sync target:** WebDAV, Nextcloud, Dropbox, S3 (or an S3-compatible store), Joplin Server, or a folder on this computer. "Local only" works too, if you do not want to sync.
- **The login details for that target.** For Nextcloud, make an app password (Nextcloud ▸ Settings ▸ Security ▸ App passwords); your account password does not work here.

| Platform | Download | Notes folder |
| --- | --- | --- |
| **Windows 10 or 11**, 64-bit | `Joplin-Lite-0.8.0-windows-amd64.zip`, 17 MB (about 42 MB unpacked) | `%USERPROFILE%\.local\share\gojoplin` |
| **macOS 11 or later**, Apple silicon | `Joplin-Lite-0.8.0-macos-arm64.zip`, 16 MB | `~/.local/share/gojoplin` |
| **Linux**, 64-bit | No released package; build it from source | `~/.local/share/gojoplin` |

The release page has the Windows and macOS packages. Linux has no released package.

The sync target, the credentials and the theme you set in the app are stored in `gojoplin.sqlite` in this folder on every platform.

## First run

On a new install the window shows a welcome card with three ways in: **Connect a sync target**, **Import a folder of Markdown files**, and **Start with a sample notebook**. It appears only when the library is empty and no sync target is set, and only once; **Skip** closes it. Taking the sample notebook opens the **Quick Tour** once, and **Help ▸ Quick Tour** explains the three panes at any time. **File ▸ Remove Sample Notebook…** removes the sample notebook and its six notes.

### Windows

1. Open the **[releases page](https://github.com/lsj5031/joplin-lite/releases/latest)** and download `Joplin-Lite-0.8.0-windows-amd64.zip`.
2. Extract the whole folder and keep `Joplin Lite.exe` together with the files beside it.
3. Start **Joplin Lite.exe**. Windows may show "Windows protected your PC" because the app is not publisher-signed: click **More info**, then **Run anyway**.
4. The window opens with an empty note list, and the footer at the bottom left says **Local only**. Go on with [Connect a sync target](#connect-a-sync-target).

### macOS

1. Download `Joplin-Lite-0.8.0-macos-arm64.zip` from the **[releases page](https://github.com/lsj5031/joplin-lite/releases/latest)**, unzip it, and drag **Joplin Lite.app** to **Applications**.
2. Open **Joplin Lite**. macOS does not know the developer, so it may refuse the first start: open **System Settings ▸ Privacy & Security**, click **Open Anyway**, and confirm.
3. The window opens with an empty note list, and the footer says **Local only**. Go on with [Connect a sync target](#connect-a-sync-target).

### Linux, from source

1. Install **Go 1.27** and `git`.
2. Clone the repository and build the app:

   ```sh
   git clone https://github.com/lsj5031/joplin-lite.git
   cd joplin-lite
   bash shell/build.sh
   ```

3. Start the app from the repository folder. The build writes the binary with the same name on every platform:

   ```sh
   "./tmp/Joplin Lite.exe"
   ```

4. The window opens with an empty note list, and the footer says **Local only**. Go on with [Connect a sync target](#connect-a-sync-target).

### Connect a sync target

1. Click **Set up sync** in the footer, or open **Settings** with `Ctrl+,` on Windows and Linux, or `⌘,` on macOS.
2. Under **Synchronization**, choose your **Sync target** and fill in the fields it shows. For WebDAV or Nextcloud, paste the folder URL, then the username and the password.
3. Click **Save**. The first sync starts at once: the footer shows **Checking items — 0 of 1…**, then a count as your notes arrive, and finally **Synced 15:04**. The notes appear in the list, and each notebook shows its count in the sidebar.

The first sync of a large library can take a while. Leave the window open until the footer says **Synced**.

## Everyday use

- **Write a note.** Click **+** in the header or press `Ctrl+N`. Type Markdown, and the note saves on its own about half a second after you stop typing. `Ctrl+S` saves at once. `Ctrl+E` switches between the editor and the preview.
- **Notebooks.** Click **+** beside **Notebooks** or press `Ctrl+Shift+N`. Right-click a notebook to make a sub-notebook, rename it, or delete it. Drag a note onto a notebook to move it.
- **Several notes at once.** `Ctrl+Click` or `Shift+Click` to select notes, then move or delete them together.
- **Tags.** Click **+** beside **Tags** or press `Ctrl+Shift+T`. Click the tag icon above a note to add or remove its tags. Click a tag in the sidebar to list its notes.
- **Search.** Press `Ctrl+K` and type. Use `"quotes"` for a phrase, `-word` to leave a word out, and `title:` to match titles only. Click the bookmark in the search field to save the search and run it again later.
- **Command palette.** Press `Ctrl+P` to jump to a note by title, or to run a command such as sync, sort, or a theme change.
- **Attachments.** Use **File ▸ Attach Files…**, drag files into the editor, or paste a file or a screenshot from the clipboard. Images open in the preview, and a PDF attachment has Previous and Next buttons for its pages.
- **To-dos.** Press `Ctrl+Shift+D` to mark the open note as a to-do. Checkboxes in a note work in the preview.
- **Sync conflicts.** When two devices change the same note, a **Conflicts** notebook appears in the sidebar. **Resolve conflict** shows both complete versions side by side, and you keep one.
- **Backups.** **File ▸ Export All Notes (JEX)…** writes one `.jex` file with every note, notebook, attachment and tag. **File ▸ Import JEX Archive…** reads one back.
- **Note history.** Open a note, then choose **⋯ ▸ Note history**, or run **Note History…** from the command palette with `Ctrl+P`. Each save, move, delete and sync keeps the version it replaced, up to 50 per note. **Restore this version** writes an old version back, and the version it replaced is kept too, so a restore can be undone. These versions stay on this computer; they are not part of sync.
- **Import a folder of Markdown files.** **File ▸ Import Markdown Folder…** reads the `.md` and `.markdown` files directly inside the folder you pick. The folder becomes a notebook and each subfolder a child notebook, as deep as the tree goes. A leading `# heading` becomes the note's title and leaves the body; YAML front matter's `title`, `created`, `updated` and `tags` are read when they are there. Images and other files are skipped. Import the same folder again and a note whose title is already in its notebook is skipped.

## Sync settings

Open Settings with `Ctrl+,`. Each target asks for these fields:

| Sync target | Fields |
| --- | --- |
| **Off** | None. The notes stay on this computer. |
| **File system** | **Sync folder**: the folder to sync with, for example `D:\Joplin`. |
| **Joplin Server** | **Server URL**, **Email**, **Password**. |
| **WebDAV** | **Folder URL**, **Username**, **Password**. Leave the username and password empty only if the server allows anonymous access. |
| **Nextcloud** | **Folder URL** such as `https://cloud.example.com/remote.php/dav/files/you/Joplin`, **Username**, and an **app password**. |
| **Dropbox** | **App key** and **App secret** of your own Dropbox app, then **Connect** to sign in. |
| **S3** | **Endpoint**, **Region**, **Bucket**, **Access key**, **Secret key**, and **Path-style addressing** for stores that need it. |

Below the target fields there is **Master password (E2EE)**. Type the password your library is encrypted with. Leave it empty when encryption is off. The app keeps it on this device only.

**Save** starts a sync at once, and the app then syncs every 10 minutes. Press `Ctrl+R` or click the sync button in the footer to sync at any time.

The footer says what sync is doing:

| Footer text | Meaning |
| --- | --- |
| **Local only** | No sync target is set. |
| **Checking remote**, **Checking items — 12 of 340…** | A sync is running. |
| **Synced 15:04** | The last sync finished, at that time. |
| **Offline · sync paused** | The network or the server cannot be reached. Your changes wait here and go out on a later try. |
| **Sync paused · another device is syncing** | Another device holds the lock. The app tries again in 45 seconds. |
| **Sync failed** | The pass stopped. Click **Details…** for the reason. The app tries again in 30 seconds when the cause looks temporary. |
| **Dropbox needs reauthorization** | The Dropbox sign-in has expired. Sign in again with **Connect**. |
| **Sync stopped · target needs a newer Joplin** | The sync target was written by a newer format. Update Joplin Lite, or use the other app to sync. |

## Keyboard shortcuts

| Action | macOS | Windows |
| --- | --- | --- |
| New note | `⌘N` | `Ctrl+N` |
| Save now | `⌘S` | `Ctrl+S` |
| Edit / preview | `⌘E` | `Ctrl+E` |
| Mark as to-do | `⇧⌘D` | `Ctrl+Shift+D` |
| Delete note | `⇧⌘⌫` | `Ctrl+Shift+Backspace` |
| Search notes | `⌘K` | `Ctrl+K` |
| Find in the open note | `⌘F` | `Ctrl+F` |
| Command palette | `⌘P` | `Ctrl+P` |
| Back / forward | `⌘[` / `⌘]` | `Alt+←` / `Alt+→` |
| Note list navigation | `↑` / `↓` | `↑` / `↓` |
| New notebook | `⇧⌘N` | `Ctrl+Shift+N` |
| New tag | `⇧⌘T` | `Ctrl+Shift+T` |
| Notebooks sidebar | `⌘\` | `Ctrl+\` |
| Rename notebook or tag | `F2` or `↩` | `F2` |
| Sync now | `⌘R` | `Ctrl+R` |
| Settings | `⌘,` | `Ctrl+,` |
| Export all notes (JEX) | `⇧⌘E` | `Ctrl+Shift+E` |
| Keyboard shortcuts | `?` or `⌘/` or `F1` | `Ctrl+/` or `F1` |

Press `?` or `F1` in the app for the same list. Delete asks first, and while you type it edits text instead.

## Troubleshooting

**"WebDAV folder does not exist (status 404); check the folder path"**
The folder URL points to a folder that is not there, and the app writes nothing. Check the URL, including the folder name at the end. If the folder does exist but is the wrong one, the app copies your notes into it, so keep a backup of the library.

**"WebDAV rejected the credentials (status 401 or 403)"**
The username or password is wrong. For Nextcloud, use an app password, and check that the URL ends with the folder you want, for example `.../files/you/Joplin`.

**"Sync failed" with a certificate, proxy or connection message**
Click **Details…** for the full reason. A proxy that blocks WebDAV shows here as a connection error. The same reason is in `desktop.log` (see [how to update, and where your notes live](#how-to-update-and-where-your-notes-live)). Fix the cause and press `Ctrl+R` to try again. `https://` is the safe choice for any server that is not on this computer.

**The footer says Offline**
The app cannot reach the server. Your edits are kept on this computer and sync when the connection is back. Files changed on the server wait until then too.

**An older build says "Unsupported sync target"**
WebDAV and Nextcloud arrived in 0.7.2. Update to 0.7.2 (or later) and set the target again.

**A first sync seems stuck**
A large library takes time, and the footer counts items as they arrive. A second device that holds the lock makes the app wait, and the footer says so.

**A note appears twice, or in a Conflicts notebook**
Two devices changed the same note. Open it from **Conflicts** and click **Resolve conflict** to keep one version.

## How to update, and where your notes live

There is no auto-updater. To update, quit Joplin Lite, replace the app folder with the new download, and start it again. On macOS, replace **Joplin Lite.app** in **Applications**. Your notes and settings stay where they are.

Notes, attachments and settings live in one folder. On Windows it is `%USERPROFILE%\.local\share\gojoplin`; on macOS and Linux it is `~/.local/share/gojoplin`. The folder holds:

```
gojoplin.sqlite   your notes, notebooks, tags and settings
resources/        your attachments
desktop.log       the log of the last runs and syncs
```

`desktop.log` rotates to `desktop.log.1` at the next start once it passes 1 MiB. It is the first place to look when sync fails.

To keep the notes on another disk, start the app with a folder of your choice:

```powershell
# Windows
& ".\Joplin Lite.exe" -data-dir "D:\Joplin"
```

```sh
# macOS and Linux
"/Applications/Joplin Lite.app/Contents/MacOS/Joplin Lite" -data-dir "$HOME/Joplin"   # macOS
"./tmp/Joplin Lite.exe" -data-dir "$HOME/Joplin"                                        # Linux
```

The sync target, the credentials and the theme are stored in this folder too, so they move with it. Delete the folder only when you no longer want the local copy of your notes: it holds the only copy that is not on the sync server.

## For developers

The app builds with **Go 1.27+**, and needs no Node.js or frontend build step.

```sh
git clone https://github.com/lsj5031/joplin-lite.git
cd joplin-lite
bash shell/build.sh          # builds tmp/Joplin Lite.exe
go test ./... && (cd shell && go test ./...)
```

See [`shell/README.md`](shell/README.md) for Windows packaging, macOS bundling and the capture tools.

## What changed in 0.8.0

The 0.8.0 download has all of this. The full list is in [CHANGELOG.md](CHANGELOG.md).

- **The sample notebook can be removed.** **File ▸ Remove Sample Notebook…** deletes it and its notes. Before, a removed sample could come back, and a note you wrote in it could go with it.
- **Restoring an old version is safe.** A restored note no longer loses newer text that arrived before the restore, and the version it replaces is kept.
- **Dropbox Disconnect stays off.** After **Disconnect**, the app starts local-only instead of finding the old sign-in again. The footer says **Not synced yet**, not an old failure.
- **Old sync settings do not stop the app.** Settings written by an earlier build no longer keep the window from opening.
- **Markdown import keeps more of the file.** An indented code block is no longer read as a title, a document that starts with a horizontal rule keeps the text before it, and a folder imported twice does not make a second copy of a note whose title only differs in how the accents are encoded.
- **Dialogs keep the menu quiet.** While note history, the Markdown import result or the Quick Tour is open, a menu item such as Delete note or Import does nothing and the app plays the alert sound.

## License

[AGPL-3.0-or-later](LICENSE). Forked from [jescarri/go-joplin](https://github.com/jescarri/go-joplin); see [NOTICE](NOTICE). Dependencies keep their own licenses, listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
