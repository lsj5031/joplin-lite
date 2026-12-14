package main

import (
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// openInEditor puts a stored note in the editor the way opening it does.
func openInEditor(app *nativeApp, n *models.Note) {
	app.note = n
	app.title, app.body = n.Title, n.Body
	app.dirty = false
	app.editing = true
}

// newFolder makes a notebook for a restore test.
func newFolder(t *testing.T, svc *service.Service, title string) *models.Folder {
	t.Helper()
	f := &models.Folder{Title: title}
	if err := svc.CreateNotebook(f); err != nil {
		t.Fatalf("CreateNotebook(%q): %v", title, err)
	}
	return f
}

// saveThroughTheEditor types a new body and saves it the way the app does.
func saveThroughTheEditor(t *testing.T, app *nativeApp, body string) {
	t.Helper()
	app.body = body
	app.dirty = true
	app.flush()
	if app.saveErr != "" {
		t.Fatalf("flush: %s", app.saveErr)
	}
	if app.note == nil || app.note.Body != body {
		t.Fatalf("save stored %+v, want body %q", app.note, body)
	}
}

// historyWithBody finds the snapshot that holds a body, newest first.
func historyWithBody(t *testing.T, app *nativeApp, body string) *models.NoteHistory {
	t.Helper()
	for _, item := range app.historyItems {
		full, err := app.db.GetNoteHistory(item.ID)
		if err != nil {
			t.Fatalf("GetNoteHistory: %v", err)
		}
		if full != nil && full.Body == body {
			return full
		}
	}
	t.Fatalf("no version holds %q", body)
	return nil
}

// TestRestoreRefusesWhenTheNoteChanged covers the race: a save or a sync lands
// while the history dialog is open, so the version being restored is older
// than the text now on screen. Nothing may be written.
func TestRestoreRefusesWhenTheNoteChanged(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notebook")
	note := addTestNote(t, svc, folder.ID, "Plan", "first text")
	openInEditor(app, note)

	saveThroughTheEditor(t, app, "second text")
	app.openHistory()
	version := historyWithBody(t, app, "first text")

	// Something else changes the note while the dialog is up.
	other := *app.note
	other.Body = "third text"
	if err := svc.UpdateNote(&other); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	app.note = &other
	app.body = other.Body

	app.restoreHistory(version)
	got, err := db.GetNote(note.ID)
	if err != nil || got == nil {
		t.Fatalf("GetNote: %v (%+v)", err, got)
	}
	if got.Body != "third text" {
		t.Fatalf("body = %q, the restore wrote over newer text", got.Body)
	}
	if app.historyErr == "" || !strings.Contains(app.historyErr, "changed since") {
		t.Fatalf("historyErr = %q, want a line about the change", app.historyErr)
	}
}

// TestRestorePutsTheNoteBackInItsNotebook covers a move: the version holds the
// notebook too, and a restore writes both back.
func TestRestorePutsTheNoteBackInItsNotebook(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	from := newFolder(t, svc, "From")
	to := newFolder(t, svc, "To")
	note := addTestNote(t, svc, from.ID, "Plan", "old body")
	openInEditor(app, note)

	// Move it the way the app does: keep the version it leaves behind.
	app.snapshotNote(note.ID, from.ID, note.Title, note.Body, "move")
	moved := *note
	moved.ParentID = to.ID
	if err := svc.UpdateNote(&moved); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	openInEditor(app, &moved)
	app.openHistory()
	version := historyWithBody(t, app, "old body")
	if version.ParentID != from.ID {
		t.Fatalf("the version records notebook %q, want %q", version.ParentID, from.ID)
	}

	app.restoreHistory(version)
	got, err := db.GetNote(note.ID)
	if err != nil || got == nil {
		t.Fatalf("GetNote: %v (%+v)", err, got)
	}
	if got.ParentID != from.ID {
		t.Fatalf("notebook = %q, want %q: the move was not restored", got.ParentID, from.ID)
	}
	if got.Body != "old body" {
		t.Fatalf("body = %q, want %q", got.Body, "old body")
	}
}

// TestRestoreKeepsTheReplacedTextInHistory covers the safety net: the text the
// restore replaces is in history afterwards, not only in memory.
func TestRestoreKeepsTheReplacedTextInHistory(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notebook")
	note := addTestNote(t, svc, folder.ID, "Plan", "first text")
	openInEditor(app, note)

	saveThroughTheEditor(t, app, "second text")
	app.openHistory()
	version := historyWithBody(t, app, "first text")

	app.restoreHistory(version)
	got, err := db.GetNote(note.ID)
	if err != nil || got == nil {
		t.Fatalf("GetNote: %v (%+v)", err, got)
	}
	if got.Body != "first text" {
		t.Fatalf("body = %q, want the restored text", got.Body)
	}
	items, err := db.ListNoteHistory(note.ID)
	if err != nil || len(items) == 0 {
		t.Fatalf("ListNoteHistory: %v (%d rows)", err, len(items))
	}
	full, err := db.GetNoteHistory(items[0].ID)
	if err != nil || full == nil {
		t.Fatalf("GetNoteHistory: %v", err)
	}
	if full.Body != "second text" {
		t.Fatalf("newest history row = %q, want the text the restore replaced", full.Body)
	}
}

// TestRestoreAsksBeforeReplacingADraft covers a save that failed: the editor
// holds text that was never stored, so a restore asks first and keeps it.
func TestRestoreAsksBeforeReplacingADraft(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := newFolder(t, svc, "Notebook")
	note := addTestNote(t, svc, folder.ID, "Plan", "first text")
	openInEditor(app, note)

	saveThroughTheEditor(t, app, "second text")
	app.openHistory()
	version := historyWithBody(t, app, "first text")

	// A save that fails leaves the new text in the editor only.
	app.body = "unsaved draft text"
	app.dirty = true
	app.restoreHistory(version)
	if !app.confirmRestoreDraft {
		t.Fatal("the restore went ahead without asking about the draft")
	}
	if app.body != "unsaved draft text" {
		t.Fatalf("the draft was replaced: %q", app.body)
	}
	if !strings.Contains(app.draftName(), "unsaved draft text") {
		t.Fatalf("the confirmation does not name the draft: %q", app.draftName())
	}

	// The person confirms.
	app.applyRestore(app.draftRestore)
	got, err := db.GetNote(note.ID)
	if err != nil || got == nil {
		t.Fatalf("GetNote: %v (%+v)", err, got)
	}
	if got.Body != "first text" {
		t.Fatalf("body = %q, want the restored text", got.Body)
	}
	items, err := db.ListNoteHistory(note.ID)
	if err != nil {
		t.Fatalf("ListNoteHistory: %v", err)
	}
	found := false
	for _, item := range items {
		full, err := db.GetNoteHistory(item.ID)
		if err != nil {
			t.Fatalf("GetNoteHistory: %v", err)
		}
		if full != nil && full.Body == "unsaved draft text" {
			found = true
		}
	}
	if !found {
		t.Fatal("the draft is not in history: it was lost")
	}
}
