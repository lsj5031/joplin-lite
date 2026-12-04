package store

import (
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func seedSummaryNotes(t *testing.T, db *DB) (folder *models.Folder, tag *models.Tag, ids []string) {
	t.Helper()

	folder = &models.Folder{ID: "fold-1", Title: "Projects", CreatedTime: 1, UpdatedTime: 1}
	if err := db.UpsertFolder(folder); err != nil {
		t.Fatalf("UpsertFolder: %v", err)
	}
	tag = &models.Tag{ID: "tag-1", Title: "sync", CreatedTime: 1, UpdatedTime: 1}
	if err := db.UpsertTag(tag); err != nil {
		t.Fatalf("UpsertTag: %v", err)
	}

	bodies := []string{
		"# First line heading\nsecond line that must not be in the excerpt",
		"plain body mentioning seiippai once",
		"",
		"fourth",
		"fifth",
	}
	for i, body := range bodies {
		n := &models.Note{
			ID:          "note-" + string(rune('a'+i)),
			ParentID:    folder.ID,
			Title:       "note",
			Body:        body,
			CreatedTime: 100,
			UpdatedTime: int64(1000 - i*10), // newest first is note-a, note-b, ...
		}
		if err := db.UpsertNote(n); err != nil {
			t.Fatalf("UpsertNote: %v", err)
		}
		ids = append(ids, n.ID)
	}
	if err := db.AddNoteTag(ids[1], tag.ID); err != nil {
		t.Fatalf("AddNoteTag: %v", err)
	}
	return folder, tag, ids
}

func TestListNoteSummariesKeyset(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	_, tag, ids := seedSummaryNotes(t, db)

	// Page 1: no cursor. Page 2: cursor from page 1. Never overlap, and the
	// body is never shipped — only the excerpt.
	var got []string
	cursor := ""
	for page := 0; page < 3; page++ {
		notes, hasMore, next, err := db.ListNoteSummaries(NoteQuery{}, 2, cursor)
		if err != nil {
			t.Fatalf("ListNoteSummaries page %d: %v", page, err)
		}
		if page < 2 && !hasMore {
			t.Fatalf("page %d: has_more = false before the last page", page)
		}
		if page == 2 && hasMore {
			t.Fatalf("last page: has_more = true")
		}
		for _, n := range notes {
			got = append(got, n.ID)
			if n.Excerpt == "" && n.ID != ids[2] {
				t.Fatalf("%s: empty excerpt", n.ID)
			}
			if len(n.Excerpt) > 141 {
				t.Fatalf("%s: excerpt too long: %q", n.ID, n.Excerpt)
			}
		}
		if !hasMore {
			break
		}
		cursor = next
	}

	if len(got) != len(ids) {
		t.Fatalf("paged %d notes, want %d (%v)", len(got), len(ids), got)
	}
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("note %s appeared on two pages", id)
		}
		seen[id] = true
	}
	// Order is updated_time DESC: note-a first.
	if got[0] != ids[0] {
		t.Fatalf("first row = %s, want %s", got[0], ids[0])
	}

	// The first line is the excerpt, without the markdown heading marker.
	first, _, _, err := db.ListNoteSummaries(NoteQuery{}, 1, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries: %v", err)
	}
	if first[0].Excerpt != "First line heading" {
		t.Fatalf("excerpt = %q, want %q", first[0].Excerpt, "First line heading")
	}

	// Tag filter.
	byTag, _, _, err := db.ListNoteSummaries(NoteQuery{TagID: tag.ID}, 10, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries by tag: %v", err)
	}
	if len(byTag) != 1 || byTag[0].ID != ids[1] {
		t.Fatalf("by tag = %+v, want only %s", byTag, ids[1])
	}
	if len(byTag[0].TagIDs) != 1 || byTag[0].TagIDs[0] != tag.ID {
		t.Fatalf("tag IDs = %v, want [%s]", byTag[0].TagIDs, tag.ID)
	}

	// Search runs on FTS5 and respects the same summary projection.
	found, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "seiippai"}, 10, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries search: %v", err)
	}
	if len(found) != 1 || found[0].ID != ids[1] {
		t.Fatalf("search = %+v, want only %s", found, ids[1])
	}

	// A query with FTS syntax characters must not error.
	if _, _, _, err := db.ListNoteSummaries(NoteQuery{Query: `-bad "quote`}, 10, ""); err != nil {
		t.Fatalf("search with punctuation errored: %v", err)
	}
}

func TestNoteExcerptLongCJK(t *testing.T) {
	exact := strings.Repeat("中", 140)
	if got := noteExcerpt(exact); got != exact {
		t.Fatalf("exactly %d CJK runes should not be truncated", len([]rune(exact)))
	}

	long := strings.Repeat("中", 150)
	want := strings.Repeat("中", 139) + "…"
	if got := noteExcerpt(long); got != want {
		t.Fatalf("noteExcerpt(150 CJK runes) = %q, want 139 runes plus ellipsis", got)
	}

	mixed := strings.Repeat("中文🙂", 50)
	got := noteExcerpt(mixed)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != 140 {
		t.Fatalf("mixed CJK excerpt = %q (%d runes), want 139 plus ellipsis", got, len([]rune(got)))
	}
}

func TestNoteExcerptStripsFirstLine(t *testing.T) {
	cases := map[string]string{
		"# Title\n\nbody":          "Title",
		"  > quoted  line  \nrest": "quoted line",
		"single line":              "single line",
		"":                         "",
	}
	for in, want := range cases {
		if got := noteExcerpt(in); got != want {
			t.Errorf("noteExcerpt(%q) = %q, want %q", in, got, want)
		}
	}
}

// seedSortedNotes gives each note a distinct title, created_time and
// updated_time so every order is unambiguous.
func seedSortedNotes(t *testing.T, db *DB) {
	t.Helper()
	notes := []*models.Note{
		{ID: "n-delta", Title: "Delta", CreatedTime: 100, UpdatedTime: 1200},
		{ID: "n-alpha", Title: "alpha", CreatedTime: 300, UpdatedTime: 1000},
		{ID: "n-charlie", Title: "Charlie", CreatedTime: 200, UpdatedTime: 1400},
		{ID: "n-bravo", Title: "bravo", CreatedTime: 500, UpdatedTime: 1100},
		{ID: "n-echo", Title: "Echo", CreatedTime: 400, UpdatedTime: 1300},
	}
	for _, n := range notes {
		if err := db.UpsertNote(n); err != nil {
			t.Fatalf("UpsertNote %s: %v", n.ID, err)
		}
	}
}

// pageIDs walks every page of one order with a small limit, returning the IDs
// in the order the caller would render them.
func pageIDs(t *testing.T, db *DB, q NoteQuery, limit int) []string {
	t.Helper()
	var ids []string
	cursor := ""
	for page := 0; page < 10; page++ {
		notes, hasMore, next, err := db.ListNoteSummaries(q, limit, cursor)
		if err != nil {
			t.Fatalf("ListNoteSummaries(%v) page %d: %v", q.Sort, page, err)
		}
		for _, n := range notes {
			ids = append(ids, n.ID)
		}
		if !hasMore {
			return ids
		}
		cursor = next
	}
	t.Fatalf("ListNoteSummaries(%v) did not terminate", q.Sort)
	return nil
}

func TestListNoteSummariesSorts(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	seedSortedNotes(t, db)

	cases := []struct {
		sort NoteSort
		want []string
	}{
		{SortUpdatedDesc, []string{"n-charlie", "n-echo", "n-delta", "n-bravo", "n-alpha"}},
		{SortUpdatedAsc, []string{"n-alpha", "n-bravo", "n-delta", "n-echo", "n-charlie"}},
		{SortCreatedDesc, []string{"n-bravo", "n-echo", "n-alpha", "n-charlie", "n-delta"}},
		{SortCreatedAsc, []string{"n-delta", "n-charlie", "n-alpha", "n-echo", "n-bravo"}},
		// Titles sort case-insensitively: alpha, bravo, Charlie, Delta, Echo.
		{SortTitleAsc, []string{"n-alpha", "n-bravo", "n-charlie", "n-delta", "n-echo"}},
		{SortTitleDesc, []string{"n-echo", "n-delta", "n-charlie", "n-bravo", "n-alpha"}},
	}
	for _, tc := range cases {
		t.Run(string(tc.sort), func(t *testing.T) {
			got := pageIDs(t, db, NoteQuery{Sort: tc.sort}, 2)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("order = %v, want %v", got, tc.want)
			}
		})
	}

	// A cursor from another order must not slice this one.
	first, _, next, err := db.ListNoteSummaries(NoteQuery{Sort: SortTitleAsc}, 2, "")
	if err != nil {
		t.Fatalf("title page 1: %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("title page 1 = %d rows", len(first))
	}
	mismatched, _, _, err := db.ListNoteSummaries(NoteQuery{Sort: SortUpdatedDesc}, 2, next)
	if err != nil {
		t.Fatalf("mismatched cursor: %v", err)
	}
	if len(mismatched) == 0 || mismatched[0].ID != "n-charlie" {
		t.Fatalf("mismatched cursor did not restart at the first row: %+v", mismatched)
	}

	// Legacy "<updated_time>:<id>" cursors still page the default order.
	legacy, _, _, err := db.ListNoteSummaries(NoteQuery{}, 2, "1200:n-delta")
	if err != nil {
		t.Fatalf("legacy cursor: %v", err)
	}
	if len(legacy) != 2 || legacy[0].ID != "n-bravo" || legacy[1].ID != "n-alpha" {
		t.Fatalf("legacy cursor page = %+v, want bravo, alpha", legacy)
	}

	// A malformed cursor is ignored rather than erroring.
	if _, _, _, err := db.ListNoteSummaries(NoteQuery{}, 2, "s1:title-asc:%%%:nope"); err != nil {
		t.Fatalf("malformed cursor errored: %v", err)
	}
}

// TestListNoteSummariesTitleCursorColon keeps titles containing ":" pageable:
// the cursor base64s the value instead of splitting on it.
func TestListNoteSummariesTitleCursorColon(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	for _, n := range []*models.Note{
		{ID: "n-one", Title: "a: first", CreatedTime: 1, UpdatedTime: 1},
		{ID: "n-two", Title: "a: second", CreatedTime: 2, UpdatedTime: 2},
	} {
		if err := db.UpsertNote(n); err != nil {
			t.Fatalf("UpsertNote: %v", err)
		}
	}
	got := pageIDs(t, db, NoteQuery{Sort: SortTitleAsc}, 1)
	if strings.Join(got, ",") != "n-one,n-two" {
		t.Fatalf("paged title order = %v", got)
	}
}

// TestListNoteSummariesSearchPages pins the search path's ordering and its
// keyset paging. Search used to be written as a join to jl_notes_fts, which
// made SQLite look up every matching note and sort the whole match set; the
// rowid-membership rewrite must return exactly the same rows in the same order
// while being able to stop at the page boundary.
func TestListNoteSummariesSearchPages(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	folder := &models.Folder{ID: "fold-search", Title: "Search", CreatedTime: 1, UpdatedTime: 1}
	if err := db.UpsertFolder(folder); err != nil {
		t.Fatalf("UpsertFolder: %v", err)
	}
	other := &models.Folder{ID: "fold-other", Title: "Other", CreatedTime: 1, UpdatedTime: 1}
	if err := db.UpsertFolder(other); err != nil {
		t.Fatalf("UpsertFolder: %v", err)
	}
	// Updated times descend with i, so the expected order is i = 0, 1, 2, ...
	var want []string
	for i := 0; i < 25; i++ {
		parent := folder.ID
		title := "common title"
		body := "common body"
		switch {
		case i == 23:
			parent, title, body = other.ID, "common title", "common body" // another folder
		case i == 24:
			title, body = "unrelated", "nothing here" // no match at all
		}
		n := &models.Note{
			ID:          "search-" + string(rune('a'+i)),
			ParentID:    parent,
			Title:       title,
			Body:        body,
			CreatedTime: int64(i),
			UpdatedTime: int64(100000 - i),
		}
		if err := db.UpsertNote(n); err != nil {
			t.Fatalf("UpsertNote: %v", err)
		}
		want = append(want, n.ID)
	}
	// The unrelated note never matches; the other-folder note matches but is
	// filtered out below.
	want = want[:24]

	got := pageIDs(t, db, NoteQuery{Query: "common"}, 4)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("search pages = %v, want %v", got, want)
	}

	// The folder filter is ANDed with the search, and paging still holds.
	wantFolder := want[:23]
	gotFolder := pageIDs(t, db, NoteQuery{Query: "common", FolderID: folder.ID}, 4)
	if strings.Join(gotFolder, ",") != strings.Join(wantFolder, ",") {
		t.Fatalf("search in folder = %v, want %v", gotFolder, wantFolder)
	}

	// has_more and the cursor stay consistent with the row count.
	_, hasMore, next, err := db.ListNoteSummaries(NoteQuery{Query: "common"}, 4, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries: %v", err)
	}
	if !hasMore || next == "" {
		t.Fatalf("first search page hasMore=%v next=%q, want a next page", hasMore, next)
	}
}

func TestSearchNegativeRowid(t *testing.T) {
	db := testDB(t)
	if _, err := db.Exec(`INSERT INTO notes(rowid, id, title) VALUES (-1, 'a', 'haystack'), (1, 'b', 'needle')`); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"haystack", "needle"} {
		notes, _, err := db.SearchNotes(term, 10, 0)
		if err != nil || len(notes) != 1 || notes[0].Title != term {
			t.Errorf("SearchNotes(%q) = %v, %v", term, notes, err)
		}
		sums, _, _, err := db.ListNoteSummaries(NoteQuery{Query: term}, 10, "")
		if err != nil || len(sums) != 1 || sums[0].Title != term {
			t.Errorf("ListNoteSummaries(%q) = %v, %v", term, sums, err)
		}
	}
}

func TestSearchDuringEdit(t *testing.T) {
	db := testDB(t)
	if _, err := db.Exec(`INSERT INTO notes(id, body) VALUES ('a', 'needle'), ('b', 'straw')`); err != nil {
		t.Fatal(err)
	}
	// Every committed snapshot contains exactly one matching note. Swap the
	// bodies atomically while both search entry points read from the WAL.
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		for {
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			if _, err := db.Exec(`UPDATE notes SET body = CASE body WHEN 'needle' THEN 'straw' ELSE 'needle' END`); err != nil {
				done <- err
				return
			}
		}
	}()
	defer func() {
		close(stop)
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for range 100 {
		notes, _, err := db.SearchNotes("needle", 10, 0)
		if err != nil || len(notes) != 1 {
			t.Fatalf("SearchNotes returned %d notes, err=%v", len(notes), err)
		}
		if notes[0].Body != "needle" {
			t.Fatalf("search returned body %q", notes[0].Body)
		}
		sums, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "needle"}, 10, "")
		if err != nil || len(sums) != 1 {
			t.Fatalf("ListNoteSummaries returned %d summaries, err=%v", len(sums), err)
		}
		if sums[0].Excerpt != "needle" {
			t.Fatalf("search returned excerpt %q", sums[0].Excerpt)
		}
	}
}
