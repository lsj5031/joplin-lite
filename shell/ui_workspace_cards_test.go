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
	registerFonts()
	app, _ := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Card", "Body")
	app.reloadNotes()
	app.showNote(note.ID)
	app.railOpen = true
	tt := ui.NewTester(app.view, 1280, 800)
	for _, dark := range []bool{false, true} {
		app.dark = dark
		applyPalette(dark)
		tt.Frame()
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 1280
		at := func(x, y float32) [4]uint8 {
			r, g, b, a := img.RGBAAt(int(x*scale), int(y*scale)).RGBA()
			return [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
		}
		notesX := cardGap + app.panes.rail + cardGap
		editorX := notesX + app.panes.list + cardGap
		y := float32(400)
		notes := at(notesX+app.panes.list/2, y)
		editor := at(editorX+app.panes.editor/2, y)
		gap := at(notesX+app.panes.list+cardGap/2, y)
		if notes == editor {
			t.Fatalf("dark=%v: the editor adds no surface step to the list (%v)", dark, notes)
		}
		if gap == notes || gap == editor {
			t.Fatalf("dark=%v: the gap between list and editor cards is not window base: gap=%v notes=%v editor=%v", dark, gap, notes, editor)
		}
		if at(notesX+1, cardGap+1) == notes || at(editorX+1, cardGap+1) == editor {
			t.Fatalf("dark=%v: a workspace card has square corners instead of the shared rounded shape", dark)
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

// noteDayLabel is the heading of a run of rows: Today, Yesterday, tomorrow's own
// day, then a date. Every day further out than tomorrow is a date, so a note due
// next month cannot read as "Tomorrow".
func TestNoteDayLabel(t *testing.T) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := today.AddDate(0, 0, 1)
	date := func(at time.Time) string {
		if at.Year() == now.Year() {
			return at.Format("02 Jan")
		}
		return at.Format("02 Jan 2006")
	}
	lastYear := time.Date(now.Year()-1, time.June, 3, 12, 0, 0, 0, now.Location())
	cases := []struct {
		at   time.Time
		want string
	}{
		{now, "Today"},
		{now.AddDate(0, 0, -1), "Yesterday"},
		{tomorrow.Add(9 * time.Hour), "Tomorrow"},
		{tomorrow.Add(23*time.Hour + 59*time.Minute), "Tomorrow"},
		{tomorrow.AddDate(0, 0, 1), date(tomorrow.AddDate(0, 0, 1))},
		{now.AddDate(0, 0, 30), date(now.AddDate(0, 0, 30))},
		{lastYear, lastYear.Format("02 Jan 2006")},
	}
	for _, c := range cases {
		if got := noteDayLabel(c.at.UnixMilli()); got != c.want {
			t.Errorf("noteDayLabel(%v) = %q, want %q", c.at.Format(time.DateTime), got, c.want)
		}
	}
	if got := noteDayLabel(now.AddDate(0, 0, 30).UnixMilli()); got == "Tomorrow" {
		t.Fatalf("a note dated 30 days out reads %q", got)
	}
	// Two notes on one day share a key; the next day does not.
	if noteDayKey(now.UnixMilli()) != noteDayKey(now.Add(-time.Hour).UnixMilli()) && now.Hour() != 0 {
		t.Fatal("notes an hour apart fell on different days")
	}
	if noteDayKey(now.UnixMilli()) == noteDayKey(now.AddDate(0, 0, 1).UnixMilli()) {
		t.Fatal("today and tomorrow share a day key")
	}
}

// Only the updated orders keep one day's notes together, so only they head a run
// of rows with its day. Under title order a day's notes are scattered, and the day
// word must not appear again down the list: every row carries its own date.
func TestDayHeadingsOnlyUnderUpdatedSort(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	for _, title := range []string{"Basalt", "Amber", "Cobalt"} {
		addTestNote(t, svc, "", title, "body")
	}
	app.sort = "title-asc"
	app.reloadNotes()
	if len(app.notes) != 3 {
		t.Fatalf("seeded %d notes, want 3", len(app.notes))
	}

	tt := ui.NewTester(app.view, 1200, 800)
	today := noteDayLabel(time.Now().UnixMilli())
	days, dates := 0, 0
	for _, text := range tt.Texts() {
		switch text {
		case today:
			days++
		case noteDate(time.Now().UnixMilli()):
			dates++
		}
	}
	if days != 0 {
		t.Fatalf("title order draws %d day headings (%q), want the date on every row", days, today)
	}
	if dates < len(app.notes) {
		t.Fatalf("title order draws %d dates for %d rows, want one per row", dates, len(app.notes))
	}
	// Three rows fit the pane here, so the list has nothing below and draws no
	// bottom fade.
	if app.listScroll.MaxY != 0 {
		t.Fatalf("three rows report %v DIPs below the pane, want none", app.listScroll.MaxY)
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

// newMoveFixture seeds three notebooks and leaves the app in the first one.
func newMoveFixture(t *testing.T) (*nativeApp, *service.Service, *models.Folder, *models.Folder, *models.Folder) {
	t.Helper()
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	from := &models.Folder{Title: "Field Notes"}
	to := &models.Folder{Title: "Archive"}
	other := &models.Folder{Title: "Reading"}
	for _, nb := range []*models.Folder{from, to, other} {
		if err := svc.CreateNotebook(nb); err != nil {
			t.Fatalf("CreateNotebook: %v", err)
		}
	}
	app.reloadNotebooks()
	app.selectedNotebook = from.ID
	app.reloadNotes()
	return app, svc, from, to, other
}

// Two moves inside one toast's time keep two undos: the first toast's time
// running out does not take the second move's way back with it.
func TestMoveUndoSurvivesANewerMove(t *testing.T) {
	app, svc, from, to, other := newMoveFixture(t)
	first := addTestNote(t, svc, from.ID, "Route notes", "Water at the second creek.")
	second := addTestNote(t, svc, from.ID, "Ferry times", "The last boat leaves at six.")

	app.moveNotes([]string{first.ID}, to.ID)
	if len(app.pendingToasts) != 1 {
		t.Fatalf("the first move queued %d toasts", len(app.pendingToasts))
	}
	firstToast := app.pendingToasts[0]
	app.moveNotes([]string{second.ID}, other.ID)
	if len(app.pendingToasts) != 2 {
		t.Fatalf("the second move clobbered the first toast: %d queued", len(app.pendingToasts))
	}
	secondToast := app.pendingToasts[1]
	if firstToast.ID == "" || firstToast.ID == secondToast.ID {
		t.Fatalf("the two toasts do not have their own IDs: %q and %q", firstToast.ID, secondToast.ID)
	}

	firstToast.OnClose()
	if len(app.undoMove) != 1 || app.undoMove[0].id != second.ID {
		t.Fatalf("the first toast's end dropped the second undo: %+v", app.undoMove)
	}
	secondToast.OnAction()
	if n, err := svc.GetNote(second.ID); err != nil || n == nil || n.ParentID != from.ID {
		t.Fatalf("the second undo did not restore its note: note=%+v err=%v", n, err)
	}
	if n, err := svc.GetNote(first.ID); err != nil || n == nil || n.ParentID != to.ID {
		t.Fatalf("the second undo moved the first note: note=%+v err=%v", n, err)
	}
}

// The Undo of a toast that outlived a newer move reverts the move it was made
// for, and leaves the newer undo standing.
func TestMoveToastUndoesTheMoveItWasMadeFor(t *testing.T) {
	app, svc, from, to, other := newMoveFixture(t)
	first := addTestNote(t, svc, from.ID, "Route notes", "Water at the second creek.")
	second := addTestNote(t, svc, from.ID, "Ferry times", "The last boat leaves at six.")

	app.moveNotes([]string{first.ID}, to.ID)
	if len(app.pendingToasts) != 1 {
		t.Fatalf("the first move queued %d toasts", len(app.pendingToasts))
	}
	firstToast := app.pendingToasts[0]
	app.moveNotes([]string{second.ID}, other.ID)
	if len(app.pendingToasts) != 2 {
		t.Fatalf("the second move clobbered the first toast: %d queued", len(app.pendingToasts))
	}

	firstToast.OnClose()
	firstToast.OnAction()
	if n, err := svc.GetNote(first.ID); err != nil || n == nil || n.ParentID != from.ID {
		t.Fatalf("the first toast's Undo did not restore its note: note=%+v err=%v", n, err)
	}
	if n, err := svc.GetNote(second.ID); err != nil || n == nil || n.ParentID != other.ID {
		t.Fatalf("the first toast's Undo moved the latest note: note=%+v err=%v", n, err)
	}
	if len(app.undoMove) != 1 || app.undoMove[0].id != second.ID {
		t.Fatalf("the first toast's Undo dropped the newer undo: %+v", app.undoMove)
	}
}

// A link reads as one by its color and weight at rest, and the underline is
// the hover state; printing a page is the one case that keeps it.
func TestPreviewLinksAreUnderlined(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := addTestNote(t, svc, "", "Survey", "The survey is at [example.com](https://example.com/survey).")
	app.reloadNotes()
	app.showNote(note.ID)
	app.prepareMarkdownOptions()
	if app.mdTheme == nil {
		t.Fatal("the preview has no theme")
	}
	if app.mdTheme.LinkUnderline {
		t.Fatal("the preview underlines every link at rest, so hover shows nothing")
	}
	if app.mdTheme.Link.A == 0 {
		t.Fatal("links have no color of their own")
	}
}
