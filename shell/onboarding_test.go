package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/service"
)

// TestWelcomeOnlyForANewLibrary covers the three conditions: an empty library,
// no sync target, and no record that the card was already answered.
func TestWelcomeOnlyForANewLibrary(t *testing.T) {
	app, db := openNativeTestApp(t)
	app = newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 44, Left: 76})
	tt.Frame()
	if !app.welcomeOpen {
		t.Fatal("an empty first-run library showed no welcome card")
	}
	if !tt.HasText("Welcome to Joplin Lite") {
		t.Fatalf("the card did not render; texts = %v", tt.Texts())
	}
	for _, want := range []string{"Choose a sync target", "Import Markdown folder", "Start with a sample notebook"} {
		if !tt.HasText(want) {
			t.Errorf("the card is missing the %q action; texts = %v", want, tt.Texts())
		}
	}

	// Skip answers the card and records that in the settings table.
	if err := tt.Click("Skip"); err != nil {
		t.Fatalf("click Skip: %v", err)
	}
	tt.Frame()
	if app.welcomeOpen {
		t.Fatal("Skip left the card open")
	}
	if shown, err := db.GetSetting(settingWelcomeShown); err != nil || shown != "1" {
		t.Fatalf("welcome setting = %q, %v; want \"1\"", shown, err)
	}
	if !tt.HasText("Your notes start here.") {
		t.Fatalf("Skip did not drop into the empty state; texts = %v", tt.Texts())
	}

	// Once answered, a new window on the same vault does not show it again.
	again := newNativeApp(db)
	tt2 := ui.NewTester(again.view, 1280, 800)
	tt2.Frame()
	if again.welcomeOpen {
		t.Fatal("the welcome card returned after it was answered")
	}
}

// TestWelcomeHiddenWhenTheLibraryOrSyncIsNotNew covers the two reasons the
// card must stay away: a library with notes, and a sync target.
func TestWelcomeHiddenWhenTheLibraryOrSyncIsNotNew(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Inbox"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	addTestNote(t, svc, nb.ID, "Alpha", "body")
	filled := newNativeApp(db)
	tt := ui.NewTester(filled.view, 1280, 800)
	tt.Frame()
	if filled.welcomeOpen {
		t.Fatal("a library with a notebook and a note showed the welcome card")
	}
	_ = app

	_, empty := openNativeTestApp(t)
	synced := newNativeApp(empty)
	synced.target, synced.targetSet = targetFolder, true
	tt = ui.NewTester(synced.view, 1280, 800)
	tt.Frame()
	if synced.welcomeOpen {
		t.Fatal("a vault with a sync target showed the welcome card")
	}
}

// TestWelcomeConnectOpensSettings covers the first way in: Settings opens with
// the Synchronization card in view.
func TestWelcomeConnectOpensSettings(t *testing.T) {
	app, db := openNativeTestApp(t)
	app = newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if err := tt.Click("Choose a sync target"); err != nil {
		t.Fatalf("click Choose a sync target: %v", err)
	}
	tt.Frame()
	if !app.settingsOpen {
		t.Fatal("the card did not open Settings")
	}
	// The first Settings frame spent the request to scroll to Synchronization.
	if app.welcomeSettings {
		t.Fatal("the scroll request to Synchronization was never used")
	}
	if app.welcomeOpen {
		t.Fatal("the card stayed open behind Settings")
	}
	if shown, _ := db.GetSetting(settingWelcomeShown); shown != "1" {
		t.Fatalf("welcome setting = %q, want \"1\"", shown)
	}
	if !tt.HasText("Synchronization") {
		t.Fatalf("Settings does not show its Synchronization card; texts = %v", tt.Texts())
	}
}

// TestSampleNotebookContents covers the notebook: six notes, each with a
// heading, and a Welcome note that names the way to remove it.
func TestSampleNotebookContents(t *testing.T) {
	app, db := openNativeTestApp(t)
	app = newNativeApp(db)

	app.startSampleNotebook()
	if app.welcomeOpen {
		t.Fatal("the card stayed open after starting the sample notebook")
	}
	if shown, _ := db.GetSetting(settingWelcomeShown); shown != "1" {
		t.Fatalf("welcome setting = %q, want \"1\"", shown)
	}
	folder := recordedSampleNotebook(t, app)
	if folder.Title != "Getting started" {
		t.Fatalf("title = %q", folder.Title)
	}
	page, err := service.New(db).ListNotes(service.NoteFilter{FolderID: folder.ID, Page: service.Page{Limit: 100}})
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(page.Notes) != 6 {
		t.Fatalf("sample notes = %d, want 6", len(page.Notes))
	}
	titles := map[string]bool{}
	welcome := (*models.Note)(nil)
	for _, n := range page.Notes {
		titles[n.Title] = true
		if n.Title == "Welcome" {
			welcome = n
		}
		// The first heading named the note and left the body, so the body must
		// not repeat the title, and it must not open with a blank line.
		if strings.HasPrefix(n.Body, "# ") || strings.Contains(n.Body, "# "+n.Title) {
			t.Errorf("%q repeats its title in the body; body = %q", n.Title, n.Body)
		}
		if strings.HasPrefix(n.Body, "\n") || strings.TrimSpace(n.Body) == "" {
			t.Errorf("%q body starts empty; body = %q", n.Title, n.Body)
		}
		if strings.Contains(n.Body, "TODO") || strings.Contains(n.Body, "placeholder") {
			t.Errorf("%q contains a placeholder", n.Title)
		}
	}
	for _, want := range []string{"Welcome", "Write and save", "Find things", "Organise", "Attachments", "Sync and safety"} {
		if !titles[want] {
			t.Errorf("missing sample note %q (have %v)", want, titles)
		}
	}
	if welcome == nil || !strings.Contains(welcome.Body, "Remove Sample Notebook") {
		t.Errorf("the Welcome note does not name the removal menu entry: %+v", welcome)
	}
	// The opened note is the sample's own note, not an empty editor.
	if app.note == nil || app.note.ParentID != folder.ID {
		t.Fatalf("open note = %+v", app.note)
	}
}

// TestRemoveSampleNotebook covers the delete path: the confirmation, the notes,
// and the notebook itself.
func TestRemoveSampleNotebook(t *testing.T) {
	app, db := openNativeTestApp(t)
	app = newNativeApp(db)
	app.startSampleNotebook()
	// The first sample notebook opens the tour; close it, as a person would,
	// before the menu path.
	if !app.tourOpen {
		t.Fatal("the sample notebook did not open the tour")
	}
	app.tourOpen = false

	app.openRemoveSample()
	if !app.confirmRemoveSample {
		t.Fatal("openRemoveSample did not ask for confirmation")
	}
	tt := ui.NewTester(app.view, 1280, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 44, Left: 76})
	tt.Frame()
	if !tt.HasText("Remove the sample notebook?") {
		t.Fatalf("the confirmation did not render; texts = %v", tt.Texts())
	}
	if err := tt.Click("Remove notes"); err != nil {
		t.Fatalf("click Remove notebook: %v", err)
	}
	tt.Frame()

	if app.confirmRemoveSample {
		t.Fatal("the confirmation stayed open")
	}
	if folder, err := db.GetFolderByTitleInParent("", sampleNotebookTitle); err != nil || folder != nil {
		t.Fatalf("sample notebook still there: %+v (err=%v)", folder, err)
	}
	var notes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notes); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	if notes != 0 {
		t.Fatalf("notes = %d, want 0", notes)
	}
	// The record goes with it, so nothing is left to remove twice.
	for _, key := range []string{settingSampleNotebook, settingSampleNotes} {
		if value, _ := db.GetSetting(key); value != "" {
			t.Fatalf("%s = %q after removal, want empty", key, value)
		}
	}
}

// recordedSampleNotebook reads the id this install recorded for the sample.
func recordedSampleNotebook(t *testing.T, app *nativeApp) *models.Folder {
	t.Helper()
	raw, err := app.db.GetSetting(settingSampleNotebook)
	if err != nil {
		t.Fatalf("read the sample record: %v", err)
	}
	var rec sampleRecord
	if raw == "" {
		t.Fatal("the sample notebook was not recorded")
	}
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		t.Fatalf("decode the sample record: %v", err)
	}
	folder, err := app.db.GetFolder(rec.ID)
	if err != nil || folder == nil {
		t.Fatalf("recorded notebook %q = %+v (err=%v)", rec.ID, folder, err)
	}
	return folder
}

// TestTourStepsAndEscape covers the tour: opening, stepping forward and back,
// and closing with Escape.
func TestTourStepsAndEscape(t *testing.T) {
	app, db := openNativeTestApp(t)
	app = newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 44, Left: 76})

	app.openTour()
	tt.Frame()
	if !tt.HasText("Quick tour") || !tt.HasText("1 of 4") || !tt.HasText("Notebooks sidebar") {
		t.Fatalf("tour did not open at step 1; texts = %v", tt.Texts())
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatalf("click Next: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2 of 4") || !tt.HasText("Note list") {
		t.Fatalf("tour did not step forward; texts = %v", tt.Texts())
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("click Back: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1 of 4") {
		t.Fatalf("tour did not step back; texts = %v", tt.Texts())
	}

	// Escape closes it at any step.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.tourOpen {
		t.Fatal("Escape left the tour open")
	}

	// It reopens from Help later, at the first step again.
	app.openTour()
	if !app.tourOpen || app.tourStep != 0 {
		t.Fatalf("reopen = open:%v step:%d", app.tourOpen, app.tourStep)
	}
}

// TestSampleRemovalLeavesAPersonalGettingStartedNotebook covers the bug: a
// notebook a person made with the sample's name is not the sample.
func TestSampleRemovalLeavesAPersonalGettingStartedNotebook(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	folder := &models.Folder{Title: sampleNotebookTitle}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	addTestNote(t, svc, folder.ID, "My plan", "Notes I wrote myself.")
	addTestNote(t, svc, folder.ID, "My other note", "More of my own text.")

	app.openRemoveSample()
	if app.confirmRemoveSample {
		t.Fatal("openRemoveSample offered to remove a notebook the app never made")
	}
	if !strings.Contains(app.backupNotice, "no record") {
		t.Fatalf("the footer did not say why nothing happens: %q", app.backupNotice)
	}
	app.removeSampleNotebook()
	var notes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notes); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	if notes != 2 {
		t.Fatalf("notes = %d, want the 2 personal notes untouched", notes)
	}
	if got, err := db.GetFolder(folder.ID); err != nil || got == nil {
		t.Fatalf("the personal notebook is gone: %+v (err=%v)", got, err)
	}
}

// TestSampleRemovalKeepsANoteAddedToTheNotebook covers the added note: only the
// recorded notes go, and a notebook that still holds one stays.
func TestSampleRemovalKeepsANoteAddedToTheNotebook(t *testing.T) {
	app, db := openNativeTestApp(t)
	app.startSampleNotebook()
	folder := recordedSampleNotebook(t, app)
	svc := service.New(db)
	added := addTestNote(t, svc, folder.ID, "Mine", "Added after the sample.")

	app.openRemoveSample()
	if !app.confirmRemoveSample {
		t.Fatal("openRemoveSample did not ask")
	}
	plan := app.sampleRemoval
	if plan == nil || len(plan.NoteIDs) != 6 || plan.Kept != 0 {
		t.Fatalf("plan = %+v, want the 6 generated notes", plan)
	}
	app.removeSampleNotebook()

	if got, err := db.GetNote(added.ID); err != nil || got == nil {
		t.Fatalf("the added note was removed: %+v (err=%v)", got, err)
	}
	if got, err := db.GetFolder(folder.ID); err != nil || got == nil {
		t.Fatalf("the notebook went while it still held a note: %+v (err=%v)", got, err)
	}
	if !strings.Contains(app.backupNotice, "stays") {
		t.Fatalf("footer = %q, want it to say the notebook stays", app.backupNotice)
	}
}

// TestSampleRemovalKeepsAnEditedNote covers the edited sample note: its text no
// longer matches the hash it was made with, so it stays.
func TestSampleRemovalKeepsAnEditedNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	app.startSampleNotebook()
	folder := recordedSampleNotebook(t, app)
	svc := service.New(db)
	page, err := svc.ListNotes(service.NoteFilter{FolderID: folder.ID, Page: service.Page{Limit: 100}})
	if err != nil || len(page.Notes) == 0 {
		t.Fatalf("ListNotes: %v (%d notes)", err, len(page.Notes))
	}
	edited := *page.Notes[0]
	edited.Body += "\n\nMine now."
	if err := svc.UpdateNote(&edited); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}

	app.openRemoveSample()
	plan := app.sampleRemoval
	if plan == nil || plan.Kept != 1 || len(plan.NoteIDs) != 5 {
		t.Fatalf("plan = %+v, want 5 notes and 1 kept", plan)
	}
	if msg := app.sampleRemovalMessage(); !strings.Contains(msg, "1 note you edited stays") {
		t.Fatalf("the confirmation does not name what stays: %q", msg)
	}
	app.removeSampleNotebook()

	if got, err := db.GetNote(edited.ID); err != nil || got == nil {
		t.Fatalf("the edited note was removed: %+v (err=%v)", got, err)
	}
	if got, err := db.GetFolder(folder.ID); err != nil || got == nil {
		t.Fatalf("the notebook went while the edited note stayed: %+v (err=%v)", got, err)
	}
}

// TestSampleRemovalWithoutTheRecordDeletesNothing covers a library built before
// the record existed: no title matching, and a word in the footer.
func TestSampleRemovalWithoutTheRecordDeletesNothing(t *testing.T) {
	app, db := openNativeTestApp(t)
	app.startSampleNotebook()
	for _, key := range []string{settingSampleNotebook, settingSampleNotes} {
		if err := db.SetSetting(key, ""); err != nil {
			t.Fatalf("clear %s: %v", key, err)
		}
	}

	app.openRemoveSample()
	if app.confirmRemoveSample {
		t.Fatal("the confirmation opened without a record")
	}
	if !strings.Contains(app.backupNotice, "no record") {
		t.Fatalf("footer = %q, want it to say there is no record", app.backupNotice)
	}
	app.removeSampleNotebook()
	var notes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notes); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	if notes != 6 {
		t.Fatalf("notes = %d, want the 6 sample notes untouched", notes)
	}
}

// The File menu offers Remove Sample Notebook only when this install recorded
// one that still exists.
func TestRemoveSampleMenuFollowsTheSampleNotebook(t *testing.T) {
	app, _ := openNativeTestApp(t)
	item := menuItemNamed(t, app.appMenu(), "Remove Sample Notebook…")
	if !item.Disabled {
		t.Fatal("Remove Sample Notebook is enabled with no sample notebook")
	}
	if _, err := app.createSampleNotebook(); err != nil {
		t.Fatalf("createSampleNotebook: %v", err)
	}
	if item.Disabled {
		t.Fatal("Remove Sample Notebook stayed disabled after the sample was created")
	}
}

// Sync Now cannot do anything while the target is off, so the menu item says
// so instead of starting a sync that has nowhere to go.
func TestSyncNowMenuIsDisabledWithTargetOff(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.target = targetOff
	if item := menuItemNamed(t, app.appMenu(), "Sync Now"); !item.Disabled {
		t.Fatal("Sync Now is enabled with the target off")
	}
	app.target = targetFolder
	if item := menuItemNamed(t, app.appMenu(), "Sync Now"); item.Disabled {
		t.Fatal("Sync Now stayed disabled with a target set")
	}
}

// Toggle Dark Appearance changes no vault state, so it stays live while a
// dialog is open and can be reached from the keyboard.
func TestToggleDarkMenuWorksWithDialogOpen(t *testing.T) {
	app, db := openNativeTestApp(t)
	app.openSettings()
	item := menuItemNamed(t, app.appMenu(), "Toggle Dark Appearance")
	if item.Accelerator == "" {
		t.Fatal("Toggle Dark Appearance has no keyboard shortcut")
	}
	before := app.dark
	item.Click(item, nil)
	if app.dark == before {
		t.Fatal("Toggle Dark Appearance was blocked by an open dialog")
	}
	if app.savedDark != app.dark || app.settings.Dark != app.dark {
		t.Fatalf("settings draft fell out of step with the shortcut: dark=%v saved=%v draft=%v",
			app.dark, app.savedDark, app.settings.Dark)
	}
	// Cancelling the dialog must keep the appearance the shortcut applied.
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Cancel settings")
	if app.settingsOpen || app.dark == before || !loadDarkSetting(db) {
		t.Fatalf("cancel reverted the shortcut theme: open=%v dark=%v before=%v", app.settingsOpen, app.dark, before)
	}
}

// The sample notebook is shipped copy, so it names the platform's chords.
func TestSampleNotesUseThePlatformShortcut(t *testing.T) {
	for _, note := range sampleNotes() {
		if isDarwin() && strings.Contains(note.body, "Ctrl+") {
			t.Fatalf("macOS sample note names Ctrl: %q", note.body)
		}
	}
}

// The tour names the key the platform actually uses, not both chords.
func TestTourUsesThePlatformShortcut(t *testing.T) {
	if !strings.Contains(tourSteps[2].body, shortcutKey("E")) {
		t.Fatalf("editor step does not name %s: %q", shortcutKey("E"), tourSteps[2].body)
	}
	if !strings.Contains(tourSteps[3].body, shortcutKey("K")) {
		t.Fatalf("search step does not name %s: %q", shortcutKey("K"), tourSteps[3].body)
	}
	for _, step := range tourSteps {
		if isDarwin() && strings.Contains(step.body, "Ctrl+") {
			t.Fatalf("macOS tour step names Ctrl: %q", step.body)
		}
	}
}
