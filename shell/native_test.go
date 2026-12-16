package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
	jsync "github.com/lsj5031/joplin-lite/internal/sync"
	"github.com/lsj5031/joplin-lite/service"
)

func openNativeTestApp(t *testing.T) (*nativeApp, *store.DB) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "vault"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return newNativeApp(db), db
}

func addTestNote(t *testing.T, svc *service.Service, parent, title, body string) *models.Note {
	t.Helper()
	n := &models.Note{ParentID: parent, Title: title, Body: body}
	if err := svc.CreateNote(n); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	return n
}

// TestNativeWorkspaceDrivesTheView runs the real native view headlessly: it
// opens an existing note in preview, edits its body, waits for autosave, switches to
// the Markdown preview, creates a note with the keyboard shortcut and types
// in the title and search fields. This covers the widget wiring that the
// direct method tests above cannot.
func TestNativeWorkspaceDrivesTheView(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	seed := addTestNote(t, svc, folder.ID, "Seed", "")
	app = newNativeApp(db)
	if app.note == nil || app.note.ID != seed.ID {
		t.Fatalf("seed note not opened: %#v", app.note)
	}

	tt := ui.NewTester(app.view, 1200, 800)
	if !tt.HasText("Seed") {
		t.Fatalf("list does not show the seed note; texts = %v", tt.Texts())
	}
	if !tt.HasText("Local only") {
		t.Fatalf("status does not report a backend-less app as local only; texts = %v", tt.Texts())
	}

	// Existing notes open as rendered pages; Edit focuses the body for writing.
	if _, ok := tt.Find("Note body"); ok {
		t.Fatal("an existing note opened in Write instead of Preview")
	}
	click(t, tt, "Edit")
	tt.Type("Hello native")
	time.Sleep(600 * time.Millisecond)
	tt.Frame()
	got, err := svc.GetNote(seed.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Body != "Hello native" {
		t.Fatalf("typed body = %q, want Hello native", got.Body)
	}

	// Ctrl+E switches to the Markdown preview and back to the editor.
	tt.Key(ui.Cmd, ui.KeyE)
	if app.editing {
		t.Fatal("Ctrl+E did not enter preview")
	}
	if !tt.HasText("Hello native") {
		t.Fatalf("preview does not render the body; texts = %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if !app.editing {
		t.Fatal("Ctrl+E did not return to the editor")
	}

	// Ctrl+N creates a note in the same notebook and focuses its body.
	tt.Key(ui.Cmd, ui.KeyN)
	if app.note == nil || app.note.ID == seed.ID || app.note.ParentID != folder.ID {
		t.Fatalf("new note = %#v", app.note)
	}
	fresh := app.note.ID
	tt.Type("Quick capture")
	time.Sleep(600 * time.Millisecond)
	tt.Frame()
	got, err = svc.GetNote(fresh)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Body != "Quick capture" {
		t.Fatalf("new note body = %q", got.Body)
	}

	// The title field is a real input; click it, type, and autosave.
	if err := tt.Click("Note title"); err != nil {
		t.Fatalf("click title: %v", err)
	}
	tt.Type("Fresh note")
	time.Sleep(600 * time.Millisecond)
	tt.Frame()
	got, err = svc.GetNote(fresh)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Fresh note" {
		t.Fatalf("typed title = %q", got.Title)
	}
	if !tt.HasText("Fresh note") {
		t.Fatalf("list does not show the new title; texts = %v", tt.Texts())
	}

	// A tag can be assigned from the note footer.
	tag := &models.Tag{Title: "Alpha"}
	if err := svc.CreateTag(tag); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	app.reloadTags()
	tt.Frame()
	if err := tt.Click("Note tags"); err != nil {
		t.Fatalf("click Note tags: %v", err)
	}
	if !app.tagMenuOpen {
		t.Fatal("tag menu did not open")
	}
	if err := tt.Click("Tag: Alpha"); err != nil {
		t.Fatalf("click Tag: Alpha: %v", err)
	}
	tags, err := svc.NoteTags(fresh)
	if err != nil {
		t.Fatalf("NoteTags: %v", err)
	}
	if len(tags) != 1 || tags[0].ID != tag.ID {
		t.Fatalf("tags on fresh note = %#v", tags)
	}
	if err := tt.Click("Note tags"); err != nil {
		t.Fatalf("close Note tags: %v", err)
	}

	// The tag rail filters the note list and can be cleared.
	click(t, tt, "Open notebooks")
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("click tag Alpha: %v", err)
	}
	if app.selectedTag != tag.ID {
		t.Fatalf("selectedTag = %q", app.selectedTag)
	}
	if len(app.notes) != 1 || app.notes[0].ID != fresh {
		t.Fatalf("tag filter = %#v", app.notes)
	}
	// Clicking the chosen tag again clears the filter.
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("click Alpha again: %v", err)
	}
	if app.selectedTag != "" {
		t.Fatalf("selectedTag after clear = %q", app.selectedTag)
	}

	// Search is wired to the store and narrows the list to the seed note.
	if err := tt.Click("Search notes"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	tt.Type("Hello native")
	tt.Advance(nativeSearchDelay)
	tt.Frame()
	if app.query != "Hello native" {
		t.Fatalf("search field = %q", app.query)
	}
	if len(app.notes) != 1 || app.notes[0].ID != seed.ID {
		t.Fatalf("search results = %#v", app.notes)
	}
	if app.note == nil || app.note.ID != seed.ID {
		t.Fatalf("search did not select the match: %#v", app.note)
	}
	if _, ok := tt.Find("Note body"); ok {
		t.Fatal("switching to an existing note did not return to Preview")
	}
	if _, ok := tt.Find("Edit"); !ok {
		t.Fatal("the existing note has no Edit action")
	}

	// Marking a note as a to-do writes through immediately from the note menu.
	click(t, tt, "Note actions")
	if err := tt.Click("Mark as To-do"); err != nil {
		t.Fatalf("click Mark as To-do: %v", err)
	}
	got, err = svc.GetNote(seed.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.IsTodo == 0 {
		t.Fatal("Todo did not set is_todo")
	}
	tt.Frame()

	// The checkbox on the list row completes the task in place.
	if err := tt.Click("Mark Seed done"); err != nil {
		t.Fatalf("click list checkbox: %v", err)
	}
	got, err = svc.GetNote(seed.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.TodoCompleted == 0 {
		t.Fatal("list checkbox did not complete the to-do")
	}

	// Delete opens a confirmation dialog; the note is gone only after the
	// dialog's Delete is chosen.
	click(t, tt, "Note actions")
	if err := tt.Click("Delete note…"); err != nil {
		t.Fatalf("click Delete: %v", err)
	}
	if !app.confirmDelete {
		t.Fatal("Delete did not open the confirmation dialog")
	}
	if err := tt.Click("Delete"); err != nil {
		t.Fatalf("confirm Delete: %v", err)
	}
	if app.confirmDelete {
		t.Fatal("confirmation dialog stayed open")
	}
	got, err = svc.GetNote(seed.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got != nil {
		t.Fatalf("deleted note still exists: %#v", got)
	}
}

// TestNativeHistoryAndMove covers the two remaining Phase 1 controls: Back
// and Forward through visited notes, and moving the open note to another
// notebook (including when that removes it from the current notebook view).
func TestNativeHistoryAndMove(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	work := &models.Folder{Title: "Work"}
	archive := &models.Folder{Title: "Archive"}
	if err := svc.CreateNotebook(work); err != nil {
		t.Fatalf("CreateNotebook Work: %v", err)
	}
	if err := svc.CreateNotebook(archive); err != nil {
		t.Fatalf("CreateNotebook Archive: %v", err)
	}
	alpha := addTestNote(t, svc, work.ID, "Alpha", "first")
	beta := addTestNote(t, svc, work.ID, "Beta", "second")

	app.reloadNotebooks()
	app.selectedNotebook = work.ID
	app.reloadNotes()
	// Both notes may share a millisecond, so pick the starting note instead
	// of relying on the list order.
	app.selectedID = beta.ID
	app.reloadNotes()
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("initial note = %#v, want beta", app.note)
	}

	tt := ui.NewTester(app.view, 1200, 800)
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("click Alpha: %v", err)
	}
	if app.note == nil || app.note.ID != alpha.ID {
		t.Fatalf("after click = %#v, want alpha", app.note)
	}

	// The keyboard equivalents. The note editor owns Alt and an arrow on
	// macOS, where that moves the caret by words in every native text field,
	// so the binding from inside a note is Cmd+[ / Cmd+] there, as in a
	// browser; Alt+Left/Right stay the binding elsewhere.
	backMods, backKey := ui.Alt, ui.KeyLeft
	forwardMods, forwardKey := ui.Alt, ui.KeyRight
	if runtime.GOOS == "darwin" {
		backMods, backKey = ui.Cmd, ui.KeyBracketLeft
		forwardMods, forwardKey = ui.Cmd, ui.KeyBracketRight
	}
	tt.Key(backMods, backKey)
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("after %s = %#v, want beta", historyHint(false), app.note)
	}
	tt.Key(forwardMods, forwardKey)
	if app.note == nil || app.note.ID != alpha.ID {
		t.Fatalf("after %s = %#v, want alpha", historyHint(true), app.note)
	}
	if runtime.GOOS == "darwin" {
		// Pins the decision above: while editing, Alt and an arrow must
		// stay the editor's word movement, not a navigation.
		click(t, tt, "Edit")
		click(t, tt, "Note body")
		tt.Key(ui.Alt, ui.KeyLeft)
		if app.note == nil || app.note.ID != alpha.ID {
			t.Fatalf("Alt+Left moved the history while editing; the editor owns it on macOS")
		}
	}

	// Moving Alpha out of Work leaves Beta as the selected row.
	if err := tt.Click("Move note"); err != nil {
		t.Fatalf("click Move note: %v", err)
	}
	if !app.moveOpen {
		t.Fatal("Move did not open the notebook menu")
	}
	if err := tt.Click("Move to Archive"); err != nil {
		t.Fatalf("click Move to Archive: %v", err)
	}
	if app.moveOpen {
		t.Fatal("move menu stayed open")
	}
	moved, err := svc.GetNote(alpha.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if moved == nil || moved.ParentID != archive.ID {
		t.Fatalf("moved note = %#v, want parent %s", moved, archive.ID)
	}
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("note after move = %#v, want beta", app.note)
	}

	// Back reaches the moved note, dropping the Work filter to show it.
	tt.Key(backMods, backKey)
	if app.note == nil || app.note.ID != alpha.ID {
		t.Fatalf("after Back = %#v, want alpha", app.note)
	}
	if app.selectedNotebook != "" {
		t.Fatalf("selectedNotebook = %q, want All notes", app.selectedNotebook)
	}
}

// TestNativeTagFilterAndToggle covers tag assignment and the tag-filtered
// note list, including a note leaving the list when its tag is removed.
func TestNativeTagFilterAndToggle(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	first := addTestNote(t, svc, folder.ID, "First", "one")
	second := addTestNote(t, svc, folder.ID, "Second", "two")
	alpha := &models.Tag{Title: "Alpha"}
	beta := &models.Tag{Title: "Beta"}
	if err := svc.CreateTag(alpha); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	if err := svc.CreateTag(beta); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}

	app.reloadNotebooks()
	app.reloadTags()
	app.selectedID = first.ID
	app.reloadNotes()
	if app.note == nil || app.note.ID != first.ID {
		t.Fatalf("open note = %#v", app.note)
	}

	app.toggleTag(alpha.ID)
	if !app.hasNoteTag(alpha.ID) {
		t.Fatal("toggleTag did not add the tag")
	}
	app.selectedTag = alpha.ID
	app.reloadNotes()
	if len(app.notes) != 1 || app.notes[0].ID != first.ID {
		t.Fatalf("alpha filter = %#v", app.notes)
	}

	// Removing the tag while filtered removes the note from the view.
	app.toggleTag(alpha.ID)
	if app.hasNoteTag(alpha.ID) {
		t.Fatal("toggleTag did not remove the tag")
	}
	if len(app.notes) != 0 || app.note != nil {
		t.Fatalf("after removing the tag: notes=%#v note=%#v", app.notes, app.note)
	}
	if tags, _ := svc.NoteTags(first.ID); len(tags) != 0 {
		t.Fatalf("stored tags = %#v", tags)
	}

	// A different tag shows the other note.
	if err := svc.AddTag(second.ID, beta.ID); err != nil {
		t.Fatalf("AddTag: %v", err)
	}
	app.selectedTag = beta.ID
	app.reloadNotes()
	if len(app.notes) != 1 || app.notes[0].ID != second.ID {
		t.Fatalf("beta filter = %#v", app.notes)
	}
}

// TestNativeConflictsResolve lists the virtual Conflicts notebook and keeps
// the conflict's version on the original note.
func TestNativeConflictsResolve(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	original := addTestNote(t, svc, folder.ID, "Original", "my body")
	conflict := &models.Note{
		ParentID:           folder.ID,
		Title:              "Original (conflict)",
		Body:               "their body",
		IsConflict:         1,
		ConflictOriginalID: original.ID,
	}
	if err := svc.CreateNote(conflict); err != nil {
		t.Fatalf("CreateNote conflict: %v", err)
	}

	app.reloadNotebooks()
	app.selectedNotebook = conflictsRail
	app.reloadNotes()
	if len(app.notes) != 1 || app.notes[0].ID != conflict.ID {
		t.Fatalf("conflicts list = %#v", app.notes)
	}
	if app.note == nil || app.note.ID != conflict.ID {
		t.Fatalf("open conflict = %#v", app.note)
	}

	tt := ui.NewTester(app.view, 1200, 800)
	if !tt.HasText("Conflicts") {
		t.Fatalf("conflicts view not labeled; texts = %v", tt.Texts())
	}
	if err := tt.Click("Resolve conflict"); err != nil {
		t.Fatalf("click Resolve conflict: %v", err)
	}
	if err := tt.Click("Keep this version"); err != nil {
		t.Fatalf("click Keep this version: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Kept this version") {
		t.Fatalf("Keep this version gave no confirmation toast: %v", tt.Texts())
	}

	got, err := svc.GetNote(original.ID)
	if err != nil {
		t.Fatalf("GetNote original: %v", err)
	}
	if got == nil || got.Title != conflict.Title || got.Body != conflict.Body {
		t.Fatalf("resolved original = %#v", got)
	}
	if gone, _ := svc.GetNote(conflict.ID); gone != nil {
		t.Fatalf("conflict still exists: %#v", gone)
	}
	if len(app.notes) != 0 || app.note != nil {
		t.Fatalf("conflicts list after resolve = %#v note %#v", app.notes, app.note)
	}
}

// TestNativeTagManagement creates, renames and deletes a tag through the tag
// rail's header and actions menu.
func TestNativeTagManagement(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	addTestNote(t, svc, folder.ID, "Note", "body")
	app.reloadNotebooks()
	app.reloadTags()
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1200, 800)
	click(t, tt, "Open notebooks")
	if err := tt.Click("New tag"); err != nil {
		t.Fatalf("click New tag: %v", err)
	}
	tt.Type("Alpha")
	if err := tt.Click("Create"); err != nil {
		t.Fatalf("click Create: %v", err)
	}
	if len(app.tags) != 1 || app.tags[0].Title != "Alpha" {
		t.Fatalf("tags after create = %#v", app.tags)
	}

	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("select Alpha: %v", err)
	}
	if app.selectedTag != app.tags[0].ID {
		t.Fatalf("selectedTag = %q", app.selectedTag)
	}

	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("right-click Alpha: %v", err)
	}
	if err := tt.ChooseMenuItem("Rename tag…"); err != nil {
		t.Fatalf("click Rename tag: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Beta")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if len(app.tags) != 1 || app.tags[0].Title != "Beta" {
		t.Fatalf("tags after rename = %#v", app.tags)
	}

	if err := tt.RightClick("Beta"); err != nil {
		t.Fatalf("right-click Beta: %v", err)
	}
	if err := tt.ChooseMenuItem("Delete tag…"); err != nil {
		t.Fatalf("click Delete tag: %v", err)
	}
	if err := tt.Click("Delete tag"); err != nil {
		t.Fatalf("confirm Delete tag: %v", err)
	}
	if len(app.tags) != 0 {
		t.Fatalf("tags after delete = %#v", app.tags)
	}
	if app.selectedTag != "" {
		t.Fatalf("selectedTag after delete = %q", app.selectedTag)
	}
	if page, _ := svc.ListTags(service.Page{Limit: 10}); len(page.Tags) != 0 {
		t.Fatalf("stored tags after delete = %#v", page.Tags)
	}
}

// TestNativeNotebookManagement creates a child notebook through the modal,
// renames it, deletes it with its notes after confirmation, and checks that a
// notebook with children cannot be deleted.
func TestNativeNotebookManagement(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	work := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(work); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	addTestNote(t, svc, work.ID, "Existing", "body")
	app.reloadNotebooks()
	app.selectedNotebook = work.ID
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1200, 800)
	click(t, tt, "Open notebooks")
	if err := tt.Click("New notebook"); err != nil {
		t.Fatalf("click New notebook: %v", err)
	}
	tt.Type("Child")
	if err := tt.Click("Create"); err != nil {
		t.Fatalf("click Create: %v", err)
	}
	child := app.notebookByID(app.selectedNotebook)
	if child == nil || child.Title != "Child" || child.ParentID != work.ID {
		t.Fatalf("created notebook = %#v", child)
	}
	childID := child.ID
	if app.notebookDepth[childID] != 1 {
		t.Fatalf("depth of child = %d, want 1", app.notebookDepth[childID])
	}

	if err := tt.RightClick("Child"); err != nil {
		t.Fatalf("right-click Child: %v", err)
	}
	if err := tt.ChooseMenuItem("Rename notebook…"); err != nil {
		t.Fatalf("click Rename: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Renamed")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if got, _ := svc.GetNotebook(childID); got == nil || got.Title != "Renamed" {
		t.Fatalf("renamed notebook = %#v", got)
	}

	// Put a note in the child, then delete the notebook and that note.
	tt.Key(ui.Cmd, ui.KeyN)
	if app.note == nil || app.note.ParentID != childID {
		t.Fatalf("new note parent = %#v", app.note)
	}
	noteID := app.note.ID
	tt.Type("Note in child")
	time.Sleep(600 * time.Millisecond)
	tt.Frame()

	if err := tt.RightClick("Renamed"); err != nil {
		t.Fatalf("right-click Renamed: %v", err)
	}
	if err := tt.ChooseMenuItem("Delete notebook…"); err != nil {
		t.Fatalf("click Delete notebook: %v", err)
	}
	if err := tt.Click("Delete notebook"); err != nil {
		t.Fatalf("confirm Delete notebook: %v", err)
	}
	if got, _ := svc.GetNotebook(childID); got != nil {
		t.Fatalf("notebook still exists: %#v", got)
	}
	if got, _ := svc.GetNote(noteID); got != nil {
		t.Fatalf("note still exists: %#v", got)
	}
	if app.selectedNotebook != "" {
		t.Fatalf("selectedNotebook = %q, want All notes", app.selectedNotebook)
	}

	// A notebook with a child refuses deletion and keeps both.
	if err := tt.Click("New notebook"); err != nil {
		t.Fatalf("click New notebook: %v", err)
	}
	tt.Type("Parent")
	if err := tt.Click("Create"); err != nil {
		t.Fatalf("click Create: %v", err)
	}
	parentID := app.selectedNotebook
	if err := tt.Click("New notebook"); err != nil {
		t.Fatalf("click New notebook: %v", err)
	}
	tt.Type("Child two")
	if err := tt.Click("Create"); err != nil {
		t.Fatalf("click Create: %v", err)
	}
	if err := tt.Click("Parent"); err != nil {
		t.Fatalf("select Parent: %v", err)
	}
	if err := tt.RightClick("Parent"); err != nil {
		t.Fatalf("right-click Parent: %v", err)
	}
	if err := tt.ChooseMenuItem("Delete notebook…"); err != nil {
		t.Fatalf("click Delete notebook: %v", err)
	}
	if !tt.HasText("Notebook has child notebooks") || tt.HasText("Delete notebook") {
		t.Fatalf("parent deletion should explain the block before confirmation: %v", tt.Texts())
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("dismiss blocked dialog: %v", err)
	}
	if got, _ := svc.GetNotebook(parentID); got == nil {
		t.Fatal("blocked delete removed the parent notebook")
	}
}

// TestNativeSyncRefresh covers the post-sync refresh: a pulled change updates
// an idle open note, while unsaved local edits are left alone.
func TestNativeSyncRefresh(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	note := addTestNote(t, svc, folder.ID, "Local", "local body")
	app.reloadNotebooks()
	app.reloadNotes()
	if app.note == nil || app.note.ID != note.ID {
		t.Fatalf("open note = %#v", app.note)
	}

	remote := *note
	remote.Title = "Pulled"
	remote.Body = "pulled body"
	if err := svc.UpdateNote(&remote); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	app.refreshAfterSync()
	if app.title != "Pulled" || app.body != "pulled body" {
		t.Fatalf("idle note not refreshed: %q %q", app.title, app.body)
	}

	// Unsaved typing wins over a pulled change.
	app.title, app.body = "Mine", "typing"
	app.markDirty()
	remote = *app.note
	remote.Title = "Pulled again"
	remote.Body = "remote again"
	if err := svc.UpdateNote(&remote); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}
	app.refreshAfterSync()
	if app.title != "Mine" || app.body != "typing" {
		t.Fatalf("refresh overwrote local edits: %q %q", app.title, app.body)
	}
}

// TestSyncStatusTransitions covers the state machine the sync footer reads.
func TestSyncStatusTransitions(t *testing.T) {
	st := &syncStatus{}
	if snap := st.snapshot(false); snap.Enabled || snap.Running || snap.Pending {
		t.Fatalf("initial snapshot = %#v", snap)
	}
	st.request()
	if snap := st.snapshot(true); !snap.Enabled || !snap.Pending || snap.Running {
		t.Fatalf("pending snapshot = %#v", snap)
	}
	st.start()
	if snap := st.snapshot(true); snap.Pending || !snap.Running {
		t.Fatalf("running snapshot = %#v", snap)
	}
	st.progress("Uploading")
	if snap := st.snapshot(true); snap.Phase != "Uploading" {
		t.Fatalf("progress snapshot = %#v", snap)
	}
	st.finish(errors.New("offline"))
	if snap := st.snapshot(true); snap.Running || snap.Pending || snap.Err != "offline" || !snap.Last.IsZero() || snap.Phase != "" {
		t.Fatalf("failed snapshot = %#v", snap)
	}
	st.request()
	st.start()
	st.finish(nil)
	if snap := st.snapshot(true); snap.Err != "" || snap.Last.IsZero() {
		t.Fatalf("successful snapshot = %#v", snap)
	}
	last := st.snapshot(true).Last

	// A lock failure is classified, and a retry records when it will run.
	st.finish(fmt.Errorf("sync refused: %w", jsync.ErrExclusiveLock))
	if snap := st.snapshot(true); snap.Kind != syncFailureLock || !snap.Last.Equal(last) {
		t.Fatalf("lock failure snapshot = %#v", snap)
	}
	when := time.Now().Add(time.Minute)
	st.retryIn(when)
	if snap := st.snapshot(true); !snap.Retry.Equal(when) {
		t.Fatalf("retry = %v, want %v", snap.Retry, when)
	}
	st.start()
	if snap := st.snapshot(true); !snap.Retry.IsZero() {
		t.Fatalf("a new pass kept the stale retry: %v", snap.Retry)
	}
	st.finish(nil)

	// A backend without an engine offers nothing to trigger.
	if (&backend{}).SyncNow() {
		t.Fatal("SyncNow on a local-only backend reported true")
	}
}

func noteIndex(rows []*models.NoteSummary, id string) int {
	for i, n := range rows {
		if n.ID == id {
			return i
		}
	}
	return -1
}

// TestNativeAppLoadAndAutosave covers the Phase 1 editing path: the first
// note loads, edits mark the app dirty, and the debounced tick writes both
// title and body through the store.
func TestNativeAppLoadAndAutosave(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	note := addTestNote(t, svc, folder.ID, "First", "alpha body")
	addTestNote(t, svc, folder.ID, "Second", "beta body")

	app.reloadNotebooks()
	app.reloadNotes()
	if len(app.notebooks) != 1 || app.notebooks[0].ID != folder.ID {
		t.Fatalf("notebooks = %#v", app.notebooks)
	}
	if len(app.notes) != 2 {
		t.Fatalf("notes = %d, want 2", len(app.notes))
	}

	app.selectedNote = noteIndex(app.notes, note.ID)
	app.loadNote()
	if app.note == nil || app.note.ID != note.ID {
		t.Fatalf("loaded note = %#v, want %s", app.note, note.ID)
	}
	if app.editing {
		t.Fatal("an existing note should open in preview")
	}
	app.toggleEdit()

	app.title = "Renamed"
	app.body = "alpha with more words"
	app.markDirty()
	if !app.dirty {
		t.Fatal("markDirty did not set dirty")
	}

	// Nothing is written before the debounce deadline.
	app.saveDue = time.Now().Add(time.Minute)
	app.tick()
	got, err := svc.GetNote(note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "First" || got.Body != "alpha body" {
		t.Fatalf("saved before the deadline: %q %q", got.Title, got.Body)
	}

	app.saveDue = time.Now().Add(-time.Millisecond)
	app.tick()
	if app.dirty {
		t.Fatal("tick left the app dirty")
	}
	got, err = svc.GetNote(note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Renamed" || got.Body != "alpha with more words" {
		t.Fatalf("saved note = %q %q", got.Title, got.Body)
	}
	if row := app.notes[noteIndex(app.notes, note.ID)]; row.Title != "Renamed" || row.Excerpt != "alpha with more words" {
		t.Fatalf("row not updated after save: %#v", row)
	}
}

// TestNativeAppSearchAndSelection covers filtering, keeping the open note
// when it is still in the results, and flushing before a note switch.
func TestNativeAppSearchAndSelection(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	alpha := addTestNote(t, svc, folder.ID, "Alpha", "plain text")
	beta := addTestNote(t, svc, folder.ID, "Beta", "kernel panic notes")

	app.reloadNotebooks()
	app.reloadNotes()
	app.selectedNote = noteIndex(app.notes, alpha.ID)
	app.loadNote()

	app.title = "Alpha unsaved"
	app.body = "typed but not debounced yet"
	app.markDirty()

	// A search that still contains the open note keeps the editor state.
	app.query = "alpha"
	app.reloadNotes()
	if len(app.notes) != 1 || app.notes[0].ID != alpha.ID {
		t.Fatalf("search alpha = %#v", app.notes)
	}
	if app.note == nil || app.note.ID != alpha.ID || app.body != "typed but not debounced yet" {
		t.Fatalf("search reset the open note: %#v", app.note)
	}

	// A search that excludes it flushes the old note before loading the new.
	app.query = "kernel"
	app.reloadNotes()
	if len(app.notes) != 1 || app.notes[0].ID != beta.ID {
		t.Fatalf("search kernel = %#v", app.notes)
	}
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("loaded note = %#v, want beta", app.note)
	}
	got, err := svc.GetNote(alpha.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Alpha unsaved" || got.Body != "typed but not debounced yet" {
		t.Fatalf("switch did not flush the old note: %q %q", got.Title, got.Body)
	}

	// Clearing the search restores both notes; selection survives.
	app.query = ""
	app.reloadNotes()
	if len(app.notes) != 2 {
		t.Fatalf("cleared search = %d notes, want 2", len(app.notes))
	}
	if app.selectedID != beta.ID || app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("selection after reload = %q note %#v", app.selectedID, app.note)
	}
}

// TestNativeAppNewNote covers creating a note in the selected notebook and
// creating the default notebook when the vault has none.
func TestNativeAppNewNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	folder := &models.Folder{Title: "Work"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	addTestNote(t, svc, folder.ID, "Existing", "body")
	app.reloadNotebooks()
	app.reloadNotes()
	app.selectedNotebook = folder.ID
	app.selectedID = ""
	app.reloadNotes()

	app.newNote()
	if len(app.notes) != 2 {
		t.Fatalf("notes after new = %d, want 2", len(app.notes))
	}
	if app.note == nil || app.note.ParentID != folder.ID {
		t.Fatalf("new note = %#v, want parent %s", app.note, folder.ID)
	}
	if !app.editing || !app.focusBody {
		t.Fatal("new note should open in the editor with focus")
	}
	app.title = "Fresh"
	app.body = "draft body"
	app.markDirty()
	app.flush()
	got, err := svc.GetNote(app.note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Title != "Fresh" || got.Body != "draft body" {
		t.Fatalf("new note saved = %q %q", got.Title, got.Body)
	}

	// A vault with no notebooks gets a default one rather than a note with
	// an empty parent.
	empty, _ := openNativeTestApp(t)
	empty.newNote()
	if len(empty.notebooks) != 1 || empty.notebooks[0].Title != "Notes" {
		t.Fatalf("default notebooks = %#v", empty.notebooks)
	}
	if empty.note == nil || empty.note.ParentID != empty.notebooks[0].ID {
		t.Fatalf("note in default notebook = %#v", empty.note)
	}
}

// TestNativeSettingsDAV opens Settings on a vault already on target 5 or 6: the
// closed picker names it, and its folder fields hold the loaded values.
func TestNativeSettingsDAV(t *testing.T) {
	for target, name := range map[int]string{5: "Nextcloud", 6: "WebDAV"} {
		t.Run(name, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			app.loadSettings = func() desktopSettings {
				return desktopSettings{Target: target, APIToken: "token", WebDAVURL: "https://dav.example.invalid/Joplin"}
			}
			tt := ui.NewTester(app.view, 1200, 800)
			if err := tt.Click("Settings"); err != nil {
				t.Fatal(err)
			}
			if !tt.HasText(name) {
				t.Fatalf("the picker does not show %q: %v", name, tt.Texts())
			}
			if r, ok := tt.Find(name + " folder URL"); !ok || r.H < 20 {
				t.Fatalf("missing folder field: %#v %v", r, tt.Texts())
			}
			if app.settings.WebDAVURL != "https://dav.example.invalid/Joplin" {
				t.Fatalf("draft URL = %q, want the loaded one", app.settings.WebDAVURL)
			}
		})
	}
}

// openTargetPicker presses the Sync target control, which opens its list.
func openTargetPicker(t *testing.T, tt *ui.Tester) {
	t.Helper()
	trigger, ok := tt.AccessByRole(ui.RolePopUpButton, "Sync target")
	if !ok || trigger.Bounds.W == 0 {
		t.Fatalf("no Sync target picker: %#v %v", trigger.Bounds, tt.Texts())
	}
	tt.ClickAt(trigger.Bounds.X+trigger.Bounds.W/2, trigger.Bounds.Y+trigger.Bounds.H/2)
	tt.Frame()
}

// chooseTarget opens the picker and presses one target by name.
func chooseTarget(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	openTargetPicker(t, tt)
	option, ok := tt.AccessByRole(ui.RoleOption, name)
	if !ok || option.Bounds.H < 20 {
		t.Fatalf("no %q option in the Sync target list: %#v", name, option.Bounds)
	}
	tt.ClickAt(option.Bounds.X+option.Bounds.W/2, option.Bounds.Y+option.Bounds.H/2)
	tt.Frame()
}

// targetOptions returns the names of the Sync target list's options, as drawn.
func targetOptions(tt *ui.Tester) []string {
	var names []string
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleOption && info.Bounds.W > 0 {
			names = append(names, info.Name)
		}
	}
	return names
}

// TestNativeTargetPickerListsEveryTarget opens the list on a vault on Off and
// on one on S3: every target this build offers is there, each once, and a
// profile already on S3 keeps its entry.
func TestNativeTargetPickerListsEveryTarget(t *testing.T) {
	for _, current := range []int{targetOff, targetS3} {
		t.Run(targetLabel(current), func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			app.loadSettings = func() desktopSettings {
				return desktopSettings{Target: current, APIToken: "token-1"}
			}
			tt := ui.NewTester(app.view, 1280, 800)
			click(t, tt, "Settings")
			click(t, tt, "Sync")
			openTargetPicker(t, tt)

			want := allSyncTargets()
			got := targetOptions(tt)
			if len(got) != len(want) {
				t.Fatalf("options = %v, want %d", got, len(want))
			}
			for _, target := range want {
				count := 0
				for _, name := range got {
					if name == targetChoiceLabel(target) {
						count++
					}
				}
				if count != 1 {
					t.Fatalf("%s appears %d times in %v", targetChoiceLabel(target), count, got)
				}
			}
		})
	}
}

// fakeDropbox stands in for the vault's Dropbox link: it authorizes at once,
// reports the URL a real flow would open, and forgets the token on Disconnect.
type fakeDropbox struct {
	token   *jsync.DropboxToken
	account string
	url     string
	key     string
	secret  string
}

func (f *fakeDropbox) Token(context.Context) (*jsync.DropboxToken, error) { return f.token, nil }

func (f *fakeDropbox) Connect(_ context.Context, key, secret string, open func(string)) (*jsync.DropboxToken, string, error) {
	f.key, f.secret = key, secret
	f.url = "https://www.dropbox.com/oauth2/authorize?client_id=" + key
	if open != nil {
		open(f.url)
	}
	token := &jsync.DropboxToken{AppKey: key, AccessToken: "fixture-access", RefreshToken: "fixture-refresh", AccountID: "dbid:fixture"}
	return token, f.account, nil
}

func (f *fakeDropbox) Account(context.Context, *jsync.DropboxToken) (string, error) {
	return f.account, nil
}

func (f *fakeDropbox) Disconnect(context.Context) error {
	f.token = nil
	return nil
}

func (f *fakeDropbox) Store(_ context.Context, token *jsync.DropboxToken) error {
	f.token = token
	return nil
}

// waitForText draws frames until text appears: the sign-in reports on channels
// that one frame drains.
func waitForText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for i := 0; i < 300; i++ {
		tt.Frame()
		if tt.HasText(text) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q; texts = %v", text, tt.Texts())
}

// TestNativeSettingsDropbox drives target 7 the way a user meets it: choose
// Dropbox, find its app fields and Connect, sign in through the browser, see the
// account, save, reopen and still find it connected, then disconnect.
func TestNativeSettingsDropbox(t *testing.T) {
	app, _ := openNativeTestApp(t)
	draft := desktopSettings{Target: targetOff, APIToken: "token-1"}
	app.loadSettings = func() desktopSettings { return draft }
	var applied []desktopSettings
	app.applySettings = func(s desktopSettings) error {
		if err := s.validate(); err != nil {
			return err
		}
		draft = s
		applied = append(applied, s)
		return nil
	}
	link := &fakeDropbox{account: "Ada Lovelace"}
	app.dropbox = link
	var opened []string
	app.openURL = func(_ *ui.Context, url string) { opened = append(opened, url) }

	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Sync")
	chooseTarget(t, tt, "Dropbox")
	if app.settings.Target != targetDropbox {
		t.Fatalf("target after choosing Dropbox = %d", app.settings.Target)
	}
	for _, field := range []string{"Dropbox app key", "Dropbox app secret", "Connect Dropbox"} {
		if _, ok := tt.Find(field); !ok {
			t.Fatalf("the Dropbox card has no %q: %v", field, tt.Texts())
		}
	}

	// An empty app key is refused in place, with the reason on the card.
	click(t, tt, "Save")
	if !app.settingsOpen || !tt.HasText("Enter the Dropbox app key.") {
		t.Fatalf("an empty app key saved: open=%v texts = %v", app.settingsOpen, tt.Texts())
	}
	if len(applied) != 0 {
		t.Fatalf("an invalid Dropbox profile reached the backend: %d", len(applied))
	}

	click(t, tt, "Dropbox app key")
	tt.Type("fixture-key")
	click(t, tt, "Dropbox app secret")
	tt.Type("fixture-secret")
	click(t, tt, "Connect Dropbox")
	waitForText(t, tt, "Connected as Ada Lovelace")
	if len(opened) == 0 || !strings.Contains(opened[0], "client_id=fixture-key") {
		t.Fatalf("the sign-in did not open the authorization URL: %v", opened)
	}
	if link.key != "fixture-key" || link.secret != "fixture-secret" {
		t.Fatalf("the flow got key %q secret %q", link.key, link.secret)
	}
	if _, ok := tt.Find("Disconnect Dropbox"); !ok {
		t.Fatalf("a connected account offers no Disconnect: %v", tt.Texts())
	}

	click(t, tt, "Save")
	if app.settingsOpen {
		t.Fatalf("a connected Dropbox profile did not save: %q", app.settingsErr)
	}
	if len(applied) != 1 {
		t.Fatalf("applied %d times, want 1", len(applied))
	}
	if got := applied[0]; got.Target != targetDropbox || got.DropboxAppKey != "fixture-key" ||
		got.DropboxAppSecret != "fixture-secret" {
		t.Fatalf("applied Dropbox settings = %+v", got)
	}

	// Reopening finds the stored token and the account it named.
	if link.token == nil || link.token.AccountID != "dbid:fixture" || app.storedDropboxAccount(link.token) != "Ada Lovelace" {
		t.Fatal("Save did not commit the token and matching name")
	}
	app.dropbox = &fakeDropbox{token: link.token, account: link.account}
	click(t, tt, "Settings")
	waitForText(t, tt, "Connected as Ada Lovelace")

	click(t, tt, "Disconnect Dropbox")
	tt.Frame()
	if app.settingsDropboxConnected {
		t.Fatal("Disconnect left the dialog connected")
	}
	if _, ok := tt.Find("Connect Dropbox"); !ok {
		t.Fatalf("Disconnect did not bring Connect back: %v", tt.Texts())
	}
	click(t, tt, "Save settings")
	if app.dropbox.(*fakeDropbox).token != nil || !dropboxDisconnected(app.db) || app.storedDropboxAccount(link.token) != "" {
		t.Fatal("Save did not commit the disconnect")
	}
}

// TestNativeSettingsS3 drives target 8: the five connection fields, a refusal
// for each missing one, then a saved profile.
func TestNativeSettingsS3(t *testing.T) {
	app, _ := openNativeTestApp(t)
	draft := desktopSettings{Target: targetOff, APIToken: "token-1"}
	app.loadSettings = func() desktopSettings { return draft }
	var applied []desktopSettings
	app.applySettings = func(s desktopSettings) error {
		if err := s.validate(); err != nil {
			return err
		}
		draft = s
		applied = append(applied, s)
		return nil
	}

	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Sync")
	chooseTarget(t, tt, "S3")
	for _, field := range []string{
		"S3 endpoint", "S3 region", "S3 bucket", "S3 access key", "S3 secret key",
	} {
		if _, ok := tt.Find(field); !ok {
			t.Fatalf("the S3 card has no %q: %v", field, tt.Texts())
		}
	}

	// The endpoint is optional (AWS's own is the default) and the key pair may
	// come from the environment, so the bucket is the first thing refused.
	for _, key := range []string{"AWS_ACCESS_KEY_ID", "ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "SECRET_ACCESS_KEY"} {
		t.Setenv(key, "")
	}
	clickField := func(label string) {
		t.Helper()
		for i := 0; i < 12; i++ {
			tt.Scroll(640, 400, 0, -160)
			tt.Frame()
		}
		for i := 0; i < 20; i++ {
			if err := tt.Click(label); err == nil {
				tt.Frame()
				return
			}
			tt.Scroll(640, 400, 0, 80)
			tt.Frame()
		}
		t.Fatalf("click %s: field never came into view", label)
	}
	for _, step := range []struct{ label, value, refusal string }{
		{"", "", "Enter the S3 bucket."},
		{"S3 bucket", "joplin", "Enter the S3 access key and secret key."},
		{"S3 access key", "fixture-access", "Enter the S3 access key and secret key."},
		{"S3 endpoint", "https://s3.example.invalid", "Enter the S3 access key and secret key."},
	} {
		if step.label != "" {
			clickField(step.label)
			tt.Type(step.value)
		}
		click(t, tt, "Save")
		if !app.settingsOpen || !tt.HasText(step.refusal) {
			t.Fatalf("saving with %q did not refuse with %q: open=%v texts = %v",
				step.value, step.refusal, app.settingsOpen, tt.Texts())
		}
	}
	if len(applied) != 0 {
		t.Fatalf("an invalid S3 profile reached the backend: %d", len(applied))
	}

	scrollTo := func(label string) {
		for i := 0; i < 8; i++ {
			r, ok := tt.Find(label)
			if ok && r.H >= 12 && r.Y >= 0 && r.Y+r.H <= 760 {
				return
			}
			dy := float32(120)
			if ok && r.Y < 0 {
				dy = -120
			}
			tt.Scroll(640, 400, 0, dy)
			tt.Frame()
		}
	}
	for _, value := range []struct{ label, text string }{
		{"S3 region", "eu-central-1"},
		{"S3 secret key", "fixture-secret"},
	} {
		scrollTo(value.label)
		click(t, tt, value.label)
		tt.Type(value.text)
	}
	scrollTo("Path-style addressing")
	if _, ok := tt.Find("Path-style addressing"); !ok {
		t.Fatalf("the S3 card has no path-style toggle: %v", tt.Texts())
	}
	click(t, tt, "Save")
	if app.settingsOpen {
		t.Fatalf("a filled S3 profile did not save: %q", app.settingsErr)
	}
	if len(applied) != 1 {
		t.Fatalf("applied %d times, want 1", len(applied))
	}
	got := applied[0]
	if got.Target != targetS3 || got.S3URL != "https://s3.example.invalid" ||
		got.S3Bucket != "joplin" || got.S3Region != "eu-central-1" ||
		got.S3AccessKey != "fixture-access" || got.S3SecretKey != "fixture-secret" {
		t.Fatalf("applied S3 settings = %+v", got)
	}
}

// TestNativeTargetPickerKeyboard chooses with the keys alone: Escape closes the
// list, the arrows open it and move, and Enter chooses.
func TestNativeTargetPickerKeyboard(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings { return desktopSettings{Target: targetOff, APIToken: "token-1"} }
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Sync")

	openTargetPicker(t, tt)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleOption, "WebDAV"); ok {
		t.Fatal("Escape left the Sync target list open")
	}

	tt.Key(0, ui.KeyDown) // opens the list on the choice
	tt.Frame()
	tt.Key(0, ui.KeyDown) // File system
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.settings.Target != targetFolder {
		t.Fatalf("target after the keys = %d, want File system", app.settings.Target)
	}
	if _, ok := tt.AccessByRole(ui.RoleOption, "File system"); ok {
		t.Fatal("Enter left the Sync target list open")
	}
}

// TestNativeTargetPickerOffHidesFields picks Off after WebDAV: its folder
// fields go away and no other target's fields show.
func TestNativeTargetPickerOffHidesFields(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetWebDAV, APIToken: "token-1", WebDAVURL: "https://dav.example.invalid/Joplin"}
	}
	app.openSettings()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if _, ok := tt.Find("WebDAV folder URL"); !ok {
		t.Fatal("the WebDAV fields did not show")
	}

	chooseTarget(t, tt, "Off")
	if app.settings.Target != targetOff {
		t.Fatalf("target after Off = %d", app.settings.Target)
	}
	for _, label := range []string{"WebDAV folder URL", "Sync folder path", "Joplin Server URL"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("%s still shows with Off", label)
		}
	}
	if !tt.HasText("Local only") {
		t.Fatal("Off does not say the notes stay on this device")
	}
	if tt.HasText("Nothing leaves this device.") || tt.HasText("Connection") {
		t.Fatalf("the sync footer repeats helper copy or labels: %v", tt.Texts())
	}
}

// TestNativeTargetPickerKeepsConfiguredS3 opens a vault already on S3: the
// picker names it, its fields load from the stored profile, and saving keeps it
// rather than wiping it.
func TestNativeTargetPickerKeepsConfiguredS3(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{
			Target: targetS3, APIToken: "token-1",
			S3URL: "https://s3.example.invalid", S3Region: "eu-central-1",
			S3Bucket: "joplin-notes", S3AccessKey: "fixture-access",
			S3SecretKey: "fixture-secret",
		}
	}
	var applied []desktopSettings
	app.applySettings = func(s desktopSettings) error {
		if err := s.validate(); err != nil {
			return err
		}
		applied = append(applied, s)
		return nil
	}
	app.openSettings()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if !tt.HasText("S3") {
		t.Fatalf("the picker does not show S3: %v", tt.Texts())
	}
	if _, ok := tt.Find("S3 bucket"); !ok {
		t.Fatalf("the stored S3 fields did not load: %v", tt.Texts())
	}
	for _, label := range []string{"Sync folder path", "Joplin Server URL", "WebDAV folder URL", "Nextcloud folder URL"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("%s shows for S3", label)
		}
	}

	click(t, tt, "Save")
	if len(applied) != 1 {
		t.Fatalf("applied %d times, want 1 (error %q)", len(applied), app.settingsErr)
	}
	if got := applied[0]; got.Target != targetS3 || got.S3Bucket != "joplin-notes" || got.S3AccessKey != "fixture-access" {
		t.Fatalf("save changed the S3 profile: %+v", got)
	}
}

// TestNativeSettingsDialog drives the real settings form: load the current
// values, switch the target, type the target's fields, save, and check that a
// rejected save stays open with the reason instead of closing.
func TestNativeSettingsDialog(t *testing.T) {
	app, _ := openNativeTestApp(t)

	var applied []desktopSettings
	app.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetOff, APIToken: "token-1"}
	}
	app.applySettings = func(s desktopSettings) error {
		if err := s.validate(); err != nil {
			return err
		}
		applied = append(applied, s)
		return nil
	}

	tt := ui.NewTester(app.view, 1200, 800)
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !app.settingsOpen {
		t.Fatal("Settings did not open the dialog")
	}
	if !tt.HasText("Appearance") {
		t.Fatalf("General page not drawn; texts = %v", tt.Texts())
	}
	if app.settings.APIToken != "token-1" {
		t.Fatalf("draft token = %q, want the loaded one", app.settings.APIToken)
	}
	click(t, tt, "Sync")
	if !tt.HasText("Synchronization") {
		t.Fatalf("Sync page not drawn; texts = %v", tt.Texts())
	}

	chooseTarget(t, tt, "File system")
	if app.settings.Target != targetFolder {
		t.Fatalf("target after choosing File system = %d", app.settings.Target)
	}
	if err := tt.Click("Sync folder path"); err != nil {
		t.Fatalf("click the folder field: %v", err)
	}
	tt.Type("/vault/sync")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if len(applied) != 1 {
		t.Fatalf("applied %d times, want 1", len(applied))
	}
	if got := applied[0]; got.Target != targetFolder || got.LocalDir != "/vault/sync" || got.APIToken != "token-1" {
		t.Fatalf("applied = %+v", got)
	}
	if app.settingsOpen {
		t.Fatal("the dialog stayed open after a successful save")
	}

	// A server target without a URL is refused in place, with the reason.
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("reopen Settings: %v", err)
	}
	click(t, tt, "Sync")
	chooseTarget(t, tt, "Joplin Server")
	if app.settings.Target != targetServer {
		t.Fatalf("target after choosing Joplin Server = %d", app.settings.Target)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if !app.settingsOpen {
		t.Fatal("an invalid save closed the dialog")
	}
	if app.settingsErr == "" || !tt.HasText("Enter the Joplin Server URL.") {
		t.Fatalf("validation reason not shown: %q texts = %v", app.settingsErr, tt.Texts())
	}
	if len(applied) != 1 {
		t.Fatalf("an invalid save reached the backend: %d", len(applied))
	}

	// Fill every required server field and save.
	for label, value := range map[string]string{
		"Joplin Server URL":       "https://sync.example.com",
		"Server account email":    "me@example.com",
		"Server account password": "hunter2",
	} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		tt.Type(value)
	}
	click(t, tt, "Security")
	if err := tt.Click("E2EE master password"); err != nil {
		t.Fatalf("click master password: %v", err)
	}
	tt.Type("master pass")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if app.settingsOpen {
		t.Fatalf("valid server settings did not save: %q", app.settingsErr)
	}
	if len(applied) != 2 {
		t.Fatalf("applied %d times after the fix, want 2", len(applied))
	}
	got := applied[1]
	if got.Target != targetServer || got.ServerURL != "https://sync.example.com" ||
		got.Username != "me@example.com" || got.Password != "hunter2" || got.MasterPassword != "master pass" {
		t.Fatalf("applied server settings = %+v", got)
	}
}

// TestNativeSettingsWebDAV drives the WebDAV target the way a user meets it:
// choose the target, type the folder and its credentials, save, then reopen
// the dialog and find the same values with the password still hidden.
func TestNativeSettingsWebDAV(t *testing.T) {
	app, _ := openNativeTestApp(t)
	draft := desktopSettings{Target: targetOff, APIToken: "token-1"}
	app.loadSettings = func() desktopSettings { return draft }
	var applied []desktopSettings
	app.applySettings = func(s desktopSettings) error {
		if err := s.validate(); err != nil {
			return err
		}
		draft = s
		applied = append(applied, s)
		return nil
	}

	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Sync")
	chooseTarget(t, tt, "WebDAV")
	if app.settings.Target != targetWebDAV {
		t.Fatalf("target after choosing WebDAV = %d", app.settings.Target)
	}
	if _, ok := tt.Find("WebDAV folder URL"); !ok {
		t.Fatalf("the WebDAV fields are missing: %v", tt.Texts())
	}

	// The folder is required; an empty one is refused in place.
	click(t, tt, "Save")
	if !app.settingsOpen || !tt.HasText("Enter the WebDAV folder URL.") {
		t.Fatalf("an empty WebDAV URL was not refused: %q", app.settingsErr)
	}
	if len(applied) != 0 {
		t.Fatalf("an invalid save reached the backend: %d", len(applied))
	}

	for label, value := range map[string]string{
		"WebDAV folder URL": "https://dav.example.com/Joplin",
		"WebDAV username":   "alice",
		"WebDAV password":   "fixture-webdav-secret",
	} {
		click(t, tt, label)
		tt.Type(value)
	}
	click(t, tt, "Save")
	if app.settingsOpen {
		t.Fatalf("valid WebDAV settings did not save: %q", app.settingsErr)
	}
	if len(applied) != 1 {
		t.Fatalf("applied %d times, want 1", len(applied))
	}
	got := applied[0]
	if got.Target != targetWebDAV || got.WebDAVURL != "https://dav.example.com/Joplin" ||
		got.WebDAVUsername != "alice" || got.WebDAVPassword != "fixture-webdav-secret" {
		t.Fatalf("applied WebDAV settings = %+v", got)
	}

	// Reopening shows what was saved, with the password masked again.
	click(t, tt, "Settings")
	if app.settingsReveal {
		t.Fatal("reopening Settings left the passwords revealed")
	}
	if app.settings.Target != targetWebDAV || app.settings.WebDAVURL != got.WebDAVURL ||
		app.settings.WebDAVUsername != "alice" || app.settings.WebDAVPassword != "fixture-webdav-secret" {
		t.Fatalf("reopened settings = %+v", app.settings)
	}
	if tt.HasText("fixture-webdav-secret") {
		t.Fatal("the WebDAV password is readable while masked")
	}

	// Nextcloud is the same folder protocol with its own URL shape and hint.
	chooseTarget(t, tt, "Nextcloud")
	if app.settings.Target != targetNextcloud {
		t.Fatalf("target after choosing Nextcloud = %d", app.settings.Target)
	}
	if _, ok := tt.Find("Nextcloud folder URL"); !ok {
		t.Fatalf("the Nextcloud fields are missing: %v", tt.Texts())
	}
	if !tt.HasText("app password") {
		t.Fatalf("the Nextcloud app-password hint is missing: %v", tt.Texts())
	}
}

// TestNativeSettingsOpensConfiguredWebDAVProfile proves a vault already on
// target 6 or 5 opens on its own segment, shows its fields, and keeps the
// target when saved. It used to open on Off, with no way back.
func TestNativeSettingsOpensConfiguredWebDAVProfile(t *testing.T) {
	for _, target := range []int{targetWebDAV, targetNextcloud} {
		t.Run(targetLabel(target), func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			stored := desktopSettings{
				Target: target, APIToken: "token-1",
				WebDAVURL:      "https://dav.example.invalid/Joplin",
				WebDAVUsername: "alice", WebDAVPassword: "fixture-webdav-secret",
			}
			app.loadSettings = func() desktopSettings { return stored }
			var applied []desktopSettings
			app.applySettings = func(s desktopSettings) error {
				if err := s.validate(); err != nil {
					return err
				}
				applied = append(applied, s)
				return nil
			}

			app.openSettings()
			tt := ui.NewTester(app.view, 1280, 800)
			tt.Frame()
			if !tt.HasText(targetLabel(target)) {
				t.Fatalf("the picker does not open on %s: %v", targetLabel(target), tt.Texts())
			}
			if _, ok := tt.Find(targetLabel(target) + " folder URL"); !ok {
				t.Fatalf("the dialog did not show the folder fields: %v", tt.Texts())
			}

			click(t, tt, "Save")
			if len(applied) != 1 {
				t.Fatalf("applied %d times, want 1 (error %q)", len(applied), app.settingsErr)
			}
			got := applied[0]
			if got.Target != target || got.WebDAVURL != stored.WebDAVURL ||
				got.WebDAVUsername != stored.WebDAVUsername || got.WebDAVPassword != stored.WebDAVPassword {
				t.Fatalf("save reset the configured WebDAV target: %+v", got)
			}
		})
	}
}

// TestNativeSortMenu switches the note-list order through the Sort popover.
// The order must match the store's, and the selection must stay on a note.
func TestNativeSortMenu(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	for _, title := range []string{"Delta", "alpha", "Charlie"} {
		addTestNote(t, svc, "", title, "body of "+title)
	}
	app.reloadNotes()
	if len(app.notes) != 3 {
		t.Fatalf("seeded %d notes, want 3", len(app.notes))
	}

	tt := ui.NewTester(app.view, 1200, 800)
	// Sort is a rare action: it lives behind the list's overflow control rather
	// than holding a permanent slot in the header.
	if _, ok := tt.Find("Sort"); ok {
		t.Fatal("the list header still shows a permanent Sort control")
	}
	if err := tt.Click("List options"); err != nil {
		t.Fatalf("click List options: %v", err)
	}
	if !app.sortOpen {
		t.Fatal("List options did not open its menu")
	}
	if err := tt.Click("Title A-Z"); err != nil {
		t.Fatalf("click Title A-Z: %v", err)
	}
	if app.sort != string(store.SortTitleAsc) {
		t.Fatalf("sort = %q, want %q", app.sort, store.SortTitleAsc)
	}
	if got := strings.Join(noteTitles(app.notes), ","); got != "alpha,Charlie,Delta" {
		t.Fatalf("title order = %s", got)
	}
	if app.sortOpen {
		t.Fatal("the sort menu stayed open after choosing")
	}

	if err := tt.Click("List options"); err != nil {
		t.Fatalf("reopen List options: %v", err)
	}
	if err := tt.Click("Title Z-A"); err != nil {
		t.Fatalf("click Title Z-A: %v", err)
	}
	if got := strings.Join(noteTitles(app.notes), ","); got != "Delta,Charlie,alpha" {
		t.Fatalf("descending title order = %s", got)
	}

	// The selected row still opens its note after the reorder.
	if err := tt.Click("Charlie"); err != nil {
		t.Fatalf("select Charlie: %v", err)
	}
	if app.note == nil || app.note.Title != "Charlie" {
		t.Fatalf("selected note = %#v", app.note)
	}
}

func noteTitles(notes []*models.NoteSummary) []string {
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.Title)
	}
	return out
}

// TestNativeSavedSearches saves the active query from the search row, applies
// it from the menu, and deletes it. The list must survive a fresh app instance
// (it lives in key_values, not in memory).
func TestNativeSavedSearches(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	addTestNote(t, svc, "", "Work todo", "finish the report")
	addTestNote(t, svc, "", "Groceries", "milk")
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1200, 800)
	if err := tt.Click("Search notes"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	tt.Type("report")
	tt.Advance(nativeSearchDelay)
	if len(app.notes) != 1 || app.notes[0].Title != "Work todo" {
		t.Fatalf("search results = %v", app.notes)
	}

	if err := tt.Click("Saved searches"); err != nil {
		t.Fatalf("open saved searches: %v", err)
	}
	if !app.savedMenuOpen {
		t.Fatal("the saved-search menu did not open")
	}
	if err := tt.Click("Save current search…"); err != nil {
		t.Fatalf("click Save current search: %v", err)
	}
	if !app.savedOpen {
		t.Fatal("the save dialog did not open")
	}
	tt.Type("Work")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	if app.savedOpen || app.savedErr != "" {
		t.Fatalf("save dialog stayed open: %q", app.savedErr)
	}
	if len(app.savedSearches) != 1 || app.savedSearches[0].Name != "Work" || app.savedSearches[0].Query != "report" {
		t.Fatalf("saved searches = %+v", app.savedSearches)
	}

	// A fresh view over the same vault loads the list.
	if fresh := newNativeApp(db); len(fresh.savedSearches) != 1 || fresh.savedSearches[0].Name != "Work" {
		t.Fatalf("reloaded saved searches = %+v", fresh.savedSearches)
	}

	// Clearing the query and applying the saved search restores it.
	app.query = ""
	app.reloadNotes()
	tt.Frame()
	if len(app.notes) != 2 {
		t.Fatalf("cleared search still filters: %v", app.notes)
	}
	if err := tt.Click("Saved searches"); err != nil {
		t.Fatalf("reopen saved searches: %v", err)
	}
	if err := tt.Click("Apply saved search Work"); err != nil {
		t.Fatalf("apply saved search: %v", err)
	}
	if app.query != "report" || len(app.notes) != 1 || app.notes[0].Title != "Work todo" {
		t.Fatalf("applied query %q, notes %v", app.query, app.notes)
	}
	if app.savedMenuOpen {
		t.Fatal("the saved-search menu stayed open after applying")
	}

	// Deleting removes it from the menu and from the vault.
	if err := tt.Click("Saved searches"); err != nil {
		t.Fatalf("reopen saved searches: %v", err)
	}
	if err := tt.Click("Delete saved search Work"); err != nil {
		t.Fatalf("delete saved search: %v", err)
	}
	tt.Frame()
	if len(app.savedSearches) != 1 {
		t.Fatal("saved search removed before confirmation")
	}
	if err := tt.Click("Delete saved search"); err != nil {
		t.Fatalf("confirm delete saved search: %v", err)
	}
	if len(app.savedSearches) != 0 {
		t.Fatalf("saved searches after delete = %+v", app.savedSearches)
	}
	if fresh := newNativeApp(db); len(fresh.savedSearches) != 0 {
		t.Fatalf("deleted search came back: %+v", fresh.savedSearches)
	}
}

// TestNativeSavedSearchReplacesByName checks that saving an existing name
// updates its query instead of duplicating the entry, and that an empty name
// is refused in the dialog.
func TestNativeSavedSearchReplacesByName(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	addTestNote(t, svc, "", "Alpha", "first")
	addTestNote(t, svc, "", "Beta", "second")
	app.reloadNotes()

	save := func(query, name string) {
		app.query = query
		app.openSaveSearch()
		app.savedName = name
		app.submitSavedSearch()
	}

	save("first", "  Work  ")
	if len(app.savedSearches) != 1 || app.savedSearches[0].Name != "Work" || app.savedSearches[0].Query != "first" {
		t.Fatalf("after first save = %+v", app.savedSearches)
	}
	save("second", "work")
	if len(app.savedSearches) != 1 || app.savedSearches[0].Query != "second" {
		t.Fatalf("after replacing = %+v", app.savedSearches)
	}

	app.savedName = "   "
	app.savedOpen = true
	app.submitSavedSearch()
	if !app.savedOpen || app.savedErr == "" {
		t.Fatalf("empty name accepted: open=%v err=%q", app.savedOpen, app.savedErr)
	}
	app.savedOpen = false
}

// TestNativeBulkMoveAndDelete drives multi-select through the real list: a
// plain click chooses one row, Cmd/Ctrl-click adds another, and the bulk bar
// moves both notes or deletes them after confirmation.
func TestNativeBulkMoveAndDelete(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	inbox := &models.Folder{Title: "Inbox"}
	target := &models.Folder{Title: "Target"}
	for _, f := range []*models.Folder{inbox, target} {
		if err := svc.CreateNotebook(f); err != nil {
			t.Fatalf("CreateNotebook: %v", err)
		}
	}
	alpha := addTestNote(t, svc, inbox.ID, "Alpha", "first")
	beta := addTestNote(t, svc, inbox.ID, "Beta", "second")
	gamma := addTestNote(t, svc, inbox.ID, "Gamma", "third")

	app.reloadNotebooks()
	app.selectedNotebook = inbox.ID
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1200, 800)
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("select Alpha: %v", err)
	}
	if err := tt.ClickWith(ui.Cmd, "Beta"); err != nil {
		t.Fatalf("cmd-click Beta: %v", err)
	}
	if app.selection.Len() != 2 {
		t.Fatalf("selection = %d rows, want 2", app.selection.Len())
	}
	if !tt.HasText("2 selected") {
		t.Fatalf("bulk bar missing; texts = %v", tt.Texts())
	}

	// Move both to Target.
	if err := tt.Click("Move selected notes"); err != nil {
		t.Fatalf("open bulk move: %v", err)
	}
	if !app.bulkMoveOpen {
		t.Fatal("bulk move menu did not open")
	}
	if err := tt.Click("Move to Target"); err != nil {
		t.Fatalf("click Target: %v", err)
	}
	for _, n := range []*models.Note{alpha, beta} {
		got, err := svc.GetNote(n.ID)
		if err != nil || got == nil {
			t.Fatalf("GetNote %s: %v", n.ID, err)
		}
		if got.ParentID != target.ID {
			t.Fatalf("%s parent = %q, want %q", n.Title, got.ParentID, target.ID)
		}
	}
	if app.selection.Len() != 0 {
		t.Fatalf("selection after move = %d rows", app.selection.Len())
	}
	if got, _ := svc.GetNote(gamma.ID); got == nil || got.ParentID != inbox.ID {
		t.Fatalf("Gamma moved unexpectedly: %#v", got)
	}

	// Select two others in All notes and delete them; Beta is one of them, so
	// the open editor must let go of it instead of saving it back.
	app.selectedNotebook = ""
	app.reloadNotes()
	tt.Frame()
	if err := tt.Click("Beta"); err != nil {
		t.Fatalf("select Beta: %v", err)
	}
	if app.note == nil || app.note.ID != beta.ID {
		t.Fatalf("open note = %#v, want Beta", app.note)
	}
	if err := tt.ClickWith(ui.Cmd, "Gamma"); err != nil {
		t.Fatalf("cmd-click Gamma: %v", err)
	}
	if err := tt.Click("Delete selected notes"); err != nil {
		t.Fatalf("open bulk delete: %v", err)
	}
	if !app.confirmBulkDelete {
		t.Fatal("bulk delete confirmation did not open")
	}
	if !tt.HasText("The 2 selected notes") {
		t.Fatalf("confirmation does not name the count; texts = %v", tt.Texts())
	}
	if err := tt.Click("Delete notes"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	for _, n := range []*models.Note{beta, gamma} {
		if got, _ := svc.GetNote(n.ID); got != nil {
			t.Fatalf("%s still exists after bulk delete", n.Title)
		}
	}
	if got, _ := svc.GetNote(alpha.ID); got == nil {
		t.Fatal("bulk delete removed an unselected note")
	}
	if app.saveErr != "" {
		t.Fatalf("save error after bulk delete: %s", app.saveErr)
	}
	if app.note != nil && app.note.ID == beta.ID {
		t.Fatal("the editor kept a deleted note")
	}
}

// TestNativeSelectionPrunesOnFilter checks that a selection made under one
// filter does not linger (and count) after the rows change.
func TestNativeSelectionPrunesOnFilter(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	addTestNote(t, svc, "", "Alpha", "first")
	addTestNote(t, svc, "", "Beta", "second")
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1200, 800)
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("select Alpha: %v", err)
	}
	if app.selection.Len() != 1 {
		t.Fatalf("selection = %d, want 1", app.selection.Len())
	}
	if err := tt.Click("Search notes"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	tt.Type("second")
	tt.Advance(nativeSearchDelay)
	if app.selection.Len() != 0 {
		t.Fatalf("hidden note stayed selected: %d", app.selection.Len())
	}
	if tt.HasText("selected") {
		t.Fatalf("bulk bar still shows; texts = %v", tt.Texts())
	}
}

// TestNativeDragNoteToNotebook simulates a real pointer drag: press a row, move
// past the drag threshold onto a notebook in the sidebar, release. A chosen row
// drags the whole choice.
func TestNativeDragNoteToNotebook(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	inbox := &models.Folder{Title: "Inbox"}
	target := &models.Folder{Title: "Target"}
	for _, f := range []*models.Folder{inbox, target} {
		if err := svc.CreateNotebook(f); err != nil {
			t.Fatalf("CreateNotebook: %v", err)
		}
	}
	alpha := addTestNote(t, svc, inbox.ID, "Alpha", "first")
	beta := addTestNote(t, svc, inbox.ID, "Beta", "second")
	gamma := addTestNote(t, svc, inbox.ID, "Gamma", "third")

	app.reloadNotebooks()
	app.selectedNotebook = inbox.ID
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1200, 800)
	drag := func(from, to string) {
		t.Helper()
		src, ok := tt.AccessByRole(ui.RoleListItem, from)
		if !ok {
			t.Fatalf("no note row %q", from)
		}
		dst, ok := tt.Find(to)
		if !ok {
			t.Fatalf("no notebook %q", to)
		}
		sx, sy := src.Bounds.X+src.Bounds.W/2, src.Bounds.Y+src.Bounds.H/2
		dx, dy := dst.X+dst.W/2, dst.Y+dst.H/2
		tt.Press(sx, sy)
		tt.Move(sx+6, sy+6)
		tt.Move((sx+dx)/2, (sy+dy)/2)
		tt.Move(dx, dy)
		if !tt.HasText("Move to “" + to + "”") {
			t.Fatal("destination did not confirm the move")
		}
		tt.Release(dx, dy)
		tt.Frame()
		tt.Frame()
	}

	// A single, unchosen row drags itself.
	click(t, tt, "Open notebooks")
	drag("Alpha", "Target")
	if got, _ := svc.GetNote(alpha.ID); got == nil || got.ParentID != target.ID {
		t.Fatalf("Alpha parent = %#v, want Target", got)
	}
	if got, _ := svc.GetNote(beta.ID); got == nil || got.ParentID != inbox.ID {
		t.Fatalf("Beta moved with a single-row drag: %#v", got)
	}

	// A chosen row drags the whole choice.
	app.selectedNotebook = ""
	app.reloadNotes()
	tt.Frame()
	clickRow := func(title string, mods ui.Modifiers) {
		bounds, ok := tt.Find(title)
		if !ok {
			t.Fatalf("row %q missing", title)
		}
		x, y := bounds.X+bounds.W/2, bounds.Y+bounds.H/2
		tt.Move(x, y)
		tt.ClickAtWith(mods, x, y)
		tt.Frame()
	}
	clickRow("Beta", 0)
	clickRow("Gamma", ui.Cmd)
	clickRow("Alpha", ui.Cmd) // already in Target; only Beta and Gamma should count
	if app.selection.Len() != 3 {
		t.Fatalf("selection = %d, want 3", app.selection.Len())
	}
	drag("Gamma", "Target")
	for _, n := range []*models.Note{beta, gamma} {
		got, _ := svc.GetNote(n.ID)
		if got == nil || got.ParentID != target.ID {
			t.Fatalf("%s parent = %#v, want Target", n.Title, got)
		}
	}
	if app.selection.Len() != 0 {
		t.Fatalf("selection survived the drag: %d", app.selection.Len())
	}
	if !tt.HasText("Moved 2 notes to “Target”") {
		t.Fatalf("bulk move result missing; texts=%v", tt.Texts())
	}
}

// TestSyncNoticeStates pins the footer's words for each state. A lock or a
// lost connection reads as paused, and says when the loop retries; a refusal
// that needs the user keeps the reason.
func TestSyncNoticeStates(t *testing.T) {
	last := time.Date(2026, 10, 19, 15, 4, 0, 0, time.Local)
	retry := time.Date(2026, 10, 19, 15, 5, 0, 0, time.Local)

	cases := []struct {
		name string
		snap syncSnapshot
		line string
		hint string
		err  bool
	}{
		{
			name: "local only",
			snap: syncSnapshot{},
			line: "Local only",
			hint: "Notes stay on this computer.",
		},
		{
			name: "running",
			snap: syncSnapshot{Enabled: true, Running: true},
			line: "Sync queued…",
			hint: "Not synced yet",
		},
		{
			name: "pending after success",
			snap: syncSnapshot{Enabled: true, Pending: true, Last: last},
			line: "Sync queued…",
			hint: "last synced 15:04",
		},
		{
			name: "uploading after success",
			snap: syncSnapshot{Enabled: true, Running: true, Phase: "Uploading", Last: last},
			line: "Uploading…",
			hint: "last synced 15:04",
		},
		{
			name: "checking items after success",
			snap: syncSnapshot{Enabled: true, Running: true, Phase: "Checking items — 2138 of 7541", Last: last},
			line: "Checking items — 2138 of 7541…",
			hint: "last synced 15:04",
		},
		{
			name: "never synced",
			snap: syncSnapshot{Enabled: true},
			line: "Not synced yet",
		},
		{
			name: "synced",
			snap: syncSnapshot{Enabled: true, Last: last},
			line: "Synced 15:04",
		},
		{
			name: "locked",
			snap: syncSnapshot{Enabled: true, Last: last, Err: "sync refused: active exclusive lock", Kind: syncFailureLock, Retry: retry},
			line: "Sync paused · another device is syncing",
			hint: "last synced 15:04 · retrying at 15:05",
		},
		{
			name: "locked without history",
			snap: syncSnapshot{Enabled: true, Err: "lock", Kind: syncFailureLock},
			line: "Sync paused · another device is syncing",
			hint: "Another device is syncing this vault.",
		},
		{
			name: "offline",
			snap: syncSnapshot{Enabled: true, Last: last, Err: "dial tcp: no such host", Kind: syncFailureOffline, Retry: retry},
			line: "Offline · sync paused",
			hint: "Changes are kept here · last synced 15:04 · retrying at 15:05",
		},
		{
			name: "target too new",
			snap: syncSnapshot{Enabled: true, Err: "sync refused: sync target format is newer than this client supports", Kind: syncFailureTarget},
			line: "Sync stopped · target needs a newer Joplin",
			hint: "sync refused: sync target format is newer than this client supports",
			err:  true,
		},
		{
			name: "refused",
			snap: syncSnapshot{Enabled: true, Last: last, Err: "invalid credentials", Kind: syncFailureOther, Retry: retry},
			line: "Sync failed",
			hint: "invalid credentials · last synced 15:04 · retrying at 15:05",
			err:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := syncNoticeFor(tc.snap)
			if got.Line != tc.line || got.Hint != tc.hint || got.Err != tc.err {
				t.Fatalf("notice = %+v, want line %q hint %q err %v", got, tc.line, tc.hint, tc.err)
			}
		})
	}
}

// TestSyncRetryPolicy covers which failures the loop retries on its own: a
// lock and a lost connection clear; a rejected login does not.
func TestSyncRetryPolicy(t *testing.T) {
	offline := fmt.Errorf("list folder: %w", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")})
	cases := []struct {
		name string
		err  error
		want time.Duration
	}{
		{"none", nil, 0},
		{"lock", fmt.Errorf("sync refused: %w", jsync.ErrExclusiveLock), syncRetryLock},
		{"network", offline, syncRetryNetwork},
		{"unresolved host", errors.New("Get \"https://api.dropboxapi.com\": dial tcp: lookup api.dropboxapi.com: no such host"), syncRetryNetwork},
		{"target too new", fmt.Errorf("sync refused: %w", jsync.ErrSyncTargetUnsupported), 0},
		{"bad credentials", errors.New("invalid credentials"), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retryAfter(tc.err); got != tc.want {
				t.Fatalf("retryAfter(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// TestNativeLocalOnlyFooterOffersSetup checks the footer of a vault without a
// target: it says notes stay local and the first button opens the sync setup
// instead of a Sync now that could do nothing.
func TestNativeLocalOnlyFooterOffersSetup(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings { return desktopSettings{Target: targetOff} }

	tt := ui.NewTester(app.view, 1200, 800)
	if !tt.HasText("Notes stay on this computer.") {
		t.Fatalf("local-only footer lacks its explanation; texts = %v", tt.Texts())
	}
	if tt.HasText("Sync now") {
		t.Fatalf("local-only footer offers a useless Sync now; texts = %v", tt.Texts())
	}
	if err := tt.Click("Set up sync"); err != nil {
		t.Fatalf("click Set up sync: %v", err)
	}
	if !app.settingsOpen {
		t.Fatal("Set up sync did not open the settings dialog")
	}
}

func TestSyncDetailsAndRetry(t *testing.T) {
	app, _ := openNativeTestApp(t)
	st := &syncStatus{}
	app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 7}}
	tt := ui.NewTester(app.view, 1200, 800)
	for _, tc := range []struct {
		err    error
		detail string
		retry  bool
	}{
		{jsync.ErrDropboxReauthorize, "run gojoplin dropbox-auth", false},
		{jsync.ErrSyncTargetUnsupported, jsync.ErrSyncTargetUnsupported.Error(), false},
		{errors.New("sync refused: permission denied"), "sync refused: permission denied", true},
	} {
		st.finish(tc.err)
		tt.Frame()
		_, retry := tt.AccessByRole(ui.RoleButton, "Sync now")
		if retry != tc.retry {
			t.Fatalf("Sync now present = %v for %v", retry, tc.err)
		}
		click(t, tt, "Details…")
		if !app.modalOpen() || app.settingsOpen || !tt.HasText(tc.detail) {
			t.Fatalf("details for %v: %v", tc.err, tt.Texts())
		}
		click(t, tt, "Close")
		if app.modalOpen() {
			t.Fatal("sync details stayed open")
		}
	}
}

func TestSyncDetailsOffersNextActionForFailedSync(t *testing.T) {
	app, _ := openNativeTestApp(t)
	st := &syncStatus{}
	app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 7}}
	tt := ui.NewTester(app.view, 1200, 800)
	st.finish(errors.New("dial tcp 203.0.113.1:443: connect: connection refused"))
	tt.Frame()
	if !tt.HasText("Offline · sync paused") {
		t.Fatalf("offline failure is not classified: %v", tt.Texts())
	}
	click(t, tt, "Details…")
	if !app.modalOpen() || !tt.HasText("connection refused") || !tt.HasText("Try again") || !tt.HasText("Open settings") {
		t.Fatalf("offline details missing cause or actions: %v", tt.Texts())
	}
	click(t, tt, "Close")
	st.finish(errors.New("sync refused: permission denied"))
	tt.Frame()
	click(t, tt, "Details…")
	if !tt.HasText("sync refused: permission denied") || !tt.HasText("Try again") || !tt.HasText("Open settings") {
		t.Fatalf("failed sync details missing cause or actions: %v", tt.Texts())
	}
	click(t, tt, "Close")
}

func TestMarkdownToolbarKeepsTypingAtCaret(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.newNote()
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Note body")
	click(t, tt, "Insert heading")
	tt.Type("Title")
	app.flush()
	n, err := app.svc.GetNote(app.note.ID)
	if err != nil || n == nil || n.Body != "## Title" {
		t.Fatalf("typed heading: note=%+v err=%v", n, err)
	}
}

func TestMetadataTypeFollowsTextScale(t *testing.T) {
	app, _ := openNativeTestApp(t)
	tt := ui.NewTester(app.view, 1280, 800)
	for _, scale := range []float32{1, 1.25, 2, 1} {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
		tt.Frame()
		want := 12 * scale
		if sizeLabel != want || sizeMono != want || sizeMonoSm != want {
			t.Fatalf("at scale %g, metadata sizes = %g, %g, %g; want %g", scale, sizeLabel, sizeMono, sizeMonoSm, want)
		}
	}
}

// TestNativeFooterShowsPausedStates drives the real footer through a backend's
// status: a lock and a lost connection read as paused with the retry time, and
// a finished pass goes back to Synced.
func TestNativeFooterShowsPausedStates(t *testing.T) {
	app, _ := openNativeTestApp(t)
	st := &syncStatus{}
	app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 2}}
	tt := ui.NewTester(app.view, 1200, 800)

	st.finish(fmt.Errorf("sync refused: %w", jsync.ErrExclusiveLock))
	st.retryIn(time.Now().Add(time.Minute))
	tt.Frame()
	if !tt.HasText("Sync paused · another device is syncing") {
		t.Fatalf("lock state not shown; texts = %v", tt.Texts())
	}
	if !tt.HasText("Sync now") {
		t.Fatalf("a configured vault lost its Sync now; texts = %v", tt.Texts())
	}

	st.finish(errors.New("Get \"https://api.dropboxapi.com\": dial tcp: lookup api.dropboxapi.com: no such host"))
	st.retryIn(time.Now().Add(time.Minute))
	tt.Frame()
	if !tt.HasText("Offline · sync paused") {
		t.Fatalf("offline state not shown; texts = %v", tt.Texts())
	}
	if tt.HasText("Sync failed") {
		t.Fatalf("offline was reported as a hard failure; texts = %v", tt.Texts())
	}

	st.start()
	tt.Frame()
	if !tt.HasText("Sync queued…") {
		t.Fatalf("running state not shown; texts = %v", tt.Texts())
	}
	for _, phase := range []string{"Checking remote", "Checking items — 0 of 7541", "Checking items — 2138 of 7541", "Checking items — 9 of 9+", "Checking items — 7541 of 7541", "Checking library", "Decrypting", "Uploading", "Finishing"} {
		st.progress(phase)
		tt.Frame()
		if !tt.HasText(phase + "…") {
			t.Fatalf("phase %q not shown; texts = %v", phase, tt.Texts())
		}
	}
	st.finish(nil)
	tt.Frame()
	if !tt.HasText("Synced " + time.Now().Format("15:04")) {
		t.Fatalf("success state not shown; texts = %v", tt.Texts())
	}
}

// Automatic passes can finish between frames, without a manual Sync now.
func TestNativeAutomaticSyncRefresh(t *testing.T) {
	app, db := openNativeTestApp(t)
	st := &syncStatus{}
	app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 2}}
	wake := make(chan struct{}, 1)
	app.invalidate = func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	tt := ui.NewTester(app.view, 1200, 800)
	t.Cleanup(func() {
		if app.syncPoll != nil {
			app.syncPoll.Stop()
		}
	})
	svc := service.New(db)
	for _, result := range []error{nil, errors.New("push refused")} {
		st.start()
		addTestNote(t, svc, "", fmt.Sprintf("Pulled note %v", result), "Pulled from another device")
		st.finish(result)
		select {
		case <-wake:
		case <-time.After(2 * time.Second):
			t.Fatal("configured idle sync did not request a new frame")
		}
		tt.Frame()
		if !tt.HasText(fmt.Sprintf("Pulled note %v", result)) {
			t.Fatalf("automatic pass did not refresh notes; texts = %v", tt.Texts())
		}
	}
}

// TestNativeSearchKeepsTheKeyboard types a query one frame per character. The
// narrowed search drops the open note and opens the first match; the query
// must still reach the field, and the note that opens must keep its body.
func TestNativeSearchKeepsTheKeyboard(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	alpha := addTestNote(t, svc, "", "Alpha", "kernel report body")
	beta := addTestNote(t, svc, "", "Beta", "nothing to do with it")
	app.reloadNotes()
	app.showNote(beta.ID)

	tt := ui.NewTester(app.view, 1200, 800)
	if err := tt.Click("Search notes"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	for _, r := range "report" {
		tt.Type(string(r))
		tt.Frame()
	}
	tt.Advance(nativeSearchDelay)
	tt.Frame()

	if app.query != "report" {
		t.Fatalf("query = %q, want report", app.query)
	}
	if app.note == nil || app.note.ID != alpha.ID {
		t.Fatalf("open note = %#v, want the first match Alpha", app.note)
	}
	if app.body != "kernel report body" {
		t.Fatalf("the search query leaked into the note: body = %q", app.body)
	}
	got, err := svc.GetNote(alpha.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Body != "kernel report body" {
		t.Fatalf("search typing changed the note: body = %q", got.Body)
	}
}

func TestNativeEmptySearchKeepsOpenNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	note := addTestNote(t, svc, "", "Still reading", "The note stays visible")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1200, 800)
	tt.Frame()

	app.query = "no-such-note"
	app.reloadNotes()
	tt.Frame()
	if len(app.notes) != 0 {
		t.Fatalf("expected no matches, got %d rows", len(app.notes))
	}
	if app.note == nil || app.note.ID != note.ID {
		t.Fatalf("empty search discarded the open note: %#v", app.note)
	}
	if app.selectedNote != -1 {
		t.Fatalf("empty search left selectedNote=%d, want -1", app.selectedNote)
	}
	if !tt.HasText("No notes match “no-such-note”") {
		t.Fatalf("missing empty-search explainer; texts = %v", tt.Texts())
	}
	if !tt.HasText("The note stays visible") {
		t.Fatal("the reading pane did not keep the open note")
	}

	// Clearing the query restores the row and keeps the same note open.
	app.query = ""
	app.reloadNotes()
	tt.Frame()
	if app.note == nil || app.note.ID != note.ID || app.selectedNote < 0 {
		t.Fatalf("clearing search did not restore the note and row: note=%#v selected=%d", app.note, app.selectedNote)
	}
}

func TestNativeResourcePreview(t *testing.T) {
	registerFonts()
	app, db := openNativeTestApp(t)
	id := "cccccccccccccccccccccccccccccccc"
	if err := db.CreateResource(&models.Resource{ID: id, Mime: "image/png", FileExtension: "png"}); err != nil {
		t.Fatal(err)
	}
	// Use the official filename and an asymmetric picture wider than the page.
	picture := image.NewRGBA(image.Rect(0, 0, 1600, 1000))
	red, blue := color.RGBA{220, 40, 60, 255}, color.RGBA{30, 100, 220, 255}
	draw.Draw(picture, image.Rect(0, 0, 600, 1000), &image.Uniform{red}, image.Point{}, draw.Src)
	draw.Draw(picture, image.Rect(600, 0, 1600, 1000), &image.Uniform{blue}, image.Point{}, draw.Src)
	f, err := os.Create(filepath.Join(db.ResourceDir(), id+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, picture)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
	body := "![Paper sample](:/" + id + ")"
	note := addTestNote(t, app.svc, "", "Picture note", body)
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		r, ok := tt.Find("Paper sample")
		if ok && r.W > 400 && r.H > 200 {
			frame := tt.Image()
			left := color.RGBAModel.Convert(frame.At(int(r.X+r.W/4), int(r.Y+20)))
			right := color.RGBAModel.Convert(frame.At(int(r.X+3*r.W/4), int(r.Y+20)))
			if left == red && right == blue {
				if r.W > 701 {
					t.Fatalf("image overflowed the reading column: %#v", r)
				}
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("resource image did not paint its original colors: rect=%#v, found=%v", r, ok)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if dir := os.Getenv("CAPTURE_DIR"); dir != "" {
		capture(t, dir, "native-resource-preview", tt)
	}
	click(t, tt, "Edit")
	if app.body != body {
		t.Fatal("rendering rewrote the original Markdown")
	}
}

func TestNativeAttachmentLinkOpensNamedCopy(t *testing.T) {
	registerFonts()
	// The opened copy goes in the user's cache directory. Point it at the
	// test's own, so the test writes nothing outside it, and works where the
	// real one is read-only.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("LOCALAPPDATA", home)
	app, db := openNativeTestApp(t)
	id := "dddddddddddddddddddddddddddddddd"
	pdf := testPDF(t)
	if err := db.CreateResource(&models.Resource{ID: id, Title: "Field guide.pdf", Mime: "application/pdf", FileExtension: "pdf"}); err != nil {
		t.Fatalf("CreateResource: %v", err)
	}
	if err := db.SaveResourceFile(id, pdf); err != nil {
		t.Fatalf("SaveResourceFile: %v", err)
	}
	for _, body := range []string{"[Field guide](:/" + id + ")", "![Field guide]( :/" + id + " )"} {
		note := addTestNote(t, app.svc, "", "Reading list", body)
		app.reloadNotes()
		app.showNote(note.ID)
		tt := ui.NewTester(app.view, 1280, 800)
		r, ok := waitForImage(t, tt, "Field guide")
		if !ok || r.W <= 400 {
			t.Fatalf("%q did not paint the PDF page", body)
		}
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		opened := tt.OpenedURLs()
		if len(opened) != 1 || !strings.HasSuffix(opened[0], "/Field%20guide.pdf") {
			t.Fatalf("clicking %q opened %q, want the named PDF once", body, opened)
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("UserCacheDir: %v", err)
	}
	copied, err := os.ReadFile(filepath.Join(cache, "joplin-lite", "attachments", id, "Field guide.pdf"))
	if err != nil {
		t.Fatalf("read opened copy: %v", err)
	}
	if !bytes.Equal(copied, pdf) {
		t.Fatalf("opened copy = %q, want %q", copied, pdf)
	}
}

func TestNativePopoverFiltersAndConflictCount(t *testing.T) {
	registerFonts()
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	work := &models.Folder{Title: "Work"}
	archive := &models.Folder{Title: "Archive"}
	for _, nb := range []*models.Folder{work, archive} {
		if err := svc.CreateNotebook(nb); err != nil {
			t.Fatal(err)
		}
	}
	for _, title := range []string{"alpha", "beta", "gamma"} {
		if err := svc.CreateTag(&models.Tag{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	note := addTestNote(t, svc, work.ID, "Plan", "body")
	conflict := &models.Note{
		ParentID:           work.ID,
		Title:              "Plan (conflict)",
		Body:               "conflict body",
		IsConflict:         1,
		ConflictOriginalID: note.ID,
	}
	if err := svc.CreateNote(conflict); err != nil {
		t.Fatal(err)
	}

	app.reloadNotebooks()
	app.reloadTags()
	app.reloadNotes()
	if app.conflictCount != 1 {
		t.Fatalf("conflictCount = %d, want 1", app.conflictCount)
	}
	if got := app.notebookByID(work.ID); got == nil || got.NoteCount != 1 {
		t.Fatalf("work NoteCount = %#v, want 1 (excluding conflict copy)", got)
	}

	tt := ui.NewTester(app.view, 1280, 800)

	// Filter tags inside the note Tags popover and open New tag… from the menu.
	if err := tt.Click("Note tags"); err != nil {
		t.Fatalf("open note tags: %v", err)
	}
	if err := tt.Click("Filter tags"); err != nil {
		t.Fatalf("focus tag filter: %v", err)
	}
	tt.Type("bet")
	tt.Frame()
	if !tt.HasText("beta") || tt.HasText("gamma") {
		t.Fatalf("tag filter should narrow to beta: %v", tt.Texts())
	}
	if err := tt.Click("New tag…"); err != nil {
		t.Fatalf("click New tag from popover: %v", err)
	}
	if app.tagMenuOpen || !app.tagOpen {
		t.Fatalf("New tag… should close tagMenuOpen (%v) and open tagOpen (%v)", app.tagMenuOpen, app.tagOpen)
	}
	tt.Type("delta")
	if err := tt.Click("Create"); err != nil {
		t.Fatalf("create tag from note popover: %v", err)
	}
	if len(app.noteTags) != 1 || app.noteTags[0].Title != "delta" {
		t.Fatalf("New tag… from note popover should attach tag to open note: %#v", app.noteTags)
	}
	tt.Frame()

	// Filter notebooks inside the Move popover.
	if err := tt.Click("Move note"); err != nil {
		t.Fatalf("open move menu: %v", err)
	}
	if err := tt.Click("Filter notebooks"); err != nil {
		t.Fatalf("focus notebook filter: %v", err)
	}
	tt.Type("arch")
	tt.Frame()
	if err := tt.Click("Move to Archive"); err != nil {
		t.Fatalf("move filtered notebook: %v", err)
	}
	if app.note == nil || app.note.ParentID != archive.ID {
		t.Fatalf("note parent = %v, want %s", app.note, archive.ID)
	}
	if w, a := app.notebookByID(work.ID), app.notebookByID(archive.ID); w.NoteCount != 0 || a.NoteCount != 1 {
		t.Fatalf("counts after move: work=%d archive=%d, want 0 and 1", w.NoteCount, a.NoteCount)
	}

	// Create a top-level notebook even while Archive is selected.
	app.selectedNotebook = archive.ID
	app.openNewNotebook()
	tt.Frame()
	if err := tt.Click("Top level"); err != nil {
		t.Fatalf("select Top level parent: %v", err)
	}
	tt.Type("TopLevelBook")
	if err := tt.Click("Create"); err != nil {
		t.Fatalf("create top-level notebook: %v", err)
	}
	if created := app.notebookByID(app.selectedNotebook); created == nil || created.ParentID != "" || created.Title != "TopLevelBook" {
		t.Fatalf("created top-level notebook = %#v", created)
	}
}

func TestNativeConflictDialogComparisonAndKeepOriginal(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	original := addTestNote(t, app.svc, "", "Original title", "original body line 1\noriginal body line 2")
	conflict := &models.Note{
		Title:              "Conflict title",
		Body:               "conflict body line 1",
		IsConflict:         1,
		ConflictOriginalID: original.ID,
	}
	if err := app.svc.CreateNote(conflict); err != nil {
		t.Fatalf("CreateNote conflict: %v", err)
	}
	app.selectedNotebook = conflictsRail
	app.reloadNotes()

	tt := ui.NewTester(app.view, 1280, 800)
	if err := tt.Click("Resolve conflict"); err != nil {
		t.Fatalf("click Resolve conflict: %v", err)
	}
	for _, want := range []string{
		"This conflict copy",
		"Original note",
		"Original title",
		"original body line 1",
		"Conflict: 4 words (1 line)  ·  Original: 8 words (2 lines)",
	} {
		if !tt.HasText(want) {
			t.Fatalf("conflict comparison dialog missing %q; texts = %v", want, tt.Texts())
		}
	}
	if err := tt.Click("Keep original"); err != nil {
		t.Fatalf("click Keep original: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Kept the original note") {
		t.Fatalf("conflict resolution gave no confirmation toast: %v", tt.Texts())
	}
	if got, _ := app.svc.GetNote(conflict.ID); got != nil {
		t.Fatalf("conflict copy still exists after Keep original: %#v", got)
	}
	if got, err := app.svc.GetNote(original.ID); err != nil || got == nil || got.Body != original.Body {
		t.Fatalf("original note altered after Keep original: %#v, err %v", got, err)
	}
	if app.conflictCount != 0 {
		t.Fatalf("conflictCount = %d, want 0", app.conflictCount)
	}
}

func TestNativeDarkAppearanceSetting(t *testing.T) {
	registerFonts()
	app, db := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetOff, APIToken: "test-token", Dark: loadDarkSetting(db)}
	}
	app.applySettings = func(s desktopSettings) error {
		if err := s.validate(); err != nil {
			return err
		}
		return s.save(db)
	}

	tt := ui.NewTester(app.view, 1280, 800)
	if app.dark || darkPalette {
		t.Fatal("expected light mode by default")
	}

	// Preview Dark in Settings, then Cancel -> restores Light.
	app.openSettings()
	tt.Frame()
	if err := tt.Click("Dark"); err != nil {
		t.Fatalf("click Dark segment: %v", err)
	}
	tt.Frame()
	if !app.dark || !darkPalette {
		t.Fatal("clicking Dark should preview dark palette immediately")
	}
	if err := tt.Click("Cancel settings"); err != nil {
		t.Fatalf("click Cancel settings: %v", err)
	}
	tt.Frame()
	if app.dark || darkPalette {
		t.Fatal("cancelling settings should restore previous appearance")
	}

	// Reopen Settings, choose Dark, Save -> persists in key_values.
	app.openSettings()
	tt.Frame()
	if err := tt.Click("Dark"); err != nil {
		t.Fatalf("click Dark segment: %v", err)
	}
	if err := tt.Click("Save settings"); err != nil {
		t.Fatalf("click Save settings: %v", err)
	}
	tt.Frame()
	if !app.dark || !loadDarkSetting(db) {
		t.Fatal("saving Dark appearance did not persist")
	}
	if fresh := newNativeApp(db); !fresh.dark {
		t.Fatal("fresh app did not load persisted dark setting")
	}
	// Reset the global palette for subsequent tests.
	applyPalette(false)
}

func TestNativeEditorAttachAndPaste(t *testing.T) {
	registerFonts()
	app, db := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Field Log", "Initial entry.")
	app.reloadNotes()
	app.showNote(note.ID)

	tmpDir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 86, G: 108, B: 74, A: 255}}, image.Point{}, draw.Src)
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	imgPath := filepath.Join(tmpDir, "diagram.png")
	if err := os.WriteFile(imgPath, pngBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}
	docPath := filepath.Join(tmpDir, "notes.txt")
	if err := os.WriteFile(docPath, []byte("attachment text"), 0o600); err != nil {
		t.Fatalf("write txt: %v", err)
	}

	app.pickAttachmentPaths = func() ([]string, error) {
		return []string{imgPath, docPath}, nil
	}

	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Note actions")
	if err := tt.Click("Attach files…"); err != nil {
		t.Fatalf("click Attach files: %v", err)
	}
	if !strings.Contains(app.body, "![diagram.png](:/") || !strings.Contains(app.body, "[notes.txt](:/") {
		t.Fatalf("expected image and file markdown links in body, got %q", app.body)
	}
	saved, err := app.svc.GetNote(note.ID)
	if err != nil || saved == nil {
		t.Fatalf("GetNote: %v", err)
	}
	linked, err := db.GetResourcesByNote(saved.ID)
	if err != nil || len(linked) != 2 {
		t.Fatalf("GetResourcesByNote = %#v, err %v (body=%q)", linked, err, saved.Body)
	}

	// Paste a PNG image from the clipboard into the focused editor.
	if err := tt.Click("Edit"); err != nil {
		t.Fatalf("click Edit: %v", err)
	}
	if !tt.Focused("Note body") {
		if err := tt.Click("Note body"); err != nil {
			t.Fatalf("focus Note body: %v", err)
		}
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBuf.Bytes()))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if !strings.Contains(app.body, "![pasted-image.png](:/") {
		t.Fatalf("expected pasted image link in body, got %q", app.body)
	}
	linked, err = db.GetResourcesByNote(note.ID)
	if err != nil || len(linked) != 3 {
		t.Fatalf("GetResourcesByNote after paste = %#v, err %v", linked, err)
	}
}

func TestNativeContextMenusInlineRenameAndPalette(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)

	work := &models.Folder{Title: "Work"}
	archive := &models.Folder{Title: "Archive"}
	for _, nb := range []*models.Folder{work, archive} {
		if err := svc.CreateNotebook(nb); err != nil {
			t.Fatalf("CreateNotebook: %v", err)
		}
	}
	alpha := addTestNote(t, svc, work.ID, "Alpha plan", "First body")
	beta := addTestNote(t, svc, work.ID, "Beta launch", "Second body")

	app = newNativeApp(db)
	if app.appMenu() == nil || app.dockMenu() == nil {
		t.Fatal("expected native OS appMenu and dockMenu to be constructed")
	}

	tt := ui.NewTester(app.view, 1280, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 44, Left: 76})
	tt.SetVibrancy(true)
	tt.Frame()

	// Open the notebooks sidebar and test double-click inline rename.
	click(t, tt, "Open notebooks")
	if err := tt.Click("Work"); err != nil {
		t.Fatalf("first click Work: %v", err)
	}
	if err := tt.Click("Work"); err != nil {
		t.Fatalf("second click Work (double-click): %v", err)
	}
	if _, ok := tt.Find("Inline rename"); !ok {
		t.Fatal("expected Inline rename input after double-clicking notebook")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Field Work")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("Field Work") {
		t.Fatalf("expected notebook to be renamed to Field Work; texts = %v", tt.Texts())
	}

	// F2 renames the chosen sidebar item without a double click.
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if _, ok := tt.Find("Inline rename"); !ok {
		t.Fatal("expected F2 to start inline rename for the chosen notebook")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Test right-click context menu on a note row to move it to Archive.
	if err := tt.RightClick("Alpha plan"); err != nil {
		t.Fatalf("RightClick Alpha plan: %v", err)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("expected note context menu to open")
	}
	if err := tt.ChooseMenuItem("Move to notebook", "Archive"); err != nil {
		t.Fatalf("ChooseMenuItem Move to notebook -> Archive: %v", err)
	}
	moved, err := svc.GetNote(alpha.ID)
	if err != nil || moved.ParentID != archive.ID {
		t.Fatalf("expected Alpha plan to move to Archive (%s), got %#v (err %v)", archive.ID, moved, err)
	}

	// A list search that hides the chosen note must not keep the palette from
	// opening it: the filter is cleared with the switch.
	app.query = "nothing matches this"
	app.reloadNotes()
	tt.Frame()

	// Test Command & Note Palette (Cmd+P) to jump to Beta launch and run a command.
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	if _, ok := tt.Find("Command palette search"); !ok {
		t.Fatal("expected Command palette search input to open on Cmd+P")
	}
	tt.Type("Alpha plan")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.note == nil || app.note.ID != alpha.ID {
		t.Fatalf("expected palette to switch to Alpha plan (%s), got %#v", alpha.ID, app.note)
	}
	if app.query != "" || app.selectedTag != "" {
		t.Fatalf("palette kept incompatible filters: query=%q tag=%q", app.query, app.selectedTag)
	}

	// The palette has no dark mode command; the menu item is the one, and it
	// still persists the appearance.
	app.toggleDark()
	tt.Frame()
	if !app.dark || !app.savedDark || !loadDarkSetting(db) {
		t.Fatal("expected the settings theme control to persist the appearance")
	}
	_ = beta
}

// TestNativeInfiniteScrollLoadsNextPage checks the note list in both layouts:
// scrolling near the end appends the next keyset page without a Load more
// button, keeps the selected note and the scroll anchor, and leaves no button
// or busy text at the end of the list.
func TestNativeInfiniteScrollLoadsNextPage(t *testing.T) {
	_, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Journal"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	for i := 0; i < 105; i++ {
		addTestNote(t, svc, nb.ID, fmt.Sprintf("Entry %03d", i), "body")
	}

	for _, tc := range []struct {
		name string
		w, h int
	}{{"wide", 1280, 800}, {"narrow", 900, 600}} {
		t.Run(tc.name, func(t *testing.T) {
			app := newNativeApp(db)
			tt := ui.NewTester(app.view, tc.w, tc.h)
			tt.Frame()

			if !app.hasMore || len(app.notes) != 100 {
				t.Fatalf("expected initial page of 100 notes with hasMore=true, got len=%d hasMore=%v", len(app.notes), app.hasMore)
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "Load more notes"); ok || tt.HasText("Load more") {
				t.Fatalf("the paged list still shows a Load more button, texts=%v", tt.Texts())
			}

			// Choose a note near the top, then move near the end of the first
			// page without a user scroll, so the append can be compared with
			// the place the list held before it.
			app.selectedNote = 10
			app.loadNote()
			app.list.ScrollTo(88, ui.Start)
			tt.Frame()
			selected := app.selectedID
			if app.note == nil || app.note.ID != selected {
				t.Fatalf("selected note did not load: %q, note=%v", selected, app.note)
			}
			firstBefore, lastBefore := app.list.Visible()
			if lastBefore < 89 || firstBefore == 0 {
				t.Fatalf("expected the list near the end before scrolling, visible=[%d, %d]", firstBefore, lastBefore)
			}
			yBefore := app.listScroll.Y

			// A one-DIP user scroll while near the end triggers EndReached.
			// Point at a row in the middle of the visible window, not one
			// clipped at the edge. Scroll up: a wide list clamped at its end
			// cannot move further down, while a short one still can.
			probeRow := firstBefore + max(0, (lastBefore-firstBefore)/2)
			rowTitle := noteRowTitle(app.notes[probeRow])
			rowBox, ok := tt.Find(rowTitle)
			if !ok {
				t.Fatalf("visible row %q not in view", rowTitle)
			}
			tt.Scroll(rowBox.X+rowBox.W/2, rowBox.Y+rowBox.H/2, 0, -1)
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			tt.Frame()

			if len(app.notes) != 105 || app.hasMore || app.cursor != "" {
				t.Fatalf("expected 105 notes and the end of the list, got len=%d hasMore=%v cursor=%q", len(app.notes), app.hasMore, app.cursor)
			}
			if app.selectedNote != 10 || app.selectedID != selected || app.note == nil || app.note.ID != selected {
				t.Fatalf("infinite scroll moved the selection: selectedNote=%d selectedID=%q note=%v, want row 10 %q", app.selectedNote, app.selectedID, app.note, selected)
			}
			firstAfter, _ := app.list.Visible()
			if firstAfter != firstBefore {
				t.Fatalf("infinite scroll moved the scroll anchor: first visible row %d -> %d", firstBefore, firstAfter)
			}
			if d := app.listScroll.Y - yBefore; d < -2 || d > 2 {
				t.Fatalf("infinite scroll jumped the scroll position: %v -> %v", yBefore, app.listScroll.Y)
			}
			seen := map[string]bool{}
			for _, n := range app.notes {
				if seen[n.ID] {
					t.Fatalf("note %s appeared twice after appending the next page", n.Title)
				}
				seen[n.ID] = true
			}
			if app.loadedFrom != 100 || app.lastLoadedCount != 5 {
				t.Fatalf("expected loadedFrom=100 lastLoadedCount=5, got %d, %d", app.loadedFrom, app.lastLoadedCount)
			}
			for _, forbidden := range []string{"Load more", "Loading"} {
				if tt.HasText(forbidden) {
					t.Fatalf("the end of the list shows %q, texts=%v", forbidden, tt.Texts())
				}
			}
			tt.Advance(time.Second)
			tt.Frame()
			if len(app.notes) != 105 || app.hasMore {
				t.Fatalf("frames at the end changed the list: len=%d hasMore=%v", len(app.notes), app.hasMore)
			}
		})
	}
}

// TestNativeInfiniteScrollFillsShortFirstPage checks that a first page that
// does not fill the viewport loads the next page without a scroll, and that
// the list settles at its end with no button or busy text.
func TestNativeInfiniteScrollFillsShortFirstPage(t *testing.T) {
	_, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Journal"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	for i := 0; i < 105; i++ {
		addTestNote(t, svc, nb.ID, fmt.Sprintf("Entry %03d", i), "body")
	}

	app := newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 9000)
	tt.Frame()
	if len(app.notes) != 105 || app.hasMore {
		t.Fatalf("expected the short first page to fill from the next page, got len=%d hasMore=%v cursor=%q", len(app.notes), app.hasMore, app.cursor)
	}
	if app.listScroll.MaxY > 0 {
		t.Fatalf("expected the tall list to fit its rows, got MaxY=%v", app.listScroll.MaxY)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Load more notes"); ok || tt.HasText("Load more") {
		t.Fatalf("the filled list shows a Load more button, texts=%v", tt.Texts())
	}
}

// TestNativeLoadMoreFeedbackKeepsRowEntrance covers the new rows' entrance
// and flash: appending a page still marks the newly loaded rows for feedback
// without changing the selected note.
func TestNativeLoadMoreFeedbackKeepsRowEntrance(t *testing.T) {
	_, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Journal"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	for i := 0; i < 105; i++ {
		addTestNote(t, svc, nb.ID, fmt.Sprintf("Entry %03d", i), "body")
	}
	app := newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	now := tt.Now()
	if !app.loadMore(now) {
		t.Fatal("loadMore failed")
	}
	if app.loadedFrom != 100 || app.lastLoadedCount != 5 || !app.loadedAt.Equal(now) {
		t.Fatalf("feedback state = from %d count %d at %v, want 100, 5, %v", app.loadedFrom, app.lastLoadedCount, app.loadedAt, now)
	}
	if app.selectedNote != 0 {
		t.Fatalf("loadMore changed selectedNote to %d, want 0", app.selectedNote)
	}
	// Scroll to the newly loaded rows and sample an unselected one during
	// its entrance: the flash paints a violet tint over the rest row.
	app.list.ScrollTo(101, ui.Start)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	item, ok := tt.AccessByRole(ui.RoleListItem, noteRowTitle(app.notes[101]))
	if !ok {
		t.Fatal("second newly loaded row missing")
	}
	x := int(item.Bounds.X + item.Bounds.W*0.65)
	y := int(item.Bounds.Y + item.Bounds.H/2)
	flash := tt.Image().RGBAAt(x, y)
	tt.Advance(time.Second)
	settled := tt.Image().RGBAAt(x, y)
	if int(settled.G)-int(flash.G) < 3 {
		t.Fatalf("new row did not show its violet flash at (%d, %d): during=%v settled=%v", x, y, flash, settled)
	}
}

// TestNativeInfiniteScrollPreloadsEarly checks that the next page loads about
// two screens before the end of the loaded rows, not only a few rows before,
// and that a user scroll still far from the end does not load it.
func TestNativeInfiniteScrollPreloadsEarly(t *testing.T) {
	_, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Journal"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	for i := 0; i < 150; i++ {
		addTestNote(t, svc, nb.ID, fmt.Sprintf("Entry %03d", i), "body")
	}
	app := newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	viewH := app.listScroll.ViewH
	if viewH <= 0 {
		t.Fatalf("list reported no viewport height: %+v", app.listScroll)
	}
	near := app.list.NearEnd
	if near != loadMoreNearRows(viewH) {
		t.Fatalf("NearEnd = %d, want %d", near, loadMoreNearRows(viewH))
	}
	if screens := float32(near) * rowHeight / viewH; screens < 1.9 || screens > 2.4 {
		t.Fatalf("next page loads %.2f screens before the end, want about two", screens)
	}

	scrollUser := func(row int, dy float32) {
		app.list.ScrollTo(row, ui.Start)
		tt.Frame()
		first, _ := app.list.Visible()
		box, ok := tt.Find(noteRowTitle(app.notes[first]))
		if !ok {
			t.Fatalf("row %d not in view after ScrollTo", first)
		}
		tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, dy)
		tt.Frame()
	}

	// Row 10 is more than two screens from the end: a user scroll there
	// keeps the first page, with no loading text or spinner.
	scrollUser(10, 1)
	if len(app.notes) != 100 || !app.hasMore {
		t.Fatalf("far from the end the list loaded %d notes (hasMore=%v)", len(app.notes), app.hasMore)
	}
	if tt.HasText("Loading") || tt.HasText("Load more") {
		t.Fatalf("the list shows loading text, texts=%v", tt.Texts())
	}

	// Inside two screens of the end, a user scroll loads the rest in the
	// same frame that appends the rows; the new extent is already in place.
	scrollUser(max(0, len(app.notes)-near-2), -1)
	if len(app.notes) != 150 || app.hasMore || app.cursor != "" {
		t.Fatalf("near the end expected 150 notes and end, got len=%d hasMore=%v cursor=%q", len(app.notes), app.hasMore, app.cursor)
	}
	if app.listScroll.MaxY <= 0 || app.listScroll.ViewH != viewH {
		t.Fatalf("append did not update the extent atomically: MaxY=%v ViewH=%v", app.listScroll.MaxY, app.listScroll.ViewH)
	}
}

// TestNativeInfiniteScrollAppendKeepsAnchor checks that appending a page
// keeps the top visible row anchored, keeps the scroll offset from moving
// or being clamped, never shrinks the extent, and shows no loading state.
func TestNativeInfiniteScrollAppendKeepsAnchor(t *testing.T) {
	_, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Journal"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	for i := 0; i < 150; i++ {
		addTestNote(t, svc, nb.ID, fmt.Sprintf("Entry %03d", i), "body")
	}

	for _, tc := range []struct {
		name string
		w, h int
	}{{"wide", 1280, 800}, {"narrow", 900, 600}} {
		t.Run(tc.name, func(t *testing.T) {
			app := newNativeApp(db)
			tt := ui.NewTester(app.view, tc.w, tc.h)
			tt.Frame()
			near := app.list.NearEnd
			app.list.ScrollTo(max(0, len(app.notes)-near-2), ui.Start)
			tt.Frame()
			firstBefore, lastBefore := app.list.Visible()
			yBefore, maxBefore := app.listScroll.Y, app.listScroll.MaxY
			probe := firstBefore + max(0, (lastBefore-firstBefore)/2)
			probeTitle := noteRowTitle(app.notes[probe])
			boxBefore, ok := tt.Find(probeTitle)
			if !ok {
				t.Fatalf("probe row %q not in view", probeTitle)
			}
			tt.Scroll(boxBefore.X+boxBefore.W/2, boxBefore.Y+boxBefore.H/2, 0, -1)
			tt.Frame()
			if len(app.notes) != 150 {
				t.Fatalf("scrolling inside the preload window did not append: len=%d", len(app.notes))
			}
			if app.listScroll.Y < yBefore-1.5 || app.listScroll.Y > yBefore+0.5 {
				t.Fatalf("append moved the scroll offset: %v -> %v", yBefore, app.listScroll.Y)
			}
			if app.listScroll.MaxY < maxBefore-0.01 {
				t.Fatalf("append shrank the scroll extent: %v -> %v", maxBefore, app.listScroll.MaxY)
			}
			boxAfter, ok := tt.Find(probeTitle)
			if !ok || abs32(boxAfter.Y-boxBefore.Y-1) > 1 {
				t.Fatalf("top visible row moved while appending: %q at y=%.1f, before y=%.1f (want +1 for the 1-DIP scroll)", probeTitle, boxAfter.Y, boxBefore.Y)
			}
			for i := 0; i < 4; i++ {
				tt.Frame()
				if app.listScroll.MaxY < maxBefore-0.01 || app.listScroll.Y < yBefore-1.5 {
					t.Fatalf("the append bounced after frame %d: offset %v extent %v", i, app.listScroll.Y, app.listScroll.MaxY)
				}
				if tt.HasText("Loading") || tt.HasText("Load more") {
					t.Fatalf("a loading state appeared after append: texts=%v", tt.Texts())
				}
			}
		})
	}
}

// TestNativeInfiniteScrollAppendAtEndStaysPut appends a page while the list
// shows its end: the top row stays where it is, the offset is not clamped,
// and the extent only grows.
func TestNativeInfiniteScrollAppendAtEndStaysPut(t *testing.T) {
	_, db := openNativeTestApp(t)
	svc := service.New(db)
	nb := &models.Folder{Title: "Journal"}
	if err := svc.CreateNotebook(nb); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	for i := 0; i < 150; i++ {
		addTestNote(t, svc, nb.ID, fmt.Sprintf("Entry %03d", i), "body")
	}
	app := newNativeApp(db)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	app.list.ScrollToEnd()
	tt.Frame()
	firstBefore, _ := app.list.Visible()
	yBefore, maxBefore := app.listScroll.Y, app.listScroll.MaxY
	if yBefore < maxBefore-0.5 {
		t.Fatalf("list did not reach its end: Y=%v MaxY=%v", yBefore, maxBefore)
	}
	if !app.loadMore(tt.Now()) {
		t.Fatal("loadMore failed")
	}
	for i := 0; i < 4; i++ {
		tt.Frame()
		first, _ := app.list.Visible()
		if first != firstBefore {
			t.Fatalf("append moved the top row at the end: %d -> %d", firstBefore, first)
		}
		if app.listScroll.Y < yBefore-0.01 {
			t.Fatalf("append clamped the scroll offset at the end: %v -> %v", yBefore, app.listScroll.Y)
		}
		if app.listScroll.MaxY < maxBefore-0.01 || app.listScroll.MaxY <= maxBefore {
			t.Fatalf("append shrank the scroll extent at the end: %v -> %v", maxBefore, app.listScroll.MaxY)
		}
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestNewNoteChosenRow covers the toolkit list's keyed choice: a new note
// inserted above the open one moves that note's row down, and the list follows
// the item it remembers by key. The editor's note must still be the chosen row,
// or the pill sits on a note that is not the one in the editor.
func TestNewNoteChosenRow(t *testing.T) {
	app, db := openNativeTestApp(t)
	svc := service.New(db)
	notebook := &models.Folder{Title: "Notes"}
	if err := svc.CreateNotebook(notebook); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	opened := &models.Note{ParentID: notebook.ID, Title: "Older note"}
	if err := svc.CreateNote(opened); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	app.reloadNotebooks()
	app.selectedNotebook = notebook.ID
	app.selectedID = opened.ID
	app.reloadNotes()
	app.showNote(opened.ID)

	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyN)
	// One frame lets the list map its remembered key to its new index; the
	// next one applies the editor's row.
	tt.Frame()
	tt.Frame()

	if app.note == nil {
		t.Fatal("expected the new note to be open")
	}
	if app.selectedNote < 0 || app.selectedNote >= len(app.notes) {
		t.Fatalf("expected a chosen row, got %d of %d", app.selectedNote, len(app.notes))
	}
	if got := app.notes[app.selectedNote].ID; got != app.note.ID {
		t.Fatalf("chosen row shows note %s, editor shows %s", got, app.note.ID)
	}
}

// TestNativeSettingsS3WithoutEndpoint covers a profile that leaves the endpoint
// to AWS. The driver supports it, and the dialog used to refuse it.
func TestNativeSettingsS3WithoutEndpoint(t *testing.T) {
	app, _ := openNativeTestApp(t)
	draft := desktopSettings{Target: targetS3, S3Bucket: "notes", S3AccessKey: "a", S3SecretKey: "s", APIToken: "token-1"}
	app.loadSettings = func() desktopSettings { return draft }
	app.applySettings = func(s desktopSettings) error {
		draft = s
		return nil
	}
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Save")
	if app.settingsOpen {
		t.Fatalf("an S3 profile with no endpoint did not save: %q", app.settingsErr)
	}
}

func TestDroppingFileOnNoteListAttachesToOpenNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	path := filepath.Join(t.TempDir(), "dropped from finder.txt")
	if err := os.WriteFile(path, []byte("hello from Finder"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if !tt.DragFiles(150, 400) {
		t.Fatal("note list did not take a file drag")
	}
	tt.Frame()
	if !tt.HasText("Drop files to attach to the open note") {
		t.Fatalf("note list gives no drop target feedback; texts = %v", tt.Texts())
	}
	if !tt.DropFiles(150, 400, path) {
		t.Fatal("note list did not take a dropped file")
	}
	tt.Frame()
	n, err := app.svc.GetNote(app.selectedID)
	if err != nil || n == nil {
		t.Fatalf("note after drop: %v (err=%v)", n, err)
	}
	if !strings.Contains(n.Body, "dropped from finder.txt") || !strings.Contains(n.Body, "](:/") {
		t.Fatalf("body missing attachment link: %q", n.Body)
	}
	res, err := db.GetResourcesByNote(n.ID)
	if err != nil || len(res) != 1 {
		t.Fatalf("resources = %v, err = %v", res, err)
	}
	data, err := os.ReadFile(db.GetResourceFile(res[0].ID))
	if err != nil || string(data) != "hello from Finder" {
		t.Fatalf("attached bytes = %q, err = %v", data, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("source file was moved or deleted: %v", err)
	}
}
