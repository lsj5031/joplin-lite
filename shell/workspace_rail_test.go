package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// newRailFixture seeds a branch with a child and opens the rail on it.
func newRailFixture(t *testing.T) (*nativeApp, *service.Service, *models.Folder, *models.Folder) {
	t.Helper()
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	work := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(work); err != nil {
		t.Fatal(err)
	}
	child := &models.Folder{Title: "2026", ParentID: work.ID}
	if err := svc.CreateNotebook(child); err != nil {
		t.Fatal(err)
	}
	app.reloadNotebooks()
	app.selectedNotebook = work.ID
	app.reloadNotes()
	app.railOpen = true
	return app, svc, work, child
}

// Browsing the tree with the arrow keys keeps a narrow drawer open: only a
// real choice, a click or Enter, leaves it.
func TestNarrowRailArrowsKeepTheDrawerOpen(t *testing.T) {
	app, _, work, _ := newRailFixture(t)
	app.narrow = true
	tt := ui.NewTester(app.view, 900, 700)
	tt.Frame()
	tabToWorkspaceControl(t, tt, work.Title)
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyUp, ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, key)
		tt.Frame()
		if !app.railOpen {
			t.Fatalf("%v closed the narrow drawer before a choice", key)
		}
		if app.selectedNotebook != work.ID {
			t.Fatalf("%v chose notebook %q", key, app.selectedNotebook)
		}
	}
}

// Left closes an open branch and Right opens it again, and neither changes the
// notebook chosen or closes the drawer.
func TestRailLeftRightOpenAndCloseBranches(t *testing.T) {
	app, _, work, _ := newRailFixture(t)
	app.narrow = true
	tt := ui.NewTester(app.view, 900, 700)
	tt.Frame()
	tabToWorkspaceControl(t, tt, work.Title)
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if app.railOutline.Open.Has(work.ID) {
		t.Fatal("Left did not close the branch")
	}
	if !app.railOpen || app.selectedNotebook != work.ID {
		t.Fatalf("Left changed the drawer or the notebook: open=%v notebook=%q", app.railOpen, app.selectedNotebook)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !app.railOutline.Open.Has(work.ID) {
		t.Fatal("Right did not open the branch")
	}
}

// Enter is a real choice: it selects the focused notebook and closes the
// narrow drawer.
func TestNarrowRailEnterChoosesAndCloses(t *testing.T) {
	app, _, work, child := newRailFixture(t)
	app.narrow = true
	tt := ui.NewTester(app.view, 900, 700)
	tt.Frame()
	tabToWorkspaceControl(t, tt, work.Title)
	// The arrows browse the tree; Enter chooses the row they reach.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.selectedNotebook != child.ID {
		t.Fatalf("Enter chose %q, want %q", app.selectedNotebook, child.ID)
	}
	if app.railOpen {
		t.Fatal("Enter did not close the narrow drawer")
	}
	if app.selectedNotebook == work.ID {
		t.Fatal("Enter left the parent notebook chosen")
	}
}

// Renaming a notebook starts from the rail's keyboard path and takes the
// focus in the row itself.
func TestRailRenameFromKeyboard(t *testing.T) {
	app, _, work, _ := newRailFixture(t)
	tt := ui.NewTester(app.view, 900, 700)
	tt.Frame()
	// F2 chooses the notebook selected; the key path is covered by the
	// shortcut test, and this one exercises the row's inline field.
	app.renameSelectedRail()
	tt.Frame()
	if app.inlineRenameKind != "notebook" || app.inlineRenameID != work.ID {
		t.Fatalf("F2 started rename %q of %q", app.inlineRenameKind, app.inlineRenameID)
	}
	if !tt.Focused("Inline rename") {
		t.Fatal("the inline rename field did not take the focus")
	}
	app.inlineRenameTitle = "Archive"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	nb := app.notebookByID(work.ID)
	if nb == nil || nb.Title != "Archive" {
		t.Fatalf("rename left notebook %+v", nb)
	}
}
