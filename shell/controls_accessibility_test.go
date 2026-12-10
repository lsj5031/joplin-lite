package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestPaletteRevealsActiveOption(t *testing.T) {
	app, _ := openNativeTestApp(t)
	for i := 0; i < 15; i++ {
		addTestNote(t, app.svc, "", fmt.Sprintf("Palette note %02d", i), "")
	}
	app.reloadNotes()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Advance(220 * time.Millisecond)
	input, ok := tt.AccessByRole(ui.RoleComboBox, "Command palette search")
	if !ok || !slices.Contains(input.Controls, "Palette results") {
		t.Fatalf("search does not control results: %+v", input)
	}
	// Keep the pointer over a result as keyboard selection scrolls beneath it.
	first, _ := tt.AccessByRole(ui.RoleOption, app.paletteEntries[0].title)
	tt.Move(first.Bounds.X+10, first.Bounds.Y+10)
	for i, entry := range app.paletteEntries {
		if i != 0 {
			tt.Key(0, ui.KeyDown)
		}
		opt, ok := tt.AccessByRole(ui.RoleOption, entry.title)
		if !ok || !opt.Selected || !opt.Focused || opt.Offscreen || opt.Bounds.H < 15 {
			t.Fatalf("option %d (%s) missing keyboard focus or visibility: %+v", i, entry.title, opt)
		}
		if entry.title == "New Notebook…" {
			tt.Key(0, ui.KeyEnter)
			if !app.notebookOpen || app.paletteOpen {
				t.Fatal("Enter did not activate the announced command")
			}
			return
		}
	}
	t.Fatal("fixture did not reach a command below the note results")
}

func TestSortAndTagMenusOwnAndReturnFocus(t *testing.T) {
	app, _ := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Menu fixture", "")
	tags := []*models.Tag{{Title: "Alpha"}, {Title: "Bravo"}}
	for _, tag := range tags {
		if err := app.svc.CreateTag(tag); err != nil {
			t.Fatal(err)
		}
	}
	app.reloadTags()
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	// The list's overflow control owns the sort popover now, so it is the
	// keyboard stop that opens and restores it.
	tabToWorkspaceControl(t, tt, "List options")
	tt.Key(0, ui.KeyEnter)
	check := func(role ui.Role, name string, on bool) {
		t.Helper()
		info, ok := tt.AccessByRole(role, name)
		if !ok || !info.Focused || info.Checked != on {
			t.Fatalf("unexpected focus or checked state for %q: %+v", name, info)
		}
	}
	check(ui.RoleMenuItemRadio, "Updated (newest)", true)
	tt.Key(0, ui.KeyDown)
	check(ui.RoleMenuItemRadio, "Updated (oldest)", false)
	tt.Key(0, ui.KeyEnter)
	if app.sortOpen || !tt.Focused("List options") {
		t.Fatal("sort did not restore focus after choosing an option")
	}
	tt.Key(0, ui.KeyEnter)
	check(ui.RoleMenuItemRadio, "Updated (oldest)", true)
	tt.Key(0, ui.KeyEscape)
	if app.sortOpen || !tt.Focused("List options") {
		t.Fatal("Escape did not return focus to List options")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyTab)
	if app.sortOpen || tt.Focused("List options") {
		t.Fatal("Tab did not dismiss List options and advance focus")
	}
	tabToWorkspaceControl(t, tt, "Note tags")
	tt.Key(0, ui.KeyEnter)
	check(ui.RoleMenuItemCheckBox, "Tag: Alpha", false)
	tt.Key(0, ui.KeyDown)
	check(ui.RoleMenuItemCheckBox, "Tag: Bravo", false)
	tt.Key(0, ui.KeySpace)
	check(ui.RoleMenuItemCheckBox, "Tag: Bravo", true)
	tt.Key(0, ui.KeyEscape)
	if app.tagMenuOpen || !tt.Focused("Note tags") {
		t.Fatal("Escape did not return focus to the populated tag opener")
	}
	tt.Key(0, ui.KeyEnter)
	check(ui.RoleMenuItemCheckBox, "Tag: Bravo", true)
	tt.Key(0, ui.KeyEnter)
	check(ui.RoleMenuItemCheckBox, "Tag: Bravo", false)
	tt.Key(0, ui.KeyEscape)
	if app.tagMenuOpen || !tt.Focused("Note tags") {
		t.Fatal("Escape did not return focus to the empty tag opener")
	}
}

func TestCreationFieldErrorsReadOnceAndClear(t *testing.T) {
	for _, kind := range []string{"tag", "notebook"} {
		t.Run(kind, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			tt := ui.NewTester(app.view, 1000, 600)
			tt.UseScreenReader()
			name := "Tag name"
			if kind == "tag" {
				app.openNewTag()
			} else {
				name = "Notebook name"
				app.openNewNotebook()
			}
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			message := "Give the " + kind + " a name."
			assertValidationAlert(t, tt, name, message)
			tt.Type("A new name")
			if field, _ := tt.AccessByRole(ui.RoleTextField, name); field.Invalid || len(field.ErrorMessage) != 0 || tt.HasText(message) {
				t.Fatal("editing did not clear the invalid state")
			}
		})
	}
}

func assertValidationAlert(t *testing.T, tt *ui.Tester, fieldName, message string) {
	t.Helper()
	tt.Frame()
	field, ok := tt.AccessByRole(ui.RoleTextField, fieldName)
	if !ok || !field.Invalid || !slices.Contains(field.ErrorMessage, message) || field.Description != message {
		t.Fatalf("missing validation on %q: %+v", fieldName, field)
	}
	if got := tt.Alerts(); !slices.Equal(got, []string{message}) {
		t.Fatalf("alerts=%q, want %q once", got, message)
	}
	tt.Frame()
	if got := tt.Alerts(); len(got) > 0 {
		t.Fatalf("alert repeated: %q", got)
	}
}
