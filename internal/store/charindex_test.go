package store

import "testing"

func TestCharIndexReplacement(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n", "f", "猫", "", 1)
	searchTestNote(t, db, "n", "f", "犬", "", 2)
	checkCharReplacement(t, db)
}

func TestCharIndexRepairsLegacyReplacement(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n", "f", "犬", "", 1)
	for _, title := range []string{"猫 ", "犬 "} {
		if _, err := db.Exec("INSERT OR REPLACE INTO jl_notes_char (rowid, title_spaced, title_len) SELECT rowid, ?, 1 FROM notes", title); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.ensureCharIndex(); err != nil {
		t.Fatal(err)
	}
	checkCharReplacement(t, db)
}

func checkCharReplacement(t *testing.T, db *DB) {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT v FROM jl_char_meta WHERE k = 'char_n'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("char_n = %d, want 1", n)
	}
	// Check postings before search has a chance to rebuild the index.
	for term, want := range map[string]int{"猫": 0, "犬": 1} {
		if err := db.QueryRow("SELECT count(*) FROM jl_notes_fts_char WHERE jl_notes_fts_char MATCH ?", term).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%q matched %d rows, want %d", term, n, want)
		}
	}
}
