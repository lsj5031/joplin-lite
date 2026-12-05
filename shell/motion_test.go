package main

import (
	"bytes"
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/service"
)

// Sample just the named surface. Cursor, hover and backdrop changes elsewhere
// in the workspace cannot pass a check for the panel's entrance.
func motionPixels(tt *ui.Tester, r ui.Rect) []byte {
	crop := image.NewRGBA(image.Rect(0, 0, int(r.W), int(r.H)))
	draw.Draw(crop, crop.Bounds(), tt.Image(), image.Pt(int(r.X), int(r.Y)), draw.Src)
	return crop.Pix
}

func TestSurfaceEntrancesReplayAndSettle(t *testing.T) {
	for _, tc := range []struct {
		name, label string
		width       int
		open        func(*nativeApp) *bool
	}{
		{"modal", "Delete note?", 1200, func(a *nativeApp) *bool { return &a.confirmDelete }},
		{"popover", "Title A-Z", 1200, func(a *nativeApp) *bool { return &a.sortOpen }},
		{"drawer", "Set up sync", 640, func(a *nativeApp) *bool { return &a.railOpen }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			open := tc.open(app)
			*open = true
			tt := ui.NewTesterWith(app.view, tc.width, 720, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			r, ok := tt.Find(tc.label)
			if !ok || r.W < 1 || r.H < 1 || tt.FramePending() {
				t.Fatalf("reduced-motion opening did not settle immediately at %v", r)
			}
			steady := motionPixels(tt, r)
			tt.SetPreferences(ui.Preferences{})
			if !bytes.Equal(steady, motionPixels(tt, r)) {
				t.Fatal("changing preferences restarted the open surface")
			}
			for i := 0; i < 2; i++ {
				tt.Key(0, ui.KeyEscape)
				if *open {
					t.Fatal("Escape did not dismiss the surface")
				}
				*open = true
				tt.Frame()
				start := motionPixels(tt, r)
				tt.Advance(65 * time.Millisecond)
				mid := motionPixels(tt, r)
				if bytes.Equal(start, mid) || bytes.Equal(mid, steady) {
					t.Fatalf("opening %d did not draw an intermediate panel", i+1)
				}
				tt.Advance(240 * time.Millisecond)
				if !bytes.Equal(steady, motionPixels(tt, r)) || tt.FramePending() {
					t.Fatalf("opening %d did not settle to the reduced-motion panel", i+1)
				}
			}
		})
	}
}

// TestEditorModeSubstitutesInPlace checks the primary reader/writer switch:
// the outgoing body leaves and the destination is drawn while its entrance
// completes, rather than the whole pane blinking.
func TestEditorModeSubstitutesInPlace(t *testing.T) {
	app, db := openNativeTestApp(t)
	addTestNote(t, service.New(db), "", "Seed", "# Read this body")
	app = newNativeApp(db)
	app.editing = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Advance(240 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyE)
	if app.editing {
		t.Fatal("Cmd+E did not switch to preview")
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "Edit"); !ok || !tt.HasText("Read this body") {
		t.Fatal("preview is not usable during its entrance")
	}
	r, ok := tt.Find("Read this body")
	if !ok || r.W < 1 || r.H < 1 {
		t.Fatalf("preview heading missing: %v", r)
	}
	start := motionPixels(tt, r)
	tt.Advance(65 * time.Millisecond)
	mid := motionPixels(tt, r)
	tt.Advance(240 * time.Millisecond)
	if bytes.Equal(start, mid) || bytes.Equal(mid, motionPixels(tt, r)) {
		t.Fatal("the preview heading did not visibly crossfade")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Edit"); !ok || !tt.HasText("Read this body") {
		t.Fatal("preview did not settle")
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if !app.editing {
		t.Fatal("Cmd+E did not switch back to editing")
	}
	tt.Advance(240 * time.Millisecond)
	if !tt.Focused("Note body") {
		t.Fatal("editor did not become focused after settling")
	}
}

func TestNarrowPaneCrossfadeAndInstantAskReturn(t *testing.T) {
	app, _ := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Seed", "# Reader heading")
	app.showNote(note.ID)
	app.narrowEditor, app.editing = true, false
	tt := ui.NewTester(app.view, 640, 720)
	r, ok := tt.Find("Reader heading")
	if !ok || r.W < 1 || r.H < 1 {
		t.Fatalf("reader heading missing at %v", r)
	}
	steady := motionPixels(tt, r)
	for _, reduced := range []bool{false, true} {
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		if tt.FramePending() {
			t.Fatalf("changing ReduceMotion to %v animated a resting pane", reduced)
		}
		app.narrowEditor = false
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		app.narrowEditor = true
		tt.Frame()
		start := motionPixels(tt, r)
		tt.Advance(65 * time.Millisecond)
		mid := motionPixels(tt, r)
		if bytes.Equal(start, steady) != reduced || bytes.Equal(mid, steady) != reduced || bytes.Equal(start, mid) != reduced {
			t.Fatalf("wrong rendered pane fade with ReduceMotion=%v", reduced)
		}
		tt.Advance(240 * time.Millisecond)
		if !bytes.Equal(steady, motionPixels(tt, r)) {
			t.Fatal("returning to the reader changed its settled appearance")
		}
	}
	tt.SetPreferences(ui.Preferences{})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	if !tt.Focused("Question") {
		t.Fatal("Ask did not take keyboard input immediately")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	if app.ask.open || !bytes.Equal(steady, motionPixels(tt, r)) {
		t.Fatal("closing Ask did not immediately restore the reader")
	}
}

func TestNoteSelectionFadeOnlyRepaints(t *testing.T) {
	app, _ := openNativeTestApp(t)
	first := addTestNote(t, app.svc, "", "First", "First body")
	second := addTestNote(t, app.svc, "", "Second", "Second body")
	app.reloadNotes()
	app.showNote(first.ID)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		app.view(c)
	}, 1280, 800)
	builds = 0
	app.showNote(second.ID)
	tt.Frame()
	tt.Advance(180 * time.Millisecond)
	if builds != 1 || !tt.HasText(second.Body) {
		t.Fatalf("opening the next note should build its preview once, got %d builds", builds)
	}
}
