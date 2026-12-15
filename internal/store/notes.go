package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// GetNote returns a note by ID.
func (db *DB) GetNote(id string) (*models.Note, error) {
	return getNoteTx(db, id)
}

func getNoteTx(ex execer, id string) (*models.Note, error) {
	n := &models.Note{}
	err := ex.QueryRow(`SELECT id, parent_id, title, body, created_time, updated_time,
		is_conflict, latitude, longitude, altitude, author, source_url,
		is_todo, todo_due, todo_completed, source, source_application, application_data,
		"order", user_created_time, user_updated_time, encryption_cipher_text,
		encryption_applied, markup_language, is_shared, share_id, conflict_original_id,
		master_key_id, user_data, deleted_time
		FROM notes WHERE id = ?`, id).Scan(
		&n.ID, &n.ParentID, &n.Title, &n.Body, &n.CreatedTime, &n.UpdatedTime,
		&n.IsConflict, &n.Latitude, &n.Longitude, &n.Altitude, &n.Author, &n.SourceURL,
		&n.IsTodo, &n.TodoDue, &n.TodoCompleted, &n.Source, &n.SourceApplication, &n.ApplicationData,
		&n.Order, &n.UserCreatedTime, &n.UserUpdatedTime, &n.EncryptionCipherText,
		&n.EncryptionApplied, &n.MarkupLanguage, &n.IsShared, &n.ShareID, &n.ConflictOriginalID,
		&n.MasterKeyID, &n.UserData, &n.DeletedTime,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.Type_ = models.TypeNote
	return n, nil
}

// ListNotes returns notes with pagination. Conflict notes (is_conflict = 1)
// are excluded unless includeConflicts is set, matching the Data API's
// include_conflicts semantics: conflict copies live in the virtual
// Conflicts notebook, not in normal note lists.
func (db *DB) ListNotes(orderBy string, orderDir string, includeConflicts bool, limit, offset int) ([]*models.Note, bool, error) {
	if orderBy == "" {
		orderBy = "updated_time"
	}
	if orderDir == "" {
		orderDir = "DESC"
	}
	if limit <= 0 {
		limit = 10
	}

	where := ""
	if !includeConflicts {
		where = "WHERE is_conflict = 0 "
	}
	query := fmt.Sprintf(`SELECT id, parent_id, title, body, created_time, updated_time,
		is_conflict, latitude, longitude, altitude, author, source_url,
		is_todo, todo_due, todo_completed, source, source_application, application_data,
		"order", user_created_time, user_updated_time, encryption_cipher_text,
		encryption_applied, markup_language, is_shared, share_id, conflict_original_id,
		master_key_id, user_data, deleted_time
		FROM notes %sORDER BY %s %s LIMIT ? OFFSET ?`, where, sanitizeColumn(orderBy), sanitizeDir(orderDir))

	rows, err := db.queryStmt(query, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var notes []*models.Note
	for rows.Next() {
		n := &models.Note{}
		if err := rows.Scan(
			&n.ID, &n.ParentID, &n.Title, &n.Body, &n.CreatedTime, &n.UpdatedTime,
			&n.IsConflict, &n.Latitude, &n.Longitude, &n.Altitude, &n.Author, &n.SourceURL,
			&n.IsTodo, &n.TodoDue, &n.TodoCompleted, &n.Source, &n.SourceApplication, &n.ApplicationData,
			&n.Order, &n.UserCreatedTime, &n.UserUpdatedTime, &n.EncryptionCipherText,
			&n.EncryptionApplied, &n.MarkupLanguage, &n.IsShared, &n.ShareID, &n.ConflictOriginalID,
			&n.MasterKeyID, &n.UserData, &n.DeletedTime,
		); err != nil {
			return nil, false, err
		}
		n.Type_ = models.TypeNote
		notes = append(notes, n)
	}

	hasMore := len(notes) > limit
	if hasMore {
		notes = notes[:limit]
	}
	return notes, hasMore, nil
}

// ListNotesByFolder returns notes in a specific folder. Conflict notes are
// excluded unless includeConflicts is set (see ListNotes).
func (db *DB) ListNotesByFolder(folderID string, includeConflicts bool, orderBy string, orderDir string, limit, offset int) ([]*models.Note, bool, error) {
	if orderBy == "" {
		orderBy = "updated_time"
	}
	if orderDir == "" {
		orderDir = "DESC"
	}
	if limit <= 0 {
		limit = 10
	}

	where := "parent_id = ? "
	if !includeConflicts {
		where += "AND is_conflict = 0 "
	}
	query := fmt.Sprintf(`SELECT id, parent_id, title, body, created_time, updated_time,
		is_conflict, latitude, longitude, altitude, author, source_url,
		is_todo, todo_due, todo_completed, source, source_application, application_data,
		"order", user_created_time, user_updated_time, encryption_cipher_text,
		encryption_applied, markup_language, is_shared, share_id, conflict_original_id,
		master_key_id, user_data, deleted_time
		FROM notes WHERE %sORDER BY %s %s LIMIT ? OFFSET ?`, where, sanitizeColumn(orderBy), sanitizeDir(orderDir))

	rows, err := db.queryStmt(query, folderID, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var notes []*models.Note
	for rows.Next() {
		n := &models.Note{}
		if err := rows.Scan(
			&n.ID, &n.ParentID, &n.Title, &n.Body, &n.CreatedTime, &n.UpdatedTime,
			&n.IsConflict, &n.Latitude, &n.Longitude, &n.Altitude, &n.Author, &n.SourceURL,
			&n.IsTodo, &n.TodoDue, &n.TodoCompleted, &n.Source, &n.SourceApplication, &n.ApplicationData,
			&n.Order, &n.UserCreatedTime, &n.UserUpdatedTime, &n.EncryptionCipherText,
			&n.EncryptionApplied, &n.MarkupLanguage, &n.IsShared, &n.ShareID, &n.ConflictOriginalID,
			&n.MasterKeyID, &n.UserData, &n.DeletedTime,
		); err != nil {
			return nil, false, err
		}
		n.Type_ = models.TypeNote
		notes = append(notes, n)
	}

	hasMore := len(notes) > limit
	if hasMore {
		notes = notes[:limit]
	}
	return notes, hasMore, nil
}

// ListConflictNotes returns conflict notes (Joplin's virtual Conflicts
// notebook: is_conflict = 1), newest first.
func (db *DB) ListConflictNotes(limit, offset int) ([]*models.Note, bool, error) {
	if limit <= 0 {
		limit = 10
	}

	query := `SELECT id, parent_id, title, body, created_time, updated_time,
		is_conflict, latitude, longitude, altitude, author, source_url,
		is_todo, todo_due, todo_completed, source, source_application, application_data,
		"order", user_created_time, user_updated_time, encryption_cipher_text,
		encryption_applied, markup_language, is_shared, share_id, conflict_original_id,
		master_key_id, user_data, deleted_time
		FROM notes WHERE is_conflict = 1 ORDER BY updated_time DESC LIMIT ? OFFSET ?`

	rows, err := db.queryStmt(query, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var notes []*models.Note
	for rows.Next() {
		n := &models.Note{}
		if err := rows.Scan(
			&n.ID, &n.ParentID, &n.Title, &n.Body, &n.CreatedTime, &n.UpdatedTime,
			&n.IsConflict, &n.Latitude, &n.Longitude, &n.Altitude, &n.Author, &n.SourceURL,
			&n.IsTodo, &n.TodoDue, &n.TodoCompleted, &n.Source, &n.SourceApplication, &n.ApplicationData,
			&n.Order, &n.UserCreatedTime, &n.UserUpdatedTime, &n.EncryptionCipherText,
			&n.EncryptionApplied, &n.MarkupLanguage, &n.IsShared, &n.ShareID, &n.ConflictOriginalID,
			&n.MasterKeyID, &n.UserData, &n.DeletedTime,
		); err != nil {
			return nil, false, err
		}
		n.Type_ = models.TypeNote
		notes = append(notes, n)
	}

	hasMore := len(notes) > limit
	if hasMore {
		notes = notes[:limit]
	}
	return notes, hasMore, nil
}

// LibraryEmpty reports whether this device has no notebooks and no notes. The
// first-run card uses it to tell a new install from a library in use.
func (db *DB) LibraryEmpty() (bool, error) {
	var n int
	err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM folders WHERE deleted_time = 0)
		+ (SELECT COUNT(*) FROM notes WHERE deleted_time = 0)`).Scan(&n)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

// NoteTitleTakenInFolder reports whether a live note with this title (ignoring
// case) is already in the notebook. The Markdown folder import uses it to skip
// a note it imported on an earlier run.
func (db *DB) NoteTitleTakenInFolder(folderID, title string) (bool, error) {
	rows, err := db.Query(`SELECT title FROM notes WHERE parent_id = ? AND deleted_time = 0`, folderID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	want := TitleKey(title)
	for rows.Next() {
		var got string
		if err := rows.Scan(&got); err != nil {
			return false, err
		}
		if TitleKey(got) == want {
			return true, nil
		}
	}
	return false, rows.Err()
}

// TitleKey is the form two titles are compared in: lowercased and in Unicode
// NFC, so a name saved in one normal form matches the same name in another.
func TitleKey(title string) string {
	return norm.NFC.String(strings.ToLower(title))
}

// CreateNote inserts a new note.
func (db *DB) CreateNote(n *models.Note) error {
	now := time.Now().UnixMilli()
	if n.ID == "" {
		n.ID = models.NewID()
	}
	if n.CreatedTime == 0 {
		n.CreatedTime = now
	}
	if n.UpdatedTime == 0 {
		n.UpdatedTime = now
	}
	if n.UserCreatedTime == 0 {
		n.UserCreatedTime = n.CreatedTime
	}
	if n.UserUpdatedTime == 0 {
		n.UserUpdatedTime = n.UpdatedTime
	}
	if n.MarkupLanguage == 0 {
		n.MarkupLanguage = 1 // Markdown
	}

	return db.writeTx(func(ex execer) error {
		return createNoteTx(ex, n)
	})
}

// createNoteTx inserts the note and its event row. It is shared by CreateNote
// and the conflict-copy path so a note and its raw bytes commit together.
func createNoteTx(ex execer, n *models.Note) error {
	n.Title, n.Body = n.TitleBody()
	_, err := ex.Exec(`INSERT INTO notes (id, parent_id, title, body, created_time, updated_time,
		is_conflict, latitude, longitude, altitude, author, source_url,
		is_todo, todo_due, todo_completed, source, source_application, application_data,
		"order", user_created_time, user_updated_time, encryption_cipher_text,
		encryption_applied, markup_language, is_shared, share_id, conflict_original_id,
		master_key_id, user_data, deleted_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.ParentID, n.Title, n.Body, n.CreatedTime, n.UpdatedTime,
		n.IsConflict, n.Latitude, n.Longitude, n.Altitude, n.Author, n.SourceURL,
		n.IsTodo, n.TodoDue, n.TodoCompleted, n.Source, n.SourceApplication, n.ApplicationData,
		n.Order, n.UserCreatedTime, n.UserUpdatedTime, n.EncryptionCipherText,
		n.EncryptionApplied, n.MarkupLanguage, n.IsShared, n.ShareID, n.ConflictOriginalID,
		n.MasterKeyID, n.UserData, n.DeletedTime,
	)
	if err != nil {
		return err
	}
	if err := indexNoteCharTx(ex, n.ID, n.Title, n.Body); err != nil {
		return err
	}
	return recordItemChangeTx(ex, models.TypeNote, n.ID, 1)
}

// CreateNoteAndRaw inserts a note and stores the exact bytes that should be
// pushed for it in one transaction — the conflict-copy shape.
func (db *DB) CreateNoteAndRaw(n *models.Note, raw []byte) error {
	return db.writeTx(func(ex execer) error {
		if err := createNoteTx(ex, n); err != nil {
			return err
		}
		return saveItemRawTx(ex, n.ID, raw, n.UpdatedTime)
	})
}

// UpdateNote updates an existing note. An update that matches no row is an
// error: a sync can remove the note while the editor still holds it, and a
// save that stored nothing must not report success.
func (db *DB) UpdateNote(n *models.Note) error {
	n.Title, n.Body = n.TitleBody()
	return db.writeTx(func(ex execer) error {
		var previous int64
		if err := ex.QueryRow("SELECT updated_time FROM notes WHERE id = ?", n.ID).Scan(&previous); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("note %s no longer exists on this device; the save was not stored", n.ID)
			}
			return err
		}
		n.UpdatedTime = max(time.Now().UnixMilli(), previous+1)
		n.UserUpdatedTime = n.UpdatedTime
		if err := snapshotReplacedNoteTx(ex, n.ID, n, "edit"); err != nil {
			return err
		}
		return updateNoteTx(ex, n)
	})
}

// updateNoteTx writes a note's row, its search index and its change record, for
// a caller that already holds a transaction.
func updateNoteTx(ex execer, n *models.Note) error {
	result, err := ex.Exec(`UPDATE notes SET parent_id=?, title=?, body=?, updated_time=?,
			is_conflict=?, latitude=?, longitude=?, altitude=?, author=?, source_url=?,
			is_todo=?, todo_due=?, todo_completed=?, source=?, source_application=?, application_data=?,
			"order"=?, user_updated_time=?, encryption_cipher_text=?,
			encryption_applied=?, markup_language=?, is_shared=?, share_id=?, conflict_original_id=?,
			master_key_id=?, user_data=?, deleted_time=?
			WHERE id = ?`,
		n.ParentID, n.Title, n.Body, n.UpdatedTime,
		n.IsConflict, n.Latitude, n.Longitude, n.Altitude, n.Author, n.SourceURL,
		n.IsTodo, n.TodoDue, n.TodoCompleted, n.Source, n.SourceApplication, n.ApplicationData,
		n.Order, n.UserUpdatedTime, n.EncryptionCipherText,
		n.EncryptionApplied, n.MarkupLanguage, n.IsShared, n.ShareID, n.ConflictOriginalID,
		n.MasterKeyID, n.UserData, n.DeletedTime,
		n.ID,
	)
	if err != nil {
		return err
	}
	matched, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if matched == 0 {
		return fmt.Errorf("note %s no longer exists on this device; the save was not stored", n.ID)
	}
	if err := indexNoteCharTx(ex, n.ID, n.Title, n.Body); err != nil {
		return err
	}
	return recordItemChangeTx(ex, models.TypeNote, n.ID, 2)
}

// UpsertNote inserts or replaces a note (used during sync).
func (db *DB) UpsertNote(n *models.Note) error {
	return UpsertNoteTx(db, n)
}

func UpsertNoteTx(ex execer, n *models.Note) error {
	n.Title, n.Body = n.TitleBody()
	_, err := ex.Exec(`INSERT INTO notes (id, parent_id, title, body, created_time, updated_time,
		is_conflict, latitude, longitude, altitude, author, source_url,
		is_todo, todo_due, todo_completed, source, source_application, application_data,
		"order", user_created_time, user_updated_time, encryption_cipher_text,
		encryption_applied, markup_language, is_shared, share_id, conflict_original_id,
		master_key_id, user_data, deleted_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			parent_id=excluded.parent_id, title=excluded.title, body=excluded.body,
			created_time=excluded.created_time, updated_time=excluded.updated_time, is_conflict=excluded.is_conflict,
			latitude=excluded.latitude, longitude=excluded.longitude, altitude=excluded.altitude,
			author=excluded.author, source_url=excluded.source_url, is_todo=excluded.is_todo,
			todo_due=excluded.todo_due, todo_completed=excluded.todo_completed, source=excluded.source,
			source_application=excluded.source_application, application_data=excluded.application_data, "order"=excluded."order",
			user_created_time=excluded.user_created_time, user_updated_time=excluded.user_updated_time, encryption_cipher_text=excluded.encryption_cipher_text,
			encryption_applied=excluded.encryption_applied, markup_language=excluded.markup_language, is_shared=excluded.is_shared,
			share_id=excluded.share_id, conflict_original_id=excluded.conflict_original_id, master_key_id=excluded.master_key_id,
			user_data=excluded.user_data, deleted_time=excluded.deleted_time`,
		n.ID, n.ParentID, n.Title, n.Body, n.CreatedTime, n.UpdatedTime,
		n.IsConflict, n.Latitude, n.Longitude, n.Altitude, n.Author, n.SourceURL,
		n.IsTodo, n.TodoDue, n.TodoCompleted, n.Source, n.SourceApplication, n.ApplicationData,
		n.Order, n.UserCreatedTime, n.UserUpdatedTime, n.EncryptionCipherText,
		n.EncryptionApplied, n.MarkupLanguage, n.IsShared, n.ShareID, n.ConflictOriginalID,
		n.MasterKeyID, n.UserData, n.DeletedTime,
	)
	if err != nil {
		return err
	}
	return indexNoteCharTx(ex, n.ID, n.Title, n.Body)
}

// DeleteNote removes a note by ID. The note and its note-tag links are
// recorded in deleted_items first; only the active remote can receive them.
func (db *DB) DeleteNote(id string) error {
	return db.DeleteNoteWithDraft(id, nil)
}

// DeleteNoteWithDraft keeps the persisted version first and the editor draft
// last. A failed snapshot must leave both the note and its sync state intact.
func (db *DB) DeleteNoteWithDraft(id string, draft *models.Note) error {
	if draft != nil && draft.ID != id {
		return fmt.Errorf("draft belongs to a different note")
	}
	var removeFiles []string
	err := db.writeTx(func(ex execer) error {
		var body string
		err := ex.QueryRow(`SELECT body FROM notes WHERE id = ?`, id).Scan(&body)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err := snapshotReplacedNoteTx(ex, id, nil, "delete"); err != nil {
			return err
		}
		if draft != nil {
			if err := snapshotNoteTx(ex, id, draft.ParentID, draft.Title, draft.Body, "delete"); err != nil {
				return err
			}
			body += "\n" + draft.Body
		}
		if err := deleteNoteTx(ex, id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, rid := range resourceIDsInText(body) {
			if seen[rid] {
				continue
			}
			seen[rid] = true
			ext, ok, err := deleteOrphanResourceTx(ex, rid, id)
			if err != nil {
				return err
			}
			if ok {
				removeFiles = append(removeFiles, db.resourceFilePath(rid, ext))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, path := range removeFiles {
		os.Remove(path)
	}
	return nil
}

// resourceIDsInText finds every 32-character hex resource id after ":/".
func resourceIDsInText(text string) []string {
	var ids []string
	for i := 0; i+2+32 <= len(text); i++ {
		if text[i] == ':' && text[i+1] == '/' && isHexID(text[i+2:i+34]) {
			ids = append(ids, text[i+2:i+34])
		}
	}
	return ids
}

// deleteOrphanResourceTx deletes a resource when no live note still references
// it. It queues the deletion for sync like DeleteResource does. The returned
// extension is the stored file extension for removing the file after commit.
func deleteOrphanResourceTx(ex execer, rid, noteID string) (string, bool, error) {
	var ext string
	err := ex.QueryRow(`SELECT COALESCE(file_extension, '') FROM resources WHERE id = ?`, rid).Scan(&ext)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var refs int
	if err := ex.QueryRow(`SELECT COUNT(*) FROM notes WHERE id != ? AND deleted_time = 0 AND instr(body, ?) > 0`,
		noteID, ":/"+rid).Scan(&refs); err != nil {
		return "", false, err
	}
	if refs > 0 {
		return "", false, nil
	}
	if err := recordDeletionTx(ex, rid, models.TypeResource); err != nil {
		return "", false, err
	}
	if _, err := ex.Exec(`DELETE FROM resources WHERE id = ?`, rid); err != nil {
		return "", false, err
	}
	if err := recordItemChangeTx(ex, models.TypeResource, rid, 3); err != nil {
		return "", false, err
	}
	return strings.TrimPrefix(ext, "."), true, nil
}

// resourceFilePath is the on-disk blob path for a resource id and optional
// extension (Lite stores extensionless files, official Joplin stores <id>.<ext>).
func (db *DB) resourceFilePath(id, ext string) string {
	path := filepath.Join(db.ResourceDir(), id)
	if ext != "" && !strings.ContainsAny(ext, `/\:`) {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path + "." + ext
		}
	}
	return path
}

func deleteNoteTx(ex execer, id string) error {
	if err := recordDeletionTx(ex, id, models.TypeNote); err != nil {
		return err
	}
	ntIDs, err := noteTagIDsTx(ex, "note_id", id)
	if err != nil {
		return err
	}
	for _, ntID := range ntIDs {
		if err := recordDeletionTx(ex, ntID, models.TypeNoteTag); err != nil {
			return err
		}
	}
	if err := deleteNoteCharTx(ex, id); err != nil {
		return err
	}
	if _, err := ex.Exec("DELETE FROM notes WHERE id = ?", id); err != nil {
		return err
	}
	if err := clearNoteSwitchBaseline(ex, id); err != nil {
		return err
	}
	// Also remove note-tag associations
	if _, err := ex.Exec("DELETE FROM note_tags WHERE note_id = ?", id); err != nil {
		return err
	}
	return recordItemChangeTx(ex, models.TypeNote, id, 3)
}

func sanitizeColumn(col string) string {
	allowed := map[string]string{
		"updated_time":      "updated_time",
		"created_time":      "created_time",
		"title":             "title",
		"order":             `"order"`,
		"user_updated_time": "user_updated_time",
		"user_created_time": "user_created_time",
		"is_todo":           "is_todo",
		"todo_due":          "todo_due",
		"todo_completed":    "todo_completed",
	}
	if v, ok := allowed[col]; ok {
		return v
	}
	return "updated_time"
}

func sanitizeDir(dir string) string {
	if dir == "ASC" || dir == "asc" {
		return "ASC"
	}
	return "DESC"
}
