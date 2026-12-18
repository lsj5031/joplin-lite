package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// TestBulkSelectionKeepsTodosOpen is the acceptance case for the selection
// rail: two open to-dos can be identified as selected, stay open, and bulk
// deletion still asks before it destroys anything.
func TestBulkSelectionKeepsTodosOpen(t *testing.T) {
	app, _ := openNativeTestApp(t)
	notebook := &models.Folder{Title: "Tasks"}
	if err := app.svc.CreateNotebook(notebook); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	first := addTestNote(t, app.svc, notebook.ID, "Book the ferry", "Call the harbour office before Friday.")
	first.IsTodo = 1
	if err := app.svc.UpdateNote(first); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	second := addTestNote(t, app.svc, notebook.ID, "Pack the field kit", "Notebook, pens, and the camera.")
	second.IsTodo = 1
	if err := app.svc.UpdateNote(second); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	app.reloadNotebooks()
	app.selectedNotebook = notebook.ID
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	app.selection.Add(first.ID)
	app.selection.Add(second.ID)
	tt.Frame()

	if app.selection.Len() != 2 {
		t.Fatalf("selection has %d notes, want 2", app.selection.Len())
	}
	for _, note := range []*models.Note{first, second} {
		if !tt.HasText(note.Title) {
			t.Fatalf("selected row %q is missing from the list", note.Title)
		}
		stored, err := app.svc.GetNote(note.ID)
		if err != nil || stored == nil {
			t.Fatalf("GetNote(%q): note=%v err=%v", note.Title, stored, err)
		}
		if stored.IsTodo == 0 || stored.TodoCompleted != 0 {
			t.Fatalf("selection changed task state for %q: todo=%d completed=%d", note.Title, stored.IsTodo, stored.TodoCompleted)
		}
	}
	if !tt.HasText("2 selected") {
		t.Fatalf("bulk bar does not name the selection; texts=%v", tt.Texts())
	}
	if app.confirmBulkDelete {
		t.Fatal("bulk delete asked for confirmation before it was requested")
	}
	click(t, tt, "Delete selected notes")
	tt.Frame()
	if !app.confirmBulkDelete {
		t.Fatal("bulk delete did not ask for confirmation")
	}
	click(t, tt, "Cancel")
	tt.Frame()
	if app.confirmBulkDelete {
		t.Fatal("Cancel left the bulk delete confirmation open")
	}
	if stored, _ := app.svc.GetNote(first.ID); stored == nil {
		t.Fatal("Cancel deleted a selected to-do")
	}
	if app.selection.Len() != 2 {
		t.Fatalf("cancelling deletion cleared the selection: %d notes left", app.selection.Len())
	}
	app.railOpen = false
	app.listW = listMinWidth
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	for _, name := range []string{"Move selected notes", "Delete selected notes", "Clear selection"} {
		btn, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || btn.Bounds.W < 28 || btn.Bounds.X+btn.Bounds.W > listMinWidth {
			t.Fatalf("%s outside %g DIP list: %+v", name, listMinWidth, btn.Bounds)
		}
	}
	click(t, tt, "Clear selection")
	if app.selection.Len() != 0 {
		t.Fatal("Clear did not clear the selection at 200% text size")
	}
}

// bulkRailPixels counts the accent rail pixels in the left edge of the row
// carrying title. A single chosen row paints none; a multi-row selection
// paints one on each chosen row. Only a vertical run of the rail's solid
// violet counts: subpixel glyph edges from platform text rasterization can
// have one stray green-ish pixel but never a column of them.
func bulkRailPixels(tt *ui.Tester, title string) int {
	r, ok := tt.Find(title)
	if !ok {
		return 0
	}
	img := tt.Image()
	b := img.Bounds()
	sx := float32(b.Dx()) / 1280
	sy := float32(b.Dy()) / 800
	x0, x1 := int((r.X-4)*sx), int((r.X+30)*sx)
	y0, y1 := int(r.Y*sy), int((r.Y+r.H)*sy)
	matches := func(x, y int) bool {
		cr, cg, cb, _ := img.At(x, y).RGBA()
		rr, gg, bb := int(cr>>8), int(cg>>8), int(cb>>8)
		return absInt(rr-86) <= 6 && absInt(gg-108) <= 8 && absInt(bb-74) <= 6
	}
	count := 0
	for x := x0; x < x1; x++ {
		run, rail := 0, 0
		for y := y0; y < y1; y++ {
			if !matches(x, y) {
				if run >= 6 {
					rail += run
				}
				run = 0
				continue
			}
			run++
		}
		if run >= 6 {
			rail += run
		}
		count += rail
	}
	return count
}


// TestSingleClickSelectionClearsOnNotebookSwitchAndNewNote checks that a row
// chosen by one click does not stay selected when the open note changes from
// the rail or the New note action.
func TestSingleClickSelectionClearsOnNotebookSwitchAndNewNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	work := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(work); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	now := time.Now().UnixMilli()
	alpha := &models.Note{ParentID: work.ID, Title: "Alpha", Body: "older", CreatedTime: now - 2000, UpdatedTime: now - 2000}
	beta := &models.Note{ParentID: work.ID, Title: "Beta", Body: "newer", CreatedTime: now - 1000, UpdatedTime: now - 1000}
	for _, n := range []*models.Note{alpha, beta} {
		if err := svc.CreateNote(n); err != nil {
			t.Fatalf("CreateNote %s: %v", n.Title, err)
		}
	}
	app.reloadNotebooks()
	app.selectedNotebook = work.ID
	app.reloadNotes()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("initial note = %#v, want Beta", app.note)
	}

	// A plain click opens Alpha and seeds the list selection with that row.
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("click Alpha: %v", err)
	}
	tt.Frame()
	if app.note == nil || app.note.ID != alpha.ID {
		t.Fatalf("note after click = %#v, want Alpha", app.note)
	}
	if app.selection.Len() != 1 || !app.selection.Has(alpha.ID) {
		t.Fatalf("selection after plain click = %v, want Alpha", app.selectedIDs())
	}
	// One chosen row is not a bulk selection: no accent rail may paint on it.
	if got := bulkRailPixels(tt, "Alpha"); got > 0 {
		t.Fatalf("single chosen row painted %d bulk-rail pixels", got)
	}
	// The rail comes back only when a second row joins the selection.
	app.selection.Add(beta.ID)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if got := bulkRailPixels(tt, "Alpha"); got == 0 {
		t.Fatal("multi-row selection painted no bulk rail on its chosen rows")
	}
	app.selection.Clear()
	app.selection.Add(alpha.ID)
	tt.Frame()

	// Switch to All notes: Alpha is still visible there, but Beta is now open.
	click(t, tt, "Open notebooks")
	if err := tt.Click("All notes"); err != nil {
		t.Fatalf("click All notes: %v", err)
	}
	tt.Frame()
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("note after switching to All notes = %#v, want Beta", app.note)
	}
	if app.selection.Len() != 0 || app.selection.Has(alpha.ID) {
		t.Fatalf("stale selection after switching notebooks: %v", app.selectedIDs())
	}
	if tt.HasText("selected") {
		t.Fatalf("bulk bar still shows after switching notebooks; texts = %v", tt.Texts())
	}

	// The same applies after creating a new note from a single-clicked row.
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("click Alpha again: %v", err)
	}
	tt.Frame()
	if app.selection.Len() != 1 {
		t.Fatalf("selection before New note = %v, want Alpha", app.selectedIDs())
	}
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if app.note == nil || app.note.ID == alpha.ID {
		t.Fatalf("new note did not open: %#v", app.note)
	}
	if app.selection.Len() != 0 || app.selection.Has(alpha.ID) {
		t.Fatalf("stale selection after New note: %v", app.selectedIDs())
	}
}
