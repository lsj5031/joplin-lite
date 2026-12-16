package store

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Note search syntax. Bare words are ANDed, "quoted text" is an exact phrase,
// a leading - excludes a term, title: restricts a term to note titles, and the
// last word is treated as a prefix so results keep narrowing while the user is
// still typing. Every term is quoted before it reaches FTS5, so punctuation
// can never become syntax by accident: the operators above are the grammar.
type searchExpr struct {
	positive []searchTerm
	negative []searchTerm
}

type searchTerm struct {
	text   string
	title  bool
	phrase bool
	prefix bool
}

// Search index names. The plain index tokenizes words; the trigram index
// exists for scripts the plain tokenizer cannot split, where a substring of
// three or more characters is the smallest searchable unit.
const (
	noteSearchIndex        = "jl_notes_fts"
	noteSearchTrigramIndex = "jl_notes_fts_trigram"

	// searchResultCap limits pagination. Ranking can still score every match.
	searchResultCap = 500

	searchCursorPrefix = "r1:"
)

func parseSearchExpr(s string) searchExpr {
	var e searchExpr
	chars := []rune(s)
	i := 0
	for i < len(chars) {
		for i < len(chars) && unicode.IsSpace(chars[i]) {
			i++
		}
		if i >= len(chars) {
			break
		}
		neg := false
		if chars[i] == '-' && i+1 < len(chars) && !unicode.IsSpace(chars[i+1]) {
			neg = true
			i++
		}
		title := false
		if i+len("title:") <= len(chars) && strings.EqualFold(string(chars[i:i+len("title:")]), "title:") {
			title = true
			i += len("title:")
		}
		var text string
		phrase := false
		if i < len(chars) && chars[i] == '"' {
			phrase = true
			i++
			var b strings.Builder
			for i < len(chars) {
				if chars[i] == '\\' && i+1 < len(chars) && chars[i+1] == '"' {
					b.WriteByte('"')
					i += 2
					continue
				}
				if chars[i] == '"' {
					i++
					break
				}
				b.WriteRune(chars[i])
				i++
			}
			text = b.String()
		} else {
			start := i
			for i < len(chars) && !unicode.IsSpace(chars[i]) {
				i++
			}
			text = string(chars[start:i])
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		t := searchTerm{text: text, title: title, phrase: phrase}
		if neg {
			e.negative = append(e.negative, t)
			continue
		}
		e.positive = append(e.positive, t)
	}
	// Only the last positive word is a prefix: earlier words are complete
	// words, while the last one is the word still being typed. A trailing
	// exclusion leaves the word before it as that last word.
	if n := len(e.positive); n > 0 {
		e.positive[n-1].prefix = !e.positive[n-1].phrase
	}
	return e
}

// fts is the MATCH expression: positives ANDed, then each exclusion as a
// binary NOT, which is the only form FTS5 accepts.
func (e searchExpr) fts(trigram bool) string {
	pos := e.positiveExpr(trigram)
	if pos == "" {
		return ""
	}
	expr := "(" + pos + ")"
	for _, t := range e.negative {
		expr += " NOT (" + t.fts(trigram) + ")"
	}
	return expr
}

// positiveExpr is the expression for the included terms alone. It also decides
// whether a title alone matched, which the row uses to choose between its
// excerpt and a body passage.
func (e searchExpr) positiveExpr(trigram bool) string {
	terms := make([]string, 0, len(e.positive))
	for _, t := range e.positive {
		terms = append(terms, t.fts(trigram))
	}
	return strings.Join(terms, " AND ")
}

func (t searchTerm) fts(trigram bool) string {
	q := quoteFTS(t.text)
	if t.prefix && !trigram {
		q += "*"
	}
	if t.title {
		return "title : " + q
	}
	return q
}

func quoteFTS(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// hasCJK reports a script the default tokenizer cannot segment. Han, kana and
// Hangul are written without spaces, so the plain tokenizer indexes a whole run
// as one token and a substring of it never matches.
func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

// hasShortCJKTerm reports whether any term needs the char index, so the
// caller can count-check its freshness before planning (the plan decides
// per group, but a stale char index must be refreshed before the broad
// probe inside plan() runs).
func hasShortCJKTerm(e searchExpr) bool {
	for _, t := range append(e.positive, e.negative...) {
		if hasCJK(t.text) && utf8.RuneCountInString(t.text) < 3 {
			return true
		}
	}
	return false
}

// bm25Clause ranks a row: the FTS index is (id, title, body), so the title
// outweighs the body four to one and a title hit comes first. Lower is better.
func bm25Clause(index string) string {
	return "bm25(" + index + ", 0.0, 4.0, 1.0)"
}

// searchCursor is the position within the bounded candidate set.
func searchCursor(offset int) string {
	return searchCursorPrefix + strconv.Itoa(offset)
}

func parseSearchCursor(c string) (int, bool) {
	rest, ok := strings.CutPrefix(c, searchCursorPrefix)
	if !ok {
		return 0, false
	}
	offset, err := strconv.Atoi(rest)
	if err != nil || offset < 0 {
		return 0, false
	}
	return offset, true
}

// SearchHighlightTerms is the text a result highlights for a query: the
// positive terms with their operators removed, so "quoted phrase", title:word
// and -excluded words highlight what they match and never the syntax around
// them. Excluded terms are not highlighted: they are what the result avoids.
func SearchHighlightTerms(query string) string {
	e := parseSearchExpr(query)
	terms := make([]string, 0, len(e.positive))
	for _, t := range e.positive {
		terms = append(terms, t.text)
	}
	return strings.Join(terms, " ")
}

// Each term uses its own tokenizer. A short CJK term needs a literal scan,
// while other terms in the same query can still use their native indexes.
type searchPlan struct {
	joins                  string
	where, ranks, passages []string
	args, passageArgs      []any
	// passageContexts is the same per-row CASE chain as passages, with a
	// wider window so a snippet that is cut short can still show its context
	// on hover.
	passageContexts    []string
	passageContextArgs []any
	// usesChar marks plans that query the short-CJK char index, whose
	// spaced copy must be count-checked for freshness before execution.
	usesChar bool
	// When exactly one index group has positive terms, matchIndex/matchExpr
	// name it so the caller can probe match breadth (>200) for the
	// early-exit walk and drop BM25 ranking there.
	positiveGroups int
	matchIndex     string
	matchExpr      string
}

// plan builds the SQL fragments for e. probeBroad, when non-nil, reports
// whether an index match expression matches over searchBroadThreshold
// rows; the char group uses it to fall back to an instr() walk for broad
// queries (see addCharIndex).
func (e searchExpr) plan(snippets bool, probeBroad func(index, expr string) bool) searchPlan {
	var p searchPlan
	var words, trigrams, chars searchExpr
	add := func(t searchTerm, negative bool) {
		group := &words
		if hasCJK(t.text) {
			if utf8.RuneCountInString(t.text) < 3 {
				group = &chars
			} else {
				group = &trigrams
			}
		}
		if negative {
			group.negative = append(group.negative, t)
		} else {
			group.positive = append(group.positive, t)
		}
	}
	for _, t := range e.positive {
		add(t, false)
	}
	for _, t := range e.negative {
		add(t, true)
	}
	p.addIndex(noteSearchIndex, words, snippets)
	p.addIndex(noteSearchTrigramIndex, trigrams, snippets)
	p.addCharIndex(chars, snippets, probeBroad)
	return p
}

func (p *searchPlan) addIndex(index string, e searchExpr, snippets bool) {
	trigram := index == noteSearchTrigramIndex
	if len(e.positive) == 0 {
		// FTS5 requires a positive operand for NOT. If the positive terms
		// use another index, exclude the matching rowids instead.
		for _, t := range e.negative {
			p.where = append(p.where, "n.rowid NOT IN (SELECT rowid FROM "+index+" WHERE "+index+" MATCH ?)")
			p.args = append(p.args, t.fts(trigram))
		}
		return
	}
	p.positiveGroups++
	p.matchIndex = index
	p.matchExpr = e.fts(trigram)
	p.joins += " JOIN " + index + " ON n.rowid = " + index + ".rowid"
	p.where = append(p.where, index+" MATCH ?")
	p.args = append(p.args, e.fts(trigram))
	p.ranks = append(p.ranks, bm25Clause(index))
	if snippets {
		p.passages = append(p.passages, "WHEN n.rowid NOT IN (SELECT rowid FROM "+index+" WHERE "+index+" MATCH ?) THEN "+
			`CASE WHEN length(substr(n.body, 1, 97)) <= 96 THEN n.body ELSE substr(n.body, max(1, instr(highlight(`+index+`, 2, char(31), ''), char(31)) - 12), 96) END`)
		p.passageArgs = append(p.passageArgs, "title : ("+e.positiveExpr(trigram)+")")
		p.passageContexts = append(p.passageContexts, "WHEN n.rowid NOT IN (SELECT rowid FROM "+index+" WHERE "+index+" MATCH ?) THEN "+
			`CASE WHEN length(substr(n.body, 1, 601)) <= 600 THEN n.body ELSE substr(n.body, max(1, instr(highlight(`+index+`, 2, char(31), ''), char(31)) - 20), 600) END`)
		p.passageContextArgs = append(p.passageContextArgs, "title : ("+e.positiveExpr(trigram)+")")
	}
}

func (p *searchPlan) addSubstring(t searchTerm, negative, snippets bool) {
	// SQLite lower() folds the ASCII portion of mixed terms such as "A股".
	position := func(column string) string {
		if strings.ContainsAny(t.text, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			return "instr(lower(" + column + "), lower(?))"
		}
		return "instr(" + column + ", ?)"
	}
	title := position("n.title")
	predicate := title + " > 0"
	p.args = append(p.args, t.text)
	if !t.title {
		body := position("n.body")
		predicate = "(" + predicate + " OR " + body + " > 0)"
		p.args = append(p.args, t.text)
		if snippets && !negative {
			p.passages = append(p.passages, "WHEN "+title+" = 0 THEN substr(n.body, max(1, "+body+" - 12), 96)")
			p.passageArgs = append(p.passageArgs, t.text, t.text)
			p.passageContexts = append(p.passageContexts, "WHEN "+title+" = 0 THEN substr(n.body, max(1, "+body+" - 20), 600)")
			p.passageContextArgs = append(p.passageContextArgs, t.text, t.text)
		}
	}
	if negative {
		predicate = "NOT (" + predicate + ")"
	}
	p.where = append(p.where, predicate)
}

// addCharIndex plans terms against jl_notes_fts_char: each term becomes a
// spaced phrase (one token per rune), so a short CJK term is a posting-list
// lookup instead of an instr() scan of every body. Snippet passages are cut
// from the original body with instr(), exactly like addSubstring - the
// spaced index's own highlight offsets would not map back to the original.
func (p *searchPlan) addCharIndex(e searchExpr, snippets bool, probeBroad func(index, expr string) bool) {
	if len(e.positive) == 0 && len(e.negative) == 0 {
		return
	}
	p.usesChar = true
	termExpr := func(t searchTerm) string {
		q := quoteFTS(strings.TrimSpace(spacedText(t.text)))
		if t.title {
			return "title : " + q
		}
		return q
	}
	if len(e.positive) == 0 {
		for _, t := range e.negative {
			p.where = append(p.where, "n.rowid NOT IN (SELECT rowid FROM "+noteSearchCharIndex+" WHERE "+noteSearchCharIndex+" MATCH ?)")
			p.args = append(p.args, termExpr(t))
		}
		return
	}
	terms := make([]string, 0, len(e.positive))
	for _, t := range e.positive {
		terms = append(terms, termExpr(t))
	}
	expr := "(" + strings.Join(terms, " AND ") + ")"
	for _, t := range e.negative {
		expr += " NOT (" + termExpr(t) + ")"
	}
	// Broad char-only search (>200 matches): an instr() walk in
	// updated_time order finds a page almost immediately (hits are
	// dense by definition), while phrase-matching every walked row
	// against the spaced FTS was measured slower than the old instr()
	// scan on all-match libraries. Selective and miss queries keep the
	// posting-list lookup below, which is where the 10-100x lives.
	// Instr substring semantics are exactly the spaced-phrase
	// semantics, so results are unchanged.
	// Probe breadth with the first term's first rune alone: phrase
	// matches are a subset of single-rune matches, so <=threshold
	// single-rune matches prove the phrase is selective, and the
	// single-token posting count is far cheaper than counting phrase
	// matches (measured ~1ms vs ~0ms at 2k notes - the probe ran on
	// every short-CJK search). A false broad here only costs the
	// instr walk below, whose results are identical.
	probeExpr := expr
	if len(e.positive) > 0 {
		first, _ := utf8.DecodeRuneInString(e.positive[0].text)
		probeExpr = quoteFTS(string(first))
		if e.positive[0].title {
			probeExpr = "title : " + probeExpr
		}
	}
	if p.positiveGroups == 0 && probeBroad != nil && probeBroad(noteSearchCharIndex, probeExpr) {
		for _, t := range e.positive {
			p.addSubstring(t, false, snippets)
		}
		for _, t := range e.negative {
			p.addSubstring(t, true, snippets)
		}
		p.usesChar = false
		return
	}
	p.positiveGroups++
	p.matchIndex = noteSearchCharIndex
	p.matchExpr = expr
	p.joins += " JOIN " + noteSearchCharIndex + " ON n.rowid = " + noteSearchCharIndex + ".rowid"
	p.where = append(p.where, noteSearchCharIndex+" MATCH ?")
	p.args = append(p.args, expr)
	p.ranks = append(p.ranks, bm25Clause(noteSearchCharIndex))
	if !snippets {
		return
	}
	for _, t := range e.positive {
		if t.title {
			continue
		}
		position := func(column string) string {
			if strings.ContainsAny(t.text, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
				return "instr(lower(" + column + "), lower(?))"
			}
			return "instr(" + column + ", ?)"
		}
		p.passages = append(p.passages, "WHEN "+position("n.title")+" = 0 THEN substr(n.body, max(1, "+position("n.body")+" - 12), 96)")
		p.passageArgs = append(p.passageArgs, t.text, t.text)
		p.passageContexts = append(p.passageContexts, "WHEN "+position("n.title")+" = 0 THEN substr(n.body, max(1, "+position("n.body")+" - 20), 600)")
		p.passageContextArgs = append(p.passageContextArgs, t.text, t.text)
	}
}
