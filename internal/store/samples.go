package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
)

// SampleHash fingerprints the title and body recorded at sample creation.
func SampleHash(title, body string) string {
	sum := sha256.Sum256([]byte(title + "\x00" + body))
	return hex.EncodeToString(sum[:])
}

type SampleRemoval struct {
	DeletedIDs    []string
	FolderDeleted bool
	FolderKept    bool
}

// RemoveSamples rechecks only the confirmed candidates. Keep the ownership
// checks, history, sync records and deletes in the same transaction.
func (db *DB) RemoveSamples(folderID string, hashes map[string]string) (SampleRemoval, error) {
	var result SampleRemoval
	err := db.writeTx(func(ex execer) error {
		for id, hash := range hashes {
			var title, body string
			err := ex.QueryRow("SELECT title, body FROM notes WHERE id = ? AND parent_id = ?", id, folderID).Scan(&title, &body)
			if err == sql.ErrNoRows {
				continue
			}
			if err != nil {
				return err
			}
			if SampleHash(title, body) != hash {
				continue
			}
			if err := snapshotNoteTx(ex, id, folderID, title, body, "delete"); err != nil {
				return err
			}
			if err := deleteNoteTx(ex, id); err != nil {
				return err
			}
			result.DeletedIDs = append(result.DeletedIDs, id)
		}
		err := ex.QueryRow(`SELECT EXISTS(SELECT 1 FROM notes WHERE parent_id = folders.id)
			OR EXISTS(SELECT 1 FROM folders child WHERE child.parent_id = folders.id)
			FROM folders WHERE id = ?`, folderID).Scan(&result.FolderKept)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil || result.FolderKept {
			return err
		}
		result.FolderDeleted = true
		return deleteFolderTx(ex, folderID)
	})
	if err != nil {
		return SampleRemoval{}, err
	}
	return result, nil
}
