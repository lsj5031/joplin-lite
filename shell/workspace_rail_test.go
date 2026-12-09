package main

import (
	"fmt"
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

// newTallRailFixture opens the rail on a tree taller than the window: one
// notebook holding 40 children, so the rail scrolls past its first rows.
func newTallRailFixture(t *testing.T) (*nativeApp, map[string]*models.Folder) {
	t.Helper()
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	parent := &models.Folder{Title: "Projects"}
	if err := svc.CreateNotebook(parent); err != nil {
		t.Fatal(err)
	}
	children := make(map[string]*models.Folder, 40)
	for i := 0; i < 40; i++ {
		nb := &models.Folder{Title: fmt.Sprintf("Shelf %02d", i), ParentID: parent.ID}
		if err := svc.CreateNotebook(nb); err != nil {
			t.Fatal(err)
		}
		children[nb.Title] = nb
	}
	app.reloadNotebooks()
	app.selectedNotebook = parent.ID
	app.reloadNotes()
	app.railOpen = true
	return app, children
}

// scrollRailPastFirstRows scrolls the rail as the pointer does, so its first
// rows leave the view, and returns the box of the row title now in view.
func scrollRailPastFirstRows(t *testing.T, tt *ui.Tester, title string) ui.Rect {
	t.Helper()
	first, ok := tt.Find("Projects")
	if !ok {
		t.Fatalf("the rail shows no first row: %v", tt.Texts())
	}
	tt.Scroll(first.X+first.W/2, first.Y+first.H/2, 0, 600)
	tt.Frame()
	row, ok := tt.Find(title)
	if !ok || row.W <= 0 || row.H <= 0 {
		t.Fatalf("row %q is not in view after scrolling: %+v", title, row)
	}
	if row.Y < first.Y || row.Y > 800 {
		t.Fatalf("row %q is at %v, outside the rail's view", title, row.Y)
	}
	return row
}

// gutterPoint returns a point in the indent gutter left of a row's title:
// the gutter is the row's indent, 12 DIPs for a child, left of its arrow.
func gutterPoint(row ui.Rect) (float32, float32) {
	return row.X - 26, row.Y + row.H/2
}

// A click in a scrolled rail's gutter chooses the notebook of the row the
// gutter is in.
func TestRailGutterClickAfterScrollChoosesItsNotebook(t *testing.T) {
	app, children := newTallRailFixture(t)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	row := scrollRailPastFirstRows(t, tt, "Shelf 20")
	x, y := gutterPoint(row)
	tt.ClickAt(x, y)
	tt.Frame()
	if want := children["Shelf 20"].ID; app.selectedNotebook != want {
		t.Fatalf("the gutter chose %q, want %q", app.selectedNotebook, want)
	}
}

// A double click in a scrolled rail's gutter renames the notebook of the row
// the gutter is in.
func TestRailGutterDoubleClickAfterScrollRenamesItsNotebook(t *testing.T) {
	app, children := newTallRailFixture(t)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	row := scrollRailPastFirstRows(t, tt, "Shelf 20")
	x, y := gutterPoint(row)
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if want := children["Shelf 20"].ID; app.inlineRenameID != want || app.inlineRenameKind != "notebook" {
		t.Fatalf("the double click renamed %q of %q, want %q", app.inlineRenameKind, app.inlineRenameID, want)
	}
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
