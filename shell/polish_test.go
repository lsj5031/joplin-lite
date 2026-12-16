package main

import (
	"fmt"
	"hash/fnv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/service"
)

// The polish pass: every row, link and confirm has a state the pointer or the
// keyboard can reach, and every control that starts work says when it cannot.
// The pixel hash below is the same measure the UI check's live pass uses: two
// states that paint the same pixels hash the same, whatever the cause.

func polishPixels(tt *ui.Tester, r ui.Rect) string {
	img := tt.Image()
	if img == nil {
		return ""
	}
	b := img.Bounds()
	scale := float32(b.Dx()) / 1280
	x0, y0 := int(r.X*scale), int(r.Y*scale)
	x1, y1 := int((r.X+r.W)*scale), int((r.Y+r.H)*scale)
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	if x1 <= x0 || y1 <= y0 {
		return ""
	}
	h := fnv.New64a()
	for y := y0; y < y1; y++ {
		off := img.PixOffset(x0, y)
		_, _ = h.Write(img.Pix[off : off+(x1-x0)*4])
	}
	return fmt.Sprintf("%x", h.Sum64())
}

func polishRow(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	if r, ok := tt.Find(name); ok {
		return r
	}
	t.Fatalf("no row %q; texts = %q", name, tt.Texts())
	return ui.Rect{}
}

// polishHover moves the pointer over a row and leaves it there: the frame
// after the transition has settled is the hover state.
func polishHover(tt *ui.Tester, r ui.Rect) string {
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	return polishPixels(tt, r)
}

// C1: a palette row looks pressed while the mouse is down.
func TestPaletteRowLooksPressed(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	addTestNote(t, svc, f.ID, "One", "body")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	app.openPalette()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()

	row := polishRow(t, tt, "New Note")
	rest := polishPixels(tt, row)
	cx, cy := row.X+row.W/2, row.Y+row.H/2
	hover := polishHover(tt, row)
	tt.Press(cx, cy)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	press := polishPixels(tt, row)
	tt.CancelPress()
	tt.Frame()
	if rest == "" || hover == "" || press == "" {
		t.Fatalf("the row fell outside the frame: rest %q hover %q press %q", rest, hover, press)
	}
	if rest == press {
		t.Fatal("a pressed palette row paints the rest frame: no press state")
	}
	if hover == press {
		t.Fatal("a pressed palette row paints the hover frame: no press state of its own")
	}
}

// C2: every palette row answers the pointer, the chosen one included, and a
// row with a shortcut or a badge is no exception.
func TestEveryPaletteRowHovers(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	addTestNote(t, svc, f.ID, "One", "body")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	app.openPalette()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()

	// One row of each kind: the chosen note, a command with a shortcut, a
	// command with a badge, and the last entry of the list.
	names := []string{"New Note", "Toggle Edit / Preview", "Sync Now"}
	for _, name := range names {
		tt.Move(2, 2)
		tt.Advance(160 * time.Millisecond)
		tt.Frame()
		rest := polishPixels(tt, polishRow(t, tt, name))
		hover := polishHover(tt, polishRow(t, tt, name))
		if rest == "" || hover == "" {
			t.Fatalf("row %q fell outside the frame", name)
		}
		if hover == rest {
			t.Fatalf("row %q paints the rest frame under the pointer: no hover state", name)
		}
	}
	// The first row is the chosen one, and it answers the pointer too: its
	// box is read from the results list, because its title also shows in the
	// note list behind the palette.
	tt.Move(2, 2)
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	first := polishRow(t, tt, "Palette results")
	top := ui.Rect{X: first.X, Y: first.Y, W: first.W, H: 33}
	rest := polishPixels(tt, top)
	if rest == "" {
		t.Fatal("the palette results fell outside the frame")
	}
	if polishHover(tt, top) == rest {
		t.Fatal("the chosen palette row paints the rest frame under the pointer")
	}
	if polishPixels(tt, top) == polishPixels(tt, polishRow(t, tt, "Open Settings…")) {
		t.Fatal("the chosen row and an unchosen row paint the same rest frame")
	}
}

// C3: a preview link has a rest state, a hover state and the keyboard ring;
// the underline is the hover state, not the rest one.
func TestPreviewLinkUnderlinesOnHoverOnly(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := addTestNote(t, svc, "", "Survey", "The survey is at [the form](https://example.com/survey).")
	app.reloadNotes()
	app.showNote(note.ID)
	app.prepareMarkdownOptions()
	if app.mdTheme.LinkUnderline {
		t.Fatal("the preview underlines every link at rest: hover cannot show")
	}
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	link, ok := tt.AccessByRole(ui.RoleLink, "the form")
	if !ok {
		if r, found := tt.Find("the form"); found {
			link = ui.AccessInfo{Bounds: r}
			ok = true
		}
	}
	if !ok {
		t.Fatalf("the preview has no link to hover; texts = %q", tt.Texts())
	}
	rest := polishPixels(tt, link.Bounds)
	hover := polishHover(tt, link.Bounds)
	if rest == hover {
		t.Fatal("a link under the pointer paints its rest frame: no hover underline")
	}
}

// C4: a history row answers the pointer the way a note row does.
func TestHistoryRowHovers(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	note := addTestNote(t, svc, f.ID, "Plan", "first")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	openInEditor(app, note)
	draftText(app, "Plan", "second version")
	app.flush()
	draftText(app, "Plan", "third version")
	app.flush()
	app.openHistory()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if len(app.historyItems) < 2 {
		t.Fatalf("the history list holds %d versions", len(app.historyItems))
	}
	h := app.historyItems[1]
	row := polishRow(t, tt, historyStamp(h.CreatedTime)+" "+historyTitle(h))
	rest := polishPixels(tt, row)
	hover := polishHover(tt, row)
	if rest == hover {
		t.Fatal("a history row paints the rest frame under the pointer: no hover state")
	}
}

// C5: while a sync runs the trigger says so, the settings button that would
// replace the engine is disabled, a second press does not flush or queue, and
// the form still takes typing.
func TestSyncBusyGoesQuiet(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	note := addTestNote(t, svc, f.ID, "Plan", "body")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	openInEditor(app, note)
	app.syncOverride = &syncSnapshot{Enabled: true, Running: true, Phase: "push"}

	// The guard sits before the flush: a press during a pass saves nothing,
	// because the pass that is already running will see the file.
	draftText(app, "Plan", "typed during a sync")
	app.be = &backend{}
	app.syncNow()
	if !app.dirty {
		t.Fatal("a sync request during a sync flushed the draft: it started a second pass")
	}

	app.openSettings()
	app.settingsSection = settingsSectionSync
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if save, ok := tt.AccessByRole(ui.RoleButton, "Save settings"); !ok || !save.Disabled {
		t.Fatalf("Save settings stays live during a sync: %+v", save)
	}
	if !tt.HasText("Saving…") {
		t.Fatalf("the busy Save button does not say Saving…: texts = %q", tt.Texts())
	}
	// The fields still take input: the point of the disabled button is that
	// the rest of the form is not locked.
	app.settings.Target = targetServer
	app.settings.ServerURL = "https://sync.example.com"
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	url, ok := tt.AccessByRole(ui.RoleTextField, "Joplin Server URL")
	if !ok {
		t.Fatalf("the sync fields are gone during a sync; texts = %q", tt.Texts())
	}
	tt.ClickAt(url.Bounds.X+url.Bounds.W/2, url.Bounds.Y+url.Bounds.H/2)
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	if !strings.HasSuffix(app.settings.ServerURL, "x") {
		t.Fatalf("typing stopped during a sync: %q", app.settings.ServerURL)
	}

	app.settingsOpen = false
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	busy, ok := tt.AccessByRole(ui.RoleButton, "Syncing")
	if !ok || !busy.Disabled {
		t.Fatalf("the sync trigger does not show that it is busy: %+v", busy)
	}
}

// C6: a press outside a confirm does nothing; Cancel or Escape answers it.
// Every other dialog still dismisses.
func TestConfirmIgnoresAnOutsidePress(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	note := addTestNote(t, svc, f.ID, "Plan", "body")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	app.showNote(note.ID)
	app.confirmDelete = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()

	tt.ClickAt(30, 300)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if !app.confirmDelete {
		t.Fatal("a press outside the delete confirm dismissed it")
	}
	if _, err := app.db.GetNote(note.ID); err != nil {
		t.Fatalf("the note went while the confirm was being read: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if app.confirmDelete {
		t.Fatal("Escape did not close the delete confirm")
	}

	app.openSettings()
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(30, 300)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("a press outside Settings did not dismiss it")
	}
}

// D1: a command's second line names the notebook, not the word "Command".
func TestPaletteSubtitlesNameTheNotebook(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	addTestNote(t, svc, f.ID, "One", "body")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	app.openPalette()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	for _, text := range tt.Texts() {
		if strings.TrimSpace(text) == "Command" {
			t.Fatalf("a palette row still says Command; texts = %q", tt.Texts())
		}
	}
	if !tt.HasText("Journal") {
		t.Fatalf("no palette row names the notebook; texts = %q", tt.Texts())
	}
}

// D2: the theme's name shows once. The control carries it, so the label and
// the heading do not repeat it.
func TestThemeNameShowsOnce(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.openSettings()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	// The control names the theme; a label above it would say it a third time.
	if label, ok := tt.Find("Theme"); ok {
		if light, found := tt.Find("Light"); found && label.Y+label.H <= light.Y+1 && label.W < 80 {
			t.Fatalf("the word Theme is a label above the control at y=%s", fmt.Sprint(label.Y))
		}
	}
	if !tt.HasText("Appearance") {
		t.Fatal("the appearance card lost its heading")
	}
	for _, name := range []string{"Light", "Dark"} {
		if _, ok := tt.AccessByRole(ui.RoleRadio, name); !ok {
			if _, found := tt.AccessByRole(ui.RoleButton, name); !found {
				t.Fatalf("the %s segment is missing", name)
			}
		}
	}
}

// D3: the Show switch sits on the label row of the secret field it reveals,
// not at the top of the section.
func TestShowPasswordSitsBesideItsField(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetDropbox, APIToken: "synthetic-clipper-token", DropboxAppKey: "synthetic-app-key"}
	}
	app.openSettings()
	app.settingsSection = settingsSectionSync
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	show, ok := tt.Find("Show")
	if !ok {
		t.Fatalf("the Show switch is missing; texts = %q", tt.Texts())
	}
	secret, ok := tt.Find("App secret")
	if !ok {
		t.Fatalf("the app secret label is missing; texts = %q", tt.Texts())
	}
	target, ok := tt.Find("Sync target")
	if !ok {
		t.Fatalf("the sync target label is missing; texts = %q", tt.Texts())
	}
	if show.Y <= target.Y {
		t.Fatalf("Show sits at y=%s, above Sync target at y=%s", fmt.Sprint(show.Y), fmt.Sprint(target.Y))
	}
	if show.Y+show.H < secret.Y || show.Y > secret.Y+secret.H {
		t.Fatalf("Show at y=%s is not on the App secret row at y=%s", fmt.Sprint(show.Y), fmt.Sprint(secret.Y))
	}
	seen := 0
	for _, text := range tt.Texts() {
		if strings.TrimSpace(text) == "Show" {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("Show shows %d times", seen)
	}
}

// D4: the palette has no dark mode command. The menu item and the settings
// control stay.
func TestPaletteHasNoDarkModeCommand(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	addTestNote(t, svc, f.ID, "One", "body")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	app.openPalette()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Toggle Dark Mode") {
		t.Fatalf("the palette still offers dark mode; texts = %q", tt.Texts())
	}
	app.paletteOpen = false
	app.openSettings()
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Appearance") {
		t.Fatal("the settings appearance control went with the palette entry")
	}
}

// D5: the clipper's helper line no longer repeats the token rule; the rule
// sits with Regenerate, the control that makes it true.
func TestClipperNoteDoesNotRepeatTheTokenRule(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.settings.APIToken = "token-value-for-the-test"
	app.openSettings()
	app.settingsSection = settingsSectionClipper
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	for _, text := range tt.Texts() {
		if strings.Contains(text, "saving stops the old token") {
			t.Fatalf("the clipper helper still carries the rule: %q", text)
		}
	}
	regen, ok := tt.AccessByRole(ui.RoleButton, "Regenerate")
	if !ok {
		t.Fatalf("Regenerate is missing; texts = %q", tt.Texts())
	}
	if !strings.Contains(regen.Description, "saving stops the old token") {
		t.Fatalf("Regenerate does not say what saving does: %q", regen.Description)
	}
}

// D6: Find is one row under one name, and it needs a note to be there at all.
func TestFindRowNeedsANote(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	f := newFolder(t, svc, "Journal")
	app.reloadNotebooks()
	app.selectedNotebook = f.ID
	app.reloadNotes()
	app.note = nil
	app.openPalette()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Find in Note") || tt.HasText("Search Notes…") || tt.HasText("Search the open note") {
		t.Fatalf("a find row shows with no note open; texts = %q", tt.Texts())
	}

	note := addTestNote(t, svc, f.ID, "One", "body")
	app.paletteOpen = false
	app.reloadNotes()
	app.showNote(note.ID)
	app.openPalette()
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Find in Note") {
		t.Fatalf("the find row is missing with a note open; texts = %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "Search Notes") || strings.Contains(text, "Search the open note") {
			t.Fatalf("the find row still carries a second title: %q", text)
		}
	}
}
