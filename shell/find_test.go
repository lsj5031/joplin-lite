package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/lsj5031/joplin-lite/service"
)

// Cmd/Ctrl+F finds inside the open note, and Next moves to the next match.
func TestFindInOpenNoteFindsMatches(t *testing.T) {
	app, db := openNativeTestApp(t)
	note := addTestNote(t, service.New(db), "", "Find fixture", "The camera repair was approved.\n\nAnother repair waits.")
	app.showNote(note.ID)
	app.editing = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	if !app.findOpen {
		t.Fatal("Cmd+F did not open the find bar")
	}
	tt.Type("repair")
	tt.Frame()
	if app.findQuery != "repair" {
		t.Fatalf("query is %q", app.findQuery)
	}
	if len(findHits(app.body, app.findQuery)) != 2 || app.findMatch != 0 || app.findShown == "" {
		t.Fatalf("find did not show the first match: %d %q", app.findMatch, app.findShown)
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.findMatch != 1 {
		t.Fatalf("Next showed match %d, want the second", app.findMatch)
	}
}

// Typing the query one key at a time keeps the focus in the find field after
// every keystroke, and never changes the note text the keys would replace.
func TestFindKeepsFocusForEveryKeystroke(t *testing.T) {
	app, db := openNativeTestApp(t)
	note := addTestNote(t, service.New(db), "", "Find focus fixture", "The camera repair was approved.\n\nAnother repair waits.")
	app.showNote(note.ID)
	app.editing = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !tt.Focused("Find") {
		t.Fatalf("the find field did not take the focus: %v", tt.Texts())
	}
	for _, key := range "repair" {
		tt.Type(string(key))
		tt.Frame()
		if !tt.Focused("Find") {
			t.Fatalf("after typing %q the focus left the find field", string(key))
		}
		if app.body != note.Body {
			t.Fatalf("after typing %q the note body changed to %q", string(key), app.body)
		}
	}
	if app.findQuery != "repair" || app.findTarget != nil {
		t.Fatalf("query %q left a pending selection: %+v", app.findQuery, app.findTarget)
	}
}

// Closing the bar gives the editor back, as Cmd+F keeps it while open.
func TestFindDoneRestoresEditorFocus(t *testing.T) {
	app, db := openNativeTestApp(t)
	note := addTestNote(t, service.New(db), "", "Find done fixture", "Find me in this body.")
	app.showNote(note.ID)
	app.editing = true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("me")
	tt.Frame()
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.findOpen || !tt.Focused("Note body") {
		t.Fatalf("Done left find=%v, focus=%v", app.findOpen, tt.Texts())
	}
}

// A preview of a short note still scrolls to the match: the bar is not only
// for notes long enough to be chunked.
func TestPreviewFindScrollsShortNote(t *testing.T) {
	app, db := openNativeTestApp(t)
	var body strings.Builder
	body.WriteString("Opening paragraph without the word.\n\n")
	for i := range 60 {
		fmt.Fprintf(&body, "Filler paragraph %d with ordinary words.\n\n", i)
	}
	body.WriteString("The lighthouse keeper wrote this line.\n")
	note := addTestNote(t, service.New(db), "", "Short find fixture", body.String())
	app.showNote(note.ID)
	if app.note == nil {
		t.Fatal("showNote did not open the note")
	}
	tt := ui.NewTester(app.view, 1280, 600)
	tt.Frame()
	// The key routing is covered in the editor; this exercises the preview.
	app.startFind()
	tt.Frame()
	if !app.findOpen {
		t.Fatal("find did not open in the preview")
	}
	tt.Type("lighthouse")
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if len(app.previewChunks) != 0 {
		t.Fatalf("the fixture is long enough to be chunked: %d chunks", len(app.previewChunks))
	}
	if app.previewScroll.Y <= 0 {
		t.Fatalf("find did not scroll the short preview: %+v anchor=%q off=%d chunks=%d open=%v query=%q pending=%v hits=%d body=%d", app.previewScroll, app.md.Anchor, app.findAnchorOffset, len(app.previewChunks), app.findOpen, app.findQuery, app.findPreview, len(findHits(app.previewBody, app.findQuery)), len(app.previewBody))
	}
	if !tt.HasText("The lighthouse keeper wrote this line.") {
		t.Fatal("the match did not come into view")
	}
}

// A preview find maps its hit through the rewritten body, so a soft break and
// an attachment before the match cannot move it to the wrong chunk.
func TestPreviewFindUsesRewrittenOffsets(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	var raw strings.Builder
	// Soft breaks: the preview rewrite adds two spaces before each newline.
	for i := range 300 {
		fmt.Fprintf(&raw, "soft line %03d with words that wrap across the preview\n", i)
	}
	raw.WriteString("\n[server.log](:/" + id + ")\n\n")
	for i := range 300 {
		fmt.Fprintf(&raw, "second soft line %03d with ordinary words in it\n", i)
	}
	raw.WriteString("\nthe lighthouse keeper wrote this line\n")

	doc := parser.New(parser.Default)
	source, _ := previewSource(doc, raw.String(), func(string) attachmentPreview {
		return attachmentPreview{kind: attachmentText, content: "alpha line\nbeta line\n", lang: "log", title: "server.log"}
	})
	previewBody := formatMarkdownPreviewWithDoc(doc, source)
	if len(previewBody) <= previewVirtualizeRunes {
		t.Fatalf("the fixture is only %d runes", len(previewBody))
	}
	pieces := previewChunksAbove(doc, previewBody, previewChunkRunes, previewVirtualizeRunes, &markdown.Theme{})
	if len(pieces) < 2 {
		t.Fatalf("the fixture made %d chunks", len(pieces))
	}
	starts := make([]int, len(pieces))
	for i, piece := range pieces {
		starts[i] = piece.start
	}
	hits := findHits(previewBody, "lighthouse")
	if len(hits) != 1 {
		t.Fatalf("the rewritten body has %d hits", len(hits))
	}
	row := findPreviewChunk(starts, hits[0])
	if !strings.Contains(pieces[row].src, "lighthouse") {
		t.Fatalf("row %d of %d does not hold the match: %q", row, len(pieces), clip(pieces[row].src, 80))
	}
	if row == 0 {
		t.Fatal("the fixture does not exercise a later chunk")
	}
}

func TestNarrowPaletteTargetsVisiblePane(t *testing.T) {
	app, db := openNativeTestApp(t)
	n := addTestNote(t, service.New(db), "", "Open note", "body")
	app.reloadNotes()
	app.showNote(n.ID)
	app.narrowEditor = true
	tt := ui.NewTester(app.view, 840, 720)
	tt.Frame()
	app.openPalette()
	app.paletteQuery = "Sort Notes By"
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	click(t, tt, "Sort Notes By…")
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if app.narrowEditor || !tt.HasText("Title A-Z") {
		t.Fatalf("sorting did not reveal the note list menu: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	app.openPalette()
	app.paletteQuery = "Find in Note"
	tt.Frame()
	if tt.HasText("Find in Note") {
		t.Fatal("a hidden editor offered Find in Note")
	}
}
