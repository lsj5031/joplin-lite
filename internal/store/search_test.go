package store

import (
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// searchTestNote inserts a note with explicit timestamps so ordering and
// ranking are unambiguous.
func searchTestNote(t *testing.T, db *DB, id, parent, title, body string, updated int64) {
	t.Helper()
	n := &models.Note{ID: id, ParentID: parent, Title: title, Body: body, CreatedTime: updated, UpdatedTime: updated}
	if err := db.UpsertNote(n); err != nil {
		t.Fatalf("UpsertNote %s: %v", id, err)
	}
}

func searchIDs(t *testing.T, db *DB, q NoteQuery, limit int) []string {
	t.Helper()
	notes, _, _, err := db.ListNoteSummaries(q, limit, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries(%q): %v", q.Query, err)
	}
	ids := make([]string, 0, len(notes))
	for _, n := range notes {
		ids = append(ids, n.ID)
	}
	return ids
}

func wantIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("results = %v, want %v", got, want)
	}
}

func TestSearchExprSyntax(t *testing.T) {
	cases := []struct{ query, want string }{
		{"camera", `("camera"*)`},
		{"camera bag", `("camera" AND "bag"*)`},
		{`"red camera" bag`, `("red camera" AND "bag"*)`},
		{"camera -bag", `("camera"*) NOT ("bag")`},
		{"camera -bag -trip", `("camera"*) NOT ("bag") NOT ("trip")`},
		{"title:camera report", `(title : "camera" AND "report"*)`},
		{"-title:bag camera", `("camera"*) NOT (title : "bag")`},
		{"-bag", ""},
		{"   ", ""},
		{`"unbalanced camera`, `("unbalanced camera")`},
	}
	for _, tc := range cases {
		e := parseSearchExpr(tc.query)
		if got := e.fts(false); got != tc.want {
			t.Errorf("fts(%q) = %q, want %q", tc.query, got, tc.want)
		}
	}
}

func TestSearchPrefixMatchesWhileTyping(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n-a", "", "Photos", "The camera settings live here", 100)
	searchTestNote(t, db, "n-b", "", "Other", "nothing to see", 200)

	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "camer"}, 50), "n-a")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "pnot"}, 50))
}

func TestSearchPhraseExclusionAndTitle(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n-a", "", "Packing", "the red camera bag is ready", 100)
	searchTestNote(t, db, "n-b", "", "Packing old", "the red old camera is dusty", 200)
	searchTestNote(t, db, "n-c", "", "needle", "text body", 300)
	searchTestNote(t, db, "n-d", "", "text body", "needle", 400)

	wantIDs(t, searchIDs(t, db, NoteQuery{Query: `"red camera"`}, 50), "n-a")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: `camera -bag`}, 50), "n-b")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: `title:needle`}, 50), "n-c")
	// An exclusion on its own has no positive term to search for.
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: `-bag`}, 50))
}

func TestSearchRanksTitleAboveBody(t *testing.T) {
	db := testDB(t)
	// The body match is newer and repeats the word, so only the title weight
	// can put it second.
	searchTestNote(t, db, "n-title", "", "needle report", "unrelated text", 100)
	searchTestNote(t, db, "n-body", "", "weekly notes", "needle needle needle needle", 900)

	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "needle"}, 50), "n-title", "n-body")
}

func TestSearchCJKTrigramAndShortFallback(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n-a", "", "周末", "今天写了中文笔记的草稿，放在桌上。", 100)
	searchTestNote(t, db, "n-b", "", "Other", "an English camera note", 200)

	// Four and three characters use the trigram index.
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "中文笔记"}, 50), "n-a")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "中文笔"}, 50), "n-a")
	// Two characters are too short for trigrams; the bounded scan answers.
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "笔记"}, 50), "n-a")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "中文"}, 50), "n-a")
	// A CJK query must not fall back to the plain tokenizer's whole-run token.
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "草稿"}, 50), "n-a")
	// Latin queries keep prefix matching.
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "camer"}, 50), "n-b")

	// The trigram index also answers the body passage for the row.
	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "中文笔记", WithMatchSnippet: true}, 10, "")
	if err != nil || len(notes) != 1 {
		t.Fatalf("trigram snippet query: %d notes, %v", len(notes), err)
	}
	if !strings.Contains(notes[0].MatchSnippet, "中文笔记") {
		t.Fatalf("trigram snippet = %q, want the matched passage", notes[0].MatchSnippet)
	}
}

func TestSearchSnippetOnlyForBodyMatches(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n-title", "", "harbour plan", "the body", 100)
	searchTestNote(t, db, "n-body", "", "weekly review", "They chose the harbour site.", 200)

	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "harbour", WithMatchSnippet: true}, 10, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries: %v", err)
	}
	if len(notes) != 2 {
		t.Fatalf("got %d notes, want two", len(notes))
	}
	for _, n := range notes {
		switch n.ID {
		case "n-title":
			if n.MatchSnippet != "" {
				t.Fatalf("title-only match carried a body passage %q", n.MatchSnippet)
			}
		case "n-body":
			if !strings.Contains(n.MatchSnippet, "the harbour site") {
				t.Fatalf("body match snippet = %q", n.MatchSnippet)
			}
		}
	}
}

func TestSearchShortCJKSnippet(t *testing.T) {
	db := testDB(t)
	body := strings.Repeat("会议记录 ", 40) + "他们选择了港口的中文笔记。"
	searchTestNote(t, db, "n-a", "", "周记", body, 100)

	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "笔记", WithMatchSnippet: true}, 10, "")
	if err != nil {
		t.Fatalf("ListNoteSummaries: %v", err)
	}
	if len(notes) != 1 {
		t.Fatalf("got %d notes, want one", len(notes))
	}
	if !strings.Contains(notes[0].MatchSnippet, "中文笔记") {
		t.Fatalf("snippet = %q, want the matched passage", notes[0].MatchSnippet)
	}
}

func TestSearchRespectsScope(t *testing.T) {
	db := testDB(t)
	if err := db.UpsertFolder(&models.Folder{ID: "fold-a", Title: "A"}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertFolder(&models.Folder{ID: "fold-b", Title: "B"}); err != nil {
		t.Fatal(err)
	}
	searchTestNote(t, db, "n-a", "fold-a", "Shared", "camera notes", 100)
	searchTestNote(t, db, "n-b", "fold-b", "Shared", "camera notes", 200)

	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "camera"}, 50), "n-b", "n-a")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "camera", FolderID: "fold-a"}, 50), "n-a")

	// A tag narrows a search the same way.
	tag := &models.Tag{ID: "tag-a", Title: "A"}
	if err := db.UpsertTag(tag); err != nil {
		t.Fatal(err)
	}
	if err := db.AddNoteTag("n-a", tag.ID); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "camera", TagID: tag.ID}, 50), "n-a")
}

func TestSearchPagesByOffsetAndStopsAtCap(t *testing.T) {
	db := testDB(t)
	var want []string
	for i := 0; i < 12; i++ {
		id := "n-" + string(rune('a'+i))
		searchTestNote(t, db, id, "", "note", "common body", int64(1000-i))
		want = append(want, id)
	}

	var got []string
	cursor := ""
	for page := 0; page < 10; page++ {
		notes, hasMore, next, err := db.ListNoteSummaries(NoteQuery{Query: "common"}, 5, cursor)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		for _, n := range notes {
			got = append(got, n.ID)
		}
		if !hasMore {
			break
		}
		if next == "" {
			t.Fatalf("page %d reported more without a cursor", page)
		}
		cursor = next
	}
	wantIDs(t, got, want...)

	// The candidate set is bounded: a cursor past the cap is the end of the
	// list, not a scan of the whole match set.
	notes, hasMore, next, err := db.ListNoteSummaries(NoteQuery{Query: "common"}, 5, searchCursor(searchResultCap))
	if err != nil {
		t.Fatalf("past-cap page: %v", err)
	}
	if len(notes) != 0 || hasMore || next != "" {
		t.Fatalf("past the cap: %d notes, hasMore=%v, next=%q", len(notes), hasMore, next)
	}
}

// An exclusion of a CJK word too short for trigrams is still enforced: the
// whole query falls back to the scan, rather than dropping the NOT.

// A body match inside Markdown renders as its words, not raw syntax, and a
// passage that starts or ends mid-word drops the broken token and says so.
func TestSearchSnippetCleansMarkdownAndCutWords(t *testing.T) {
	db := testDB(t)
	body := strings.Repeat("filler text here ", 40) +
		"![Watercolour study](:/aaa0000bb11cccdddeeeeffff00001111)\n\n" +
		"They walked over the water. We wrote down what we saw."
	searchTestNote(t, db, "rich", "", "Weekly", body, 100)

	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "water", WithMatchSnippet: true}, 10, "")
	if err != nil || len(notes) != 1 {
		t.Fatalf("got %d notes, %v", len(notes), err)
	}
	snippet := notes[0].MatchSnippet
	for _, bad := range []string{"![", "](", ":/", "\n", "  "} {
		if strings.Contains(snippet, bad) {
			t.Errorf("snippet %q leaks %q", snippet, bad)
		}
	}
	if len([]rune(snippet)) > 96 || !strings.Contains(snippet, "water") {
		t.Fatalf("snippet = %q (%d runes)", snippet, len([]rune(snippet)))
	}
	if !strings.HasPrefix(snippet, "…") || !strings.HasSuffix(snippet, "…") {
		t.Errorf("cut passage %q should be elided at both ends", snippet)
	}
	if strings.Contains(snippet, "…ed ") || strings.Contains(snippet, "w…") {
		t.Errorf("passage %q kept a cut word", snippet)
	}
}

func TestSearchShortCJKExclusionIsEnforced(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "keep", "", "周记", "今天写了中文笔记。", 100)
	searchTestNote(t, db, "drop", "", "周记", "今天写了中文笔记和草稿。", 200)

	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "中文笔记 -草稿"}, 50), "keep")
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "中文笔记 -中文"}, 50))
}

// A short CJK match past the 320-byte excerpt still gets its passage, computed
// in SQL over the full body.
func TestSearchShortCJKSnippetPastExcerpt(t *testing.T) {
	db := testDB(t)
	late := strings.Repeat("filler text here ", 40) + "他们选择了港口的笔记本。"
	searchTestNote(t, db, "late", "", "Weekly", late, 100)

	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "笔记", WithMatchSnippet: true}, 10, "")
	if err != nil || len(notes) != 1 {
		t.Fatalf("got %d notes, %v", len(notes), err)
	}
	if !strings.Contains(notes[0].MatchSnippet, "笔记本") {
		t.Fatalf("late match snippet = %q, want the passage", notes[0].MatchSnippet)
	}
}

// Query text is bound, never spliced into SQL: a term carrying SQL syntax is
// searched for literally and the notes table survives.
func TestSearchShortCJKTermIsBound(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "n-a", "", "周记", "中文笔记", 100)

	if _, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "笔记'); DROP TABLE notes; --", WithMatchSnippet: true}, 10, ""); err != nil {
		t.Fatalf("query: %v", err)
	}
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "中文笔记"}, 50), "n-a")
}

// Highlighting uses the search words only, never the operators.
func TestSearchHighlightTermsDropOperators(t *testing.T) {
	cases := map[string]string{
		`"red camera" bag`: "red camera bag",
		"camera -bag":      "camera",
		"title:needle":     "needle",
		"-bag":             "",
	}
	for q, want := range cases {
		if got := SearchHighlightTerms(q); got != want {
			t.Errorf("SearchHighlightTerms(%q) = %q, want %q", q, got, want)
		}
	}
}

func TestMixedScriptSearchKeepsWordBoundaries(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "word", "", "Workshop", "car 中文笔记", 100)
	searchTestNote(t, db, "substring", "", "Workshop", "scar 中文笔记", 200)
	for _, term := range []string{"笔记", "中文笔记"} {
		wantIDs(t, searchIDs(t, db, NoteQuery{Query: "car " + term}, 10), "word")
		wantIDs(t, searchIDs(t, db, NoteQuery{Query: term + " -car"}, 10), "substring")
	}
	wantIDs(t, searchIDs(t, db, NoteQuery{Query: "car　笔记"}, 10), "word")
}

func TestSearchPassageForSplitShortTerms(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "split", "", "周末", strings.Repeat("x", 400)+"笔记", 100)
	searchTestNote(t, db, "title", "", "周末笔记", "周末", 200)
	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "周末 笔记", WithMatchSnippet: true}, 10, "")
	if err != nil || len(notes) != 2 {
		t.Fatalf("rows %d: %v", len(notes), err)
	}
	for _, n := range notes {
		if n.ID == "split" && !strings.Contains(n.MatchSnippet, "笔记") || n.ID == "title" && n.MatchSnippet != "" {
			t.Errorf("%s passage = %q", n.ID, n.MatchSnippet)
		}
	}
}

func TestReopenRebuildsMissingSearchIndex(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "note", "", "周末笔记", "", 100)
	if _, err := db.Exec("DROP TABLE jl_notes_fts_trigram"); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(db.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	wantIDs(t, searchIDs(t, reopened, NoteQuery{Query: "周末笔"}, 10), "note")
}

func TestSearchSnippetHoverContext(t *testing.T) {
	db := testDB(t)
	body := strings.Repeat("Filler note content here. ", 20) +
		"They chose the harbour site for the ferry. " + strings.Repeat("More trailing context here. ", 12)
	searchTestNote(t, db, "long", "", "Weekly", body, 100)
	searchTestNote(t, db, "title", "", "Harbour", "body", 200)
	notes, _, _, err := db.ListNoteSummaries(NoteQuery{Query: "harbour", WithMatchSnippet: true}, 10, "")
	if err != nil || len(notes) != 2 {
		t.Fatalf("rows %d: %v", len(notes), err)
	}
	for _, n := range notes {
		switch n.ID {
		case "title":
			if n.MatchSnippet != "" || n.MatchContext != "" {
				t.Fatalf("title-only match carried passages %q / %q", n.MatchSnippet, n.MatchContext)
			}
		case "long":
			if !strings.Contains(n.MatchSnippet, "the harbour site") || len([]rune(n.MatchSnippet)) > 96 {
				t.Fatalf("snippet = %q", n.MatchSnippet)
			}
			if len([]rune(n.MatchContext)) <= 240 || len([]rune(n.MatchContext)) > 600 ||
				!strings.Contains(n.MatchContext, "the harbour site") || !strings.Contains(n.MatchContext, "ferry") ||
				!strings.Contains(n.MatchContext, "More trailing context") {
				t.Fatalf("hover context = %q (%d runes)", n.MatchContext, len([]rune(n.MatchContext)))
			}
		}
	}
}

func TestUpsertKeepsSearchIndexesInSync(t *testing.T) {
	db := testDB(t)
	searchTestNote(t, db, "note", "", "Old 周末笔记", "", 100)
	searchTestNote(t, db, "note", "", "New 中文笔记", "", 200)
	for _, index := range []string{noteSearchIndex, noteSearchTrigramIndex} {
		if _, err := db.Exec("INSERT INTO " + index + "(" + index + ", rank) VALUES ('integrity-check', 1)"); err != nil {
			t.Errorf("%s after replacement: %v", index, err)
		}
	}
}
