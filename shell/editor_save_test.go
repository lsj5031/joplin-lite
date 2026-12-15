package main

import (
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestAutosavePreservesConcurrentPull(t *testing.T) {
	a, db := openNativeTestApp(t)
	n := openTestNote(t, a, a.svc, "Original", "before")
	draftText(a, n.Title, "editor text")
	remote := *n
	remote.Title, remote.Body = "Renamed", "remote change"
	remote.Author, remote.IsTodo = "peer", 1
	remote.UpdatedTime += 60000
	if err := db.ApplyPulledItem(&remote, 2, []byte(models.SerializeNote(&remote))); err != nil {
		t.Fatal(err)
	}
	a.refreshAfterSync()
	a.flush()
	saved, err := db.GetNote(n.ID)
	if err != nil || saved == nil || a.dirty || saved.Body != "editor text" || saved.Title != remote.Title || saved.Author != remote.Author || saved.IsTodo != 1 || saved.UpdatedTime <= remote.UpdatedTime {
		t.Fatalf("saved=%+v err=%v editor error=%q", saved, err, a.saveErr)
	}
	if a.title != remote.Title || !a.todo || a.note.Author != remote.Author {
		t.Fatalf("stale editor after save: %+v", a.note)
	}
	if h := newestVersion(t, a, n.ID); h.Title != remote.Title || h.Body != remote.Body {
		t.Fatalf("lost pulled text: %+v", h)
	}
}

func TestAutosaveRetriesWhileIdle(t *testing.T) {
	a, db := openNativeTestApp(t)
	n := openTestNote(t, a, a.svc, "test", "initial")
	wake := make(chan struct{}, 2)
	a.invalidate = func() { wake <- struct{}{} }
	if _, err := db.Exec("CREATE TRIGGER reject_save BEFORE UPDATE ON notes BEGIN SELECT RAISE(ABORT,'transient'); END"); err != nil {
		t.Fatal(err)
	}
	draftText(a, n.Title, "new body")
	defer a.saveTimer.Stop()
	tickOnWake := func() {
		t.Helper()
		select {
		case <-wake:
			a.tick()
		case <-time.After(2 * time.Second):
			t.Fatal("no autosave wakeup")
		}
	}
	tickOnWake()
	if a.saveErr == "" || !a.dirty {
		t.Fatal("expected failed autosave")
	}
	if items, err := db.ListNoteHistory(n.ID); err != nil || len(items) != 0 {
		t.Fatalf("failed save left history: %v, %v", items, err)
	}
	if _, err := db.Exec("DROP TRIGGER reject_save"); err != nil {
		t.Fatal(err)
	}
	tickOnWake()
	if saved, err := db.GetNote(n.ID); err != nil || saved == nil || saved.Body != "new body" || a.dirty || a.saveErr != "" {
		t.Fatalf("idle retry failed: %+v, %v, %s", saved, err, a.saveErr)
	}
}
