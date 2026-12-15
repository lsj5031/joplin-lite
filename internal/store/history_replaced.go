package store

import (
	"database/sql"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// snapshotReplacedNoteTx reads the actual version being replaced. A nil next
// means deletion. Metadata-only updates and encrypted placeholders have no
// new recoverable version to keep.
func snapshotReplacedNoteTx(ex execer, id string, next *models.Note, reason string) error {
	var parent, title, body string
	var deleted int64
	err := ex.QueryRow("SELECT parent_id, title, body, deleted_time FROM notes WHERE id = ? AND encryption_applied = 0", id).
		Scan(&parent, &title, &body, &deleted)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if next != nil {
		newTitle, newBody := next.TitleBody()
		if parent == next.ParentID && title == newTitle && body == newBody && !(deleted == 0 && next.DeletedTime != 0) {
			return nil
		}
		if reason == "edit" && parent != next.ParentID && title == newTitle && body == newBody {
			reason = "move"
		}
	}
	return snapshotNoteTx(ex, id, parent, title, body, reason)
}
