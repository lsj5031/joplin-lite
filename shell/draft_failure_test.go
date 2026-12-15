package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestNativeDraftSurvivesWriteFailure(t *testing.T) {
	for _, action := range []string{"switch", "empty list", "history", "new", "preview", "close", "delete", "bulk delete", "notebook delete"} {
		t.Run(action, func(t *testing.T) {
			a, db := openNativeTestApp(t)
			folder := &models.Folder{Title: "Work"}
			if err := a.svc.CreateNotebook(folder); err != nil {
				t.Fatal(err)
			}
			addTestNote(t, a.svc, folder.ID, "One", "")
			addTestNote(t, a.svc, folder.ID, "Two", "")
			a.selectedNotebook = folder.ID
			a.reloadNotebooks()
			a.reloadNotes()
			a.selectedNote = 1
			a.loadNote()
			id, pos := a.note.ID, a.histPos
			a.title, a.body, a.editing = "Draft", "Pending text", true
			a.markDirty()
			op := "UPDATE"
			if strings.HasSuffix(action, "delete") {
				op = "DELETE"
			}
			if _, err := db.Exec(fmt.Sprintf(`CREATE TRIGGER reject_draft BEFORE %s ON notes WHEN OLD.id = '%s' BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`, op, id)); err != nil {
				t.Fatal(err)
			}
			switch action {
			case "switch":
				a.selectedNote = 0
				a.loadNote()
			case "empty list":
				a.chooseNotebookRail("empty")
			case "history":
				a.goHistory(-1)
			case "new":
				a.newNote()
			case "preview":
				a.toggleEdit()
			case "close":
				e := &mygo.CloseEvent{}
				a.onClose(e)
				if !e.DefaultPrevented() {
					t.Fatal("allowed window to close with unsaved edits")
				}
			case "delete":
				a.deleteNote()
			case "bulk delete":
				a.selection.Add(a.notes[0].ID)
				a.selection.Add(id)
				a.deleteSelected()
				if len(a.notes) != 1 {
					t.Fatal("expected first deletion to succeed")
				}
			case "notebook delete":
				a.deleteNotebook()
			}
			lost := a.note == nil || a.note.ID != id || !a.editing || !strings.Contains(a.saveErr, "fixture failure")
			if action == "delete" || action == "bulk delete" {
				// A delete writes the draft before it tries, so a refused delete
				// leaves the note holding the text rather than a pending buffer.
				if got, _ := a.svc.GetNote(id); got == nil || got.Body != "Pending text" {
					lost = true
				}
			} else if !a.dirty {
				lost = true
			}
			if lost {
				t.Fatalf("draft lost: note=%v dirty=%v editing=%v err=%q", a.note, a.dirty, a.editing, a.saveErr)
			}
			if a.selectedID != id || a.selectedNote != a.rowOf(id) || a.histPos != pos {
				t.Fatalf("wrong selection or history: %s row=%d pos=%d", a.selectedID, a.selectedNote, a.histPos)
			}
			if _, err := db.Exec("DROP TRIGGER reject_draft"); err != nil {
				t.Fatal(err)
			}
			a.flush()
			got, err := a.svc.GetNote(id)
			if err != nil || got == nil || got.Title != "Draft" || got.Body != "Pending text" || a.dirty {
				t.Fatalf("retry lost draft: %v, %v", got, err)
			}
		})
	}
}

func TestNativeSettingsReselectOpeningTarget(t *testing.T) {
	for _, target := range []int{targetNextcloud, targetWebDAV, targetDropbox, targetS3} {
		t.Run(targetLabel(target), func(t *testing.T) {
			a, _ := openNativeTestApp(t)
			a.loadSettings = func() desktopSettings { return desktopSettings{Target: target} }
			a.openSettings()
			tt := ui.NewTester(a.view, 1200, 800)
			chooseTarget(t, tt, "Off")
			if a.settings.Target != targetOff {
				t.Fatal("Off not selected")
			}
			chooseTarget(t, tt, targetLabel(target))
			if a.settings.Target != target {
				t.Fatal("could not restore opening target")
			}
		})
	}
}
