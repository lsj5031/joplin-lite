package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/mdimport"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// Onboarding is three small pieces: a first-run card that offers three ways
// in, the sample notebook that card can create, and a short tour that stays
// reachable from Help. The card is recorded in the vault's key_values table,
// so it appears at most once per install; the tour never is, because it is a
// reference, not a step.

const (
	// settingWelcomeShown records that the first-run card was answered.
	settingWelcomeShown = "desktop.onboarding.welcome"
	// sampleNotebookTitle names the notebook the card can create and the menu
	// can remove.
	sampleNotebookTitle = "Getting started"
)

// welcomeCheck decides once per start whether the first-run card shows: an
// empty library, no sync target, and no record that the card was answered.
// The sync target is known only after the backend loads, so this runs on the
// first frame rather than in the constructor.
func (a *nativeApp) welcomeCheck() {
	if a.welcomeDecided {
		return
	}
	a.welcomeDecided = true
	if a.db == nil {
		return
	}
	if shown, err := a.db.GetSetting(settingWelcomeShown); err != nil || shown == "1" {
		return
	}
	if a.targetSet && a.target != targetOff {
		return
	}
	empty, err := a.db.LibraryEmpty()
	if err != nil || !empty {
		return
	}
	a.welcomeOpen = true
}

// dismissWelcome records the answer and closes the card. A failed write still
// closes it; the worst case is that it shows once more on the next start.
func (a *nativeApp) dismissWelcome() {
	a.welcomeOpen = false
	if a.db == nil {
		return
	}
	if err := a.db.SetSetting(settingWelcomeShown, "1"); err != nil {
		a.saveErr = err.Error()
	}
}

// welcomeCard is the first-run invitation, centred where the empty editor
// would be: one line about the app, three ways in, and a quiet Skip that
// drops into the ordinary empty state.
func (a *nativeApp) welcomeCard(c *ui.Context, t *ui.Theme) {
	paneBody(c, "welcome").AlignItems(ui.Center).Justify(ui.Center).Padding(24).Children(func() {
		card := ui.Column(c).Width(min(440, max(300, a.panes.editor-96))).Gap(10).
			Padding(22, 24).Background(paperSunken.Alpha(0.55)).
			Border(1, hairline).Radius(radiusPanel).Shrink(0)
		card.Children(func() {
			ui.Text(c, "Welcome to Joplin Lite").Font(fontHeading).FontSize(sizeTitle).
				TextColor(inkNavy).TextAlign(ui.Center).Role(ui.RoleHeading).Level(2)
			ui.Text(c, "A quiet place for your notes. They save on this device as you type, and stay here until you choose to sync.").
				MaxWidth(380).FontSize(sizeUI).TextColor(inkSoft).TextAlign(ui.Center)

			ui.Column(c).Gap(6).PaddingTop(4).Children(func() {
				if actionButton(c, "Connect a sync target").Label("Connect a sync target").
					Tooltip("Open Settings at Synchronization").Clicked() {
					a.dismissWelcome()
					a.welcomeSettings = true
					a.openSettings()
				}
				if actionButton(c, "Import a folder of Markdown files").Label("Import a folder of Markdown files").
					Tooltip("Bring a folder of .md files into this library").Clicked() {
					a.dismissWelcome()
					a.importMarkdownFolder()
				}
				if primaryAction(c, "Start with a sample notebook").Label("Start with a sample notebook").
					Tooltip("Create the Getting started notebook").Clicked() {
					a.startSampleNotebook()
				}
			})

			ui.Text(c, "The sample notebook has six short notes about this app, and you can delete it at any time.").
				MaxWidth(360).FontSize(sizeSmall).TextColor(inkSoft).TextAlign(ui.Center)

			skip := chromeButton(c, "Skip")
			skip.Label("Skip the introduction").Tooltip("Go to the empty workspace")
			if skip.Clicked() {
				a.dismissWelcome()
			}
		})
	})
}

// sampleNote is one note of the sample notebook. Its body starts with the
// heading that becomes the note's title, the same way an imported Markdown
// file names a note; the body itself keeps no copy of that heading.
type sampleNote struct {
	body string
}

// startSampleNotebook creates the Getting started notebook, shows it in the
// list and opens its first note. Done from the welcome card.
func (a *nativeApp) startSampleNotebook() {
	a.dismissWelcome()
	folder, err := a.createSampleNotebook()
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	a.query, a.selectedTag = "", ""
	a.selectedNotebook = folder.ID
	a.reloadNotebooks()
	a.reloadNotes()
	if len(a.notes) > 0 {
		a.selectedNote = 0
		a.loadNote()
	}
	a.editing = false
}

// createSampleNotebook writes the notebook and its notes through the normal
// service paths, so they save, sync and behave like any other notes. An
// existing Getting started notebook is reused, never doubled.
func (a *nativeApp) createSampleNotebook() (*models.Folder, error) {
	if existing, err := a.db.GetFolderByTitleInParent("", sampleNotebookTitle); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}
	folder := &models.Folder{Title: sampleNotebookTitle}
	if err := a.svc.CreateNotebook(folder); err != nil {
		return nil, err
	}
	for _, sample := range sampleNotes() {
		// The first heading names the note and leaves the body, as it does for
		// a Markdown file imported from a folder.
		doc := mdimport.Parse("sample", []byte(sample.body))
		note := &models.Note{ParentID: folder.ID, Title: doc.Title, Body: doc.Body}
		if err := a.svc.CreateNote(note); err != nil {
			return folder, err
		}
	}
	return folder, nil
}

// sampleNotebook returns the Getting started notebook, when this device has it.
func (a *nativeApp) sampleNotebook() (*models.Folder, error) {
	if a.db == nil {
		return nil, nil
	}
	return a.db.GetFolderByTitleInParent("", sampleNotebookTitle)
}

// openRemoveSample starts the confirmation that removes the sample notebook.
func (a *nativeApp) openRemoveSample() {
	if folder, err := a.sampleNotebook(); err != nil {
		a.saveErr = err.Error()
	} else if folder == nil {
		a.saveErr = "The Getting started notebook is not on this device."
	} else {
		a.confirmRemoveSample = true
	}
}

// removeSampleNotebook deletes the sample notebook and every note in it the
// way the notebook delete does: notes first, then the notebook, so the next
// sync removes them from the remote copy too.
func (a *nativeApp) removeSampleNotebook() {
	folder, err := a.sampleNotebook()
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	if folder == nil {
		return
	}
	if a.note != nil && a.note.ParentID == folder.ID {
		a.flush()
	}
	filter := service.NoteFilter{FolderID: folder.ID, Page: service.Page{Limit: 100}}
	for {
		page, err := a.svc.ListNoteSummaries(filter)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		for _, note := range page.Notes {
			if err := a.deleteNoteByID(note.ID); err != nil {
				a.saveErr = err.Error()
				return
			}
		}
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		filter.Cursor = page.NextCursor
	}
	if err := a.svc.DeleteNotebook(folder.ID); err != nil {
		a.saveErr = err.Error()
		return
	}
	if a.selectedNotebook == folder.ID {
		a.selectedNotebook = ""
		a.note = nil
		a.title, a.body = "", ""
	}
	a.history, a.histPos = nil, 0
	a.reloadNotebooks()
	a.reloadNotes()
}

// sampleDialog draws the sample notebook's delete confirmation.
func (a *nativeApp) sampleDialog(c *ui.Context, t *ui.Theme) {
	if a.confirmRemoveSample {
		if a.confirmDialog(c, "remove-sample", dangerTheme, &a.confirmRemoveSample,
			"Remove the sample notebook?",
			"The Getting started notebook and its notes are removed from this device. The deletion is queued for the next sync.",
			"Remove notebook") == 1 {
			a.removeSampleNotebook()
		}
	}
}

// sampleNotes is the Getting started notebook. Every line is true of this app
// and of its own shortcuts, and every note is short enough to read in one
// sitting. The Welcome note says how to remove the notebook.
func sampleNotes() []sampleNote {
	return []sampleNote{
		{
			body: `# Welcome

Joplin Lite is a quiet place for your notes. They save on this device as you type, and they stay here until you connect a sync target.

This notebook is called “Getting started”. It is safe to delete at any time; none of your own notes are in it.

**Delete this notebook:** choose File ▸ Remove Sample Notebook. It asks once, then removes this notebook and its six notes.

When you are ready, click the note list and start writing.`,
		},
		{
			body: `# Write and save

Type, then stop. The note saves about half a second after you stop typing, and the footer says “Saving…” and then “Saved” with the time.

- Save now: Ctrl+S on Windows and Linux, ⌘S on macOS.
- Switch between writing and reading: Ctrl+E / ⌘E, or the Edit / Preview button in the note header.
- New note: Ctrl+N / ⌘N.

Nothing is lost by closing the app: a pending save is written before the window closes.`,
		},
		{
			body: `# Find things

- Search all notes: Ctrl+K / ⌘K. Put "quotes" around a phrase, start a word with - to exclude it, and write title: to match titles only.
- Find inside the open note: Ctrl+F / ⌘F.
- Save a search: type it, then click the bookmark in the search field.
- Run a command: Ctrl+P / ⌘P.

A search stays inside the open notebook or tag until you click the scope chip in the list header and choose all notes.`,
		},
		{
			body: `# Organise

- Notebooks hold notes, and a notebook can sit inside another one. New notebook: Ctrl+Shift+N / ⇧⌘N.
- Tags cross notebooks. New tag: Ctrl+Shift+T / ⇧⌘T, then add it from the note header.
- Pick several notes: hold Ctrl / ⌘ or Shift while you click.
- Note history: open a note, choose ⋯ ▸ Note history, then read or restore an earlier version.`,
		},
		{
			body: `# Attachments

- Drag a file onto the open note to attach it.
- Paste a screenshot with Ctrl+V / ⌘V. It is saved with the note.

An attachment is a normal Joplin resource, so it travels with the note when you sync. A note shows its attachments as rows above the text.`,
		},
		{
			body: `# Sync and safety

- The footer says “Local only” until you set a target. Settings: Ctrl+, / ⌘,.
- Sync now: Ctrl+R / ⌘R. The footer shows the phase and the last result.
- When two devices change the same note, the later copy lands in the Conflicts notebook. Open it and choose Keep this version.
- Full backup: File ▸ Export All Notes (JEX)….
- Note history stays on this device. It is never uploaded.

Your notes are plain Markdown, so nothing is locked in.`,
		},
	}
}

// The tour is the fallback form the brief allows when a highlight overlay is
// too much for this layout: one small dialog, four steps, an arrow per step.
// MyGO exposes no measured pane rectangles here, so a dimmed highlight would
// mean rebuilding the three-pane layout around the tour. The steps are short
// lines, and Escape closes the dialog at any step.
var tourSteps = []struct{ title, body string }{
	{
		"Notebooks sidebar",
		"Your notebooks and tags live in the left column. Open one to filter the note list; drag a note onto a notebook to move it. Ctrl+\\ (⌘\\) hides the column.",
	},
	{
		"Note list",
		"The middle column lists the notes in the current view, newest first. Click one to open it, or hold Ctrl (⌘) or Shift and click to pick several.",
	},
	{
		"Editor",
		"The right column holds the note. Write in it, then press Ctrl+E (⌘E) or the header button to read the Markdown preview.",
	},
	{
		"Footer and search",
		"The strip at the bottom of the list shows sync state and the last result; click it for details. Search sits at the top: Ctrl+K (⌘K).",
	},
}

// openTour starts the tour at its first step.
func (a *nativeApp) openTour() {
	a.tourStep = 0
	a.tourOpen = true
}

// tourDialog shows one step of the quick tour with Back, Next and Skip.
func (a *nativeApp) tourDialog(c *ui.Context, t *ui.Theme) {
	a.modal(c, "tour", &a.tourOpen, func() {
		step := tourSteps[min(max(a.tourStep, 0), len(tourSteps)-1)]
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconChevronRight).Size(14, 14).TextColor(routeBlue).Shrink(0)
			ui.Text(c, "Quick tour").FontSize(sizeBody).Bold().Role(ui.RoleHeading).Level(2)
		})
		ui.Text(c, fmt.Sprintf("%d of %d", a.tourStep+1, len(tourSteps))).
			Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(inkSoft)
		ui.Text(c, step.title).FontSize(sizeUI).Bold().TextColor(inkNavy)
		ui.Text(c, step.body).MaxWidth(420).FontSize(sizeUI).TextColor(inkSoft)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			if a.tourStep > 0 {
				if actionButton(c, "Back").Clicked() {
					a.tourStep--
				}
			}
			if actionButton(c, "Skip").AutoFocus().Clicked() {
				a.tourOpen = false
			}
			label := "Next"
			if a.tourStep == len(tourSteps)-1 {
				label = "Done"
			}
			if dialogPrimary(c, label, actionTheme).Clicked() {
				if a.tourStep == len(tourSteps)-1 {
					a.tourOpen = false
				} else {
					a.tourStep++
				}
			}
		})
		if c.Shortcut(0, ui.KeyEscape) {
			a.tourOpen = false
		}
	})
}
