package store

import (
	"fmt"
	"testing"
)

// TestNoteHistorySkipsUnchangedText covers the snapshot itself: text that
// matches the newest snapshot is not stored twice, and one snapshot round-trips
// with its full body.
func TestNoteHistorySkipsUnchangedText(t *testing.T) {
	db := testDB(t)

	if err := db.SnapshotNote("note-a", "", "One", "first body", "edit"); err != nil {
		t.Fatalf("SnapshotNote: %v", err)
	}
	// A move keeps the same text, so it adds no second copy.
	if err := db.SnapshotNote("note-a", "", "One", "first body", "move"); err != nil {
		t.Fatalf("SnapshotNote(unchanged): %v", err)
	}

	items, err := db.ListNoteHistory("note-a")
	if err != nil {
		t.Fatalf("ListNoteHistory: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("snapshots = %d, want 1", len(items))
	}
	if items[0].Title != "One" || items[0].Preview != "first body" || items[0].Reason != "edit" {
		t.Fatalf("snapshot = %+v", items[0])
	}
	if items[0].CreatedTime == 0 {
		t.Fatal("snapshot has no time")
	}

	full, err := db.GetNoteHistory(items[0].ID)
	if err != nil || full == nil {
		t.Fatalf("GetNoteHistory = %+v (err=%v)", full, err)
	}
	if full.Body != "first body" {
		t.Fatalf("body = %q, want %q", full.Body, "first body")
	}
	if gone, err := db.GetNoteHistory(9999); gone != nil || err != nil {
		t.Fatalf("GetNoteHistory(missing) = %+v, %v; want nil, nil", gone, err)
	}
}

// TestNoteHistoryCapAndPrune pins the cap: fifty snapshots per note, newest
// kept, oldest dropped on write, and one note's history is not another's.
func TestNoteHistoryCapAndPrune(t *testing.T) {
	db := testDB(t)

	total := noteHistoryLimit + 10
	for i := 0; i < total; i++ {
		if err := db.SnapshotNote("note-a", "", fmt.Sprintf("v%d", i), fmt.Sprintf("body %d", i), "edit"); err != nil {
			t.Fatalf("SnapshotNote(%d): %v", i, err)
		}
	}

	items, err := db.ListNoteHistory("note-a")
	if err != nil {
		t.Fatalf("ListNoteHistory: %v", err)
	}
	if len(items) != noteHistoryLimit {
		t.Fatalf("snapshots = %d, want %d", len(items), noteHistoryLimit)
	}
	if items[0].Title != fmt.Sprintf("v%d", total-1) {
		t.Fatalf("newest = %q, want v%d", items[0].Title, total-1)
	}
	if items[len(items)-1].Title != "v10" {
		t.Fatalf("oldest kept = %q, want v10", items[len(items)-1].Title)
	}

	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM jl_note_history WHERE note_id = 'note-a'`).Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != noteHistoryLimit {
		t.Fatalf("rows = %d, want %d", rows, noteHistoryLimit)
	}

	if err := db.SnapshotNote("note-b", "", "Other", "other body", "edit"); err != nil {
		t.Fatalf("SnapshotNote(note-b): %v", err)
	}
	other, err := db.ListNoteHistory("note-b")
	if err != nil || len(other) != 1 {
		t.Fatalf("note-b snapshots = %d (err=%v), want 1", len(other), err)
	}
}
