package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSearchShowsBodyMatchInRows covers the list half of search: a title match
// keeps the compact title-only row, while a match found only in the body adds
// the passage so the reader can tell the note apart before opening it.
func TestSearchShowsBodyMatchInRows(t *testing.T) {
	app, _ := openNativeTestApp(t)
	addTestNote(t, app.svc, "", "Weekly review", "The camera decision was recorded beside the harbour.")
	app.reloadNotebooks()

	app.query = "harbour"
	app.reloadNotes()
	app.note = nil
	app.title, app.body = "", ""
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if _, ok := tt.Find("The camera decision was recorded beside the harbour."); !ok {
		t.Fatalf("body-only match has no passage in the row; texts=%v", tt.Texts())
	}

	app.query = "review"
	app.reloadNotes()
	app.note = nil
	app.title, app.body = "", ""
	tt.Frame()
	if _, ok := tt.Find("The camera decision was recorded beside the harbour."); ok {
		t.Fatal("title match should keep the row title-only")
	}
}

func TestSearchShowsLateBodyMatch(t *testing.T) {
	app, _ := openNativeTestApp(t)
	body := strings.Repeat("Meeting minutes 会議\n", 60) + "They chose the harbour site for the ferry."
	addTestNote(t, app.svc, "", "Weekly review", body)
	app.query = "harbour"
	app.reloadNotes()
	app.note = nil
	tt := ui.NewTester(app.view, 1280, 800)
	if len(app.notes) != 1 {
		t.Fatalf("got %d search results, want one", len(app.notes))
	}
	snippet := app.notes[0].MatchSnippet
	if !strings.Contains(snippet, "the harbour site") || strings.Contains(snippet, "\n") || len([]rune(snippet)) > 96 || !tt.HasText(snippet) {
		t.Fatalf("unexpected body match %q in %v", snippet, tt.Texts())
	}
}

func TestSavingSearchResultKeepsEditorAndRefreshesRows(t *testing.T) {
	app, _ := openNativeTestApp(t)
	other := addTestNote(t, app.svc, "", "Map", "The harbour entrance")
	note := addTestNote(t, app.svc, "", "Meeting", "They chose the harbour site.")
	app.query = "harbour"
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Edit")
	for _, body := range []string{"They sold the harbour site.", "They sold the site.", "The harbour reopened."} {
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(body)
		tt.Key(ui.Cmd, ui.KeyS)
		tt.Frame()
		if !app.editing || app.note == nil || app.note.ID != note.ID || app.note.Body != body {
			t.Fatalf("saving %q changed the open editor or lost the edit", body)
		}
		i := app.rowOf(note.ID)
		if !app.noteInRows(other.ID) || app.selectedNote != i {
			t.Fatalf("after saving %q: selected index %d, edited note at %d", body, app.selectedNote, i)
		}
		if strings.Contains(body, app.query) {
			if i < 0 || app.notes[i].MatchSnippet != body {
				t.Fatalf("missing updated search passage %q", body)
			}
		} else if i >= 0 {
			t.Fatalf("nonmatching note survived in the results at %d", i)
		}
	}
}
