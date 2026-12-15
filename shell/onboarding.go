package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/mdimport"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// Onboarding is three small pieces: a first-run card that offers three ways
// in, the sample notebook that card can create, and a short tour that stays
// reachable from Help. The card is recorded in the vault's key_values table,
// so it appears at most once per install. So is the tour's single automatic
// offer: the person either sees it then, or it waits for the next start when a
// dialog is in the way. Help opens the tour as often as anyone likes.

const (
	// settingWelcomeShown records that the first-run card was answered.
	settingWelcomeShown = "desktop.onboarding.welcome"
	// settingSampleNotebook and settingSampleNotes record exactly what this
	// install created: the notebook's id, and each note's id with a hash of
	// the text it was created with. Removal deletes from that record, so a
	// notebook a person made with the same name is never touched.
	settingSampleNotebook = "desktop.onboarding.sample.notebook"
	settingSampleNotes    = "desktop.onboarding.sample.notes"
	// settingTourState records the one automatic offer of the tour. It holds
	// tourPending while a dialog kept that offer from opening, and tourSeen
	// once the tour opened, by that offer or from Help. An empty value means
	// the offer has not happened yet.
	settingTourState = "desktop.onboarding.tour"
	tourPending      = "pending"
	tourSeen         = "1"
	// sampleNotebookTitle names the notebook the card creates.
	sampleNotebookTitle = "Getting started"
)

// sampleRecord is the notebook half of that record.
type sampleRecord struct {
	ID string `json:"id"`
}

// sampleNoteRecord is one generated note: its id, and a hash of its title and
// body as created. A note whose text no longer matches was edited.
type sampleNoteRecord struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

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

// tourOfferCheck opens the tour when an earlier start could not: a dialog was
// open when the sample notebook was made, so the offer was left pending.
func (a *nativeApp) tourOfferCheck() {
	if a.db == nil || a.tourOpen || a.welcomeOpen || a.modalOpen() {
		// One stack: the offer waits for a dialog instead of landing on it.
		return
	}
	state, err := a.db.GetSetting(settingTourState)
	if err != nil || state != tourPending {
		return
	}
	a.offerTourOnce()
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
	paneBody(c, "welcome").AlignItems(ui.Center).Justify(ui.Center).Padding(space5).Children(func() {
		card := ui.Column(c).Width(min(440, max(300, a.panes.editor-96))).Gap(space3).
			Padding(space5).Shrink(0)
		wellCard(card)
		card.Radius(radiusPanel)
		card.Children(func() {
			ui.Text(c, "Welcome to Joplin Lite").Font(fontHeading).FontSize(sizeTitle).
				TextColor(inkNavy).TextAlign(ui.Center).Role(ui.RoleHeading).Level(2)
			ui.Text(c, "A quiet place for your notes. They save as you type and stay on this device until you sync.").
				MaxWidth(380).FontSize(sizeUI).TextColor(inkSoft).TextAlign(ui.Center)

			ui.Column(c).Gap(space2).PaddingY(space1).Children(func() {
				if actionButton(c, "Choose a sync target").Label("Choose a sync target").
					Tooltip("Open Settings at Synchronization").Clicked() {
					a.dismissWelcome()
					a.welcomeSettings = true
					a.openSettings()
				}
				if actionButton(c, "Import Markdown folder").Label("Import Markdown folder").
					Tooltip("Bring a folder of .md files into this library").Clicked() {
					a.dismissWelcome()
					a.importMarkdownFolder()
				}
				if primaryAction(c, "Start with a sample notebook").Label("Start with a sample notebook").
					Tooltip("Create the Getting started notebook").Clicked() {
					a.startSampleNotebook()
				}
			})

			ui.Text(c, "The sample notebook has six short notes about this app. Delete it at any time.").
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
	// The card is gone, the notebook is there: a person who has never seen the
	// tour gets it now, once.
	if a.tourUnseen() {
		a.offerTourOnce()
	}
}

// tourUnseen reports whether the tour has never been offered or opened here.
func (a *nativeApp) tourUnseen() bool {
	if a.db == nil {
		return false
	}
	state, err := a.db.GetSetting(settingTourState)
	return err == nil && state == ""
}

// offerTourOnce opens the tour for the one automatic offer. A dialog that is
// already open comes first: the offer is recorded as pending, so the next
// start can make it without two dialogs on top of each other.
func (a *nativeApp) offerTourOnce() {
	if a.modalOpen() {
		if err := a.db.SetSetting(settingTourState, tourPending); err != nil && a.saveErr == "" {
			a.saveErr = err.Error()
		}
		return
	}
	a.openTour()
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
	records := make([]sampleNoteRecord, 0, len(sampleNotes()))
	for _, sample := range sampleNotes() {
		// The first heading names the note and leaves the body, as it does for
		// a Markdown file imported from a folder.
		doc := mdimport.Parse("sample", []byte(sample.body))
		note := &models.Note{ParentID: folder.ID, Title: doc.Title, Body: doc.Body}
		if err := a.svc.CreateNote(note); err != nil {
			return folder, err
		}
		records = append(records, sampleNoteRecord{ID: note.ID, Hash: store.SampleHash(note.Title, note.Body)})
	}
	a.recordSample(folder.ID, records)
	if a.removeSampleItem != nil {
		a.removeSampleItem.SetEnabled(true)
	}
	return folder, nil
}

// recordSample writes what this install created, so removal deletes those rows
// and nothing else. A failure is logged: the notebook still works, and removal
// then refuses rather than guess.
func (a *nativeApp) recordSample(notebookID string, notes []sampleNoteRecord) {
	if a.db == nil {
		return
	}
	notebook, err := json.Marshal(sampleRecord{ID: notebookID})
	if err == nil {
		err = a.db.SetSetting(settingSampleNotebook, string(notebook))
	}
	rows, rowsErr := json.Marshal(notes)
	if err == nil && rowsErr == nil {
		err = a.db.SetSetting(settingSampleNotes, string(rows))
	}
	if err != nil || rowsErr != nil {
		slog.Warn("cannot record the sample notebook", "notebook", notebookID, "err", cmp.Or(err, rowsErr))
	}
}

// sampleRemovalAvailable reports whether the File menu can offer removal:
// this install recorded a sample notebook, that notebook still exists, and
// at least one generated note or edited note is still in it.
func (a *nativeApp) sampleRemovalAvailable() bool {
	if a.db == nil {
		return false
	}
	plan, message, err := a.planSampleRemoval()
	if err != nil || message != "" || plan == nil {
		return false
	}
	if len(plan.NoteIDs) == 0 && plan.Kept == 0 {
		return false
	}
	folder, err := a.db.GetFolder(plan.NotebookID)
	return err == nil && folder != nil
}

// sampleRemovalPlan is what the confirmation will delete. It comes from the
// ids this install recorded when it made the notebook, never from a title.
type sampleRemovalPlan struct {
	NotebookID string
	NoteIDs    []string
	Hashes     map[string]string
	Kept       int // recorded notes that stay: they were edited here
}

// planSampleRemoval reads that record and checks every note against the text
// it was created with. When there is no record, it says so and plans nothing.
func (a *nativeApp) planSampleRemoval() (*sampleRemovalPlan, string, error) {
	if a.db == nil {
		return nil, "This device has no record of the sample notebook.", nil
	}
	rawNotebook, err := a.db.GetSetting(settingSampleNotebook)
	if err != nil {
		return nil, "", err
	}
	var notebook sampleRecord
	if rawNotebook != "" {
		if err := json.Unmarshal([]byte(rawNotebook), &notebook); err != nil {
			return nil, "", err
		}
	}
	if notebook.ID == "" {
		return nil, "This device has no record of the sample notebook, so nothing was removed.", nil
	}
	plan := &sampleRemovalPlan{NotebookID: notebook.ID, Hashes: make(map[string]string)}
	var records []sampleNoteRecord
	if rawNotes, err := a.db.GetSetting(settingSampleNotes); err != nil {
		return nil, "", err
	} else if rawNotes != "" {
		if err := json.Unmarshal([]byte(rawNotes), &records); err != nil {
			return nil, "", err
		}
	}
	for _, rec := range records {
		n, err := a.db.GetNote(rec.ID)
		if err != nil {
			return nil, "", err
		}
		if n == nil || n.ParentID != notebook.ID {
			continue // already gone: nothing to delete, and nothing to push
		}
		if store.SampleHash(n.Title, n.Body) != rec.Hash {
			plan.Kept++
			continue
		}
		plan.Hashes[n.ID] = rec.Hash
		plan.NoteIDs = append(plan.NoteIDs, n.ID)
	}
	return plan, "", nil
}

// openRemoveSample works out what removal would delete, then asks.
func (a *nativeApp) openRemoveSample() {
	if !a.flushBeforeTransition() {
		a.backupErr = a.saveErr
		return
	}
	plan, message, err := a.planSampleRemoval()
	if err != nil {
		a.backupErr = err.Error()
		return
	}
	if message != "" {
		a.backupErr, a.backupNotice = "", message
		return
	}
	a.backupErr, a.backupNotice = "", ""
	a.sampleRemoval = plan
	a.confirmRemoveSample = true
}

// sampleRemovalMessage names exactly what the confirmation will delete.
func (a *nativeApp) sampleRemovalMessage() string {
	plan := a.sampleRemoval
	if plan == nil {
		return ""
	}
	var message string
	switch n := len(plan.NoteIDs); n {
	case 0:
		message = "None of the notes that came with Joplin Lite are left."
	case 1:
		message = "1 note that came with Joplin Lite is removed."
	default:
		message = strconv.Itoa(n) + " notes that came with Joplin Lite are removed."
	}
	switch plan.Kept {
	case 1:
		message += " 1 note you edited stays."
	default:
		if plan.Kept > 1 {
			message += " " + strconv.Itoa(plan.Kept) + " notes you edited stay."
		}
	}
	return message + " Notes you added, moved or edited stay, and the notebook goes only when nothing else is left in it."
}

// removeSampleNotebook deletes the recorded notes that still hold their
// generated text, then the notebook when nothing is left in it. Everything
// goes through the normal delete path, so each deletion is queued for sync the
// way any other deletion is.
func (a *nativeApp) removeSampleNotebook() {
	plan := a.sampleRemoval
	a.sampleRemoval = nil
	if plan == nil || a.db == nil {
		return
	}
	if !a.flushBeforeTransition() {
		a.backupErr = a.saveErr
		return
	}
	result, err := a.db.RemoveSamples(plan.NotebookID, plan.Hashes)
	if err != nil {
		a.backupErr = err.Error()
		return
	}
	for _, id := range result.DeletedIDs {
		for i := len(a.history) - 1; i >= 0; i-- {
			if a.history[i] == id {
				a.dropFromHistory(i)
			}
		}
		if a.note != nil && a.note.ID == id {
			a.note, a.selectedID, a.noteMenuOpen = nil, "", false
			a.title, a.body, a.todo, a.noteTags = "", "", false, nil
		}
	}
	removed := len(result.DeletedIDs)
	notice := "Removed " + strconv.Itoa(removed) + " " + plural(removed, "note") + "."
	if result.FolderDeleted {
		if a.selectedNotebook == plan.NotebookID {
			a.selectedNotebook = ""
		}
		a.db.SetSetting(settingSampleNotebook, "")
		a.db.SetSetting(settingSampleNotes, "")
		notice += " The notebook is gone too."
	} else if result.FolderKept {
		notice += " The notebook stays because it still contains notes or notebooks."
	}
	a.backupErr, a.backupNotice = "", notice
	if a.removeSampleItem != nil {
		a.removeSampleItem.SetEnabled(a.sampleRemovalAvailable())
	}
	a.reloadNotebooks()
	a.reloadNotes()
}

// plural picks the singular or plural word for a count, for a message.
func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// sampleDialog draws the sample notebook's delete confirmation.
func (a *nativeApp) sampleDialog(c *ui.Context, t *ui.Theme) {
	if !a.confirmRemoveSample {
		return
	}
	if a.confirmDialog(c, "remove-sample", dangerTheme, &a.confirmRemoveSample,
		"Remove the sample notebook?",
		a.sampleRemovalMessage(),
		"Remove notes") == 1 {
		a.removeSampleNotebook()
		return
	}
	if !a.confirmRemoveSample {
		// Cancelled: the plan is stale, and the next attempt works it out again.
		a.sampleRemoval = nil
	}
}

// sampleBody writes the sample notebook in the platform's own chords, so a
// macOS reader is not told about Ctrl and a Windows reader is not told about
// Command.
func sampleBody(s string) string {
	return strings.NewReplacer(
		"Ctrl+S on Windows and Linux, ⌘S on macOS", shortcutKey("S"),
		"Ctrl+E / ⌘E", shortcutKey("E"),
		"Ctrl+N / ⌘N", shortcutKey("N"),
		"Ctrl+K / ⌘K", shortcutKey("K"),
		"Ctrl+F / ⌘F", shortcutKey("F"),
		"Ctrl+P / ⌘P", shortcutKey("P"),
		"Ctrl+Shift+N / ⇧⌘N", shortcutShiftKey("N"),
		"Ctrl+Shift+T / ⇧⌘T", shortcutShiftKey("T"),
		"Ctrl / ⌘", shortcutModifier(),
		"Ctrl+V / ⌘V", shortcutKey("V"),
		"Ctrl+, / ⌘,", shortcutKey(","),
		"Ctrl+R / ⌘R", shortcutKey("R"),
	).Replace(s)
}

// sampleNotes is the Getting started notebook. Every line is true of this app
// and of its own shortcuts, and every note is short enough to read in one
// sitting. The Welcome note says how to remove the notebook.
func sampleNotes() []sampleNote {
	return []sampleNote{
		{
			body: sampleBody(`# Welcome

Joplin Lite is a quiet place for your notes. They save on this device as you type, and they stay here until you connect a sync target.

This notebook is called “Getting started”. It is safe to delete at any time; none of your own notes are in it.

**Delete this notebook:** choose File ▸ Remove Sample Notebook. It asks once, then removes this notebook and its six notes.

When you are ready, click the note list and start writing.`),
		},
		{
			body: sampleBody(`# Write and save

Type, then stop. The note saves about half a second after you stop typing, and the footer says “Saving…” and then “Saved” with the time.

- Save now: Ctrl+S on Windows and Linux, ⌘S on macOS.
- Switch between writing and reading: Ctrl+E / ⌘E, or the Edit / Preview button in the note header.
- New note: Ctrl+N / ⌘N.

Nothing is lost by closing the app: a pending save is written before the window closes.`),
		},
		{
			body: sampleBody(`# Find things

- Search all notes: Ctrl+K / ⌘K. Put "quotes" around a phrase, start a word with - to exclude it, and write title: to match titles only.
- Find inside the open note: Ctrl+F / ⌘F.
- Save a search: type it, then click the bookmark in the search field.
- Run a command: Ctrl+P / ⌘P.

A search stays inside the open notebook or tag until you click the scope chip in the list header and choose all notes.`),
		},
		{
			body: sampleBody(`# Organise

- Notebooks hold notes, and a notebook can sit inside another one. New notebook: Ctrl+Shift+N / ⇧⌘N.
- Tags cross notebooks. New tag: Ctrl+Shift+T / ⇧⌘T, then add it from the note header.
- Pick several notes: hold Ctrl / ⌘ or Shift while you click.
- Note history: open a note, choose ⋯ ▸ Note history, then read or restore an earlier version.`),
		},
		{
			body: sampleBody(`# Attachments

- Drag a file onto the open note to attach it.
- Paste a screenshot with Ctrl+V / ⌘V. It is saved with the note.

An attachment is a normal Joplin resource, so it travels with the note when you sync. A note shows its attachments as rows above the text.`),
		},
		{
			body: sampleBody(`# Sync and safety

- The footer says “Local only” until you set a target. Settings: Ctrl+, / ⌘,.
- Sync now: Ctrl+R / ⌘R. The footer shows the phase and the last result.
- When two devices change the same note, the later copy lands in the Conflicts notebook. Open it and choose Keep this version.
- Full backup: File ▸ Export All Notes (JEX)….
- Note history stays on this device. It is never uploaded.

Your notes are plain Markdown, so nothing is locked in.`),
		},
	}
}

// The tour is the fallback form the brief allows when a highlight overlay is
// too much for this layout: one small dialog, four steps, a help mark.
// MyGO exposes no measured pane rectangles here, so a dimmed highlight would
// mean rebuilding the three-pane layout around the tour. The steps are short
// lines, and Escape closes the dialog at any step.
var tourSteps = []struct{ title, body string }{
	{
		"Notebooks sidebar",
		"Your notebooks and tags live in the sidebar. Open one to filter the note list; drag a note onto a notebook to move it. " + shortcutKey("\\") + " hides the sidebar.",
	},
	{
		"Note list",
		"The note list shows the notes in the current view, newest first. Click one to open it, or hold " + shortcutModifier() + " or Shift and click to pick several.",
	},
	{
		"Editor",
		"Write here, then press " + shortcutKey("E") + " or the header button to read the preview.",
	},
	{
		"Footer and search",
		"The footer shows sync state and the last result; click it for details. Search: " + shortcutKey("K") + ".",
	},
}

// openTour starts the tour at its first step. Opening it counts as seen, so
// the automatic offer does not come back; it never clears that record.
func (a *nativeApp) openTour() {
	a.tourStep = 0
	a.tourOpen = true
	if a.db == nil {
		return
	}
	if err := a.db.SetSetting(settingTourState, tourSeen); err != nil && a.saveErr == "" {
		a.saveErr = err.Error()
	}
}

// tourDialog shows one step of the quick tour with Back, Next and Skip.
func (a *nativeApp) tourDialog(c *ui.Context, t *ui.Theme) {
	a.modal(c, "tour", &a.tourOpen, func() {
		step := tourSteps[min(max(a.tourStep, 0), len(tourSteps)-1)]
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			iconOnCap(c, iconHelp, 14, sizeBody, routeBlue)
			ui.Text(c, "Quick tour").FontSize(sizeBody).Bold().Role(ui.RoleHeading).Level(2)
		})
		ui.Text(c, fmt.Sprintf("%d of %d", a.tourStep+1, len(tourSteps))).
			Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(inkSoft)
		ui.Text(c, step.title).FontSize(sizeUI).Bold().TextColor(inkNavy)
		ui.Text(c, step.body).MaxWidth(420).FontSize(sizeUI).TextColor(inkSoft)
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Justify(ui.End).Children(func() {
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
