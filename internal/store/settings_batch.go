package store

import (
	"fmt"
	"maps"
	"slices"
)

// SetSettings saves related key_values entries in one transaction.
func (db *DB) SetSettings(values map[string]string) error {
	keys := slices.Sorted(maps.Keys(values))
	return db.writeTx(func(ex execer) error {
		for _, key := range keys {
			_, err := ex.Exec(`INSERT OR REPLACE INTO key_values (key, value, type, updated_time)
				VALUES (?, ?, 1, strftime('%s','now') * 1000)`, key, values[key])
			if err != nil {
				return fmt.Errorf("save %s: %w", key, err)
			}
		}
		return nil
	})
}
