package store

import (
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestLocalChangesAdvancePastPulledTime(t *testing.T) {
	db := testDB(t)
	n := &models.Note{ID: noteID, Title: "future", Body: "remote", UpdatedTime: time.Now().Add(time.Hour).UnixMilli()}
	if err := db.ApplyPulledItem(n, 2, []byte(models.SerializeNote(n))); err != nil {
		t.Fatal(err)
	}
	previous := n.UpdatedTime
	n.IsTodo = 1
	if err := db.UpdateNote(n); err != nil {
		t.Fatal(err)
	}
	if n.UpdatedTime <= previous {
		t.Fatal("metadata change predates pull")
	}
	previous = n.UpdatedTime
	n.Body = "restored"
	if err := db.RestoreNote(n, "restore"); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetNote(n.ID)
	if err != nil || got == nil || got.Body != n.Body || got.UpdatedTime <= previous || got.UserUpdatedTime != got.UpdatedTime {
		t.Fatalf("restore is not newer than the metadata write: %+v, %v", got, err)
	}
}

func TestPulledNoteHistory(t *testing.T) {
	db := testDB(t)
	n := &models.Note{ID: noteID, Title: "original", Body: "body", ParentID: folID}
	pull := func() {
		t.Helper()
		n.UpdatedTime++
		if err := db.ApplyPulledItem(n, 2, []byte(models.SerializeNote(n))); err != nil {
			t.Fatal(err)
		}
	}
	pull()
	n.Author = "Alice"
	pull()
	if h, err := db.ListNoteHistory(n.ID); err != nil || len(h) != 0 {
		t.Fatalf("initial or metadata pull created history: %v, %v", h, err)
	}
	n.Title = "new"
	pull()
	n.ParentID = ""
	pull()
	pull()
	h, err := db.ListNoteHistory(n.ID)
	if err != nil || len(h) != 2 || h[0].ParentID != folID || h[0].Title != "new" || h[1].Title != "original" {
		t.Fatalf("history after rename, move and replay = %v, %v", h, err)
	}
}

func TestRemoteDeleteHistory(t *testing.T) {
	db := testDB(t)
	n := &models.Note{ID: noteID, Title: "original", Body: "body", UpdatedTime: 10}
	if err := db.ApplyPulledItem(n, 2, []byte("raw")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TRIGGER block_history BEFORE INSERT ON jl_note_history BEGIN SELECT RAISE(ABORT, 'blocked'); END"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteLocalItem(noteID, 0); err == nil {
		t.Fatal("remote delete ignored history failure")
	}
	n.Body = "replacement"
	if err := db.ApplyPulledItem(n, 2, []byte("replacement")); err == nil {
		t.Fatal("pull ignored history failure")
	}
	if got, err := db.GetNote(noteID); err != nil || got == nil || got.Body != "body" {
		t.Fatalf("note after failure = %v, %v", got, err)
	}
	if si, err := db.GetSyncItem(noteID, 2); err != nil || si == nil {
		t.Fatalf("sync item after failure = %v, %v", si, err)
	}
	if raw, _, ok, err := db.GetItemRaw(noteID); err != nil || !ok || string(raw) != "raw" {
		t.Fatalf("raw after failure = %q, %v", raw, err)
	}
	if _, err := db.Exec("DROP TRIGGER block_history"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteLocalItem(noteID, 0); err != nil {
		t.Fatal(err)
	}
	h, err := db.ListNoteHistory(noteID)
	if err != nil || len(h) != 1 || h[0].Preview != "body" || h[0].Reason != "sync" {
		t.Fatalf("remote deletion history = %v, %v", h, err)
	}
	if got, err := db.GetNote(noteID); err != nil || got != nil {
		t.Fatalf("note after delete = %v, %v", got, err)
	}
	if len(deletedIDs(t, db, 2)) != 0 {
		t.Fatal("remote deletion echoed back to target")
	}
}
