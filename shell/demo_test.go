package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/service"
)

// TestCaptureDemo drives the real workspace through a short product tour and
// writes every frame, so ffmpeg can cut it into the native demo clip. It is
// opt-in like TestCaptureScreens: set CAPTURE_DIR to run it.
//
//	CAPTURE_DIR=../tmp/ui-audit go test -run TestCaptureDemo ./shell/
//	ffmpeg -y -framerate 30 -i ../tmp/ui-audit/demo/%04d.png \
//	  -c:v libx264 -pix_fmt yuv420p -crf 20 -movflags +faststart \
//	  ../tmp/ui-audit/native-workspace.mp4
const demoFPS = 30

// demo writes one PNG per frame at 30 frames a second, so holds and the few
// transitions a screen has read at real speed.
type demo struct {
	t        *testing.T
	tt       *ui.Tester
	dir      string
	n        int
	extraDir string
	extraN   int
}

func (d *demo) frame() {
	d.tt.Advance(time.Second / demoFPS)
	d.tt.Frame()
	d.n++
	img := d.tt.Image()
	f, err := os.Create(filepath.Join(d.dir, fmt.Sprintf("%04d.png", d.n)))
	if err != nil {
		d.t.Fatalf("create frame %d: %v", d.n, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		d.t.Fatalf("encode frame %d: %v", d.n, err)
	}
	if d.extraDir != "" {
		d.extraN++
		ef, err := os.Create(filepath.Join(d.extraDir, fmt.Sprintf("%04d.png", d.extraN)))
		if err != nil {
			d.t.Fatalf("create extra frame %d: %v", d.extraN, err)
		}
		defer ef.Close()
		if err := png.Encode(ef, img); err != nil {
			d.t.Fatalf("encode extra frame %d: %v", d.extraN, err)
		}
	}
}

// hold keeps the current screen for seconds.
func (d *demo) hold(seconds float64) {
	for i := int(seconds * demoFPS); i > 0; i-- {
		d.frame()
	}
}

// click presses the control showing or labeled s. The tour holds the frame
// before each action, so the tree is already settled; a Frame here would clear
// the label index the finder reads.
func (d *demo) click(s string) {
	if err := d.tt.Click(s); err != nil {
		d.t.Fatalf("click %s: %v", s, err)
	}
	d.tt.Frame()
}

// TestCaptureDemo renders the tour.
func TestCaptureDemo(t *testing.T) {
	root := captureDir(t)
	frames := filepath.Join(root, "demo")
	writingFrames := filepath.Join(root, "writing-demo")
	for _, p := range []string{frames, writingFrames} {
		if err := os.RemoveAll(p); err != nil {
			t.Fatalf("clear demo frames: %v", err)
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatalf("mkdir demo: %v", err)
		}
	}
	registerFonts()

	app, db := openNativeTestApp(t)
	svc := service.New(db)
	work, _, long := seedCaptures(t, svc)
	long.Title = "A slower Saturday"
	long.Body = "## Leave the afternoon open\n\nA walk by the water, a small notebook, and no particular hurry.\n\n### Take along\n\n- [x] A thermos of coffee\n- [ ] The book from the bedside table\n- [ ] Something to write with\n\n> Make room for the things you notice."
	if err := svc.UpdateNote(long); err != nil {
		t.Fatal(err)
	}
	app.reloadNotebooks()
	app.reloadTags()
	app.selectedNotebook = work.ID
	app.selectedID = long.ID
	app.reloadNotes()
	app.showNote(long.ID)

	tt := ui.NewTester(app.view, 1280, 800)
	tt.SetSize(1280, 800)
	setCaptureTitleBar(tt)
	d := &demo{t: t, tt: tt, dir: frames}
	d.hold(0.2)

	// Existing notes start in preview; show the editor and return to reading.
	d.hold(1.2)
	tt.Key(ui.Cmd, ui.KeyE)
	d.hold(1.8)
	tt.Key(ui.Cmd, ui.KeyE)
	d.hold(0.5)

	// Open the notebooks rail, browse all notes, and close the rail.
	d.click("Open notebooks")
	d.hold(1.0)
	d.click("All notes")
	d.hold(0.6)
	d.click("Close notebooks")
	d.hold(0.7)
	d.click("Meeting 12 Oct")
	d.hold(0.9)

	// Command palette (Cmd/Ctrl+P) and search.
	d.tt.Key(ui.Cmd, ui.KeyP)
	d.tt.Frame()
	d.hold(1.1)
	app.paletteOpen = false
	d.hold(0.3)

	// Search the vault and clear it.
	d.click("Search notes")
	for _, chunk := range []string{"re", "adi", "ng"} {
		tt.Type(chunk)
		d.hold(0.25)
	}
	d.hold(1.0)
	d.click("Clear search")
	d.hold(0.4)

	// Write a note: body first (the new note focuses it), then its title.
	d.extraDir = writingFrames
	d.hold(0.5)
	tt.Key(ui.Cmd, ui.KeyN)
	d.hold(0.5)
	tt.Type("## Along the waterfront")
	d.hold(0.35)
	tt.Type("\n\nTake the long way home.")
	d.hold(0.5)
	tt.Type("\n\n- Stop for coffee\n- Bring a book")
	d.hold(0.6)
	d.click("Note title")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Sunday plans")
	d.hold(0.9)
	tt.Key(ui.Cmd, ui.KeyE)
	d.hold(1.8)
	tt.Key(ui.Cmd, ui.KeyE)
	d.hold(0.5)
	d.extraDir = ""

	// The tag menu, then settings.
	d.click("Note tags")
	d.hold(1.2)
	d.click("Note tags")
	d.click("Settings")
	d.hold(1.8)
	d.click("Cancel")
	d.hold(0.4)

	// The narrow shell: list, drawer, editor.
	tt.SetSize(900, 640)
	app.narrowEditor = false
	d.hold(0.9)
	app.railOpen = true
	d.hold(1.3)
	d.click("Close notebooks")
	app.narrowEditor = true
	d.hold(1.3)
	tt.SetSize(1280, 800)
	app.narrowEditor = false
	d.hold(0.5)

	// Compare conflicting versions without discarding either one.
	app.selectedNotebook = conflictsRail
	app.reloadNotes()
	d.hold(0.4)
	d.click("Resolve conflict")
	d.hold(1.8)
	d.click("Cancel")

	// Finish in a quiet reading view, in both appearances.
	app.selectedNotebook = work.ID
	app.selectedID = long.ID
	app.reloadNotes()
	app.showNote(long.ID)
	app.editing = false
	app.dark = true
	d.hold(2.0)
	app.dark = false
	d.hold(1.5)

	t.Logf("demo: %d frames in %s (%.1fs at %d fps), writing: %d frames in %s (%.1fs)",
		d.n, frames, float64(d.n)/demoFPS, demoFPS,
		d.extraN, writingFrames, float64(d.extraN)/demoFPS)
}
