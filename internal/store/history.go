package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// Local note history: `jl_note_history` holds a note's title and body as they
// were before a change replaced them. The rows live only in this database —
// nothing here is pushed, and the note's own fields are the only thing a sync
// sees.

const (
	// noteHistoryLimit is how many snapshots one note keeps. The oldest is
	// dropped on write.
	noteHistoryLimit = 50
	// historyPreviewChars is how much of a body the list query returns.
	historyPreviewChars = 160
)

// SnapshotNote stores a note's notebook, title and body, then drops that
// note's oldest snapshots past noteHistoryLimit. Text identical to the newest
// snapshot is not stored twice, so a move or a delete does not add a copy of
// the note as it stands.
func (db *DB) SnapshotNote(noteID, parentID, title, body, reason string) error {
	if noteID == "" {
		return nil
	}
	return db.writeTx(func(ex execer) error {
		return snapshotNoteTx(ex, noteID, parentID, title, body, reason)
	})
}

// snapshotNoteTx is the body of SnapshotNote, for a caller that already holds
// a transaction.
func snapshotNoteTx(ex execer, noteID, parentID, title, body, reason string) error {
	var lastParent, lastTitle, lastBody string
	err := ex.QueryRow(`SELECT parent_id, title, body FROM jl_note_history WHERE note_id = ?
		ORDER BY id DESC LIMIT 1`, noteID).Scan(&lastParent, &lastTitle, &lastBody)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil && lastParent == parentID && lastTitle == title && lastBody == body {
		return nil
	}
	if _, err := ex.Exec(`INSERT INTO jl_note_history (note_id, parent_id, title, body, reason, created_time)
		VALUES (?, ?, ?, ?, ?, ?)`,
		noteID, parentID, title, body, reason, time.Now().UnixMilli()); err != nil {
		return err
	}
	_, err = ex.Exec(`DELETE FROM jl_note_history WHERE note_id = ? AND id NOT IN (
		SELECT id FROM jl_note_history WHERE note_id = ? ORDER BY id DESC LIMIT ?)`,
		noteID, noteID, noteHistoryLimit)
	return err
}

// RestoreNote writes an older title, body and notebook onto a note in one
// transaction: the text the note holds now goes into its history first, then
// the note row changes. Either both land or neither does, so a restore can
// never lose the newer text and can never leave half a change behind.
func (db *DB) RestoreNote(n *models.Note, reason string) error {
	return db.restoreNote(n, reason, nil, nil)
}

// RestoreNoteIfUnchanged checks the dialog baseline and protects any unsaved
// draft in the same transaction as the restore.
func (db *DB) RestoreNoteIfUnchanged(n, base, draft *models.Note) error {
	if base == nil {
		return fmt.Errorf("missing history baseline")
	}
	return db.restoreNote(n, "restore", base, draft)
}

func (db *DB) restoreNote(n *models.Note, reason string, base, draft *models.Note) error {
	if n == nil || n.ID == "" {
		return fmt.Errorf("no note to restore into")
	}
	n.Title, n.Body = n.TitleBody()
	return db.writeTx(func(ex execer) error {
		var curParent, curTitle, curBody string
		var previous int64
		err := ex.QueryRow(`SELECT parent_id, title, body, updated_time FROM notes WHERE id = ?`, n.ID).
			Scan(&curParent, &curTitle, &curBody, &previous)
		if err == sql.ErrNoRows {
			return fmt.Errorf("note %s no longer exists on this device; nothing was restored", n.ID)
		}
		if err != nil {
			return err
		}
		const changed = "This note changed since this dialog opened. Nothing was restored."
		if base != nil && (base.ID != n.ID || base.Title != curTitle || base.Body != curBody || base.ParentID != curParent) {
			return fmt.Errorf(changed)
		}
		if draft != nil {
			if err := snapshotNoteTx(ex, n.ID, curParent, draft.Title, draft.Body, "draft"); err != nil {
				return fmt.Errorf("could not keep the unsaved draft in history: %w", err)
			}
		}
		if err := snapshotNoteTx(ex, n.ID, curParent, curTitle, curBody, reason); err != nil {
			return err
		}
		n.UpdatedTime = max(time.Now().UnixMilli(), previous+1)
		n.UserUpdatedTime = n.UpdatedTime
		// Restore only fields history owns. Other metadata may have changed.
		result, err := ex.Exec(`UPDATE notes SET parent_id=?, title=?, body=?, updated_time=?, user_updated_time=?
			WHERE id=? AND parent_id=? AND title=? AND body=?`,
			n.ParentID, n.Title, n.Body, n.UpdatedTime, n.UserUpdatedTime, n.ID, curParent, curTitle, curBody)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil {
			return err
		} else if count != 1 {
			return fmt.Errorf(changed)
		}
		if err := indexNoteCharTx(ex, n.ID, n.Title, n.Body); err != nil {
			return err
		}
		return recordItemChangeTx(ex, models.TypeNote, n.ID, 2)
	})
}

// ListNoteHistory returns a note's snapshots, newest first, with a short body
// preview instead of the full text.
func (db *DB) ListNoteHistory(noteID string) ([]*models.NoteHistory, error) {
	rows, err := db.queryStmt(`SELECT id, note_id, parent_id, title, substr(body, 1, ?), reason, created_time
		FROM jl_note_history WHERE note_id = ? ORDER BY id DESC LIMIT ?`,
		historyPreviewChars, noteID, noteHistoryLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.NoteHistory
	for rows.Next() {
		h := &models.NoteHistory{}
		if err := rows.Scan(&h.ID, &h.NoteID, &h.ParentID, &h.Title, &h.Preview, &h.Reason, &h.CreatedTime); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// GetNoteHistory returns one snapshot with its full body (nil, nil when it is
// gone — a prune can drop it while the dialog still holds its row).
func (db *DB) GetNoteHistory(id int64) (*models.NoteHistory, error) {
	h := &models.NoteHistory{}
	err := db.QueryRow(`SELECT id, note_id, parent_id, title, body, reason, created_time
		FROM jl_note_history WHERE id = ?`, id).Scan(
		&h.ID, &h.NoteID, &h.ParentID, &h.Title, &h.Body, &h.Reason, &h.CreatedTime,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}
