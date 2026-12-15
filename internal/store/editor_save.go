package store

import (
	"fmt"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// SaveEditorText applies only fields edited since base. A pull can replace
// the row even within the same millisecond, so compare the actual text and
// snapshot the version being replaced inside the same write transaction.
func (db *DB) SaveEditorText(base *models.Note, title, body string) (*models.Note, error) {
	if base == nil || base.ID == "" {
		return nil, fmt.Errorf("no note to save")
	}
	var n *models.Note
	err := db.writeTx(func(ex execer) error {
		var err error
		n, err = getNoteTx(ex, base.ID)
		if err != nil {
			return err
		}
		if n == nil {
			return fmt.Errorf("note %s no longer exists on this device; the save was not stored", base.ID)
		}
		if n.EncryptionApplied != 0 || n.DeletedTime != 0 {
			return fmt.Errorf("note %s is encrypted or deleted; the save was not stored", base.ID)
		}
		oldTitle, oldBody := n.Title, n.Body
		if title != base.Title {
			n.Title = title
		}
		if body != base.Body {
			n.Body = body
		}
		n.Title, n.Body = n.TitleBody()
		if n.Title == oldTitle && n.Body == oldBody {
			return nil
		}
		if err := snapshotNoteTx(ex, n.ID, n.ParentID, oldTitle, oldBody, "edit"); err != nil {
			return err
		}
		// A pulled timestamp can be ahead of the local clock. Push requires
		// updated_time to be strictly newer than the last sync point.
		n.UpdatedTime = max(time.Now().UnixMilli(), n.UpdatedTime+1)
		n.UserUpdatedTime = n.UpdatedTime
		return updateNoteTx(ex, n)
	})
	if err != nil {
		return nil, err
	}
	return n, nil
}
