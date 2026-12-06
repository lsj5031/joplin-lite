package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// TestNativeSearchWaitsForTheTypingPause covers the debounce: a keystroke
// records the query but leaves the rows alone until the deadline passes, and
// one tick then applies it.
func TestNativeSearchWaitsForTheTypingPause(t *testing.T) {
	app, _ := openNativeTestApp(t)
	addTestNote(t, app.svc, "", "Alpha", "the camera decision")
	addTestNote(t, app.svc, "", "Beta", "unrelated")
	app.reloadNotes()

	tt := ui.NewTester(app.view, 900, 600)
	if err := tt.Click("Search notes"); err != nil {
		t.Fatal(err)
	}
	tt.Type("cam")
	tt.Advance(nativeSearchDelay / 2)
	tt.Type("er")
	tt.Advance(nativeSearchDelay / 2)
	if app.searchApplied != "" || len(app.notes) != 2 {
		t.Fatalf("search applied before the pause: shown=%q rows=%d", app.searchApplied, len(app.notes))
	}

	tt.Advance(nativeSearchDelay)
	if app.searchApplied != "camer" || len(app.notes) != 1 || app.notes[0].Title != "Alpha" {
		t.Fatalf("after the pause: shown=%q rows=%d", app.searchApplied, len(app.notes))
	}
}

// TestNativeSearchScopeAndAllNotesToggle covers searching where the user is:
// a query is limited to the chosen notebook until the all-notes chip lifts it.
func TestNativeSearchScopeAndAllNotesToggle(t *testing.T) {
	app, _ := openNativeTestApp(t)
	work := &models.Folder{Title: "Work"}
	if err := app.svc.CreateNotebook(work); err != nil {
		t.Fatal(err)
	}
	home := &models.Folder{Title: "Home"}
	if err := app.svc.CreateNotebook(home); err != nil {
		t.Fatal(err)
	}
	addTestNote(t, app.svc, work.ID, "Work camera list", "body")
	addTestNote(t, app.svc, home.ID, "Home camera list", "body")
	app.reloadNotebooks()

	app.selectedNotebook = work.ID
	app.query = "camera"
	app.reloadNotes()
	if len(app.notes) != 1 || app.notes[0].Title != "Work camera list" {
		t.Fatalf("scoped search = %#v, want only the work note", app.notes)
	}

	tt := ui.NewTester(app.view, 1200, 800)
	label := "Search scope: Work only. Search all notes instead"
	if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
		t.Fatal("missing scope button")
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(app.notes) != 2 {
		t.Fatalf("all-notes search = %d rows, want both", len(app.notes))
	}
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	if app.searchAllNotes || len(app.notes) != 1 {
		t.Fatal("clearing the search did not restore notebook scope")
	}
	if err := tt.Click("Search notes"); err != nil {
		t.Fatal(err)
	}
	tt.Type("absent")
	tt.Key(0, ui.KeyEnter)
	if app.searchApplied != "absent" || len(app.notes) != 0 || app.inlineRenameKind != "" {
		t.Fatalf("Enter left query %q, %d rows, rename %q", app.searchApplied, len(app.notes), app.inlineRenameKind)
	}

}

// TestNativePaletteSearchesBodiesWithTheSameQuery covers the palette using the
// note search rather than a substring over the 140-character excerpt: the
// match here is past that excerpt, found only by the full-text index.
func TestNativePaletteSearchesBodiesWithTheSameQuery(t *testing.T) {
	app, _ := openNativeTestApp(t)
	body := strings.Repeat("filler text for the excerpt ", 20) + "the cameraman stood by the harbour"
	addTestNote(t, app.svc, "", "Journal", body)
	app.reloadNotes()

	tt := ui.NewTester(app.view, 900, 600)
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Type("camer")
	tt.Frame()

	if len(app.paletteEntries) == 0 || app.paletteEntries[0].title != "Journal" {
		t.Fatalf("palette entries = %#v, want the body match", app.paletteEntries)
	}
}
