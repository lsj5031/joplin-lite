package store

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// benchDB builds a 1000-note library with 2 KB bodies: enough for the list
// paths to show their per-row cost without making the benchmark slow.
func benchDB(b *testing.B) *DB {
	b.Helper()
	db, err := Open(b.TempDir())
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { db.Close() })
	body := strings.Repeat("lorem ipsum dolor sit amet ", 80)
	for i := 0; i < 1000; i++ {
		n := &models.Note{
			ID:             fmt.Sprintf("bench-note-%04d", i),
			Title:          fmt.Sprintf("note %d", i),
			Body:           body + fmt.Sprintf("\n%d", i),
			CreatedTime:    int64(i),
			UpdatedTime:    int64(1000 + i),
			MarkupLanguage: 1,
		}
		if err := db.UpsertNote(n); err != nil {
			b.Fatalf("UpsertNote: %v", err)
		}
	}
	return db
}

func BenchmarkListNotesFull(b *testing.B) {
	db := benchDB(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, err := db.ListNotes("", "", false, 50, 0)
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNotes: %d notes, %v", len(notes), err)
		}
	}
}

// BenchmarkListNoteSummariesLongCJK measures the list query against a library
// where every note is a long CJK note. The summary path must still fetch only
// the 320-character prefix and reduce it to a single-line excerpt.
func BenchmarkListNoteSummariesLongCJK(b *testing.B) {
	db, err := Open(b.TempDir())
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { db.Close() })
	body := strings.Repeat("这是一段很长的中文笔记，包含标点和链接。", 160) + "\n\n第二段。"
	for i := 0; i < 1000; i++ {
		n := &models.Note{
			ID:             fmt.Sprintf("bench-cjk-%04d", i),
			Title:          fmt.Sprintf("长笔记 %04d：关于周末散步、阅读和写作的详细记录", i),
			Body:           body,
			CreatedTime:    int64(i),
			UpdatedTime:    int64(1000 + i),
			MarkupLanguage: 1,
		}
		if err := db.UpsertNote(n); err != nil {
			b.Fatalf("UpsertNote: %v", err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(NoteQuery{}, 50, "")
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}

func BenchmarkListNoteSummaries(b *testing.B) {
	db := benchDB(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(NoteQuery{}, 50, "")
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}

func BenchmarkListNoteSummariesDeepCursor(b *testing.B) {
	db := benchDB(b)
	// Walk to a deep page once, then measure seeking there by cursor.
	cursor := ""
	for i := 0; i < 15; i++ {
		_, _, next, err := db.ListNoteSummaries(NoteQuery{}, 50, cursor)
		if err != nil {
			b.Fatal(err)
		}
		cursor = next
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(NoteQuery{}, 50, cursor)
		if err != nil || len(notes) == 0 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}

// BenchmarkListNoteSummariesSearchLongCJK measures a full-text search page
// against a library where every note matches. Search is written as rowid
// membership in jl_notes_fts rather than a join, so SQLite can walk the
// (is_conflict, updated_time) index in order and stop at the page boundary
// instead of looking up every matching note and sorting the match set. With
// 1000 matching notes the join took ~4.6ms per page; this path takes ~0.4ms.
func BenchmarkListNoteSummariesSearchLongCJK(b *testing.B) {
	db, err := Open(b.TempDir())
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { db.Close() })
	body := strings.Repeat("这是一段很长的中文笔记，包含标点和链接。", 160) + "\n\n第二段。"
	for i := 0; i < 1000; i++ {
		n := &models.Note{
			ID:             fmt.Sprintf("bench-cjk-%04d", i),
			Title:          fmt.Sprintf("长笔记 %04d：关于周末散步、阅读和写作的详细记录", i),
			Body:           body,
			CreatedTime:    int64(i),
			UpdatedTime:    int64(1000 + i),
			MarkupLanguage: 1,
		}
		if err := db.UpsertNote(n); err != nil {
			b.Fatalf("UpsertNote: %v", err)
		}
	}
	q := NoteQuery{Query: "长笔记"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(q, 50, "")
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}
