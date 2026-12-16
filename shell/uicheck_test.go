//go:build uicheck

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
	jsync "github.com/lsj5031/joplin-lite/internal/sync"
	"github.com/lsj5031/joplin-lite/service"
)

// TestUICheck is the UI check harness: it lays out the app's own views at
// every size and theme, reads the layout tree MyGO exports under the uicheck
// build tag, runs the rules of uicheck-rules.md over it and writes
// tmp/uicheck/report.md, one image per state, a contact sheet per size and
// the pixel differences against the last accepted baseline.
//
//	bash shell/uicheck.sh            # full sweep
//	bash shell/uicheck.sh --fast     # layout tree only, no images
//	bash shell/uicheck.sh --update   # accept the images as the baseline
func TestUICheck(t *testing.T) {
	dir := os.Getenv("UICHECK_DIR")
	if dir == "" {
		t.Skip("set UICHECK_DIR to run the UI check")
	}
	fast := os.Getenv("UICHECK_FAST") == "1"
	update := os.Getenv("UICHECK_UPDATE") == "1"
	registerFonts()

	sizes := []struct {
		name string
		w, h int
	}{{"900x634", 900, 634}, {"1280x800", 1280, 800}, {"1600x1000", 1600, 1000}}
	themes := []string{"light", "dark"}

	var trees []uiTree
	for _, st := range uiStates {
		st := st
		t.Run(st.name, func(t *testing.T) {
			app, db := openNativeTestApp(t)
			defer func() { _ = db.Close() }()
			svc := service.New(db)
			// A fixed clock keeps two runs of the same screen identical:
			// the note list and the footer print times.
			tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{
				Now: time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local),
			})
			st.build(t, app, svc, tt)
			uiStableNotes(app)
			for _, size := range sizes {
				for _, theme := range themes {
					tt.SetSize(size.w, size.h)
					app.dark = theme == "dark"
					applyPalette(app.dark)
					if app.settingsOpen {
						app.settings.Dark = app.dark
					}
					tt.Frame()
					// Dialogs and panels fade and rise in; settle them so the
					// tree and the image are the screen a person sees. The
					// scroll that brings a chosen row into view runs longer
					// than a fade, and a half-finished one shows a different
					// number of rows on every run.
					tt.Advance(1200 * time.Millisecond)
					tt.Frame()
					scale := float64(designPreferences.TextScale)
					if scale <= 0 {
						scale = 1
					}
					tree := uiTree{
						View: st.name, Size: size.name, Theme: theme,
						Width: float32(size.w), Height: float32(size.h), Scale: scale,
						Nodes: uiNodes(t, tt),
					}
					trees = append(trees, tree)
					if fast {
						continue
					}
					img := tt.Image()
					path := filepath.Join(dir, size.name, theme, st.name+".png")
					if err := writePNG(path, img); err != nil {
						t.Fatalf("write %s: %v", path, err)
					}
					if err := uiDiff(dir, size.name, theme, st.name, img, update); err != nil {
						t.Fatalf("diff %s: %v", path, err)
					}
				}
			}
			app.dark = false
			applyPalette(false)
		})
	}

	tokens := uiThemeTokens(t)
	// The live pass drives each view through its other states; --fast leaves
	// it out so the quick run stays quick.
	var probes []uiProbe
	if !fast {
		probes = uiRunProbes(t)
	}
	result := runUIRules(trees, tokens, probes)
	if err := writeUIReport(dir, trees, tokens, probes, result, fast); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if !fast {
		if err := writeSheets(dir, uiStateNames(), sizes, themes); err != nil {
			t.Fatalf("write contact sheets: %v", err)
		}
	}
	counts := map[string]int{}
	for _, f := range result.Findings {
		counts[f.Severity]++
	}
	t.Logf("uicheck: %d trees, E=%d W=%d I=%d unmeasured=%d",
		len(trees), counts["E"], counts["W"], counts["I"], len(result.Unmeasured))
}

// uiNodes reads the last frame's layout tree as the harness's own shape.
func uiNodes(t *testing.T, tt *ui.Tester) []uiNode {
	t.Helper()
	raw, err := json.Marshal(tt.DebugTree())
	if err != nil {
		t.Fatalf("marshal tree: %v", err)
	}
	var nodes []uiNode
	if err := json.Unmarshal(raw, &nodes); err != nil {
		t.Fatalf("unmarshal tree: %v", err)
	}
	return nodes
}

// uiState is one screen the sweep lays out: its name and the app state it
// puts the view in, reached the way the app's own tests reach it.
type uiState struct {
	name  string
	build func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester)
}

// uiStableSample puts the sample notebook's notes in one order. Their
// timestamps are equal, so the database returns them in any order, and two
// runs of the same screen then wrap different text.
func uiStableSample(app *nativeApp) {
	sort.SliceStable(app.notes, uiNoteLess(app.notes))
	if len(app.notes) > 0 {
		app.selectedNote = 0
		app.loadNote()
	}
}

// uiNoteLess orders notes by title, then by body: two sample notes can share a
// title, and their IDs are new on every run, so the body is the tie-break that
// makes the order the same twice.
func uiNoteLess(notes []*models.NoteSummary) func(i, j int) bool {
	return func(i, j int) bool {
		if notes[i].Title != notes[j].Title {
			return notes[i].Title < notes[j].Title
		}
		if notes[i].Excerpt != notes[j].Excerpt {
			return notes[i].Excerpt < notes[j].Excerpt
		}
		return notes[i].CreatedTime < notes[j].CreatedTime
	}
}

// uiStableNotes puts the note list in one order before a tree is captured.
// Notes made in one loop share a timestamp, so the database returns them in
// any order; the chosen row then sits at a different place and a different
// set of rows is in view, which changes the counts between two runs.
func uiStableNotes(app *nativeApp) {
	id := ""
	if app.note != nil {
		id = app.note.ID
	}
	sort.SliceStable(app.notes, uiNoteLess(app.notes))
	if id == "" {
		return
	}
	for i, n := range app.notes {
		if n.ID == id {
			app.selectedNote = i
			return
		}
	}
}

var uiStates = []uiState{
	{name: "empty-library", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeCheck()
		tt.Frame()
	}},
	{name: "welcome-card", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeOpen = true
		tt.Frame()
	}},
	{name: "sample-notebook", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeOpen = true
		app.startSampleNotebook()
		app.tourOpen = false
		tt.Frame()
	}},
	{name: "rail-open", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.railOpen = true
		app.selectedNotebook = work.ID
		for _, nb := range app.notebooks {
			if nb.ParentID == work.ID {
				app.selectedNotebook = nb.ID
				break
			}
		}
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "note-list-long-titles", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		for i := 0; i < 6; i++ {
			addTestNote(t, svc, work.ID, strings.Repeat("A long notebook title that keeps going ", 5)+fmt.Sprint(i), "Body.\n")
		}
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "note-list-paged", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		// More notes than one keyset page: the list shows its first page
		// and loads the next one by scrolling, with no Load more button.
		for i := 0; i < 100; i++ {
			addTestNote(t, svc, work.ID, fmt.Sprintf("Paged note %03d", i), "Body.\n")
		}
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "editor-code-image-table", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.editing = false
		tt.Frame()
	}},
	{name: "tag-panel", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		if len(app.tags) > 0 {
			app.selectedTag = app.tags[0].ID
			app.selectedNotebook = ""
			app.reloadNotes()
		}
		tt.Frame()
	}},
	{name: "note-history", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		if err := app.db.SnapshotNote(long.ID, long.ParentID, long.Title, "An earlier version of the note.\n", "edit"); err != nil {
			t.Fatal(err)
		}
		app.openHistory()
		tt.Frame()
	}},
	{name: "history-selected", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		if err := app.db.SnapshotNote(long.ID, long.ParentID, long.Title, "An earlier version of the note.\n", "edit"); err != nil {
			t.Fatal(err)
		}
		app.openHistory()
		if len(app.historyItems) > 0 {
			app.pickHistory(app.historyItems[0])
		}
		tt.Frame()
	}},
	{name: "markdown-import", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "one.md"), []byte("# One\n\nBody.\n"), 0o644); err != nil {
			t.Fatalf("write markdown: %v", err)
		}
		res, err := svc.ImportMarkdownFolder(root, nil)
		if err != nil {
			t.Fatalf("ImportMarkdownFolder: %v", err)
		}
		app.reloadNotebooks()
		app.reloadNotes()
		app.mdImportResult = res
		app.mdImportOpen = true
		tt.Frame()
	}},
	{name: "settings-general", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.openSettings()
		tt.Advance(220 * time.Millisecond)
	}},
	{name: "settings-sync", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.loadSettings = func() desktopSettings {
			return desktopSettings{Target: targetDropbox, APIToken: "synthetic-clipper-token", DropboxAppKey: "m044w3cvmxhzvop"}
		}
		app.openSettings()
		app.settingsSection = settingsSectionSync
		tt.Advance(220 * time.Millisecond)
	}},
	{name: "settings-security", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.openSettings()
		app.settingsSection = settingsSectionSecurity
		tt.Advance(220 * time.Millisecond)
	}},
	{name: "settings-clipper", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.loadSettings = func() desktopSettings {
			return desktopSettings{APIToken: strings.Repeat("fa6dd823dc6fc77d", 8)}
		}
		app.openSettings()
		app.settingsSection = settingsSectionClipper
		tt.Advance(220 * time.Millisecond)
	}},
	{name: "sync-target-form", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.loadSettings = func() desktopSettings {
			return desktopSettings{
				Target: targetWebDAV, APIToken: "synthetic-clipper-token",
				WebDAVURL:      "https://dav.example.com/Joplin",
				WebDAVUsername: "alice@example.invalid",
				WebDAVPassword: "synthetic-webdav-secret",
			}
		}
		app.openSettings()
		app.settingsSection = settingsSectionSync
		tt.Advance(220 * time.Millisecond)
	}},
	{name: "dropbox-connected", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.loadSettings = func() desktopSettings {
			return desktopSettings{Target: targetDropbox, APIToken: "synthetic-clipper-token", DropboxAppKey: "synthetic-app-key"}
		}
		app.dropbox = &fakeDropbox{
			token:   &jsync.DropboxToken{AccessToken: "synthetic-access"},
			account: "Ada Lovelace",
		}
		app.openSettings()
		app.settingsSection = settingsSectionSync
		tt.Advance(220 * time.Millisecond)
	}},
	{name: "search-results", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.query = "reading"
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "search-highlight", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.query = "the"
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "empty-search", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.query = "no such note anywhere"
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "note-menu", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.noteMenuOpen = true
		tt.Frame()
	}},
	{name: "note-context-menu", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.narrowEditor = false
		tt.Frame()
		if err := tt.RightClick("Release checklist"); err != nil {
			t.Fatalf("right-click note row: %v", err)
		}
		tt.Frame()
		// Park the pointer off the row so the row's tooltip does not become
		// part of this state's tree and picture.
		tt.Move(2, 2)
		tt.Frame()
	}},
	{name: "menu-under-dialog", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.sortOpen = true
		tt.Frame()
		app.openSettings()
		tt.Frame()
	}},
	{name: "command-palette", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.openPalette()
		tt.Frame()
	}},
	{name: "quick-tour-1", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeOpen = true
		app.startSampleNotebook()
		app.tourOpen = false
		uiStableSample(app)
		app.openTour()
		tt.Frame()
	}},
	{name: "quick-tour-2", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeOpen = true
		app.startSampleNotebook()
		app.tourOpen = false
		uiStableSample(app)
		app.openTour()
		tt.Frame()
		click(t, tt, "Next")
	}},
	{name: "quick-tour-3", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeOpen = true
		app.startSampleNotebook()
		app.tourOpen = false
		uiStableSample(app)
		app.openTour()
		tt.Frame()
		click(t, tt, "Next")
		click(t, tt, "Next")
	}},
	{name: "quick-tour-4", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		app.welcomeOpen = true
		app.startSampleNotebook()
		app.tourOpen = false
		uiStableSample(app)
		app.openTour()
		tt.Frame()
		click(t, tt, "Next")
		click(t, tt, "Next")
		click(t, tt, "Next")
	}},
	{name: "conflict-notebook", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = conflictsRail
		app.reloadNotes()
		tt.Frame()
	}},
	{name: "conflict-dialog", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		orig := &models.Note{ParentID: work.ID, Title: "Conflict original", Body: strings.Repeat("Original line of the note.\n\n", 14)}
		if err := svc.CreateNote(orig); err != nil {
			t.Fatalf("CreateNote original: %v", err)
		}
		conf := &models.Note{
			ParentID: work.ID, Title: "Conflict copy",
			Body:       strings.Repeat("Conflict line of the note.\n\n", 14),
			IsConflict: 1, ConflictOriginalID: orig.ID,
		}
		if err := svc.CreateNote(conf); err != nil {
			t.Fatalf("CreateNote conflict: %v", err)
		}
		app.reloadNotebooks()
		app.selectedNotebook = conflictsRail
		app.reloadNotes()
		app.showNote(conf.ID)
		app.openResolveConflict()
		tt.Frame()
	}},
	{name: "delete-confirm", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.confirmDelete = true
		tt.Frame()
	}},
	{name: "toast", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.editing = false
		app.pendingToasts = []ui.Toast{{ID: "toast-state", Title: "Deleted “Second note”", Timeout: -1}}
		tt.Frame()
	}},
	{name: "error-footer", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		st := &syncStatus{last: time.Date(2026, 10, 19, 15, 4, 0, 0, time.Local)}
		app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 7}}
		st.finish(fmt.Errorf("push: invalid credentials"))
		tt.Frame()
	}},
	{name: "sync-error-details", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		st := &syncStatus{last: time.Date(2026, 10, 19, 15, 4, 0, 0, time.Local)}
		app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 7}}
		st.finish(fmt.Errorf("sync refused: permission denied"))
		app.syncDetailsOpen = true
		tt.Frame()
	}},
	{name: "workspace-text-125", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		app.editing = false
		tt.SetPreferences(ui.Preferences{TextScale: 1.25})
		tt.Frame()
	}},
	{name: "wide-table", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		body := "| Measurement | Value | Owner | Window | Notes | Status | Source | Updated |\n" +
			"|---|---|---|---|---|---|---|---|\n" +
			"| Processes | 1 | Native shell | 900x600 | One process, no Chromium | Ready | release | Today |\n" +
			"| Binary | 17.5 MiB | Native shell | 1280x800 | Stripped, signed | Ready | release | Today |\n" +
			"| Idle RSS | ~120 MB | Native shell | 1600x1000 | After a long note | Ready | release | Today |\n"
		note := &models.Note{ParentID: work.ID, Title: "Wide table", Body: body}
		if err := svc.CreateNote(note); err != nil {
			t.Fatalf("CreateNote wide table: %v", err)
		}
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(note.ID)
		app.editing = false
		tt.Frame()
	}},
	{name: "long-title", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		note := &models.Note{ParentID: work.ID, Title: strings.Repeat("W", 200), Body: "A title that runs past the reading measure."}
		if err := svc.CreateNote(note); err != nil {
			t.Fatalf("CreateNote long title: %v", err)
		}
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(note.ID)
		app.editing = false
		tt.Frame()
	}},
	{name: "rtl-title", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, _ := seedCaptures(t, svc)
		note := &models.Note{ParentID: work.ID, Title: "مرحبا بالعالم mixed English نص طويل", Body: "RTL title stress."}
		if err := svc.CreateNote(note); err != nil {
			t.Fatalf("CreateNote RTL title: %v", err)
		}
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(note.ID)
		app.editing = false
		tt.Frame()
	}},
	{name: "first-paint", build: func(t *testing.T, app *nativeApp, svc *service.Service, tt *ui.Tester) {
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		tt.Frame()
	}},
}

//go:embed design.go
var uiDesignSource string

// Read the assignments themselves. Looking at the live globals after a switch
// cannot distinguish an omitted assignment from an inherited colour.
func uiPaletteAssignments(t *testing.T, source string) (light, dark map[string]string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "design.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	assignments := func(stmts []ast.Stmt) map[string]string {
		keys := make(map[string]string)
		for _, stmt := range stmts {
			a, ok := stmt.(*ast.AssignStmt)
			if !ok || a.Tok != token.ASSIGN {
				t.Fatalf("unexpected palette statement %T", stmt)
			}
			for _, lhs := range a.Lhs {
				keys[types.ExprString(lhs)] = types.ExprString(a.Rhs[0])
			}
		}
		return keys
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "applyPalette" {
			continue
		}
		for i, stmt := range fn.Body.List {
			branch, ok := stmt.(*ast.IfStmt)
			if !ok || types.ExprString(branch.Cond) != "dark" || branch.Else != nil {
				continue
			}
			body := branch.Body.List
			if len(body) > 0 {
				if _, ok := body[len(body)-1].(*ast.ReturnStmt); ok {
					return assignments(fn.Body.List[i+1:]), assignments(body[:len(body)-1])
				}
			}
		}
	}
	t.Fatal("expected applyPalette to return after the dark assignments")
	return nil, nil
}

// uiThemeTokens collects the app's own tokens: the type sizes, every colour
// the palette and the widget theme define in both modes, and the motion
// durations.
func uiThemeTokens(t *testing.T) uiTokens {
	var tk uiTokens
	tk.Sizes = []float32{sizeDisplay, sizeTitle, sizeBrand, sizeBody, sizeMarkdownH4, sizeUI, sizeSmall, sizeLabel, sizeMono, sizeMonoSm}
	tk.Scale = 1
	tk.Light, tk.Dark = uiPaletteAssignments(t, uiDesignSource)
	tk.States = map[string]uiStateTokens{}
	tk.Rings = map[string]uiRingToken{}
	tk.Elevations = map[string][]uiElevationToken{}
	tk.Errors = map[string]uiErrorTokens{}
	for _, dark := range []bool{false, true} {
		applyPalette(dark)
		for _, c := range []ui.Color{
			windowBase, paper, paperSunken, paperRaised, paperCard, inkNavy, inkSoft,
			hairline, hairlineStrong, outlineControl, outlineControlHover, routeBlue, routeBlueDeep, routeBlueDown,
			moss, signalRed, signalRedHover, signalRedPressed, signalRedText, errorInk, errorSurface, amberInk, violet,
			shadowRaised, shadowFloating, elevatedEdge, scrim,
			glassEdge, fieldFill, fieldEdge,
			glassRailTone, glassRailTint, glassListTone, glassListTint,
			glassCardTone, glassCardTint, glassRaisedTone, glassRaisedTint, glassWellTint,
			glassFieldTint, codeFunction,
			tintHover, tintPressed, tintChosen, tintChosenHover, tintChosenPressed,
			rowSelected, rowSelectedHover, rowSelectedPressed,
			selectionFill, selectionFillHover, selectionFillPressed,
			selectionEdge, selectionEdgeHover, selectionEdgePressed,
			chosenRingShadow, chosenDropShadow, chosenDarkShadow, chosenDarkDeep,
			faceDropShadow, faceRingShadow, facePlaceholder,
			glassRimHi, glassRimDim, glassRimLo, sheenTop, sheenBot, glassShadow,
			outlineControl.Mix(inkNavy, 0.15),
		} {
			tk.Colours = append(tk.Colours, uiHex(c))
		}
		th := designTheme()
		for _, c := range []ui.Color{
			th.Background, th.Surface, th.SurfaceHover, th.SurfacePressed, th.Border,
			th.Text, th.TextMuted, th.Accent, th.AccentHover, th.AccentPressed,
			th.AccentText, th.Danger, th.Warning, th.Success, th.Focus, th.Inverse,
			th.InverseText, th.Scrollbar,
		} {
			tk.Colours = append(tk.Colours, uiHex(c))
		}
		theme := "light"
		if dark {
			theme = "dark"
		}
		tk.States[theme] = uiStateTokens{
			Surface: uiHex(glassListTone), Hover: uiHex(tintHover), Pressed: uiHex(tintPressed),
			Chosen: uiHex(tintChosen), ChosenHover: uiHex(tintChosenHover), ChosenPressed: uiHex(tintChosenPressed),
			Selection: uiHex(selectionFill), SelectionHover: uiHex(selectionFillHover), SelectionPressed: uiHex(selectionFillPressed),
			RowSelected: uiHex(rowSelected), RowSelectedHover: uiHex(rowSelectedHover), RowSelectedPressed: uiHex(rowSelectedPressed),
		}
		tk.Rings[theme] = uiRingToken{Colour: uiHex(th.Focus), Width: th.FocusRingWidth, Offset: th.FocusRingOffset}
		tk.Errors[theme] = uiErrorTokens{Ink: uiHex(errorInk), Surface: uiHex(errorSurface), Base: uiHex(windowBase)}
		for _, e := range []struct {
			level string
			fn    func() (float32, float32, float32, float32, ui.Color)
		}{{"raised", raisedElevation}, {"floating", floatingElevation}} {
			x, y, blur, spread, c := e.fn()
			tk.Elevations[theme] = append(tk.Elevations[theme], uiElevationToken{
				Level: e.level, X: x, Y: y, Blur: blur, Spread: spread, Colour: uiHex(c),
			})
		}
		// kero chosen elevation recipes: faint ring and tiny drop in light;
		// tight dark shadows in dark. The settings chosen row carries the
		// ArcMD tiny (0,1,3) shadow in light.
		chosen := []uiElevationToken{
			{Level: "chosen", X: 0, Y: 1, Blur: 3, Spread: 0, Colour: uiHex(chosenDropShadow)},
		}
		if dark {
			chosen = append(chosen,
				uiElevationToken{Level: "chosen", X: 0, Y: 1, Blur: 1, Spread: 0, Colour: uiHex(chosenDarkShadow)},
				uiElevationToken{Level: "chosen", X: 0, Y: 2, Blur: 2, Spread: -1, Colour: uiHex(chosenDarkShadow)},
				uiElevationToken{Level: "chosen", X: 0, Y: 4, Blur: 6, Spread: -3, Colour: uiHex(chosenDarkDeep)},
			)
		} else {
			chosen = append(chosen,
				uiElevationToken{Level: "chosen", X: 0, Y: 0, Blur: 0, Spread: 0.5, Colour: uiHex(chosenRingShadow)},
				uiElevationToken{Level: "chosen", X: 0, Y: 0.5, Blur: 2, Spread: 0, Colour: uiHex(chosenDropShadow)},
			)
		}
		tk.Elevations[theme] = append(tk.Elevations[theme], chosen...)
		// kero control face elevation: tiny drop and faint ring in light; the
		// same tight dark trio under the lit gradient edge in dark.
		face := []uiElevationToken{
			{Level: "face", X: 0, Y: 0.5, Blur: 1.5, Spread: 0, Colour: uiHex(faceDropShadow)},
			{Level: "face", X: 0, Y: 0, Blur: 0, Spread: 0.5, Colour: uiHex(faceRingShadow)},
		}
		if dark {
			face = []uiElevationToken{
				{Level: "face", X: 0, Y: 1, Blur: 1, Spread: 0, Colour: uiHex(chosenDarkShadow)},
				{Level: "face", X: 0, Y: 2, Blur: 2, Spread: -1, Colour: uiHex(chosenDarkShadow)},
				{Level: "face", X: 0, Y: 4, Blur: 6, Spread: -3, Colour: uiHex(chosenDarkDeep)},
			}
		}
		tk.Elevations[theme] = append(tk.Elevations[theme], face...)
	}
	applyPalette(false)
	tk.Motion = []float64{
		float64(motionFade.Duration.Milliseconds()),
		float64(motionHover.Duration.Milliseconds()),
	}
	return tk
}

func uiHex(c ui.Color) string {
	if c.A == 0 {
		return ""
	}
	if c.A == 255 {
		return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, c.A)
}

// uiStateNames lists the states of one sweep, for the contact sheets.
func uiStateNames() []string {
	out := make([]string, 0, len(uiStates))
	for _, st := range uiStates {
		out = append(out, st.name)
	}
	return out
}

var _ = models.Note{}
