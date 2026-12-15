package main

import (
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestNoteMetadataTodoPreservesPulledRevision(t *testing.T) {
	a, db := openNativeTestApp(t)
	n := openTestNote(t, a, a.svc, "Original", "before")
	remote := *n
	remote.ParentID = newFolder(t, a.svc, "Elsewhere").ID
	remote.Title, remote.Body, remote.Author = "Renamed", "new text", "peer"
	remote.UpdatedTime += 60000
	if err := db.ApplyPulledItem(&remote, 2, []byte(models.SerializeNote(&remote))); err != nil {
		t.Fatal(err)
	}
	a.setTodo(true)
	got, err := db.GetNote(n.ID)
	if err != nil || got == nil || got.IsTodo == 0 || got.Title != remote.Title || got.Body != remote.Body || got.Author != remote.Author || got.ParentID != remote.ParentID || got.UpdatedTime <= remote.UpdatedTime {
		t.Fatalf("conversion lost pulled fields: %+v, %v, %s", got, err, a.saveErr)
	}
	remote = *got
	remote.Body = "newer text"
	remote.UpdatedTime++
	if err := db.UpsertNote(&remote); err != nil {
		t.Fatal(err)
	}
	a.setTodoCompleted(n.ID, true)
	if a.body != remote.Body || a.title != remote.Title || !a.todo || a.note.TodoCompleted == 0 || a.note.UpdatedTime <= remote.UpdatedTime {
		t.Fatalf("stale editor after completion: %+v, %q, %s", a.note, a.body, a.saveErr)
	}
	saveEditor(t, a, "Local rename", a.body)
	if saved, err := db.GetNote(n.ID); err != nil || saved == nil || saved.Body != remote.Body || saved.TodoCompleted == 0 {
		t.Fatalf("next edit lost pulled text or completion: %+v, %v", saved, err)
	}
}

func TestNoteMetadataFailedSaveStopsTodoActions(t *testing.T) {
	a, db := openNativeTestApp(t)
	n := openTestNote(t, a, a.svc, "Title", "stored")
	a.setTodo(true)
	if _, err := db.Exec(`CREATE TRIGGER reject_draft BEFORE UPDATE ON notes
		WHEN NEW.body <> OLD.body BEGIN SELECT RAISE(ABORT, 'reject draft'); END`); err != nil {
		t.Fatal(err)
	}
	draftText(a, n.Title, "draft")
	a.setTodoCompleted(n.ID, true)
	a.setTodo(false)
	got, err := db.GetNote(n.ID)
	if err != nil || got == nil || got.IsTodo == 0 || got.TodoCompleted != 0 || !a.dirty || a.body != "draft" || a.saveErr == "" {
		t.Fatalf("failed draft save allowed a toggle: %+v, %v, %s", got, err, a.saveErr)
	}
}

func TestNoteMetadataMoveAndUndoPreservePulledRevision(t *testing.T) {
	a, svc, from, to, _ := newMoveFixture(t)
	n := addTestNote(t, svc, from.ID, "Original", "before")
	a.selectedNotebook = ""
	a.reloadNotes()
	remote := *n
	remote.Body, remote.IsTodo, remote.Author = "pulled", 1, "peer"
	remote.UpdatedTime += 60000
	if err := a.db.UpsertNote(&remote); err != nil {
		t.Fatal(err)
	}
	a.moveTo(to.ID)
	moved, err := svc.GetNote(n.ID)
	if err != nil || moved == nil || moved.ParentID != to.ID || moved.Body != remote.Body || moved.Author != remote.Author || moved.UpdatedTime <= remote.UpdatedTime || a.body != remote.Body || !a.todo {
		t.Fatalf("move lost pulled revision: %+v, %v, %s", moved, err, a.saveErr)
	}
	if h := newestVersion(t, a, n.ID); h.ParentID != from.ID || h.Body != remote.Body || h.Reason != "move" {
		t.Fatalf("wrong move snapshot: %+v", h)
	}
	moved.Title, moved.TodoCompleted = "new title", 42
	moved.UpdatedTime++
	if err := a.db.UpsertNote(moved); err != nil {
		t.Fatal(err)
	}
	a.undoMoveNotes()
	back, err := svc.GetNote(n.ID)
	if err != nil || back == nil || back.ParentID != from.ID || back.Title != moved.Title || back.TodoCompleted != moved.TodoCompleted || back.UpdatedTime <= moved.UpdatedTime || a.title != moved.Title {
		t.Fatalf("undo lost pulled revision: %+v, %v, %s", back, err, a.saveErr)
	}
}

func TestNoteMetadataMoveSkipsChangedParent(t *testing.T) {
	a, svc, from, to, other := newMoveFixture(t)
	n := addTestNote(t, svc, from.ID, "Original", "body")
	a.reloadNotes()
	n.ParentID = other.ID
	if err := a.db.UpsertNote(n); err != nil {
		t.Fatal(err)
	}
	a.moveNotes([]string{n.ID}, to.ID)
	if got, err := svc.GetNote(n.ID); err != nil || got == nil || got.ParentID != other.ID || len(a.undoMove) != 0 {
		t.Fatalf("move replaced a newer parent: %+v, %v", got, err)
	}
}

func TestNoteMetadataMoveRollsBackSnapshot(t *testing.T) {
	a, svc, from, to, _ := newMoveFixture(t)
	n := addTestNote(t, svc, from.ID, "Original", "body")
	if _, err := a.db.Exec(`CREATE TRIGGER reject_move BEFORE UPDATE ON notes BEGIN SELECT RAISE(ABORT, 'reject move'); END`); err != nil {
		t.Fatal(err)
	}
	a.moveNotes([]string{n.ID}, to.ID)
	if history, err := a.db.ListNoteHistory(n.ID); err != nil || len(history) != 0 || a.saveErr == "" {
		t.Fatalf("failed move left history: %+v, %v, %s", history, err, a.saveErr)
	}
}
