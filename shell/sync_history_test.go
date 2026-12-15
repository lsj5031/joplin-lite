package main

import (
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

func TestPullSnapshotsClosedNote(t *testing.T) {
	a, db := openNativeTestApp(t)
	svc := service.New(db)
	n := addTestNote(t, svc, "", "not open", "previous body")
	openTestNote(t, a, svc, "open note", "unchanged")
	n.Body = "remote version"
	n.UpdatedTime += 1000
	if err := db.ApplyPulledItem(n, 2, []byte(models.SerializeNote(n))); err != nil {
		t.Fatal(err)
	}
	a.refreshAfterSync()
	h, err := db.ListNoteHistory(n.ID)
	if err != nil || len(h) != 1 || h[0].Preview != "previous body" || h[0].Reason != "sync" {
		t.Fatalf("closed note history = %+v, %v", h, err)
	}
}
