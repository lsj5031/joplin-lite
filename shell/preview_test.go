package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func longPreviewFixture() string {
	var b strings.Builder
	for i := range 1400 {
		fmt.Fprintf(&b, "Row %04d 中文 mixed text with punctuation。 readable words and numbers 12345\n", i)
	}
	b.WriteString("Last preview line")
	return b.String()
}

func TestPreviewShortAndInlineBodiesUnsplit(t *testing.T) {
	for i, body := range []string{
		strings.Repeat("a normal source line\n", 200),
		"**" + strings.Repeat("unsplittable text ", 2000) + "end**",
	} {
		app := &nativeApp{body: body, md: &markdown.Options{}}
		app.prepareMarkdownOptions()
		if len(app.previewChunks) != 0 {
			t.Fatalf("fixture %d: a short body or an intact inline span was split", i)
		}
	}
}

func TestOpenPreviewFollowsTextScale(t *testing.T) {
	app, _ := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Reading size", "An open paragraph")
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	for _, scale := range []float32{1, 2, 1} {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
		tt.Frame()
		if !tt.HasText(note.Body) || app.md.Theme.FontSize != 17*scale {
			t.Fatalf("preview at scale %g: want visible body at %g DIP", scale, 17*scale)
		}
	}
}

func manyParagraphFixture() string {
	var b strings.Builder
	for i := range 600 {
		fmt.Fprintf(&b, "第%03d段：这是一段中文笔记，包含标点和链接。\n\n", i)
	}
	return b.String()
}

// A long note's preview builds its text in virtual chunks, but assistive
// technology must read it as the document it is, not as a table whose rows
// bundle fifty lines each.
func TestLongPreviewReadsAsDocumentNotTable(t *testing.T) {
	registerFonts()
	app := &nativeApp{body: longPreviewFixture(), md: &markdown.Options{}}
	tt := ui.NewTester(app.previewContent, 796, 600)
	var preview, rows int
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTable {
			t.Fatalf("long preview exposed a table: %q", a.Name)
		}
		if a.Role == ui.RoleGroup && a.Name == "Note preview" {
			preview++
		}
		if a.Role == ui.RoleGroup && a.Name != "Note preview" {
			rows++
		}
	}
	if preview != 1 || rows == 0 {
		t.Fatalf("long preview exposed as groups: preview=%d rows=%d", preview, rows)
	}
}

func TestPreviewVirtualizedOpeningScrollingAndReplacement(t *testing.T) {
	registerFonts()
	app := &nativeApp{body: longPreviewFixture(), md: &markdown.Options{}}
	tt := ui.NewTester(app.previewContent, 796, 600)
	first, last := app.previewList.Visible()
	if len(app.previewChunks) < 10 || first != 0 || last >= len(app.previewChunks)/2 {
		t.Fatalf("opening built too much: visible=%d..%d chunks=%d", first, last, len(app.previewChunks))
	}
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "Last preview line") {
		t.Fatal("opening eagerly built the document's end")
	}
	app.previewList.ScrollToEnd()
	tt.Frame()
	if _, last := app.previewList.Visible(); last != len(app.previewChunks)-1 {
		t.Fatal("cannot scroll to the end")
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "Last preview line") {
		t.Fatal("the final content is missing")
	}
	tt.SetSize(520, 400)
	tt.Frame()
	app.body = "Replacement start\n" + longPreviewFixture()
	tt.Frame()
	if first, _ := app.previewList.Visible(); first != 0 {
		t.Fatal("replacing the body retained the previous scroll position")
	}
	app.body = "A short note"
	tt.Frame()
	if len(app.previewChunks) != 0 || !tt.HasText("A short note") {
		t.Fatal("short note did not return to a single Markdown view")
	}
	app.body = longPreviewFixture()
	tt.Frame()
	if first, _ := app.previewList.Visible(); first != 0 {
		t.Fatal("returning to a long note did not start at the top")
	}
} // comparePreviewFirstScreen asserts that the virtualized preview shows the
// same first screen as one Markdown view of the whole body.
func comparePreviewFirstScreen(t *testing.T, body string, dark bool, width, height int) {
	t.Helper()
	applyPalette(dark)
	t.Cleanup(func() { applyPalette(false) })

	app := &nativeApp{body: body, md: &markdown.Options{}, dark: dark}
	rendered := app.prepareMarkdownOptions()
	reference := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(designTheme())
		// previewContent is the card's child; the card owns the surface inset.
		ui.Scroll(c).Fill().Padding(0).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MaxWidth(700).Children(func() {
					markdown.View(c, rendered, app.md)
				})
			})
		})
	}, width, height)
	actual := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(designTheme())
		app.previewContent(c)
	}, width, height)
	// Scrollbar geometry reflects estimated rather than fully measured content
	// height; compare the reading area, not the scrollbar.
	want, got := reference.Image(), actual.Image()
	for y := 0; y < height; y++ {
		a, z := want.PixOffset(40, y), want.PixOffset(width-40, y)
		if !bytes.Equal(want.Pix[a:z], got.Pix[a:z]) {
			t.Fatalf("reading area differs at y=%d", y)
		}
	}
}

func TestPreviewVirtualizedFirstScreenMatchesWholeDocument(t *testing.T) {
	registerFonts()
	for _, tc := range []struct {
		name   string
		body   func() string
		height int
	}{
		{"one-paragraph", longPreviewFixture, 600},
		// Tall enough to show the seam between the first two chunks.
		{"many-paragraphs", manyParagraphFixture, 1100},
	} {
		for _, dark := range []bool{false, true} {
			for _, width := range []int{520, 1000} {
				t.Run(fmt.Sprintf("%s/dark=%v/width=%d", tc.name, dark, width), func(t *testing.T) {
					comparePreviewFirstScreen(t, tc.body(), dark, width, tc.height)
				})
			}
		}
	}
}

// A live palette change must make a new markdown view. The view is cached by
// pdfRevision, so without a bump the old light-theme text stays dark on the
// dark card.
func TestPreviewThemeChangeInvalidatesMarkdownView(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.body = "# Hello"
	app.dark = true
	app.prepareMarkdownOptions()
	before := app.pdfRevision
	app.dark = false
	app.prepareMarkdownOptions()
	if app.pdfRevision == before {
		t.Fatal("changing the palette did not invalidate the markdown view")
	}
}

// The settings dialog changes a.dark after workspace.view applied the old
// palette. The first dark frame must build the Markdown theme from the dark
// tokens, not cache light ink on the dark card.
func TestPreviewThemeUsesTheNewPaletteWhenDarkChangesMidFrame(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.body = "# Hello"
	app.dark = false
	app.prepareMarkdownOptions()
	app.dark = true
	app.prepareMarkdownOptions()
	if !darkPalette {
		t.Fatal("prepareMarkdownOptions did not apply the dark palette")
	}
	if app.mdTheme.Text != inkNavy {
		t.Fatalf("markdown text = %v, want the dark ink %v", app.mdTheme.Text, inkNavy)
	}
}
