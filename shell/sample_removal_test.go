package main

import (
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestSampleRemovalRechecksOwnership(t *testing.T) {
	for _, kind := range []string{"pending", "edited while confirming", "moved before prompt", "moved while confirming"} {
		t.Run(kind, func(t *testing.T) {
			a, db := openNativeTestApp(t)
			a.startSampleNotebook()
			a.tourOpen = false
			original := *a.note
			personal := &models.Folder{Title: "Personal"}
			if err := a.svc.CreateNotebook(personal); err != nil {
				t.Fatal(err)
			}
			move := func() {
				original.ParentID = personal.ID
				if err := a.svc.UpdateNote(&original); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "pending":
				a.body = "my edit"
				a.markDirty()
			case "moved before prompt":
				move()
			}
			a.openRemoveSample()
			if !a.confirmRemoveSample {
				t.Fatalf("no confirmation: %s", a.backupErr)
			}
			switch kind {
			case "edited while confirming":
				original.Body = "my edit"
				if err := a.svc.UpdateNote(&original); err != nil {
					t.Fatal(err)
				}
			case "moved while confirming":
				move()
			default:
				if len(a.sampleRemoval.NoteIDs) != 5 {
					t.Fatal("confirmation includes a changed note")
				}
			}
			a.removeSampleNotebook()
			n, err := db.GetNote(original.ID)
			if err != nil || n == nil || n.ParentID != original.ParentID || (n.ParentID != personal.ID && n.Body != "my edit") {
				t.Fatalf("lost personal note: %+v, %v", n, err)
			}
			if a.backupErr != "" || len(a.notes) > 1 {
				t.Fatalf("cleanup failed: %s (%d rows)", a.backupErr, len(a.notes))
			}
		})
	}
}

func TestSampleRemovalKeepsParentOfNewChild(t *testing.T) {
	a, db := openNativeTestApp(t)
	f, err := a.createSampleNotebook()
	if err != nil {
		t.Fatal(err)
	}
	a.openRemoveSample()
	child := &models.Folder{Title: "Personal", ParentID: f.ID}
	if err := a.svc.CreateNotebook(child); err != nil {
		t.Fatal(err)
	}
	addTestNote(t, a.svc, child.ID, "Mine", "personal work")
	a.removeSampleNotebook()
	if parent, err := db.GetFolder(f.ID); err != nil || parent == nil || a.backupErr != "" {
		t.Fatalf("parent=%v err=%v cleanup=%s", parent, err, a.backupErr)
	}
}

func TestSampleRemovalStopsOnFailedFlush(t *testing.T) {
	a, db := openNativeTestApp(t)
	a.startSampleNotebook()
	a.openRemoveSample()
	ids := a.sampleRemoval.NoteIDs
	if _, err := db.Exec("CREATE TRIGGER reject_save BEFORE UPDATE ON notes BEGIN SELECT RAISE(ABORT, 'save failed'); END"); err != nil {
		t.Fatal(err)
	}
	a.body = "unsaved work"
	a.markDirty()
	a.removeSampleNotebook()
	if !a.dirty || a.body != "unsaved work" || a.backupErr == "" {
		t.Fatal("failed save did not retain draft and report error")
	}
	for _, id := range ids {
		if n, err := db.GetNote(id); err != nil || n == nil {
			t.Fatalf("missing sample %s: %v", id, err)
		}
	}
}

func TestSampleRemovalRollsBackOnFolderFailure(t *testing.T) {
	a, db := openNativeTestApp(t)
	a.startSampleNotebook()
	a.openRemoveSample()
	ids := a.sampleRemoval.NoteIDs
	if _, err := db.Exec("CREATE TRIGGER reject_folder BEFORE DELETE ON folders BEGIN SELECT RAISE(ABORT, 'delete failed'); END"); err != nil {
		t.Fatal(err)
	}
	a.removeSampleNotebook()
	if a.backupErr == "" || len(ids) != 6 {
		t.Fatalf("expected failed cleanup of six samples, got %d and %q", len(ids), a.backupErr)
	}
	for _, id := range ids {
		if n, err := db.GetNote(id); err != nil || n == nil {
			t.Fatalf("missing sample after rollback %s: %v", id, err)
		}
	}
}
