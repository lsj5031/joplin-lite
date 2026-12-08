package main

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestWorkspaceDragFeedback(t *testing.T) {
	app, _ := openNativeTestApp(t)
	source := regressionNotebook(t, app, "Inbox")
	target := regressionNotebook(t, app, "Fieldwork")
	n := addTestNote(t, app.svc, source.ID, "Field observations", "body")
	tag := &models.Tag{Title: "Research"}
	if err := app.svc.CreateTag(tag); err != nil {
		t.Fatal(err)
	}
	app.reloadNotebooks()
	app.reloadTags()
	app.selectedNotebook, app.railOpen = source.ID, true
	app.reloadNotes()
	app.conflictCount = 1
	tt := ui.NewTester(app.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.UseScreenReader()
	bounds := func(role ui.Role, name string) ui.Rect {
		t.Helper()
		info, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("no %v named %q", role, name)
		}
		return info.Bounds
	}
	src := bounds(ui.RoleListItem, n.Title)
	dst := bounds(ui.RoleTreeItem, target.Title)
	sx, sy := src.X+src.W/2, src.Y+src.H/2
	dx, dy := dst.X+dst.W/2, dst.Y+dst.H/2
	start := func() {
		tt.Press(sx, sy)
		tt.Move(sx+8, sy)
	}
	for _, name := range []string{tag.Title, "Conflicts", "All notes", source.Title} {
		r := bounds(ui.RoleTreeItem, name)
		x, y := r.X+r.W/2, r.Y+r.H/2
		start()
		tt.Move(x, y)
		if tt.HasText("Move to “" + name + "”") {
			t.Fatalf("%q offered an invalid move", name)
		}
		tt.Release(x, y)
		got, err := app.svc.GetNote(n.ID)
		if err != nil || got == nil || got.ParentID != source.ID || app.moveNotice != "" || app.saveErr != "" {
			t.Fatalf("drop on %q: note=%+v err=%v status=%q/%q", name, got, err, app.moveNotice, app.saveErr)
		}
	}

	// Count the title's dark glyph pixels in the source and in the same
	// rectangle translated with the pointer over an empty part of the list.
	titleRect := image.Rect(int(src.X+8), int(src.Y+4), int(sx), int(src.Y+src.H-4))
	ghostRect := titleRect.Add(image.Pt(0, 200))
	ink := func(r image.Rectangle) int {
		img, count := tt.Image(), 0
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if pixel := img.RGBAAt(x, y); pixel.R < 150 && pixel.G < 150 && pixel.B < 175 {
					count++
				}
			}
		}
		return count
	}
	tt.Move(sx, sy+200)
	sourceInk, blankInk := ink(titleRect), ink(ghostRect)
	start()
	tt.Move(sx, sy+200)
	if dim, ghost := ink(titleRect), ink(ghostRect); dim >= sourceInk || ghost < blankInk+20 {
		t.Fatalf("dragged title did not dim and follow pointer: source %d -> %d, copy %d -> %d", sourceInk, dim, blankInk, ghost)
	}
	tt.Move(dx, dy)
	const moveHint = "Move to “Fieldwork”"
	cue, ok := tt.Find(moveHint)
	ghost := image.Rect(int(dx-sx+src.X), int(dy-sy+src.Y), int(dx-sx+src.X+src.W), int(dy-sy+src.Y+src.H))
	if !ok || cue.X < dst.X || cue.X+cue.W > dst.X+dst.W+1 || cue.H <= 0 {
		t.Fatalf("missing or misplaced destination cue %+v for target %+v", cue, dst)
	}
	cueRect := image.Rect(int(cue.X), int(cue.Y), int(cue.X+cue.W), int(cue.Y+cue.H))
	if !cueRect.Intersect(ghost).Empty() {
		t.Fatalf("drag copy %v obscures destination cue %v", ghost, cueRect)
	}
	cueInk := ink(cueRect)
	tt.Key(0, ui.KeyEscape)
	tt.Release(dx, dy)
	if tt.HasText(moveHint) || app.moveNotice != "" || cueInk < ink(cueRect)+10 {
		t.Fatal("cancel left move feedback active")
	}
	start()
	tt.Move(dx, dy)
	tt.Release(dx, dy)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	msg := "Moved 1 note to “Fieldwork”"
	if !tt.HasText(msg) || !slices.Contains(tt.Announcements(), msg) {
		t.Fatal("completed move missing from visible or spoken feedback")
	}
	result := bounds(ui.RoleText, msg)
	if result.H <= 0 || result.Y+result.H > 800 || ink(image.Rect(int(result.X), int(result.Y), int(result.X+result.W), int(result.Y+result.H))) < 20 {
		t.Fatalf("move result did not paint inside the window: %+v", result)
	}
	// The result is the window's own toast: it closes by itself and takes the
	// undo it offered with it.
	tt.Advance(9 * time.Second)
	if tt.HasText(msg) {
		t.Fatal("move result survived its time")
	}
	if app.undoMove != nil {
		t.Fatal("undo survived the move result")
	}
	if app.moveNotice == "" {
		t.Fatal("the move no longer reports itself")
	}
}
