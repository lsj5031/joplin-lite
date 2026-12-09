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
// the body. In the editor it selects the current match; in the preview it
// scrolls the chunk that holds it into view.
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
	ui.FindBar(c, &a.findOpen, &a.findQuery, len(hits), &a.findMatch)
	if !a.findOpen {
		return
	}
	// Escape leaves the bar from the app's own key pass too: the field keeps
	// the key inside a pane the note body also listens to.
	if c.Shortcut(0, ui.KeyEscape) {
		a.findOpen = false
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
		a.findTarget = &hit
		return
	}
	a.findPreviewRow = 0
	for i, start := range a.previewChunkStarts {
		if start > hit.start {
			break
		}
		a.findPreviewRow = i
	}
	a.findPreview = true
}
