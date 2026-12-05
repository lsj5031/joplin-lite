package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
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
