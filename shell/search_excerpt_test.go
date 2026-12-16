package main

import (
	"fmt"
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

// snippetTooltip gives the hover text for a body search passage. The row
// passage is capped at 96 runes, so it can end in an ellipsis while still
// fitting the row at 900x634; hover then shows the wider context behind it,
// not the same short string again. A passage that fits and is not capped has
// no tooltip, so a tooltip never repeats visible text.
func TestSearchSnippetTooltip(t *testing.T) {
	long := "…This is the other device's version of the note, with a changed first paragraph and an…"
	context := long + " extra line for comparison and more of the passage."
	if tip, ok := snippetTooltip(long, context, false); !ok || tip != context {
		t.Fatalf("capped snippet tooltip = %q, %v; want the wider context", tip, ok)
	}
	if tip, ok := snippetTooltip("A short note", "A short note", false); ok {
		t.Fatalf("short snippet got a repeating tooltip %q", tip)
	}
	if tip, ok := snippetTooltip("…fits…", "…fits…", false); ok {
		t.Fatalf("elided snippet with no wider context got a repeating tooltip %q", tip)
	}
	if tip, ok := snippetTooltip("Cut row text", "", true); !ok || tip != "Cut row text" {
		t.Fatalf("layout-truncated tooltip = %q, %v; want the passage", tip, ok)
	}
}

// TestSearchQueryChangeShowsResultsFromTop keeps a new result set at its
// first row even when the open note ranks lower in the search order. Scrolling
// to that note hides the top result under the sticky list header and leaves a
// clipped row above the chosen one.
func TestSearchQueryChangeShowsResultsFromTop(t *testing.T) {
	app, _ := openNativeTestApp(t)
	addTestNote(t, app.svc, "", "Tax receipts", "Keep the originals in the folder.")
	body := "# Release checklist\n\nThis is the other device's version of the note, with a changed first paragraph and an extra line for comparison."
	for i := 0; i < 8; i++ {
		body += "\n\nThis is the other device's version of the note, with a changed first paragraph and an extra line for comparison."
	}
	addTestNote(t, app.svc, "", "Long title for the note list", "Body text.")
	for i := 0; i < 12; i++ {
		addTestNote(t, app.svc, "", fmt.Sprintf("Personal note %02d", i), "A short note in the personal notebook with the same words.")
	}
	open := addTestNote(t, app.svc, "", "Release checklist (conflict)", body)
	app.reloadNotebooks()
	app.reloadNotes()
	app.showNote(open.ID)
	tt := ui.NewTester(app.view, 900, 634)
	tt.Frame()
	app.query = "the"
	app.reloadNotes()
	tt.Frame()
	tt.Frame()
	if len(app.notes) < 10 {
		t.Fatalf("search returned %d rows, want the matching set", len(app.notes))
	}
	if app.selectedNote <= 0 {
		t.Fatalf("search order should rank the open note below first, got index %d", app.selectedNote)
	}
	firstVisible, _ := app.list.Visible()
	if app.listScroll.Y != 0 || firstVisible != 0 {
		t.Fatalf("search scroll should start at row 0, got y=%v visible from %d", app.listScroll.Y, firstVisible)
	}
	if app.notes[0].ID == open.ID {
		t.Fatalf("fixture no longer ranks the open note away from the top; selectedNote=%d", app.selectedNote)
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
