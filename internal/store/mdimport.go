package store

// ImportFolderIDs indexes live siblings by Unicode-normalized title. Choose
// a stable ID if sync has produced multiple notebooks with the same name.
func (db *DB) ImportFolderIDs(parentID string) (map[string]string, error) {
	rows, err := db.Query(`SELECT id, title FROM folders WHERE parent_id = ? AND deleted_time = 0 ORDER BY id`, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make(map[string]string)
	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		ids[TitleKey(title)] = id
	}
	return ids, rows.Err()
}

// ImportNoteTitleKeys lets a batch check every file with one query per notebook.
func (db *DB) ImportNoteTitleKeys(folderID string) (map[string]bool, error) {
	rows, err := db.Query(`SELECT title FROM notes WHERE parent_id = ? AND deleted_time = 0`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := make(map[string]bool)
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		keys[TitleKey(title)] = true
	}
	return keys, rows.Err()
}
