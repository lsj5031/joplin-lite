package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// openTestNote loads one note into the editor, so the save path has something
// to write.
func openTestNote(t *testing.T, app *nativeApp, svc *service.Service, title, body string) *models.Note {
	t.Helper()
	note := addTestNote(t, svc, "", title, body)
	app.reloadNotes()
	app.selectedNote = noteIndex(app.notes, note.ID)
	app.loadNote()
	if app.note == nil || app.note.ID != note.ID {
		t.Fatalf("loaded note = %+v, want %s", app.note, note.ID)
	}
	app.toggleEdit()
	return note
}

// saveEditor types a title and body and lets the debounced save run.
func saveEditor(t *testing.T, app *nativeApp, title, body string) {
	t.Helper()
	app.title, app.body = title, body
	app.markDirty()
	app.saveDue = time.Now().Add(-time.Millisecond)
	app.tick()
	if app.dirty {
		t.Fatal("save left the app dirty")
	}
}

// TestNoteHistorySnapshotsTheTextASaveReplaces covers snapshot-on-change: the
// version a save replaces is kept once, and a save of unchanged text keeps
// nothing.
func TestNoteHistorySnapshotsTheTextASaveReplaces(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := openTestNote(t, app, svc, "First", "alpha body")

	saveEditor(t, app, "Renamed", "alpha with more words")
	items, err := db.ListNoteHistory(note.ID)
	if err != nil {
		t.Fatalf("ListNoteHistory: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("snapshots = %d, want 1", len(items))
	}
	if items[0].Title != "First" || items[0].Preview != "alpha body" {
		t.Fatalf("snapshot = %+v, want the text before the save", items[0])
	}

	// Saving the same text again replaces nothing, so it keeps nothing.
	saveEditor(t, app, "Renamed", "alpha with more words")
	if items, err = db.ListNoteHistory(note.ID); err != nil || len(items) != 1 {
		t.Fatalf("snapshots after unchanged save = %d (err=%v), want 1", len(items), err)
	}
}

// TestNoteHistoryRestoreWritesTheOldText covers Restore: the chosen version is
// written to the note and saved, and the view follows it.
func TestNoteHistoryRestoreWritesTheOldText(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := openTestNote(t, app, svc, "First", "alpha body")
	saveEditor(t, app, "Second", "second body")
	saveEditor(t, app, "Third", "third body")

	items, err := db.ListNoteHistory(note.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("snapshots = %d (err=%v), want 2", len(items), err)
	}
	pick, err := db.GetNoteHistory(items[0].ID) // the text before the last save
	if err != nil || pick == nil || pick.Title != "Second" {
		t.Fatalf("pick = %+v (err=%v)", pick, err)
	}
	app.historyOpen = true
	app.restoreHistory(pick)

	got, err := svc.GetNote(note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Second" || got.Body != "second body" {
		t.Fatalf("restored note = %q %q", got.Title, got.Body)
	}
	if app.title != "Second" || app.body != "second body" || app.dirty || app.historyOpen {
		t.Fatalf("view after restore = %q %q dirty=%v open=%v", app.title, app.body, app.dirty, app.historyOpen)
	}
	if row := app.notes[noteIndex(app.notes, note.ID)]; row.Title != "Second" || row.Excerpt != "second body" {
		t.Fatalf("row after restore = %#v", row)
	}
}

// TestNoteHistoryRestoreIsUndoable covers the snapshot Restore takes first:
// the text it replaced is the newest version, and restoring that brings it
// back.
func TestNoteHistoryRestoreIsUndoable(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := openTestNote(t, app, svc, "First", "alpha body")
	saveEditor(t, app, "Second", "second body")
	saveEditor(t, app, "Third", "third body")

	items, err := db.ListNoteHistory(note.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("snapshots = %d (err=%v), want 2", len(items), err)
	}
	pick, err := db.GetNoteHistory(items[0].ID)
	if err != nil || pick == nil {
		t.Fatalf("GetNoteHistory: %v", err)
	}
	app.restoreHistory(pick)

	items, err = db.ListNoteHistory(note.ID)
	if err != nil || len(items) != 3 {
		t.Fatalf("snapshots after restore = %d (err=%v), want 3", len(items), err)
	}
	undo, err := db.GetNoteHistory(items[0].ID)
	if err != nil || undo == nil || undo.Title != "Third" || undo.Body != "third body" {
		t.Fatalf("undo snapshot = %+v (err=%v), want the text restore replaced", undo, err)
	}
	if undo.Reason != "restore" {
		t.Fatalf("undo reason = %q, want restore", undo.Reason)
	}

	app.restoreHistory(undo)
	got, err := svc.GetNote(note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Third" || got.Body != "third body" {
		t.Fatalf("note after undo = %q %q", got.Title, got.Body)
	}
}

// TestNoteHistoryKeepsTheTextOfADeletedNote covers the delete hook.
func TestNoteHistoryKeepsTheTextOfADeletedNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := openTestNote(t, app, svc, "Doomed", "keep me")

	if err := app.deleteNoteByID(note.ID); err != nil {
		t.Fatalf("deleteNoteByID: %v", err)
	}
	items, err := db.ListNoteHistory(note.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("snapshots = %d (err=%v), want 1", len(items), err)
	}
	if items[0].Title != "Doomed" || items[0].Preview != "keep me" {
		t.Fatalf("snapshot = %+v", items[0])
	}
}

// TestNoteHistoryMenuOpensAndRestores drives the real view: the note's ⋯ menu
// opens Note history, the dialog lists the version before the last save, and
// the Restore button writes it back.
func TestNoteHistoryMenuOpensAndRestores(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	note := addTestNote(t, svc, folder.ID, "Seed", "alpha body")
	app = newNativeApp(db)
	if app.note == nil || app.note.ID != note.ID {
		t.Fatalf("seed note not opened: %#v", app.note)
	}

	saveEditor(t, app, "Renamed", "alpha with more words")
	items, err := db.ListNoteHistory(note.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("snapshots = %d (err=%v), want 1", len(items), err)
	}

	tt := ui.NewTester(app.view, 1400, 900)
	click(t, tt, "Note actions")
	click(t, tt, "Note history…")
	if !app.historyOpen {
		t.Fatal("the note menu did not open note history")
	}
	if !tt.HasText("Note history") || !tt.HasText("Seed") {
		t.Fatalf("history dialog does not show the version; texts = %v", tt.Texts())
	}

	app.pickHistory(items[0])
	tt.Frame()
	if !tt.HasText("alpha body") {
		t.Fatalf("history dialog does not show the old body; texts = %v", tt.Texts())
	}
	click(t, tt, "Restore this version")
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "Restored version from") {
		t.Fatalf("restore gave no confirmation toast: %v", tt.Texts())
	}

	got, err := svc.GetNote(note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Seed" || got.Body != "alpha body" {
		t.Fatalf("restored note = %q %q", got.Title, got.Body)
	}
	if app.historyOpen || app.title != "Seed" || app.body != "alpha body" {
		t.Fatalf("view after restore = %q %q open=%v", app.title, app.body, app.historyOpen)
	}
}

// TestHistoryStampNamesRecentDays covers the readable time: today and
// yesterday by name, then the date.
func TestHistoryStampNamesRecentDays(t *testing.T) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 14, 32, 0, 0, now.Location())
	if got := historyStamp(today.UnixMilli()); got != "Today 14:32" {
		t.Fatalf("today = %q, want %q", got, "Today 14:32")
	}
	yesterday := today.AddDate(0, 0, -1)
	if got := historyStamp(yesterday.UnixMilli()); got != "Yesterday 14:32" {
		t.Fatalf("yesterday = %q, want %q", got, "Yesterday 14:32")
	}
	older := today.AddDate(0, 0, -3)
	if got, want := historyStamp(older.UnixMilli()), noteDate(older.UnixMilli())+" 14:32"; got != want {
		t.Fatalf("older = %q, want %q", got, want)
	}
}

// historyPreview renders Markdown down to the words in the list row, including
// headings that start a later line of the snapshot.
func TestHistoryPreviewStripsMarkdown(t *testing.T) {
	h := &models.NoteHistory{Preview: "An earlier version of the note.\n\n## Before the beta\n\nSee [the notes](docs/x.md) and **bold** text."}
	got := historyPreview(h)
	if strings.Contains(got, "##") || strings.Contains(got, "](") || strings.Contains(got, "**") {
		t.Fatalf("history preview leaks Markdown: %q", got)
	}
	if !strings.Contains(got, "An earlier version") || !strings.Contains(got, "Before the beta") {
		t.Fatalf("history preview = %q", got)
	}
}

// historyBody keeps the selected version's paragraphs but not its Markdown
// markers, so a taller dialog does not show raw ** or ## syntax.
func TestHistoryBodyStripsMarkdown(t *testing.T) {
	h := &models.NoteHistory{Body: "# Welcome\n\nThis is **bold** and [a link](docs/x.md).\n\n## Next\n\n- one\n- two\n"}
	got := historyBody(h)
	for _, leak := range []string{"**", "](", "##", "# "} {
		if strings.Contains(got, leak) {
			t.Fatalf("history body leaks %q: %q", leak, got)
		}
	}
	if !strings.Contains(got, "Welcome") || !strings.Contains(got, "bold") || !strings.Contains(got, "a link") || !strings.Contains(got, "Next") {
		t.Fatalf("history body = %q", got)
	}
	if !strings.Contains(got, "\n") {
		t.Fatalf("history body lost its paragraphs: %q", got)
	}
}
