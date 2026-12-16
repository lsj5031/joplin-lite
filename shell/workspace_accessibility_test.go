package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

func tabToWorkspaceControl(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 80; i++ {
		if tt.Focused(label) {
			return
		}
		tt.Key(0, ui.KeyTab)
	}
	t.Fatalf("Tab did not reach %q", label)
}

func TestWorkspaceKeyboardSplittersAndRail(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprint(dark), func(t *testing.T) {
			app, db := openNativeTestApp(t)
			nb := &models.Folder{Title: "Keyboard notebook"}
			if err := service.New(db).CreateNotebook(nb); err != nil {
				t.Fatal(err)
			}
			app.reloadNotebooks()
			app.railOpen, app.dark = true, dark
			tt := ui.NewTester(app.view, 1800, 800)
			tabToWorkspaceControl(t, tt, nb.Title)
			tt.Key(0, ui.KeyEnter)
			if app.selectedNotebook != nb.ID {
				t.Fatal("Enter did not choose the focused notebook")
			}
			tabToWorkspaceControl(t, tt, "Notebook pane width")
			before := app.railW
			tt.Key(0, ui.KeyRight)
			if app.railW != before+10 {
				t.Fatalf("Right resized rail to %v, from %v", app.railW, before)
			}
			tt.Key(0, ui.KeyHome)
			if app.railW != railWidth {
				t.Fatalf("Home did not reset rail: %v", app.railW)
			}
			app.railW = railMinWidth
			tt.Frame()
			tt.Key(0, ui.KeyLeft)
			if app.railW != railMinWidth {
				t.Fatal("rail escaped its minimum")
			}
			tabToWorkspaceControl(t, tt, "Note list width")
			before = app.listW
			tt.Key(0, ui.KeyLeft)
			if app.listW != before-10 {
				t.Fatal("Left did not resize note list")
			}
			if dir := os.Getenv("WORKSPACE_CAPTURE_DIR"); dir != "" {
				capture(t, dir, fmt.Sprintf("workspace-keyboard-dark-%v", dark), tt)
			}
		})
	}
}

// TestWorkspaceNoteViewTopInsetMatchesSide checks the note card's one shared
// inset: the gap from the meta bar to the title equals the side inset, and the
// writing text starts on the title's left edge.
func TestWorkspaceNoteViewTopInsetMatchesSide(t *testing.T) {
	app, db := openNativeTestApp(t)
	n := addTestNote(t, service.New(db), "", "Inset fixture", "A body with one line.\n")
	app.showNote(n.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	title, ok := tt.Find("Note title")
	if !ok {
		t.Fatal("note title not in the frame")
	}
	pill, ok := tt.AccessByRole(ui.RoleButton, "Move note")
	if !ok {
		t.Fatal("notebook pill not in the frame")
	}
	pad := app.contentPadding()
	if gap := title.Y - (pill.Bounds.Y + pill.Bounds.H); math.Abs(float64(gap-pad)) > 1 {
		t.Fatalf("title top gap %v, side inset %v", gap, pad)
	}
	app.editing = true
	tt.Frame()
	body, ok := tt.Find("Note body")
	if !ok || math.Abs(float64(body.X-title.X)) > 1 {
		t.Fatalf("writing text left %v, title left %v", body.X, title.X)
	}
}

func TestWorkspaceWritingMeasureAtMinimumAndWideWidths(t *testing.T) {
	for _, width := range []int{900, 1800} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d-dark-%v", width, dark), func(t *testing.T) {
				app, db := openNativeTestApp(t)
				n := addTestNote(t, service.New(db), "", "Measure fixture", strings.Repeat("A readable writing measure. ", 60))
				app.showNote(n.ID)
				app.editing, app.narrowEditor, app.dark = true, true, dark
				tt := ui.NewTester(app.view, width, 600)
				tt.Frame()
				body, ok := tt.Find("Note body")
				if !ok || body.W < 300 || body.X < 0 || body.X+body.W > float32(width) {
					t.Fatalf("body outside usable window: %+v", body)
				}
				// The card supplies the side inset; the text area itself has no
				// horizontal padding, so its box is the writing measure.
				measure := body.W
				if measure > 700.5 {
					t.Fatalf("writing measure exceeds 700 DIP: %v", measure)
				}
				if width == 1800 && measure < 699.5 {
					t.Fatalf("wide writing measure did not reach cap: %v", measure)
				}
				if dir := os.Getenv("WORKSPACE_CAPTURE_DIR"); dir != "" {
					capture(t, dir, fmt.Sprintf("writing-%d-dark-%v", width, dark), tt)
				}
				tt.Key(ui.Cmd, ui.KeyE)
				if app.editing || !tt.HasText(strings.TrimSpace(n.Body)) {
					t.Fatalf("preview did not render the same note: editing=%v, texts=%q", app.editing, tt.Texts())
				}
				if dir := os.Getenv("WORKSPACE_CAPTURE_DIR"); dir != "" {
					capture(t, dir, fmt.Sprintf("reading-%d-dark-%v", width, dark), tt)
				}
			})
		}
	}
}

// TestWorkspaceReadingColumnCentered checks the note header, title, writing
// body and rendered preview sit in one 700 DIP column centered in the editor
// card, so the visible left and right gaps match instead of leaving a wide
// blank gutter on the right.
func TestWorkspaceReadingColumnCentered(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {900, 600}} {
		for _, dark := range []bool{false, true} {
			app, db := openNativeTestApp(t)
			app.railOpen = false
			n := addTestNote(t, service.New(db), "", "Centered fixture", "## Centered heading\n\nA short body.\n")
			app.showNote(n.ID)
			app.dark = dark
			app.narrowEditor = true
			tt := ui.NewTester(app.view, size[0], size[1])
			settle(tt)
			paneW := app.panes.editor
			paneX := cardGap
			if !app.narrow {
				paneX = cardGap + app.listW + cardGap
			}
			pad := app.contentPadding()
			contentX := paneX + 1 + pad
			contentW := paneW - 2 - 2*pad
			wantX := contentX + (contentW-contentMeasure)/2
			wantW := contentMeasure
			if contentW < contentMeasure {
				wantX, wantW = contentX, contentW
			}
			check := func(name string, r ui.Rect) {
				t.Helper()
				if math.Abs(float64(r.X-wantX)) > 1 || math.Abs(float64(r.W-wantW)) > 1 {
					t.Fatalf("%dx%d dark=%v %s: x %.1f w %.1f, want x %.1f w %.1f", size[0], size[1], dark, name, r.X, r.W, wantX, wantW)
				}
				left := r.X - contentX
				right := contentX + contentW - (r.X + r.W)
				if math.Abs(float64(left-right)) > 1 {
					t.Fatalf("%dx%d dark=%v %s: left gap %.1f, right gap %.1f", size[0], size[1], dark, name, left, right)
				}
			}
			title, ok := tt.Find("Note title")
			if !ok {
				t.Fatal("note title not in the frame")
			}
			check("title", title)
			app.editing = true
			tt.Frame()
			body, ok := tt.Find("Note body")
			if !ok {
				t.Fatal("note body not in the frame")
			}
			check("writing body", body)
			app.editing = false
			tt.Frame()
			heading, ok := tt.Find("Centered heading")
			if !ok {
				t.Fatal("preview heading not in the frame")
			}
			if math.Abs(float64(heading.X-wantX)) > 1 {
				t.Fatalf("%dx%d dark=%v preview heading left %.1f, want measure left %.1f", size[0], size[1], dark, heading.X, wantX)
			}
		}
	}
}

func TestWorkspaceAnnouncesStatusWithoutStreamingNoise(t *testing.T) {
	app, db := openNativeTestApp(t)
	n := addTestNote(t, service.New(db), "", "Status fixture", "Before")
	app.showNote(n.ID)
	app.editing = true
	st := &syncStatus{}
	app.be = &backend{db: db, cfg: &config.Config{SyncTarget: targetFolder}, status: st}
	t.Cleanup(func() {
		if app.syncPoll != nil {
			app.syncPoll.Stop()
		}
	})
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Announcements()
	expect := func(want string) {
		t.Helper()
		got := tt.Announcements()
		if !slices.Contains(got, want) {
			t.Fatalf("announcement %q missing from %q", want, got)
		}
		tt.Frame()
		if repeated := tt.Announcements(); len(repeated) != 0 {
			t.Fatalf("unchanged state repeated announcements: %q", repeated)
		}
	}
	click(t, tt, "Note body")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("After")
	tt.Key(ui.Cmd, ui.KeyS)
	expect("Note saved")
	app.saveErr = "Disk unavailable"
	tt.Frame()
	expect("Could not save: Disk unavailable")
	app.saveErr = ""
	tt.Frame()
	tt.Announcements()
	st.start()
	tt.Frame()
	expect("Syncing notes")
	st.progress("Downloading 1 of 99")
	tt.Frame()
	if got := tt.Announcements(); len(got) != 0 {
		t.Fatalf("sync progress was noisy: %q", got)
	}
	st.finish(errors.New("Denied"))
	tt.Frame()
	expect("Sync failed. Denied")
	st.finish(nil)
	tt.Frame()
	got := tt.Announcements()
	if len(got) != 1 || !strings.HasPrefix(got[0], "Synced ") {
		t.Fatalf("successful sync was not announced once: %q", got)
	}
	app.backupBusy = "Exporting 1 of 42"
	tt.Frame()
	expect("Import or export in progress")
	app.backupBusy = "Exporting 2 of 42"
	tt.Frame()
	if got := tt.Announcements(); len(got) != 0 {
		t.Fatalf("backup progress was noisy: %q", got)
	}
	app.backupBusy, app.backupNotice = "", "Exported 42 notes"
	tt.Frame()
	expect("Exported 42 notes")
	app.backupErr = "Could not import: invalid archive"
	tt.Frame()
	expect("Could not import: invalid archive")
	// A second edit/save still announces even if it occurs in the same minute.
	click(t, tt, "Note body")
	tt.Type(" another edit")
	tt.Key(ui.Cmd, ui.KeyS)
	expect("Note saved")
}

func TestWorkspaceSavedSearchTextScale(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.query = "tag:work"
	app.openSaveSearch()
	tt := ui.NewTester(app.view, 900, 600)
	before, ok := tt.Find("Save this search")
	if !ok {
		t.Fatal("saved search dialog did not open")
	}
	tt.SetPreferences(ui.Preferences{TextScale: 2, HighContrast: true})
	after, ok := tt.Find("Save this search")
	if !ok || after.H < before.H*1.8 {
		t.Fatalf("saved-search heading did not scale: %+v -> %+v", before, after)
	}
	tt.Type("Work filter")
	click(t, tt, "Save")
	if app.savedOpen || len(app.savedSearches) != 1 || app.savedSearches[0].Name != "Work filter" {
		t.Fatal("enlarged saved search dialog could not save")
	}
	click(t, tt, "Saved searches")
	if _, ok := tt.Find("Apply saved search Work filter"); !ok {
		t.Fatal("saved search menu lost its apply action at enlarged text size")
	}
	if dir := os.Getenv("WORKSPACE_CAPTURE_DIR"); dir != "" {
		capture(t, dir, "saved-search-enlarged", tt)
	}
	tt.Key(0, ui.KeyEscape)
	app.query = ""
	tt.Frame()
}

func TestWorkspaceEditorFloorAfterResizeAndDrag(t *testing.T) {
	app, db := openNativeTestApp(t)
	n := addTestNote(t, service.New(db), "", "Writing space", "A note with a to-do and both header actions.")
	app.showNote(n.ID)
	app.setTodo(true)
	app.editing, app.railOpen = true, true
	app.railW, app.listW = railMaxWidth, listMaxWidth
	tt := ui.NewTester(app.view, 1800, 800)
	tt.SetSize(1024, 600)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	body, ok := tt.Find("Note body")
	if !ok || body.W < 310 {
		t.Fatalf("text measure after resize: body=%+v padding=%v", body, app.contentPadding())
	}
	click(t, tt, "Note actions")
	if !app.noteMenuOpen {
		t.Fatal("narrowed card lost its overflow action")
	}
	tt.Key(0, ui.KeyEscape)
	click(t, tt, "Preview")
	if app.editing {
		t.Fatal("narrowed card lost its mode switch")
	}
	tt.SetSize(1800, 800)
	if app.panes.rail != railMaxWidth || app.panes.list != listMaxWidth {
		t.Fatalf("resizing overwrote preferred widths: %+v", app.panes)
	}
	app.listW = listMinWidth
	tt.SetSize(1024, 600)
	split, _ := tt.Find("Note list width")
	x := split.X + split.W/2
	tt.Press(x, 300)
	tt.Move(x+120, 300)
	tt.Release(x+120, 300)
	if app.panes.editor < minEditorWidth || app.listW <= listMinWidth || app.listW >= listMaxWidth {
		t.Fatalf("drag failed to stop at the editor floor: list=%v panes=%+v", app.listW, app.panes)
	}
}

func TestWorkspaceStatusAndDrawerAtEnlargedText(t *testing.T) {
	forceMacChrome(t)
	app, _ := openNativeTestApp(t)
	app.listW = listMinWidth
	app.saveErr = "Disk full while writing this note"
	tt := ui.NewTester(app.view, 1280, 600)
	setCaptureTitleBar(tt)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	errLine, ok := tt.Find(app.statusText())
	if !ok || errLine.H < 38 || errLine.Y+errLine.H > 600.1 {
		t.Fatalf("clipped save error: %+v", errLine)
	}
	state, _ := tt.Find("Local only")
	action, _ := tt.Find("Set up sync")
	if state.W < 100 || state.Y+state.H > action.Y || action.Y+action.H > errLine.Y {
		t.Fatalf("sync status needs its own line: state=%+v action=%+v error=%+v", state, action, errLine)
	}
	tt.SetSize(900, 600)
	click(t, tt, "Open notebooks")
	screen(tt)
	heading, ok := tt.Find("Notebooks")
	if !ok || heading.Y < 46 {
		t.Fatalf("drawer heading intersects titlebar: %+v", heading)
	}
}
