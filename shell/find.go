package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// findHit is one match of the find bar in the note body, in byte offsets.
type findHit struct{ start, end int }

// findHits returns the matches of query in text, folding ASCII case as the note
// list does, so an offset can slice the text safely.
func findHits(text, query string) []findHit {
	if query == "" {
		return nil
	}
	var hits []findHit
	for from := 0; ; {
		i := indexFold(text, query, from)
		if i < 0 {
			return hits
		}
		hits = append(hits, findHit{start: i, end: i + len(query)})
		from = i + len(query)
	}
}

// noteFind is the find bar of the open note: MyGO's FindBar with the matches of
// the body. In the editor it selects the current match; in the preview the
// chunk that holds it is scrolled into view once the preview is rewritten.
func (a *nativeApp) noteFind(c *ui.Context) {
	if a.note == nil {
		a.findOpen = false
		return
	}
	hits := findHits(a.body, a.findQuery)
	if len(hits) == 0 {
		a.findMatch = 0
	} else {
		a.findMatch = min(max(a.findMatch, 0), len(hits)-1)
	}
	wasOpen := a.findOpen
	ui.FindBar(c, &a.findOpen, &a.findQuery, len(hits), &a.findMatch)
	if wasOpen && !a.findOpen {
		a.endFind()
		return
	}
	if !a.findOpen {
		return
	}
	// Escape leaves the bar from the app's own key pass too: the field keeps
	// the key inside a pane the note body also listens to.
	if c.Shortcut(0, ui.KeyEscape) {
		a.findOpen = false
		a.endFind()
		return
	}
	// FindBar writes the query and the match as it builds, so read them again:
	// the bar is one keystroke behind, the selection must not be.
	hits = findHits(a.body, a.findQuery)
	if len(hits) == 0 {
		return
	}
	a.findMatch = min(max(a.findMatch, 0), len(hits)-1)
	shown := a.findQuery + "\x00" + strconv.Itoa(a.findMatch)
	if shown == a.findShown {
		return
	}
	a.findShown = shown
	hit := hits[a.findMatch]
	if a.editing {
		// The match is selected without taking the focus: the find field keeps
		// what is typed next, or the rest of the query would replace the note.
		a.findTarget = &hit
		return
	}
	// The preview renders a rewritten body, so its match is found there, in
	// previewContent, once the rewrite is current.
	a.findPreview = true
}

// findPreviewChunk returns the chunk that holds hit, whose starts are byte
// offsets into the same text the hit was found in.
func findPreviewChunk(starts []int, hit findHit) int {
	row := 0
	for i, start := range starts {
		if start > hit.start {
			break
		}
		row = i
	}
	return row
}

// endFind returns the focus to the note when the find bar closes, and forgets
// the match it last showed so the next note selects its own first match.
func (a *nativeApp) endFind() {
	a.findShown = ""
	a.findPreview = false
	a.findTarget = nil
	if a.md != nil {
		a.md.Anchor = ""
	}
	if a.editing {
		a.focusBody = true
	} else {
		a.ask.titleFocus.Focus()
	}
}
