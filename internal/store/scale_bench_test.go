package store

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func benchDB10k(b *testing.B, cjk bool) *DB {
	b.Helper()
	db, err := Open(b.TempDir())
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { db.Close() })
	var body, titleFmt string
	if cjk {
		body = strings.Repeat("这是一段很长的中文笔记，包含标点和链接。", 160) + "\n\n第二段。"
		titleFmt = "长笔记 %04d：关于周末散步、阅读和写作的详细记录"
	} else {
		body = strings.Repeat("lorem ipsum dolor sit amet ", 80)
		titleFmt = "note %d"
	}
	for i := 0; i < 10000; i++ {
		n := &models.Note{
			ID: fmt.Sprintf("bench-%04d", i), Title: fmt.Sprintf(titleFmt, i),
			Body:        body + fmt.Sprintf("\n%d", i),
			CreatedTime: int64(i), UpdatedTime: int64(1000 + i), MarkupLanguage: 1,
		}
		if err := db.UpsertNote(n); err != nil {
			b.Fatalf("UpsertNote: %v", err)
		}
	}
	return db
}

func BenchmarkScale10kSearchLongCJK(b *testing.B) {
	db := benchDB10k(b, true)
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

func BenchmarkScale10kSearchPrefix(b *testing.B) {
	db := benchDB10k(b, false)
	q := NoteQuery{Query: "lore"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(q, 50, "")
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}

func BenchmarkScale10kSearchShortCJKHit(b *testing.B) {
	db := benchDB10k(b, true)
	q := NoteQuery{Query: "笔记"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(q, 50, "")
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}

func BenchmarkScale10kSearchShortCJKMiss(b *testing.B) {
	db := benchDB10k(b, true)
	q := NoteQuery{Query: "无关"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(q, 50, "")
		if err != nil || len(notes) != 0 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}

func BenchmarkScale10kListCreatedDesc(b *testing.B) {
	db := benchDB10k(b, false)
	q := NoteQuery{Sort: SortCreatedDesc}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		notes, _, _, err := db.ListNoteSummaries(q, 50, "")
		if err != nil || len(notes) != 50 {
			b.Fatalf("ListNoteSummaries: %d notes, %v", len(notes), err)
		}
	}
}
