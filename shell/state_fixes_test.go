package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// draftText types into the open note without letting the debounce run, the way
// the 500 ms window looks before the timer fires.
func draftText(app *nativeApp, title, body string) {
	app.title, app.body = title, body
	app.markDirty()
}

// versionWithTitle finds a snapshot by its title, newest first.
func versionWithTitle(t *testing.T, app *nativeApp, noteID, title string) *models.NoteHistory {
	t.Helper()
	items, err := app.db.ListNoteHistory(noteID)
	if err != nil {
		t.Fatalf("ListNoteHistory: %v", err)
	}
	for _, item := range items {
		full, err := app.db.GetNoteHistory(item.ID)
		if err != nil || full == nil {
			continue
		}
		if full.Title == title {
			return full
		}
	}
	return nil
}

// newestVersion reads the most recent snapshot of a note in full.
func newestVersion(t *testing.T, app *nativeApp, noteID string) *models.NoteHistory {
	t.Helper()
	items, err := app.db.ListNoteHistory(noteID)
	if err != nil {
		t.Fatalf("ListNoteHistory: %v", err)
	}
	if len(items) == 0 {
		t.Fatalf("no history for %s", noteID)
	}
	full, err := app.db.GetNoteHistory(items[0].ID)
	if err != nil || full == nil {
		t.Fatalf("GetNoteHistory: %v", err)
	}
	return full
}

// TestDeleteKeepsTheDraftItWasShowing is the save-window case: type, delete
// before the debounce, and the version history keeps must hold what was on
// screen, not the save before it.
func TestDeleteKeepsTheDraftItWasShowing(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	note := addTestNote(t, svc, folder.ID, "Plan", "the saved body")
	openInEditor(app, note)

	draftText(app, "Plan for Friday", "the saved body, plus a line I just typed")
	app.deleteNote()

	if stored, err := db.GetNote(note.ID); err != nil || stored != nil {
		t.Fatalf("the note was not deleted: %v %v", stored, err)
	}
	version := newestVersion(t, app, note.ID)
	if version.Body != "the saved body, plus a line I just typed" {
		t.Fatalf("history holds %q, the typed line is gone", version.Body)
	}
	if version.Title != "Plan for Friday" {
		t.Fatalf("history holds title %q, want the one on screen", version.Title)
	}
}

// TestDeleteKeepsTheDraftWhenTheSaveFails is the same window after a failed
// save: the store refuses the write, so only the draft in memory can be kept.
func TestDeleteKeepsTheDraftWhenTheSaveFails(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	note := addTestNote(t, svc, folder.ID, "Plan", "the saved body")
	openInEditor(app, note)

	draftText(app, "Plan", "a line the vault never took")
	if _, err := db.Exec(`CREATE TRIGGER reject_draft BEFORE UPDATE ON notes
		WHEN OLD.id = '` + note.ID + `' BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	app.deleteNote()
	if _, err := db.Exec("DROP TRIGGER reject_draft"); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}

	if stored, _ := db.GetNote(note.ID); stored != nil {
		t.Fatal("the note was not deleted")
	}
	version := newestVersion(t, app, note.ID)
	if version.Body != "a line the vault never took" {
		t.Fatalf("history holds %q, the unsaved line is gone", version.Body)
	}
}

// TestRestoreAsksWhenOnlyTheTitleChanged covers the guard that read the body
// alone: a renamed note was replaced without a question.
func TestRestoreAsksWhenOnlyTheTitleChanged(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	note := addTestNote(t, svc, folder.ID, "Plan", "old body")
	openInEditor(app, note)

	saveThroughTheEditor(t, app, "current body")
	app.openHistory()
	version := historyWithBody(t, app, "old body")

	// Only the title differs from the stored note.
	draftText(app, "Plan, renamed", "current body")
	app.restoreHistory(version)
	if !app.confirmRestoreDraft {
		t.Fatal("a changed title was replaced without asking")
	}
	if app.draftRestoreWhat != "the title" {
		t.Fatalf("the question says %q, want the title", app.draftRestoreWhat)
	}
	if !strings.Contains(restoreDraftMessage("“Plan”", app.draftRestoreWhat), "the title") {
		t.Fatal("the question does not name the title")
	}
	if app.historyOpen {
		t.Fatal("the question opened behind the version list, where it cannot be read")
	}

	// Confirming keeps the draft in history before it writes the version.
	app.applyRestore(app.draftRestore)
	if restore := versionWithTitle(t, app, note.ID, "Plan, renamed"); restore == nil || restore.Body != "current body" {
		t.Fatalf("the kept draft is %+v, want the renamed title and the body on screen", restore)
	}
}

// TestRenameCommitsBeforeADialogOpens covers the field left armed behind a
// modal: the name must be written, not dropped or left following the row.
func TestRenameCommitsBeforeADialogOpens(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	notebook := newFolder(t, svc, "Studio")
	app.reloadNotebooks()

	app.startInlineRename("notebook", notebook.ID, "Studio")
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	app.inlineRenameTitle = "Studio notes"
	app.openSettings()
	tt.Frame()

	if app.inlineRenameKind != "" || app.inlineRenameID != "" {
		t.Fatalf("the rename survived the dialog: %q %q", app.inlineRenameKind, app.inlineRenameID)
	}
	stored, err := svc.GetNotebook(notebook.ID)
	if err != nil || stored == nil {
		t.Fatalf("GetNotebook: %v", err)
	}
	if stored.Title != "Studio notes" {
		t.Fatalf("notebook is %q, the typed name was dropped", stored.Title)
	}
}

// TestRenameCommitsWhenTheFieldLosesFocus covers a click elsewhere: it keeps
// the name instead of abandoning it.
func TestRenameCommitsWhenTheFieldLosesFocus(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	notebook := newFolder(t, svc, "Studio")
	addTestNote(t, svc, notebook.ID, "Seed", "text")
	app.railOpen = true
	app.reloadNotebooks()
	app.selectedNotebook = notebook.ID
	app.reloadNotes()

	app.startInlineRename("notebook", notebook.ID, "Studio")
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	app.inlineRenameTitle = "Studio notes"
	if err := tt.Click("All notes"); err != nil {
		t.Fatalf("click outside: %v", err)
	}
	tt.Frame()

	if app.inlineRenameKind != "" {
		t.Fatalf("the field stayed armed after the click: %q", app.inlineRenameID)
	}
	stored, err := svc.GetNotebook(notebook.ID)
	if err != nil || stored == nil {
		t.Fatalf("GetNotebook: %v", err)
	}
	if stored.Title != "Studio notes" {
		t.Fatalf("notebook is %q, the click dropped the name", stored.Title)
	}
}

// TestRenameNeverFollowsANewRow starts a second rename while the first is
// armed: the first name is written, and the field points at the new row only.
func TestRenameNeverFollowsANewRow(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	alpha := newFolder(t, svc, "Alpha")
	beta := newFolder(t, svc, "Beta")
	app.reloadNotebooks()

	app.startInlineRename("notebook", alpha.ID, "Alpha")
	app.inlineRenameTitle = "Alpha notes"
	app.startInlineRename("notebook", beta.ID, "Beta")

	stored, err := svc.GetNotebook(alpha.ID)
	if err != nil || stored == nil {
		t.Fatalf("GetNotebook: %v", err)
	}
	if stored.Title != "Alpha notes" {
		t.Fatalf("the first name was lost: %q", stored.Title)
	}
	if app.inlineRenameID != beta.ID || app.inlineRenameTitle != "Beta" {
		t.Fatalf("the field follows %q with %q", app.inlineRenameID, app.inlineRenameTitle)
	}
}

// TestBulkDeleteDeletesTheRowsItNamed covers the answer arriving after a
// reload: the ids captured when the dialog opened are the ids deleted.
func TestBulkDeleteDeletesTheRowsItNamed(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	keep := addTestNote(t, svc, folder.ID, "Keep", "")
	one := addTestNote(t, svc, folder.ID, "One", "")
	three := addTestNote(t, svc, folder.ID, "Three", "")
	app.reloadNotebooks()
	app.selectedNotebook = folder.ID
	app.reloadNotes()
	app.selection.Add(one.ID)
	app.selection.Add(three.ID)

	app.openBulkDelete()
	if app.bulkDeleteCount != 2 || len(app.bulkDeleteIDs) != 2 {
		t.Fatalf("dialog captured %d ids, count %d", len(app.bulkDeleteIDs), app.bulkDeleteCount)
	}
	// The list reloads before the answer; the captured ids must still win.
	app.reloadNotes()
	app.deleteCapturedSelection()

	for _, gone := range []*models.Note{one, three} {
		if stored, _ := db.GetNote(gone.ID); stored != nil {
			t.Fatalf("%q was not deleted", gone.Title)
		}
	}
	if stored, _ := db.GetNote(keep.ID); stored == nil {
		t.Fatal("a note the dialog did not name was deleted")
	}
}

// TestBulkDeleteRefusesWhenTheSelectionChanged covers a selection that moved
// under the dialog: it says so and deletes nothing.
func TestBulkDeleteRefusesWhenTheSelectionChanged(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	one := addTestNote(t, svc, folder.ID, "One", "")
	two := addTestNote(t, svc, folder.ID, "Two", "")
	three := addTestNote(t, svc, folder.ID, "Three", "")
	app.reloadNotebooks()
	app.selectedNotebook = folder.ID
	app.reloadNotes()
	app.selection.Add(one.ID)
	app.selection.Add(three.ID)

	app.openBulkDelete()
	app.selection.Clear()
	app.selection.Add(two.ID)
	app.selection.Add(three.ID)
	app.deleteCapturedSelection()

	for _, kept := range []*models.Note{one, two, three} {
		if stored, _ := db.GetNote(kept.ID); stored == nil {
			t.Fatalf("%q was deleted by a dialog that named another set", kept.Title)
		}
	}
	if len(app.pendingToasts) == 0 || !strings.Contains(app.pendingToasts[0].Title, "selection changed") {
		t.Fatalf("no word about the changed selection: %+v", app.pendingToasts)
	}
}

// --- Group B ---------------------------------------------------------------

// TestFailedSaveWritesOncePerPeriod covers a vault that refuses: the retry
// waits, instead of writing on every frame.
func TestFailedSaveWritesOncePerPeriod(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	note := addTestNote(t, svc, folder.ID, "Plan", "body")
	openInEditor(app, note)
	if _, err := db.Exec(`CREATE TRIGGER refuse_save BEFORE UPDATE ON notes
		BEGIN SELECT RAISE(ABORT, 'vault busy'); END`); err != nil {
		t.Fatalf("trigger: %v", err)
	}

	draftText(app, "Plan", "typed while the vault refuses")
	app.saveDue = time.Now().Add(-time.Millisecond)
	for i := 0; i < 10; i++ {
		app.tick()
	}
	// One attempt, not ten: the trigger refuses every write, so only the
	// counter can tell how often the app tried.
	if app.saveTries != 1 {
		t.Fatalf("%d vault attempts for one change, want one", app.saveTries)
	}
	if app.saveErr == "" {
		t.Fatal("the failure is not reported")
	}
	if got := app.statusText(); !strings.HasPrefix(got, "Could not save: ") {
		t.Fatalf("status line %q, want one line about the save", got)
	}
	if !app.saveDue.After(time.Now()) {
		t.Fatal("the retry is due at once, so it writes again this frame")
	}
}

// TestSearchClickDuringTheDebounceKeepsTheRow covers a click made while the
// query is still settling: the row the person chose stays open.
func TestSearchClickDuringTheDebounceKeepsTheRow(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	one := addTestNote(t, svc, folder.ID, "One", "first")
	addTestNote(t, svc, folder.ID, "Two", "second")
	app.reloadNotebooks()
	app.selectedNotebook = folder.ID
	app.reloadNotes()
	app.railOpen = false

	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	// The person types, and the rows still describe the old query.
	app.query = "Two"
	app.searchDue = time.Now().Add(time.Hour)
	tt.Frame()
	if err := tt.Click("One"); err != nil {
		t.Fatalf("click One: %v", err)
	}
	tt.Frame()
	if app.note == nil || app.note.ID != one.ID {
		t.Fatalf("the click did not open One: %+v", app.note)
	}
	if app.keepAfterReload != one.ID {
		t.Fatalf("the click left %q to be replaced", app.keepAfterReload)
	}

	// The search lands: One is not in its results, and must stay open.
	app.reloadNotes()
	if app.note == nil || app.note.ID != one.ID {
		t.Fatalf("the reload replaced the chosen note with %+v", app.note)
	}
}

// TestMenusCloseWhenASurfaceOpens covers the two panels at once: a dialog or
// the palette closes every popover, so Escape reaches the dialog.
func TestMenusCloseWhenASurfaceOpens(t *testing.T) {
	app, _ := openNativeTestApp(t)
	tt := ui.NewTester(app.view, 1280, 800)

	app.noteMenuOpen = true
	app.openSettings()
	tt.Frame()
	if app.noteMenuOpen {
		t.Fatal("the note menu stayed open under the settings dialog")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("Escape did not close the dialog")
	}

	app.moveOpen = true
	app.openPalette()
	tt.Frame()
	if app.moveOpen {
		t.Fatal("the move menu stayed open under the palette")
	}
}

// TestSavedSearchMenuDoesNotReturn covers a menu whose anchor is gone: without
// the badge there is no popover to come back to.
func TestSavedSearchMenuDoesNotReturn(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.query = ""
	app.savedSearches = nil
	app.savedMenuOpen = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if app.savedMenuOpen {
		t.Fatal("the saved-search menu stayed open with no badge to hang from")
	}
}

// TestMoveMenuClosesWhenTheNoteChanges covers a menu opened for one note: a
// jump to another note ends it, so it cannot act on the new one.
func TestMoveMenuClosesWhenTheNoteChanges(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	one := addTestNote(t, svc, folder.ID, "One", "")
	two := addTestNote(t, svc, folder.ID, "Two", "")
	app.reloadNotebooks()
	app.selectedNotebook = folder.ID
	app.reloadNotes()
	app.showNote(one.ID)

	app.moveOpen = true
	app.moveNoteID = one.ID
	app.showNote(two.ID)
	if app.moveOpen || app.moveNoteID != "" {
		t.Fatalf("the move menu follows the new note: open=%v id=%q", app.moveOpen, app.moveNoteID)
	}
}

// TestBackSkipsADeletedNote covers a visited note that is gone: Back drops it
// and moves on, rather than spending a step on nothing.
func TestBackSkipsADeletedNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notes")
	one := addTestNote(t, svc, folder.ID, "One", "")
	two := addTestNote(t, svc, folder.ID, "Two", "")
	app.reloadNotebooks()
	app.selectedNotebook = folder.ID
	app.reloadNotes()
	app.showNote(two.ID)
	app.history = []string{one.ID, two.ID}
	app.histPos = 1

	if err := svc.DeleteNote(two.ID); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	app.reloadNotes()
	app.goHistory(-1)
	if app.note == nil || app.note.ID != one.ID {
		t.Fatalf("Back did not reach the note before the deleted one: %+v", app.note)
	}

	// Forward must not step onto the deleted note either.
	app.history = []string{one.ID, two.ID}
	app.histPos = 0
	app.goHistory(+1)
	if app.histPos != 0 || app.note == nil || app.note.ID != one.ID {
		t.Fatalf("Forward stepped onto a deleted note: pos=%d note=%+v", app.histPos, app.note)
	}
	if n, _ := db.GetNote(one.ID); n == nil {
		t.Fatal("the open note was lost")
	}
}

// TestDraftQuestionCountsAsModal covers the gate: the restore question stops
// the menu bar, like every other dialog.
func TestDraftQuestionCountsAsModal(t *testing.T) {
	app, _ := openNativeTestApp(t)
	if app.modalOpen() {
		t.Fatal("an idle app reports a modal")
	}
	app.confirmRestoreDraft = true
	if !app.modalOpen() {
		t.Fatal("the restore question is missing from modalOpen")
	}
}

// TestToastUndoWaitsForADialog covers an undo pressed while a dialog is up: it
// must not change the vault behind it.
func TestToastUndoWaitsForADialog(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	from := newFolder(t, svc, "From")
	to := newFolder(t, svc, "To")
	note := addTestNote(t, svc, from.ID, "Plan", "")
	app.reloadNotebooks()
	app.selectedNotebook = from.ID
	app.reloadNotes()
	app.showNote(note.ID)

	app.moveNotes([]string{note.ID}, to.ID)
	if len(app.pendingToasts) != 1 || app.pendingToasts[0].OnAction == nil {
		t.Fatalf("no undo toast: %+v", app.pendingToasts)
	}
	undo := app.pendingToasts[0].OnAction
	app.settingsOpen = true
	undo()
	stored, err := svc.GetNote(note.ID)
	if err != nil || stored == nil {
		t.Fatalf("GetNote: %v", err)
	}
	if stored.ParentID != to.ID {
		t.Fatal("a toast undo ran behind a dialog and moved the note back")
	}
	app.settingsOpen = false
	undo()
	if stored, _ = svc.GetNote(note.ID); stored == nil || stored.ParentID != from.ID {
		t.Fatalf("the undo no longer works outside a dialog: %+v", stored)
	}
}

// TestSecondSettingsOpenKeepsTheDraft covers the one-stack rule: a second open
// reloads nothing, so typed fields survive.
func TestSecondSettingsOpenKeepsTheDraft(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings { return desktopSettings{LocalDir: "from-disk"} }
	app.openSettings()
	app.settings.LocalDir = "typed by hand"
	app.openSettings()
	if app.settings.LocalDir != "typed by hand" {
		t.Fatalf("the second open reloaded the draft: %q", app.settings.LocalDir)
	}
}

// TestTourWaitsForADialog covers the tour offer landing on a dialog: it waits.
func TestTourWaitsForADialog(t *testing.T) {
	app, db := openNativeTestApp(t)
	if err := db.SetSetting(settingTourState, tourPending); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	app.settingsOpen = true
	app.tourOfferCheck()
	if app.tourOpen {
		t.Fatal("the tour opened over a dialog")
	}
	app.settingsOpen = false
	app.tourOfferCheck()
	if !app.tourOpen {
		t.Fatal("the tour never offers once the dialog is gone")
	}
}

// TestSavedSearchDeleteFailureIsNotANoteSaveError covers the status strip: a
// failed saved-search delete is not reported as a note that did not save.
func TestSavedSearchDeleteFailureIsNotANoteSaveError(t *testing.T) {
	app, db := openNativeTestApp(t)
	app.savedSearches = []savedSearch{{Name: "Water", Query: "water"}}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	app.deleteSavedSearch("Water")
	if app.saveErr != "" {
		t.Fatalf("the note-save strip says %q", app.saveErr)
	}
	if len(app.pendingToasts) == 0 {
		t.Fatal("the failure was not reported at all")
	}
}
