package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/service"
)

func TestHistoryRestoreRejectsConcurrentRename(t *testing.T) {
	a, db := openNativeTestApp(t)
	openTestNote(t, a, service.New(db), "First", "original")
	saveEditor(t, a, "Second", "saved")
	a.openHistory()
	version := historyWithBody(t, a, "original")
	remote := *a.note
	remote.Title = "renamed"
	if err := a.svc.UpdateNote(&remote); err != nil {
		t.Fatal(err)
	}
	a.restoreHistory(version)
	if !strings.Contains(a.historyErr, "changed since") {
		t.Fatalf("missing rename warning: %q", a.historyErr)
	}
	// Simulate the rename landing after the dialog's preflight check.
	a.historyErr = ""
	a.applyRestore(version)
	got, err := db.GetNote(remote.ID)
	if err != nil || got.Title != remote.Title || !strings.Contains(a.historyErr, "changed since") {
		t.Fatalf("stale restore: %+v, %v, %q", got, err, a.historyErr)
	}
	a.rebaseHistory()
	// Change the row between the transaction's read and final update.
	if _, err := db.Exec(`CREATE TRIGGER change_title AFTER INSERT ON jl_note_history
		BEGIN UPDATE notes SET title='late rename' WHERE id=NEW.note_id; END`); err != nil {
		t.Fatal(err)
	}
	a.restoreHistory(version)
	items, err := db.ListNoteHistory(remote.ID)
	if err != nil || len(items) != len(a.historyItems) || !strings.Contains(a.historyErr, "changed since") {
		t.Fatalf("restore failed to roll back: %v, %q, %d snapshots", err, a.historyErr, len(items))
	}
	if _, err := db.Exec("DROP TRIGGER change_title"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER change_author AFTER INSERT ON jl_note_history
		BEGIN UPDATE notes SET author='new author' WHERE id=NEW.note_id; END`); err != nil {
		t.Fatal(err)
	}
	a.restoreHistory(version)
	got, err = db.GetNote(remote.ID)
	if err != nil || got.Title != "First" || got.Author != "new author" || a.note.Author != got.Author {
		t.Fatalf("restore after rebase: %+v, %v", got, err)
	}
}

func TestDraftRestoreWaitsForConfirmation(t *testing.T) {
	a, db := openNativeTestApp(t)
	openTestNote(t, a, service.New(db), "First", "original")
	saveEditor(t, a, "Second", "saved")
	if _, err := db.Exec(`CREATE TRIGGER fail_pending BEFORE UPDATE ON notes WHEN NEW.body='pending'
		BEGIN SELECT RAISE(ABORT,'cannot save draft'); END`); err != nil {
		t.Fatal(err)
	}
	a.body = "pending"
	a.markDirty()
	a.openHistory()
	version := historyWithBody(t, a, "original")
	a.restoreHistory(version)
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Frame()
	if !a.confirmRestoreDraft || a.draftRestore != version || a.historyOpen {
		t.Fatal("pending confirmation lost its version")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.confirmRestoreDraft || a.draftRestore != nil || a.draftRestoreWhat != "" || !a.historyOpen {
		t.Fatal("cancel did not return to history")
	}
	a.historyOpen = false
	if a.modalOpen() {
		t.Fatal("menu still blocked after dismissal")
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_draft BEFORE INSERT ON jl_note_history WHEN NEW.reason='draft'
		BEGIN SELECT RAISE(ABORT,'cannot snapshot draft'); END`); err != nil {
		t.Fatal(err)
	}
	a.restoreHistory(version)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Restore anyway"); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetNote(a.note.ID)
	if err != nil || got.Body != "saved" || !a.dirty || a.body != "pending" || !a.historyOpen || !strings.Contains(a.historyErr, "cannot snapshot draft") {
		t.Fatalf("draft failure: %+v, %v, editor=%q, history=%q", got, err, a.body, a.historyErr)
	}
}
