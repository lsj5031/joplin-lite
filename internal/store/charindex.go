package store

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Short CJK search index. A one- or two-rune CJK term is below the trigram
// index's three-rune minimum, so it used to fall back to instr() scans of
// every title and body: a miss over 1,000 notes cost ~30ms where a plain
// list page costs ~0.4ms, scaling linearly with corpus bytes. This index
// stores a spaced copy of each title/body in jl_notes_char (one token per
// rune) behind an FTS5 table, so a short term becomes a phrase lookup over
// single-rune postings: a two-rune term becomes a spaced phrase, adjacent
// tokens iff the runes are adjacent in the original text.
//
// Maintenance mirrors the other search indexes where it can: the FTS table
// is external content over jl_notes_char with triggers, so FTS postings are
// always in step with the spaced copy. The spaced copy itself is written by
// the note write funnels in notes.go (create/UPDATE/upsert/delete) and
// reconciled against notes at open and whenever a count check disagrees -
// that covers writes that bypass the funnels (raw SQL, a desktop Joplin
// writing the same profile while this app is closed). A same-length
// title/body edit that bypasses the funnels is the one case reconciliation
// cannot detect; funnel writes (all production paths) are always exact.
const noteSearchCharIndex = "jl_notes_fts_char"

const charSpacedTable = "jl_notes_char"
const charReadyMarker = "jl.fts.char.ready"

var charIndexStatements = []string{
	"CREATE TABLE IF NOT EXISTS jl_notes_char (" +
		"rowid INTEGER PRIMARY KEY," +
		"title_spaced TEXT NOT NULL DEFAULT ''," +
		"body_spaced TEXT NOT NULL DEFAULT ''," +
		"title_len INTEGER NOT NULL DEFAULT 0," +
		"body_len INTEGER NOT NULL DEFAULT 0" +
		")",
	"CREATE VIRTUAL TABLE IF NOT EXISTS jl_notes_fts_char USING fts5(" +
		"id UNINDEXED, title, body, content='jl_notes_char', content_rowid='rowid')",
	"CREATE TRIGGER IF NOT EXISTS jl_notes_fts_char_before_update BEFORE UPDATE ON jl_notes_char BEGIN" +
		" INSERT INTO jl_notes_fts_char(jl_notes_fts_char, rowid, id, title, body) VALUES('delete', old.rowid, '', old.title_spaced, old.body_spaced);" +
		" END",
	"CREATE TRIGGER IF NOT EXISTS jl_notes_fts_char_before_delete BEFORE DELETE ON jl_notes_char BEGIN" +
		" INSERT INTO jl_notes_fts_char(jl_notes_fts_char, rowid, id, title, body) VALUES('delete', old.rowid, '', old.title_spaced, old.body_spaced);" +
		" END",
	"CREATE TRIGGER IF NOT EXISTS jl_notes_fts_char_after_update AFTER UPDATE ON jl_notes_char BEGIN" +
		" INSERT INTO jl_notes_fts_char(rowid, id, title, body) VALUES(new.rowid, '', new.title_spaced, new.body_spaced);" +
		" END",
	"CREATE TRIGGER IF NOT EXISTS jl_notes_fts_char_after_insert AFTER INSERT ON jl_notes_char BEGIN" +
		" INSERT INTO jl_notes_fts_char(rowid, id, title, body) VALUES(new.rowid, '', new.title_spaced, new.body_spaced);" +
		" END",
	// Row counters maintained by triggers on both tables. Comparing them
	// is the O(1) freshness check for refreshCharIndex: counting either
	// table directly costs ~6ms per 10k rows in the modernc driver, which
	// would dominate every short-CJK search. Triggers fire for every
	// writer (funnels, raw SQL, another client on the same profile), so
	// the counters cannot drift apart silently inside a session.
	"CREATE TABLE IF NOT EXISTS jl_char_meta (k TEXT PRIMARY KEY, v INTEGER NOT NULL)",
	"CREATE TRIGGER IF NOT EXISTS jl_char_meta_notes_after_insert AFTER INSERT ON notes BEGIN" +
		" UPDATE jl_char_meta SET v = v + 1 WHERE k = 'notes_n';" +
		" END",
	"CREATE TRIGGER IF NOT EXISTS jl_char_meta_notes_after_delete AFTER DELETE ON notes BEGIN" +
		" UPDATE jl_char_meta SET v = v - 1 WHERE k = 'notes_n';" +
		" END",
	"CREATE TRIGGER IF NOT EXISTS jl_char_meta_char_after_insert AFTER INSERT ON jl_notes_char BEGIN" +
		" UPDATE jl_char_meta SET v = v + 1 WHERE k = 'char_n';" +
		" END",
	"CREATE TRIGGER IF NOT EXISTS jl_char_meta_char_after_delete AFTER DELETE ON jl_notes_char BEGIN" +
		" UPDATE jl_char_meta SET v = v - 1 WHERE k = 'char_n';" +
		" END",
}

// spacedText renders s as space-separated single-rune tokens for the char
// index. Letters and digits (any script) become their own token; every run
// of anything else collapses to one filler token "x" so CJK runes separated
// by punctuation or spaces are not token-adjacent - a phrase match on the
// spaced text then means the runes really are adjacent in the original.
func spacedText(s string) string {
	var b strings.Builder
	b.Grow(len(s) + len(s)/2)
	filler := true // at the start, a leading filler would be pure noise
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			b.WriteByte(' ')
			filler = false
		} else if !filler {
			b.WriteString("x ")
			filler = true
		}
	}
	return b.String()
}

// indexNoteCharTx refreshes the spaced copy (and, via triggers, the FTS
// postings) for one note inside the caller's transaction. The rowid comes
// from notes itself, so it stays correct whichever funnel wrote the note.
func indexNoteCharTx(ex execer, id, title, body string) error {
	// REPLACE skips delete triggers unless recursive triggers are enabled,
	// leaving old postings behind and incrementing char_n on every edit.
	_, err := ex.Exec("INSERT INTO jl_notes_char (rowid, title_spaced, body_spaced, title_len, body_len) "+
		"SELECT rowid, ?, ?, ?, ? FROM notes WHERE id = ? "+
		"ON CONFLICT(rowid) DO UPDATE SET title_spaced=excluded.title_spaced, body_spaced=excluded.body_spaced, "+
		"title_len=excluded.title_len, body_len=excluded.body_len",
		spacedText(title), spacedText(body),
		utf8.RuneCountInString(title), utf8.RuneCountInString(body), id)
	return err
}

// deleteNoteCharTx removes the spaced copy for a note about to be deleted;
// it must run while the notes row still exists to resolve the rowid.
func deleteNoteCharTx(ex execer, id string) error {
	_, err := ex.Exec("DELETE FROM jl_notes_char WHERE rowid = (SELECT rowid FROM notes WHERE id = ?)", id)
	return err
}

// ensureCharIndex creates the char index tables/triggers if needed and
// rebuilds the spaced copy at open when it is missing, unmarked, or out of
// step with notes (length-level reconciliation, which catches edits made
// outside the funnels whenever they change a title/body length).
func (db *DB) ensureCharIndex() error {
	for _, stmt := range charIndexStatements {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("create %s: %w", charSpacedTable, err)
		}
	}
	// Initialize the counters on first sight of this database (or after
	// an upgrade that predates them); afterwards the triggers maintain
	// them. INSERT OR IGNORE keeps existing values on later opens.
	for _, stmt := range []string{
		"INSERT OR IGNORE INTO jl_char_meta (k, v) VALUES ('notes_n', (SELECT count(*) FROM notes))",
		"INSERT OR IGNORE INTO jl_char_meta (k, v) VALUES ('char_n', (SELECT count(*) FROM jl_notes_char))",
	} {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("init %s counters: %w", charSpacedTable, err)
		}
	}
	var mismatch bool
	err := db.QueryRow("SELECT "+
		"EXISTS(SELECT 1 FROM notes n LEFT JOIN jl_notes_char c ON c.rowid = n.rowid "+
		"WHERE c.rowid IS NULL OR c.title_len != length(n.title) OR c.body_len != length(n.body)) "+
		"OR EXISTS(SELECT 1 FROM jl_notes_char c LEFT JOIN notes n ON n.rowid = c.rowid WHERE n.rowid IS NULL) "+
		"OR NOT EXISTS(SELECT 1 FROM key_values WHERE key = ? AND value = '2')", charReadyMarker).Scan(&mismatch)
	if err != nil {
		return fmt.Errorf("check %s: %w", charSpacedTable, err)
	}
	if !mismatch {
		return db.refreshCharIndex()
	}
	return db.rebuildCharIndex()
}

// rebuildCharIndex rewrites the whole spaced copy from notes in one
// transaction. It is the recovery path for funnel-bypassing writes and runs
// at open (and, via the count check, before a short-CJK search) only when
// stale; on a fresh or funnel-maintained database it never runs.
func (db *DB) rebuildCharIndex() error {
	return db.writeTx(func(ex execer) error {
		if _, err := ex.Exec("DELETE FROM jl_notes_char"); err != nil {
			return err
		}
		// Row deletes alone cannot remove stale postings or counter drift
		// left by older versions using REPLACE.
		if _, err := ex.Exec("INSERT INTO jl_notes_fts_char(jl_notes_fts_char) VALUES('delete-all')"); err != nil {
			return err
		}
		if _, err := ex.Exec("UPDATE jl_char_meta SET v = CASE k WHEN 'notes_n' THEN (SELECT count(*) FROM notes) ELSE 0 END WHERE k IN ('notes_n', 'char_n')"); err != nil {
			return err
		}
		rows, err := ex.Query("SELECT rowid, title, body FROM notes")
		if err != nil {
			return err
		}
		type spacedRow struct {
			rowid       int64
			title, body string
		}
		var pending []spacedRow
		for rows.Next() {
			var r spacedRow
			if err := rows.Scan(&r.rowid, &r.title, &r.body); err != nil {
				rows.Close()
				return err
			}
			pending = append(pending, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, r := range pending {
			if _, err := ex.Exec("INSERT INTO jl_notes_char (rowid, title_spaced, body_spaced, title_len, body_len) VALUES (?, ?, ?, ?, ?)",
				r.rowid, spacedText(r.title), spacedText(r.body),
				utf8.RuneCountInString(r.title), utf8.RuneCountInString(r.body)); err != nil {
				return err
			}
		}
		_, err = ex.Exec("INSERT OR REPLACE INTO key_values (key, value, type, updated_time) VALUES (?, '2', 1, strftime('%s','now') * 1000)", charReadyMarker)
		return err
	})
}

// refreshCharIndex rebuilds the spaced copy when the trigger-maintained
// row counters disagree - the O(1) per-search guard for writes that
// bypassed the funnels since open. (Counting either table directly was
// measured at ~12ms per 10k notes, which would have dominated the search
// it guards.) A same-count length-changing edit is caught by the full
// reconciliation at the next open.
func (db *DB) refreshCharIndex() error {
	var notes, chars int64
	if err := db.QueryRow("SELECT (SELECT v FROM jl_char_meta WHERE k = 'notes_n'), (SELECT v FROM jl_char_meta WHERE k = 'char_n')").Scan(&notes, &chars); err != nil {
		return err
	}
	if notes == chars {
		return nil
	}
	return db.rebuildCharIndex()
}
