package store

import (
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// An autosave that matches no row must fail. A sync can delete the open note
// while the editor still holds it; nothing was stored, so the save must not
// report success and lose the text without a word.
func TestUpdateNoteReportsMissingNote(t *testing.T) {
	db := testDB(t)

	gone := &models.Note{ID: "0123456789abcdef0123456789abcdef", Title: "draft", Body: "text"}
	if err := db.UpdateNote(gone); err == nil {
		t.Fatal("UpdateNote on a note that no longer exists returned success")
	}
}
