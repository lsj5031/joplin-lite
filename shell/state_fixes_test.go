package main

import (
	"strings"
	"testing"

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
