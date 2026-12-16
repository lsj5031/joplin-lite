package store

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// NoteQuery selects a page of note summaries. Query is ANDed with the other
// filters; callers that expose the Data API's "query wins" semantics decide
// that before calling. A query uses the note-list search syntax (see
// searchquery.go), returns at most searchResultCap rows and ignores Sort.
//
// Cursor is the position returned by the previous page: a keyset position for
// Sort while browsing, or an offset within the ranked set while searching.
// Keyset paging is what keeps a deep browse page from scanning every row
// before it — OFFSET pagination degrades linearly on a large library.
type NoteQuery struct {
	FolderID         string
	TagID            string
	Query            string
	WithMatchSnippet bool
	ConflictOnly     bool
	IncludeConflicts bool
	Sort             NoteSort
	Cursor           string
}

// NoteSort is the note-list order. The empty value is the default,
// updated_time descending (Joplin's "last modified" order).
type NoteSort string

const (
	SortUpdatedDesc NoteSort = ""
	SortUpdatedAsc  NoteSort = "updated-asc"
	SortCreatedDesc NoteSort = "created-desc"
	SortCreatedAsc  NoteSort = "created-asc"
	SortTitleAsc    NoteSort = "title-asc"
	SortTitleDesc   NoteSort = "title-desc"
)

// ParseNoteSort accepts the public spellings and falls back to the default for
// anything else, so a stored or API-supplied value can never reach the SQL.
func ParseNoteSort(s string) NoteSort {
	switch NoteSort(s) {
	case SortUpdatedAsc, SortCreatedDesc, SortCreatedAsc, SortTitleAsc, SortTitleDesc:
		return NoteSort(s)
	}
	return SortUpdatedDesc
}

// noteSortSpec names the column, direction and type of one order. Keyset
// comparison and ORDER BY are derived from it, so they can never disagree.
type noteSortSpec struct {
	sort   NoteSort
	column string
	desc   bool
	text   bool
}

func noteSortSpecFor(s NoteSort) noteSortSpec {
	switch s {
	case SortUpdatedAsc:
		return noteSortSpec{s, "n.updated_time", false, false}
	case SortCreatedDesc:
		return noteSortSpec{s, "n.created_time", true, false}
	case SortCreatedAsc:
		return noteSortSpec{s, "n.created_time", false, false}
	case SortTitleAsc:
		return noteSortSpec{s, "n.title", false, true}
	case SortTitleDesc:
		return noteSortSpec{s, "n.title", true, true}
	}
	return noteSortSpec{SortUpdatedDesc, "n.updated_time", true, false}
}

// NoteCursor serializes a keyset position for the default order. IDs are
// 32-hex, so ":" is safe as the separator.
func NoteCursor(updatedTime int64, id string) string {
	return noteCursor(SortUpdatedDesc, strconv.FormatInt(updatedTime, 10), id)
}

// noteCursor serializes a position for any order. The sort is part of the key
// so a cursor is only reused with the query that produced it; text values are
// base64 (URL-safe) because a title may contain ":".
func noteCursor(sort NoteSort, value, id string) string {
	key := sortKey(sort)
	return "s1:" + key + ":" + base64.RawURLEncoding.EncodeToString([]byte(value)) + ":" + id
}

func sortKey(s NoteSort) string {
	if s == SortUpdatedDesc {
		return "updated-desc"
	}
	return string(s)
}

type noteCursorPos struct {
	sort  NoteSort
	value string
	id    string
}

func parseNoteCursor(c string) (noteCursorPos, bool) {
	rest, ok := strings.CutPrefix(c, "s1:")
	if !ok {
		// Legacy "<updated_time>:<id>" cursors (one running app across the
		// upgrade) still page the default order.
		ts, id, ok := strings.Cut(c, ":")
		if !ok || id == "" {
			return noteCursorPos{}, false
		}
		if _, err := strconv.ParseInt(ts, 10, 64); err != nil {
			return noteCursorPos{}, false
		}
		return noteCursorPos{SortUpdatedDesc, ts, id}, true
	}
	parts := strings.SplitN(rest, ":", 3)
	if len(parts) != 3 || parts[2] == "" {
		return noteCursorPos{}, false
	}
	value, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return noteCursorPos{}, false
	}
	return noteCursorPos{ParseNoteSort(parts[0]), string(value), parts[2]}, true
}

const matchingNoteRowids = `n.rowid IN (SELECT rowid FROM jl_notes_fts WHERE jl_notes_fts MATCH ?)`

// searchNotesTable selects a query plan. For up to 200 matches, NOT INDEXED
// makes SQLite look up matching notes by rowid. A broad search can walk the
// sort index in order and stop after one page. Both plans evaluate the FTS
// predicate in the same statement that reads the note contents, so concurrent
// edits can only affect the plan choice.
func (db *DB) searchNotesTable(fts string) (string, error) {
	stmt, err := db.prepared(`SELECT EXISTS(SELECT 1 FROM jl_notes_fts WHERE jl_notes_fts MATCH ? LIMIT 1 OFFSET 200)`)
	if err != nil {
		return "", err
	}
	var broad bool
	if err := stmt.QueryRow(fts).Scan(&broad); err != nil {
		return "", err
	}
	if broad {
		return "notes n", nil
	}
	return "notes n NOT INDEXED", nil
}

// searchBroadThreshold is the match count above which a ranked search stops
// scoring every match with BM25 and instead walks the updated_time index
// (the same trade searchNotesTable makes with its 200-match probe). A broad
// page then costs one index walk to the first pageful instead of ranking
// the whole match set; selective queries keep BM25 order.
const searchBroadThreshold = 200

// ftsHasOver reports whether an FTS match expression matches more than
// threshold rows, stopping at threshold+1 postings.
func (db *DB) ftsHasOver(index, expr string, threshold int) (bool, error) {
	stmt, err := db.prepared(fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE %s MATCH ? LIMIT 1 OFFSET %d)", index, index, threshold))
	if err != nil {
		return false, err
	}
	var over bool
	if err := stmt.QueryRow(expr).Scan(&over); err != nil {
		return false, err
	}
	return over, nil
}

// ListNoteSummaries returns one page of list rows. Browsing keeps q.Sort
// order (newest first by default) and pages by keyset. A query switches the
// list to offset paging over the top searchResultCap matches. Indexed terms
// use BM25 with a higher title weight. Only a 320-character prefix and the
// optional 96-character passage and its wider hover context reach Go.
func (db *DB) ListNoteSummaries(q NoteQuery, limit int, cursor string) ([]*models.NoteSummary, bool, string, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	table := "notes n"
	matchSnippet := `''`
	matchContext := `''`
	where := make([]string, 0, 6)
	selectArgs := make([]any, 0, 2)
	whereArgs := make([]any, 0, 8)

	search := q.Query != ""
	offset := 0
	var rank string
	var plan searchPlan
	if search {
		expr := parseSearchExpr(q.Query)
		if len(expr.positive) == 0 {
			return []*models.NoteSummary{}, false, "", nil
		}
		offset, _ = parseSearchCursor(cursor)
		if hasShortCJKTerm(expr) {
			if err := db.refreshCharIndex(); err != nil {
				return nil, false, "", err
			}
		}
		probeBroad := func(index, expr string) bool {
			over, err := db.ftsHasOver(index, expr, searchBroadThreshold)
			return err == nil && over
		}
		plan = expr.plan(q.WithMatchSnippet, probeBroad)
		table += plan.joins
		where, whereArgs = plan.where, plan.args
		rank = strings.Join(plan.ranks, " + ")
		if len(plan.passages) > 0 {
			matchSnippet = "CASE " + strings.Join(plan.passages, " ") + " ELSE '' END"
			matchContext = "CASE " + strings.Join(plan.passageContexts, " ") + " ELSE '' END"
			selectArgs = append(selectArgs, plan.passageArgs...)
			selectArgs = append(selectArgs, plan.passageContextArgs...)
		}
	}
	if q.ConflictOnly {
		where = append(where, "n.is_conflict = 1")
	} else if !q.IncludeConflicts {
		where = append(where, "n.is_conflict = 0")
	}
	if q.FolderID != "" {
		where = append(where, "n.parent_id = ?")
		whereArgs = append(whereArgs, q.FolderID)
	}
	if q.TagID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM note_tags nt WHERE nt.note_id = n.id AND nt.tag_id = ?)")
		whereArgs = append(whereArgs, q.TagID)
	}

	fetch := limit + 1
	broadSearch := false
	if search && plan.positiveGroups == 1 && plan.matchExpr != "" {
		broad, err := db.ftsHasOver(plan.matchIndex, plan.matchExpr, searchBroadThreshold)
		if err != nil {
			return nil, false, "", err
		}
		broadSearch = broad
		if broad {
			// Force the walk: notes drives in idx_notes_updated_id order
			// and the FTS table is probed by rowid per row, stopping at
			// LIMIT. Without CROSS JOIN the planner drives from the FTS
			// match set and sorts it - the full cost this path exists to
			// avoid (measured: no gain at 1k notes).
			table = "notes n INDEXED BY idx_notes_updated_id CROSS JOIN " + plan.matchIndex
			where = append(where, "n.rowid = "+plan.matchIndex+".rowid")
		}
	}
	order := ""
	if search {
		remaining := searchResultCap - offset
		if remaining <= 0 {
			return []*models.NoteSummary{}, false, "", nil
		}
		fetch = min(fetch, remaining)
		order = " ORDER BY "
		idDir := " ASC"
		if broadSearch {
			// No BM25 over the whole match set: walk idx_notes_updated_id
			// in order and stop after one page (id DESC matches that
			// index, so the walk needs no sorter).
			rank = ""
			idDir = " DESC"
		}
		if rank != "" {
			order += rank + " ASC, "
		}
		order += "n.updated_time DESC, n.id" + idDir
	} else {
		spec := noteSortSpecFor(q.Sort)
		if q.FolderID == "" {
			// Force the sort's index. Without this the planner (no
			// ANALYZE stats) picks idx_notes_conflict_updated + sorter
			// for created/title orders - a full scan evaluating substr
			// and the tag subquery for every row (44ms at 2k notes,
			// measured) instead of an index walk that stops at LIMIT.
			// Folder-scoped browses keep the planner free to seek via
			// idx_notes_parent_conflict_updated.
			browseIndex := "idx_notes_updated_id"
			switch spec.sort {
			case SortCreatedDesc, SortCreatedAsc:
				browseIndex = "idx_notes_created_id"
			case SortTitleAsc, SortTitleDesc:
				browseIndex = "idx_notes_title_nocase_id"
			}
			table += " INDEXED BY " + browseIndex
		}
		// A cursor made for a different order cannot describe a position in
		// this one; ignore it and start from the first page instead of
		// returning a confusing slice.
		if cursor != "" {
			if pos, ok := parseNoteCursor(cursor); ok && pos.sort == spec.sort {
				op := "<"
				if !spec.desc {
					op = ">"
				}
				column := spec.column
				if spec.text {
					column += " COLLATE NOCASE"
				}
				if spec.text {
					where = append(where, fmt.Sprintf("(%s %s ? OR (%s = ? AND n.id %s ?))", column, op, column, op))
					whereArgs = append(whereArgs, pos.value, pos.value, pos.id)
				} else if ts, err := strconv.ParseInt(pos.value, 10, 64); err == nil {
					where = append(where, fmt.Sprintf("(%s %s ? OR (%s = ? AND n.id %s ?))", column, op, column, op))
					whereArgs = append(whereArgs, ts, ts, pos.id)
				}
			}
		}
		dir := "DESC"
		if !spec.desc {
			dir = "ASC"
		}
		orderCol := spec.column
		if spec.text {
			orderCol += " COLLATE NOCASE"
		}
		order = fmt.Sprintf(" ORDER BY %s %s, n.id %s", orderCol, dir, dir)
	}

	sql := `SELECT n.id, n.parent_id, n.title, substr(n.body, 1, 320), ` + matchSnippet + `, ` + matchContext + `, n.created_time, n.updated_time,
		n.is_conflict, n.is_todo, n.todo_due, n.todo_completed, n.conflict_original_id,
		COALESCE((SELECT group_concat(nt.tag_id, ',') FROM note_tags nt WHERE nt.note_id = n.id), '')
		FROM ` + table
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += order
	args := make([]any, 0, len(selectArgs)+len(whereArgs)+2)
	args = append(args, selectArgs...)
	args = append(args, whereArgs...)
	if search {
		sql += " LIMIT ? OFFSET ?"
		args = append(args, fetch, offset)
	} else {
		sql += " LIMIT ?"
		args = append(args, fetch)
	}

	query := db.queryStmt
	if search {
		// The number and placement of substring predicates depend on user input.
		// Keep these variable SQL shapes out of the lifetime statement cache.
		query = db.Query
	}
	rows, err := query(sql, args...)
	if err != nil {
		return nil, false, "", err
	}
	defer rows.Close()

	out := make([]*models.NoteSummary, 0, limit)
	for rows.Next() {
		s := &models.NoteSummary{}
		var tagIDs string
		if err := rows.Scan(
			&s.ID, &s.ParentID, &s.Title, &s.Excerpt, &s.MatchSnippet, &s.MatchContext, &s.CreatedTime, &s.UpdatedTime,
			&s.IsConflict, &s.IsTodo, &s.TodoDue, &s.TodoCompleted, &s.ConflictOriginalID,
			&tagIDs,
		); err != nil {
			return nil, false, "", err
		}
		rawExcerpt := s.Excerpt
		s.Excerpt = noteExcerpt(s.Excerpt)
		if s.MatchSnippet != "" {
			s.MatchSnippet = noteSnippet(s.MatchSnippet, rawExcerpt)
		}
		if s.MatchContext != "" {
			s.MatchContext = notePassage(s.MatchContext, rawExcerpt, 240)
		}
		if tagIDs != "" {
			s.TagIDs = strings.Split(tagIDs, ",")
		}
		s.Type_ = models.TypeNote
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, false, "", err
	}

	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	next := ""
	if search {
		hasMore = hasMore && offset+limit < searchResultCap
		if hasMore {
			next = searchCursor(offset + limit)
		}
		return out, hasMore, next, nil
	}
	if n := len(out); n > 0 {
		last := out[n-1]
		value := strconv.FormatInt(last.UpdatedTime, 10)
		spec := noteSortSpecFor(q.Sort)
		switch spec.sort {
		case SortCreatedDesc, SortCreatedAsc:
			value = strconv.FormatInt(last.CreatedTime, 10)
		case SortTitleAsc, SortTitleDesc:
			value = last.Title
		}
		next = noteCursor(spec.sort, value, last.ID)
	}
	return out, hasMore, next, nil
}

// noteExcerpt reduces a body prefix to the single readable line a list row
// shows: first line, markdown heading markers stripped, whitespace collapsed,
// and hard-truncated by runes so a long CJK title cannot overflow the row.
//
// The fast path does not allocate: most bodies are already one short line,
// and this runs once per list row on every page (the benchmark in
// summaries_bench_test.go tracks it).

var (
	snippetImage  = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)?`)
	snippetLink   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)?`)
	snippetTag    = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	snippetBold   = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__|~~([^~]+)~~`)
	snippetItalic = regexp.MustCompile(`\*([^*\s][^*]*?)\*`)
	snippetHead   = regexp.MustCompile(`(^| )#{1,6} +`)
	snippetQuote  = regexp.MustCompile(`(^| )>+ +`)
	snippetTask   = regexp.MustCompile(`\[[ xX]\] `)
	snippetBullet = regexp.MustCompile(`^([-*+]|\d+\.) +`)
)

// noteSnippet turns the raw 96-character window SQL returns around a search
// match into a clean one-line passage: Markdown syntax is rendered down to
// its text, a word cut at either edge is dropped, and an ellipsis marks a
// passage that continues outside the window.
func noteSnippet(raw, bodyPrefix string) string {
	return notePassage(raw, bodyPrefix, 96)
}

// notePassage cleans a raw SQL passage and elides a window that ran off the
// body. detail is the longer hover context; snippetWidth keeps the row text
// short while the tooltip can show the wider surrounding text.
func notePassage(raw, bodyPrefix string, maxRunes int) string {
	raw = strings.TrimRight(raw, "\r\n")
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	startsAtStart := strings.HasPrefix(bodyPrefix, raw)
	truncatedEnd := len([]rune(bodyPrefix)) > len([]rune(raw))
	truncatedStart := !startsAtStart
	s := raw
	if truncatedStart {
		s = trimPartialEdgeToken(s, true)
	}
	if truncatedEnd {
		s = trimPartialEdgeToken(s, false)
	}
	s = snippetImage.ReplaceAllString(s, "$1")
	s = snippetLink.ReplaceAllString(s, "$1")
	s = snippetTag.ReplaceAllString(s, "")
	s = snippetBold.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Trim(m, "*_~")
	})
	s = snippetItalic.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Trim(m, "*")
	})
	s = strings.ReplaceAll(s, "`", "")
	s = snippetHead.ReplaceAllString(s, "$1")
	s = snippetQuote.ReplaceAllString(s, "$1")
	s = snippetTask.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = snippetBullet.ReplaceAllString(s, "")
	if truncatedStart {
		s = "…" + s
	}
	if truncatedEnd && !strings.HasSuffix(s, "…") {
		s += "…"
	}
	return truncateRunes(s, maxRunes)
}

// trimPartialEdgeToken removes the first token when a snippet starts inside a
// word, or the last token when it ends inside one. Only short tokens with a
// space beside them are touched, so CJK passages without spaces stay whole.
func trimPartialEdgeToken(s string, start bool) string {
	if start {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if s == "" || !unicode.IsLetter(rune(s[0])) && !unicode.IsDigit(rune(s[0])) {
			return s
		}
		i := strings.IndexFunc(s, unicode.IsSpace)
		if i <= 0 || i > 16 {
			return s
		}
		if !unicode.IsLetter(rune(s[i-1])) && !unicode.IsDigit(rune(s[i-1])) {
			return s
		}
		return s[i:]
	}
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	if s == "" {
		return s
	}
	last := s[len(s)-1]
	if !unicode.IsLetter(rune(last)) && !unicode.IsDigit(rune(last)) {
		return s
	}
	i := strings.LastIndexFunc(s, unicode.IsSpace)
	if i < 0 || len([]rune(s[i+1:])) > 16 {
		return s
	}
	return s[:i]
}

func truncateRunes(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	r := []rune(s)
	if max < 2 {
		return string(r[:max])
	}
	if r[max-1] == '…' {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func noteExcerpt(body string) string {
	body = strings.TrimSpace(body)
	if i := strings.IndexAny(body, "\r\n"); i >= 0 {
		body = body[:i]
	}
	body = strings.TrimLeft(body, "#> \t")

	if needsSpaceCollapse(body) {
		body = strings.Join(strings.Fields(body), " ")
	}

	const maxRunes = 140
	if len(body) <= maxRunes { // ASCII and short: bytes == runes, nothing to cut
		return body
	}
	// Walk only to the cut instead of materializing []rune for the whole
	// prefix. A 320-character CJK prefix is almost a kilobyte of UTF-8, and
	// this runs once per row on every page (the benchmark tracks it).
	count, cut := 0, 0
	for i := range body {
		if count == maxRunes {
			// Keep 139 runes plus the ellipsis, matching the old slice path.
			return body[:cut] + "…"
		}
		if count == maxRunes-1 {
			cut = i
		}
		count++
	}
	return body
}

// needsSpaceCollapse reports whether the excerpt has a tab or a run of
// spaces that the one-line display would render literally.
func needsSpaceCollapse(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '\t' || s[i] == '\r' || s[i] == '\n' {
			return true
		}
		if s[i] == ' ' && i+1 < len(s) && s[i+1] == ' ' {
			return true
		}
	}
	return false
}

// ftsQuery turns free text into a safe FTS5 expression: every whitespace
// token is quoted and joined with AND. Raw user input is not valid FTS5
// syntax (a stray "-", ":" or unbalanced quote makes MATCH fail), and phrase
// semantics on the whole string would require words to be adjacent.
func ftsQuery(s string) string {
	return strings.Join(quotedFTSTerms(s), " AND ")
}

func quotedFTSTerms(s string) []string {
	terms := strings.Fields(s)
	for i, term := range terms {
		terms[i] = `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
	}
	return terms
}

// String makes NoteQuery easy to log without dumping every field by hand.
func (q NoteQuery) String() string {
	return fmt.Sprintf("folder=%q tag=%q query=%q conflict=%v include=%v cursor=%q",
		q.FolderID, q.TagID, q.Query, q.ConflictOnly, q.IncludeConflicts, q.Cursor)
}
