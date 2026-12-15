package store

import (
	"fmt"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// MoveNote returns nil if the note disappeared or left the expected notebook.
// Undo uses the original move's destination as its source.
func (db *DB) MoveNote(id, from, to string) (*models.Note, error) {
	return db.changeNoteMetadata(id, func(ex execer, n *models.Note) (bool, error) {
		if n.ParentID != from || from == to {
			return false, nil
		}
		// A sync can remove the destination after its menu was opened.
		// Undo can also return a note to its original, unfiled state.
		if to != "" {
			var exists bool
			if err := ex.QueryRow(`SELECT EXISTS(SELECT 1 FROM folders
				WHERE id = ? AND deleted_time = 0 AND encryption_applied = 0)`, to).Scan(&exists); err != nil {
				return false, err
			}
			if !exists {
				return false, fmt.Errorf("destination notebook no longer exists or is encrypted")
			}
		}
		if err := snapshotNoteTx(ex, id, from, n.Title, n.Body, "move"); err != nil {
			return false, err
		}
		n.ParentID = to
		return true, nil
	})
}

// SetTodo preserves a completion already pulled for a newly converted to-do.
func (db *DB) SetTodo(id string, on bool) (*models.Note, error) {
	return db.changeNoteMetadata(id, func(_ execer, n *models.Note) (bool, error) {
		if (n.IsTodo != 0) != on {
			n.IsTodo = 0
			if on {
				n.IsTodo = 1
			}
			n.TodoCompleted = 0
		}
		return true, nil
	})
}

func (db *DB) SetTodoCompleted(id string, done bool) (*models.Note, error) {
	return db.changeNoteMetadata(id, func(_ execer, n *models.Note) (bool, error) {
		if n.IsTodo != 0 && (n.TodoCompleted != 0) != done {
			n.TodoCompleted = 0
			if done {
				n.TodoCompleted = 1
			}
		}
		return true, nil
	})
}

// A rejected move returns nil. An already satisfied toggle returns the current
// revision so the editor can pick up any newly pulled text without a write.
func (db *DB) changeNoteMetadata(id string, apply func(execer, *models.Note) (bool, error)) (*models.Note, error) {
	var result *models.Note
	err := db.writeTx(func(ex execer) error {
		n, err := getNoteTx(ex, id)
		if err != nil || n == nil {
			return err
		}
		if n.EncryptionApplied != 0 || n.DeletedTime != 0 {
			return fmt.Errorf("note %s is encrypted or deleted", id)
		}
		parent, todo, completed := n.ParentID, n.IsTodo, n.TodoCompleted
		if ok, err := apply(ex, n); err != nil || !ok {
			return err
		}
		result = n
		if n.ParentID == parent && n.IsTodo == todo && n.TodoCompleted == completed {
			return nil
		}
		n.UpdatedTime = max(time.Now().UnixMilli(), n.UpdatedTime+1)
		n.UserUpdatedTime = n.UpdatedTime
		return updateNoteTx(ex, n)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
