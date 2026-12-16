package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// TestTooltipPlacementAndClamp checks the tooltip rules on the real app
// surfaces: a tooltip sits below its anchor when there is room, flips above a
// bottom-anchored footer without covering it, stays inside the window, and a
// long snippet stays a readable multi-line tooltip within a bounded height.
func TestTooltipPlacementAndClamp(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {900, 634}} {
		for _, dark := range []bool{false, true} {
			app, db := openNativeTestApp(t)
			app.dark = dark
			applyPalette(dark)
			folder := &models.Folder{Title: "Work"}
			if err := app.svc.CreateNotebook(folder); err != nil {
				t.Fatalf("CreateNotebook: %v", err)
			}
			title := strings.Repeat("A very long note title that has to truncate in the note list at this window width so its hover opens a tooltip. ", 3)
			body := "needle The harbour decision was recorded with enough detail for a normal paragraph to wrap over several lines in the hover tooltip without clipping its end."
			note := addTestNote(t, app.svc, folder.ID, title, body)
			app.reloadNotebooks()
			app.query = "needle"
			app.reloadNotes()
			app.showNote(note.ID)
			app.title, app.body = note.Title, note.Body
			now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)
			tt := ui.NewTesterWith(app.view, size[0], size[1], ui.TesterOptions{Now: now})
			tt.Frame()
			tt.Advance(240 * time.Millisecond)
			tt.Frame()

			checks := []struct {
				name string
				tip  func(string) bool
				// below is true when the anchor has room below it and the tip
				// must sit under it; false when it must flip above (footer).
				below bool
				maxH  float32
			}{
				{"title", func(s string) bool { return s == title }, true, 0},
				{"snippet", func(s string) bool { return strings.Contains(s, "needle The harbour decision") }, true, 64 * 4},
				{"footer", func(s string) bool { return strings.HasPrefix(s, "Local only") }, false, 0},
			}
			for _, tc := range checks {
				var anchor ui.AccessInfo
				found := false
				for _, a := range tt.AccessAll() {
					if a.Description != "" && tc.tip(a.Description) && a.Bounds.W > 0 && a.Bounds.H > 0 {
						anchor, found = a, true
						break
					}
				}
				if !found {
					t.Fatalf("%dx%d: no %s tooltip anchor", size[0], size[1], tc.name)
				}
				tt.Move(anchor.Bounds.X+anchor.Bounds.W/2, anchor.Bounds.Y+anchor.Bounds.H/2)
				tt.Frame()
				tt.Advance(700 * time.Millisecond)
				tt.Frame()
				var tip ui.AccessInfo
				hasTip := false
				for _, a := range tt.AccessAll() {
					if a.Role == ui.RoleTooltip && a.Bounds.W > 0 && a.Bounds.H > 0 {
						tip, hasTip = a, true
						break
					}
				}
				if !hasTip {
					t.Fatalf("%dx%d: no %s tooltip shown for %q", size[0], size[1], tc.name, anchor.Description)
				}
				if tip.Bounds.X < -0.5 || tip.Bounds.Y < -0.5 || tip.Bounds.X+tip.Bounds.W > float32(size[0])+0.5 || tip.Bounds.Y+tip.Bounds.H > float32(size[1])+0.5 {
					t.Errorf("%dx%d %s: tooltip %v..%v x %v..%v is outside the window", size[0], size[1], tc.name, tip.Bounds.X, tip.Bounds.X+tip.Bounds.W, tip.Bounds.Y, tip.Bounds.Y+tip.Bounds.H)
				}
				if tc.below {
					if tip.Bounds.Y < anchor.Bounds.Y+anchor.Bounds.H-0.5 {
						t.Errorf("%dx%d %s: tooltip top %v covers anchor bottom %v (anchor %v..%v, tip %v..%v)", size[0], size[1], tc.name, tip.Bounds.Y, anchor.Bounds.Y+anchor.Bounds.H, anchor.Bounds.Y, anchor.Bounds.Y+anchor.Bounds.H, tip.Bounds.Y, tip.Bounds.Y+tip.Bounds.H)
					}
				} else if tip.Bounds.Y+tip.Bounds.H > anchor.Bounds.Y+0.5 {
					t.Errorf("%dx%d %s: footer tooltip bottom %v covers anchor top %v (anchor %v..%v, tip %v..%v)", size[0], size[1], tc.name, tip.Bounds.Y+tip.Bounds.H, anchor.Bounds.Y, anchor.Bounds.Y, anchor.Bounds.Y+anchor.Bounds.H, tip.Bounds.Y, tip.Bounds.Y+tip.Bounds.H)
				}
				if tc.maxH > 0 && tip.Bounds.H > tc.maxH+0.5 {
					t.Errorf("%dx%d %s: tooltip height %v exceeds %v", size[0], size[1], tc.name, tip.Bounds.H, tc.maxH)
				}
				if tc.name == "snippet" {
					if strings.Contains(tip.Name, "…") || !strings.Contains(tip.Name, "without clipping its end.") {
						t.Errorf("%dx%d snippet tooltip clipped a normal paragraph: %q", size[0], size[1], tip.Name)
					}
					if tip.Bounds.H < 32 {
						t.Errorf("%dx%d snippet tooltip is one line (%v high), want a readable multi-line tooltip", size[0], size[1], tip.Bounds.H)
					}
				}
				tt.Move(1, 1)
				tt.Frame()
				tt.Advance(50 * time.Millisecond)
				tt.Frame()
			}

			// The notebook rail lives in the drawer; open it and hover a row.
			click(t, tt, "Open notebooks")
			tt.Frame()
			tt.Advance(240 * time.Millisecond)
			tt.Frame()
			rail, found := tt.Find("Work")
			if !found || rail.W <= 0 || rail.H <= 0 {
				t.Fatalf("%dx%d: no rail tooltip anchor", size[0], size[1])
			}
			tt.Move(rail.X+rail.W/2, rail.Y+rail.H/2)
			tt.Frame()
			tt.Advance(700 * time.Millisecond)
			tt.Frame()
			var tip ui.AccessInfo
			hasTip := false
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleTooltip && a.Bounds.W > 0 && a.Bounds.H > 0 {
					tip, hasTip = a, true
					break
				}
			}
			if !hasTip {
				t.Fatalf("%dx%d: no rail tooltip shown", size[0], size[1])
			}
			if tip.Bounds.Y < rail.Y+rail.H-0.5 {
				t.Errorf("%dx%d rail: tooltip top %v covers anchor bottom %v", size[0], size[1], tip.Bounds.Y, rail.Y+rail.H)
			}
			if tip.Bounds.X < -0.5 || tip.Bounds.Y < -0.5 || tip.Bounds.X+tip.Bounds.W > float32(size[0])+0.5 || tip.Bounds.Y+tip.Bounds.H > float32(size[1])+0.5 {
				t.Errorf("%dx%d rail: tooltip %v..%v x %v..%v is outside the window", size[0], size[1], tip.Bounds.X, tip.Bounds.X+tip.Bounds.W, tip.Bounds.Y, tip.Bounds.Y+tip.Bounds.H)
			}
			_ = db.Close()
		}
	}
}

// TestTooltipClampsVeryLongSnippet checks that a passage past a normal
// paragraph is clamped to a bounded, readable multi-line tooltip instead of
// growing taller than the window.
func TestTooltipClampsVeryLongSnippet(t *testing.T) {
	app, _ := openNativeTestApp(t)
	body := "clamp " + strings.Repeat("ＡＢＣＤＥＦＧＨＩＪ", 80)
	addTestNote(t, app.svc, "", "Very long passage", body)
	app.reloadNotebooks()
	app.query = "clamp"
	app.reloadNotes()
	app.note = nil
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)
	tt := ui.NewTesterWith(app.view, 900, 634, ui.TesterOptions{Now: now})
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	var anchor ui.AccessInfo
	found := false
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Description, "ＡＢ") && a.Bounds.W > 0 {
			anchor, found = a, true
			break
		}
	}
	if !found {
		t.Fatal("no long snippet tooltip anchor")
	}
	tt.Move(anchor.Bounds.X+anchor.Bounds.W/2, anchor.Bounds.Y+anchor.Bounds.H/2)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	var tip ui.AccessInfo
	hasTip := false
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTooltip && a.Bounds.W > 0 && a.Bounds.H > 0 {
			tip, hasTip = a, true
			break
		}
	}
	if !hasTip {
		t.Fatal("no long snippet tooltip shown")
	}
	if tip.Bounds.H > 64*4+0.5 {
		t.Errorf("long snippet tooltip height %v exceeds the sensible limit %v", tip.Bounds.H, float32(64*4))
	}
	if tip.Bounds.H < 120 {
		t.Errorf("long snippet tooltip is only %v high; want a readable multi-line block", tip.Bounds.H)
	}
	if tip.Bounds.X < -0.5 || tip.Bounds.Y < -0.5 || tip.Bounds.X+tip.Bounds.W > 900.5 || tip.Bounds.Y+tip.Bounds.H > 634.5 {
		t.Errorf("long snippet tooltip is outside the window: %v", tip.Bounds)
	}
}
