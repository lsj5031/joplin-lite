package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestDeleteConfirmationStaysWithRequestedNote(t *testing.T) {
	a, db := openNativeTestApp(t)
	b := addTestNote(t, a.svc, "", "B", "keep me")
	n := openTestNote(t, a, a.svc, "A", "going away")
	a.toggleEdit()
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackspace)
	tt.Frame()
	if !a.confirmDelete || a.note.ID != n.ID {
		t.Fatal("expected a delete confirmation for A")
	}
	if err := db.DeleteLocalItem(n.ID, models.TypeNote); err != nil {
		t.Fatal(err)
	}
	a.refreshAfterSync()
	if a.note == nil || a.note.ID != b.ID {
		t.Fatal("refresh did not switch to B")
	}
	click(t, tt, "Delete")
	tt.Frame()
	if saved, err := db.GetNote(b.ID); err != nil || saved == nil {
		t.Fatalf("confirming deletion of A lost B: %v", err)
	}
}

func TestDeleteAbortsWhenDraftCannotBeKept(t *testing.T) {
	app, db := openNativeTestApp(t)
	note := openTestNote(t, app, app.svc, "Plan", "saved")
	draftText(app, "Plan", "pending")
	if _, err := db.Exec(`CREATE TRIGGER reject_save BEFORE UPDATE ON notes
		BEGIN SELECT RAISE(ABORT, 'save failed'); END;
		CREATE TRIGGER reject_history BEFORE INSERT ON jl_note_history WHEN NEW.body='pending'
		BEGIN SELECT RAISE(ABORT, 'snapshot failed'); END`); err != nil {
		t.Fatal(err)
	}
	app.deleteNote()
	stored, err := db.GetNote(note.ID)
	if err != nil || stored == nil || stored.Body != "saved" || !app.dirty || app.body != "pending" || app.note == nil || app.saveErr == "" {
		t.Fatalf("failed deletion lost work: stored=%+v, draft=%q, dirty=%v, err=%v", stored, app.body, app.dirty, err)
	}
	if items, err := db.ListNoteHistory(note.ID); err != nil || len(items) != 0 {
		t.Fatalf("incomplete history transaction: %d items, %v", len(items), err)
	}
}

func TestMoveToastSkipsNewerMoveOfSameNote(t *testing.T) {
	a, svc, from, to, other := newMoveFixture(t)
	n := addTestNote(t, svc, from.ID, "Twice", "")
	a.moveNotes([]string{n.ID}, to.ID)
	first := a.pendingToasts[0]
	a.moveNotes([]string{n.ID}, other.ID)
	first.OnAction()
	if got, err := svc.GetNote(n.ID); err != nil || got == nil || got.ParentID != other.ID {
		t.Fatalf("older undo overwrote the newer move: note=%+v err=%v", got, err)
	}
	a.undoMoveNotes()
	if got, err := svc.GetNote(n.ID); err != nil || got == nil || got.ParentID != to.ID {
		t.Fatalf("newer undo lost its target: note=%+v err=%v", got, err)
	}
}
