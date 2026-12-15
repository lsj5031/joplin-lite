//go:build uicheck

package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// TestUIInteractionStress drives the window the way a person does: rapid switching,
// a hover left mid-animation, a drag across rows, a dialog over a scrolled
// list, three window sizes, a keyboard-only pass, and the menu and palette
// keys. It reports the numbers it measured and fails only on a lost state.
func TestUIInteractionStress(t *testing.T) {
	app, db := openNativeTestApp(t)
	defer func() { _ = db.Close() }()
	svc := service.New(db)
	work, _, long := seedCaptures(t, svc)
	for i := 0; i < 40; i++ {
		n := &models.Note{ParentID: work.ID, Title: fmt.Sprintf("Interact %02d", i), Body: "row"}
		if err := svc.CreateNote(n); err != nil {
			t.Fatalf("CreateNote: %v", err)
		}
	}
	app.reloadNotebooks()
	app.reloadTags()
	app.selectedNotebook = work.ID
	app.reloadNotes()
	app.showNote(long.ID)
	app.editing = false
	tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)})
	tt.Frame()
	tt.Advance(1200 * time.Millisecond)
	tt.Frame()

	// Rapid switching: the last click wins, and the editor shows that note.
	nodes := uiNodes(t, tt)
	clicked := 0
	var last string
	for i := 0; i < 6 && i < len(app.notes); i++ {
		id := app.notes[i].ID
		var row *uiNode
		for k := range nodes {
			if nodes[k].Key == id && nodes[k].H >= 30 {
				row = &nodes[k]
				break
			}
		}
		if row == nil {
			continue
		}
		tt.ClickAt(row.X+row.W/2, row.Y+row.H/2)
		tt.Frame()
		clicked++
		last = id
		nodes = uiNodes(t, tt)
	}
	if clicked < 2 || app.selectedID != last || app.note == nil || app.note.ID != last {
		t.Fatalf("rapid switching: clicked %d, selected %q, last %q, note %+v", clicked, app.selectedID, last, app.note)
	}
	t.Logf("rapid switching: %d clicks, final %q", clicked, last)

	// Hover then leave mid-animation: the row returns to its rest pixels.
	nodes = uiNodes(t, tt)
	var row uiNode
	for _, n := range nodes {
		if n.H == rowHeight && n.W > 200 && n.Y > 100 && n.Y < 400 && n.Key != app.selectedID {
			row = n
			break
		}
	}
	if row.ID != 0 {
		rest := uiHashRect(tt.Image(), 1, row.X, row.Y, row.W, row.H)
		tt.Move(row.X+row.W/2, row.Y+row.H/2)
		tt.Advance(80 * time.Millisecond)
		tt.Frame()
		tt.Move(2, 2)
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		after := uiNodes(t, tt)
		if n, ok := uiFindSame(after, row); ok {
			got := uiHashRect(tt.Image(), 1, n.X, n.Y, n.W, n.H)
			if got != rest {
				t.Fatalf("hover leave: row pixels changed from rest (%s -> %s)", rest, got)
			}
			if n.Hovered {
				t.Fatal("hover leave: row still hovered")
			}
		}
		t.Logf("hover leave: row %s returned to rest", uiName(row))
	}

	// Drag across rows: no panic, and every row keeps its height.
	nodes = uiNodes(t, tt)
	var rows []uiNode
	for _, n := range nodes {
		if n.H == rowHeight && n.W > 200 && n.Y > 100 && n.Y < 500 {
			rows = append(rows, n)
		}
	}
	if len(rows) >= 3 {
		noteIDs := map[string]bool{}
		for _, n := range app.notes {
			noteIDs[n.ID] = true
		}
		tt.Press(rows[0].X+rows[0].W/2, rows[0].Y+rows[0].H/2)
		tt.Move(rows[2].X+rows[2].W/2, rows[2].Y+rows[2].H/2)
		tt.Release(rows[2].X+rows[2].W/2, rows[2].Y+rows[2].H/2)
		tt.Frame()
		for _, n := range uiNodes(t, tt) {
			if noteIDs[n.Key] && n.H > 0 && n.H != rowHeight {
				t.Fatalf("drag: row %s height %s", uiName(n), uiFmt(n.H))
			}
		}
		t.Logf("drag: %d rows, heights stayed %s", len(rows), uiFmt(rowHeight))
	}

	// A dialog over a scrolled list: closing it keeps the list's place.
	tt.Wheel(150, 400, 0, 500)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	before := app.listScroll.Y
	app.openSettings()
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("dialog: Escape did not close settings")
	}
	if d := app.listScroll.Y - before; d < -1 || d > 1 {
		t.Fatalf("dialog: list scroll moved from %s to %s", uiFmt(before), uiFmt(app.listScroll.Y))
	}
	t.Logf("dialog over scroll: list stayed at %s", uiFmt(before))

	// Three window sizes: no negative box, no lost pane.
	for _, size := range []struct {
		name string
		w, h int
	}{{"1600x1000", 1600, 1000}, {"900x600", 900, 600}, {"900x400", 900, 400}} {
		tt.SetSize(size.w, size.h)
		tt.Frame()
		for _, n := range uiNodes(t, tt) {
			if !uiShown(n) || n.Overlay {
				continue
			}
			if n.W < -0.5 || n.H < -0.5 || n.X < -1 || n.Y < -1 {
				t.Fatalf("%s: %s has box %s,%s %sx%s", size.name, uiName(n), uiFmt(n.X), uiFmt(n.Y), uiFmt(n.W), uiFmt(n.H))
			}
		}
		t.Logf("resize %s: panes list=%s editor=%s", size.name, uiFmt(app.panes.list), uiFmt(app.panes.editor))
	}
	tt.SetSize(1280, 800)
	tt.Frame()

	// Keyboard-only pass: focus moves, paints a ring, and never traps.
	seen := map[uint64]bool{}
	stuck := 0
	lastFocus := uint64(0)
	for i := 0; i < 40; i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		var focused *uiNode
		nodes = uiNodes(t, tt)
		for k := range nodes {
			if nodes[k].Focused {
				focused = &nodes[k]
				break
			}
		}
		if focused == nil {
			t.Fatalf("keyboard: Tab %d left no focused node", i+1)
		}
		if !focused.FocusVisible && !focused.Ring {
			t.Fatalf("keyboard: Tab %d focused %s with no ring", i+1, uiName(*focused))
		}
		seen[focused.ID] = true
		if focused.ID == lastFocus {
			stuck++
			if stuck > 3 {
				t.Fatalf("keyboard: focus trapped on %s", uiName(*focused))
			}
		} else {
			stuck = 0
		}
		lastFocus = focused.ID
	}
	if len(seen) < 5 {
		t.Fatalf("keyboard: only %d focus stops", len(seen))
	}
	t.Logf("keyboard: 40 Tabs, %d stops, no trap", len(seen))

	// Menu keys: Down then Enter chooses, Escape closes.
	tt.Click("List options")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.sortOpen {
		t.Fatal("menu: Enter did not close the list menu")
	}
	tt.Click("Note actions")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.noteMenuOpen {
		t.Fatal("menu: Escape did not close the note menu")
	}
	t.Log("menu: Down/Enter and Escape closed both menus")

	// Palette keys: type, Down, Enter opens the chosen command.
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	tt.Type("settings")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !app.settingsOpen {
		t.Fatal("palette: Enter did not open Settings")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	t.Log("palette: typed, Down, Enter opened Settings")
}
