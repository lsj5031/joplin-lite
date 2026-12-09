package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/service"
)

// Cmd/Ctrl+F finds inside the open note, and Next moves to the next match.
func TestFindInOpenNoteFindsMatches(t *testing.T) {
	app, db := openNativeTestApp(t)
	note := addTestNote(t, service.New(db), "", "Find fixture", "The camera repair was approved.\n\nThe repair is done.")
	app.showNote(note.ID)
	app.editing = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	if !app.findOpen {
		t.Fatal("Cmd+F did not open the find bar")
	}
	tt.Type("repair")
	tt.Frame()
	if app.findQuery != "repair" {
		t.Fatalf("query is %q", app.findQuery)
	}
	if len(findHits(app.body, app.findQuery)) != 2 || app.findMatch != 0 || app.findShown == "" {
		t.Fatalf("find did not show the first match: %d %q", app.findMatch, app.findShown)
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.findMatch != 1 {
		t.Fatalf("Next showed match %d, want the second", app.findMatch)
	}
}
