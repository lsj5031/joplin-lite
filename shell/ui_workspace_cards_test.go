package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// Every pane is a card of one shape, and the editor is the strongest of the
// three. The corner and the gap are shared, so lift is what separates them; a
// pane that lost its step would read as another pane's surface.
func TestWorkspaceCardsShareOneShape(t *testing.T) {
	if cardGap != 8 {
		t.Fatalf("card gap is %v, want 8", cardGap)
	}
	if radiusCard != 12 {
		t.Fatalf("card radius is %v, want 12", radiusCard)
	}
	for _, dark := range []bool{false, true} {
		applyPalette(dark)
		if editorSurface() == listSurface() {
			t.Fatalf("dark=%v: the editor adds no step to the list", dark)
		}
	}
	applyPalette(false)
}

// A list of one day's notes names the day once, at the head of its run, so the
// stamp column stops repeating the same date down the pane.
func TestNoteListNamesEachDayOnce(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	for _, title := range []string{"First", "Second", "Third"} {
		addTestNote(t, svc, "", title, "body")
	}
	app.reloadNotes()
	if len(app.notes) != 3 {
		t.Fatalf("seeded %d notes, want 3", len(app.notes))
	}

	tt := ui.NewTester(app.view, 1200, 800)
	headings := 0
	for _, text := range tt.Texts() {
		if text == noteDayLabel(time.Now().UnixMilli()) {
			headings++
		}
	}
	if headings != 1 {
		t.Fatalf("the list draws %d day headings, want 1", headings)
	}
}

// noteDayLabel is the heading of a run of rows: Today, Yesterday, then a date.
func TestNoteDayLabel(t *testing.T) {
	now := time.Now()
	cases := []struct {
		at   time.Time
		want string
	}{
		{now, "Today"},
		{now.AddDate(0, 0, -1), "Yesterday"},
		{time.Date(now.Year()-1, time.June, 3, 12, 0, 0, 0, now.Location()), "03 Jun " + time.Date(now.Year()-1, 1, 1, 0, 0, 0, 0, now.Location()).Format("2006")},
	}
	for _, c := range cases {
		if got := noteDayLabel(c.at.UnixMilli()); got != c.want {
			t.Errorf("noteDayLabel(%v) = %q, want %q", c.at.Format(time.DateOnly), got, c.want)
		}
	}
	// Two notes on one day share a key; the next day does not.
	if noteDayKey(now.UnixMilli()) != noteDayKey(now.Add(-time.Hour).UnixMilli()) && now.Hour() != 0 {
		t.Fatal("notes an hour apart fell on different days")
	}
	if noteDayKey(now.UnixMilli()) == noteDayKey(now.AddDate(0, 0, 1).UnixMilli()) {
		t.Fatal("today and tomorrow share a day key")
	}
}

// A move applies at once and is undone from the toast it shows; the note goes
// back to the notebook it came from and the undo clears.
func TestMoveCanBeUndone(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	from := &models.Folder{Title: "Field Notes"}
	to := &models.Folder{Title: "Archive"}
	for _, nb := range []*models.Folder{from, to} {
		if err := svc.CreateNotebook(nb); err != nil {
			t.Fatalf("CreateNotebook: %v", err)
		}
	}
	note := addTestNote(t, svc, from.ID, "Route notes", "Water at the second creek.")
	app.reloadNotebooks()
	app.selectedNotebook = from.ID
	app.reloadNotes()

	app.moveNotes([]string{note.ID}, to.ID)
	moved, err := svc.GetNote(note.ID)
	if err != nil || moved == nil || moved.ParentID != to.ID {
		t.Fatalf("move did not apply: note=%+v err=%v", moved, err)
	}
	if len(app.undoMove) != 1 || app.moveNotice == "" {
		t.Fatalf("move left no undo: undo=%v notice=%q", app.undoMove, app.moveNotice)
	}

	app.undoMoveNotes()
	back, err := svc.GetNote(note.ID)
	if err != nil || back == nil || back.ParentID != from.ID {
		t.Fatalf("undo did not restore the notebook: note=%+v err=%v", back, err)
	}
	if len(app.undoMove) != 0 {
		t.Fatalf("undo is still offered after it ran: %v", app.undoMove)
	}
}

// Links are underlined as well as colored, so a URL in a note reads as one at
// a glance instead of as a run of body text.
func TestPreviewLinksAreUnderlined(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := addTestNote(t, svc, "", "Survey", "The survey is at [example.com](https://example.com/survey).")
	app.reloadNotes()
	app.showNote(note.ID)
	app.prepareMarkdownOptions()
	if app.mdTheme == nil || !app.mdTheme.LinkUnderline {
		t.Fatal("the preview theme does not underline links")
	}
	if app.mdTheme.Link.A == 0 {
		t.Fatal("links have no color of their own")
	}
}
