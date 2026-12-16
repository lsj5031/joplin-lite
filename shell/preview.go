package main

import (
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// previewContent only builds visible chunks of long notes. ListState measures
// their heights and anchors scrolling while previously unseen chunks load.
func (a *nativeApp) previewContent(c *ui.Context) {
	start := time.Now()
	defer func() {
		a.metrics.observeAttrs(spanUIMarkdownPreview, start, slog.Int("body_bytes", len(a.body)))
	}()
	body := a.prepareMarkdownOptions()
	// A find scrolls the preview to its match, in the text the chunks came
	// from: the rewrite moves offsets, so the raw body's do not apply here.
	if a.findPreview {
		a.findPreview = false
		a.scrollPreviewToFind()
	}
	if len(a.previewChunks) > 0 {
		a.previewList.RowsAsGroups = true
		ui.List(c.Key("preview-pages"), &a.previewList, len(a.previewChunks), func(row int) {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Column(c.Key("preview-measure")).Grow(1).MaxWidth(contentMeasure).Children(func() {
					var top float32
					if row < len(a.previewChunkTops) {
						top = a.previewChunkTops[row] * a.mdTheme.FontSize
					}
					a.previewMarkdown(c, a.previewChunks[row], a.previewChunkStarts[row], top)
				})
			})
		}).TrackScroll(&a.previewListScroll).Fill().Gap(0).Padding(0).Label("Note preview").Role(ui.RoleGroup)
		return
	}
	ui.Scroll(c).Fill().TrackScroll(&a.previewScroll).Padding(0).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c.Key("preview-measure")).Grow(1).MaxWidth(contentMeasure).Gap(space4).Children(func() {
				if body == "" {
					ui.Text(c, "This note is empty.").FontSize(sizeBody).TextColor(inkSoft)
					return
				}
				a.previewMarkdown(c, body, 0, 0)
			})
		})
	})
}

// scrollPreviewToFind moves the preview to the match of the find bar, in the
// rewritten body the chunks and the single view are drawn from. A note long
// enough to be chunked scrolls to its chunk; a short one anchors the view at
// the block that holds the match.
func (a *nativeApp) scrollPreviewToFind() {
	hits := findHits(a.previewBody, a.findQuery)
	if len(hits) == 0 {
		return
	}
	hit := hits[min(max(a.findMatch, 0), len(hits)-1)]
	if len(a.previewChunks) > 0 {
		row := findPreviewChunk(a.previewChunkStarts, hit)
		a.findPreviewRow = row
		a.previewList.ScrollTo(row, ui.Start)
		return
	}
	a.findAnchorOffset = hit.start
	a.findAnchorVer++
	a.findAnchor = 1
	a.md.Anchor = "find-match"
	a.md.AnchorVersion = a.findAnchorVer
	a.md.AnchorBlock = a.matchBlock
}

// matchBlock is the Markdown block that holds the preview's find match, named
// by the offset the bar found in the rewritten body.
func (a *nativeApp) matchBlock(d *parser.Document, _ string) int {
	off := a.findAnchorOffset
	for i := 1; i < d.Len(); i = d.Block(i).Next {
		b := d.Block(i)
		if b.Start <= off && off < b.End {
			return i
		}
		if b.Start > off {
			break
		}
	}
	return -1
}

// markFindPreview wraps the active find match in <mark> inside the source a
// preview view renders, so the match the find bar scrolled to is visible in
// read mode as well as selected in the editor.
func (a *nativeApp) markFindPreview(source string, start int) string {
	if !a.findOpen || a.findQuery == "" {
		return source
	}
	hits := findHits(a.previewBody, a.findQuery)
	if len(hits) == 0 || a.findMatch < 0 {
		return source
	}
	hit := hits[min(a.findMatch, len(hits)-1)]
	rel, end := hit.start-start, hit.end-start
	if rel < 0 || end > len(source) || rel >= end {
		return source
	}
	seg := source[rel:end]
	if strings.ContainsAny(seg, "\n<>") {
		return source
	}
	// Do not touch a link destination or an HTML tag: wrapping those breaks
	// the address instead of highlighting what it shows.
	before := source[:rel]
	if i := strings.LastIndex(before, "]("); i >= 0 {
		if strings.IndexByte(before[i+2:], ')') < 0 && strings.IndexByte(source[rel:], ')') >= 0 {
			return source
		}
	}
	if i := strings.LastIndexByte(before, '<'); i > strings.LastIndexByte(before, '>') {
		return source
	}
	return source[:rel] + "<mark>" + seg + "</mark>" + source[end:]
}

func (a *nativeApp) previewMarkdown(c *ui.Context, source string, start int, top float32) {
	a.md.OnTask = nil
	if a.note != nil && a.note.EncryptionApplied == 0 {
		id, raw, preview := a.note.ID, a.previewRaw, a.previewBody
		a.md.OnTask = func(line int, checked bool) {
			offset, ok := previewLineStart(source, line)
			if !ok {
				return
			}
			a.setPreviewTask(id, raw, preview, start+offset, checked)
		}
	}
	view := markdown.View(c.Key(a.pdfRevision), a.markFindPreview(source, start), a.md)
	if top > 0 {
		// A chunk in its own view loses the spacing its first block gets
		// from following the previous chunk's last block.
		view.Margin(top, 0, 0, 0)
	}
}

// attachmentMarkdown draws a Markdown attachment through the preview's own
// view, so a note and the document attached to it read alike. The nested
// options take the theme, the image loader and the link handler but no block
// hook, so a fenced block inside an attachment stays a code block.
func (a *nativeApp) attachmentMarkdown(c *ui.Context, b *markdown.CodeBlockView) {
	markdown.View(c.Key(attachmentMarkdownKey{b.Index}), b.Code(), a.attachmentMD)
}

// attachmentMarkdownKey identifies one nested Markdown view across frames.
type attachmentMarkdownKey struct {
	index int
}

// pdfBlockView draws a PDF attachment where the note put it: the page, and
// directly under it the page controls, so they never appear above unrelated
// text at the top of the note.
func (a *nativeApp) pdfBlockView(c *ui.Context, b *markdown.CodeBlockView) {
	raw := strings.TrimSpace(b.Code())
	lines := strings.Split(raw, "\n")
	ref := strings.TrimSpace(lines[0])
	alt := ""
	if len(lines) > 1 {
		alt = strings.TrimSpace(lines[1])
	}
	id, ok := previewResourceID(ref)
	if !ok {
		return
	}
	title := alt
	if p := a.previewAttachment(id); p.title != "" {
		title = p.title
	}
	if alt == "" {
		alt = title
	}
	if alt == "" {
		alt = "PDF"
	}
	ui.Column(c.Key(pdfBlockKey{b.Index})).Gap(space2).Children(func() {
		src := "[![" + markdownText(alt) + "](" + ref + ")](" + ref + ")"
		markdown.View(c.Key(pdfPageKey{b.Index, a.pdfRevision}), src, a.attachmentMD)
		v, ok := a.pdf.documents.Load(ref)
		if !ok {
			return
		}
		doc := v.(pdfDocument)
		if doc.pages <= 1 {
			return
		}
		a.pdfNavigationRow(c, c.Key("pdf-nav:"+ref), ref, doc)
	})
}

type pdfBlockKey struct{ index int }
type pdfPageKey struct{ index, revision int }

func (a *nativeApp) pdfNavigationRow(c *ui.Context, key any, ref string, doc pdfDocument) {
	page := a.pdfPages[ref]
	ui.Row(c.Key(key)).Wrap().Gap(space2).AlignItems(ui.Center).FocusGroup(ui.Horizontal).Children(func() {
		ui.Text(c, doc.title).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…").Shrink(1)
		actionButton(c, "Previous").Label("Previous page of " + doc.title).Disabled(page == 0).OnClick(func() { a.selectPDFPage(ref, page-1) })
		ui.Text(c, fmt.Sprintf("Page %d of %d", page+1, doc.pages)).FontSize(sizeSmall).Role(ui.RoleStatus)
		actionButton(c, "Next").Label("Next page of " + doc.title).Disabled(page+1 >= doc.pages).OnClick(func() { a.selectPDFPage(ref, page+1) })
	})
}

func (a *nativeApp) selectPDFPage(ref string, page int) {
	// The Markdown loader runs on background goroutines. Each view gets an
	// immutable selection and releases its old per-URL image cache on a turn.
	pages := maps.Clone(a.pdfPages)
	if pages == nil {
		pages = make(map[string]int)
	}
	pages[ref] = page
	a.pdfPages = pages
	a.pdfRevision++
	a.md = &markdown.Options{LoadImage: func(ref string) (ui.ImageSource, error) {
		return a.loadImagePage(ref, pages[ref])
	}}
}

// Preview formatting and attachment rewrites preserve lines but can change
// their length. Map the clicked marker by line and byte column; a line map from
// previewSource names the raw line each preview line came from, including after
// an attachment block added lines.
// Chunk offsets refer to the complete preview, including off-screen paragraphs.
func previewSourceOffset(raw, preview string, offset int, lines []int) int {
	if offset < 0 || offset >= len(preview) {
		return -1
	}
	prefix := preview[:offset]
	line := strings.Count(prefix, "\n") + strings.Count(prefix, "\r") - strings.Count(prefix, "\r\n")
	previewStart := strings.LastIndexAny(prefix, "\r\n") + 1
	if line < len(lines) {
		return lines[line] + offset - previewStart
	}
	rawStart, ok := previewLineStart(raw, line+1)
	if !ok {
		return -1
	}
	return rawStart + offset - previewStart
}

// previewLineStart returns the byte offset in src where a 1-based line starts,
// counting \n, \r\n and \r ends as the Markdown view does.
func previewLineStart(src string, line int) (int, bool) {
	if line < 1 {
		return 0, false
	}
	offset := 0
	for n := 1; n < line; n++ {
		i := strings.IndexAny(src[offset:], "\r\n")
		if i < 0 {
			return 0, false
		}
		offset += i
		if src[offset] == '\r' && offset+1 < len(src) && src[offset+1] == '\n' {
			offset += 2
		} else {
			offset++
		}
	}
	return offset, offset <= len(src)
}

func (a *nativeApp) setPreviewTask(id, raw, preview string, offset int, checked bool) {
	if a.note == nil || a.note.ID != id || a.body != raw {
		return
	}
	pos := previewSourceOffset(raw, preview, offset, a.previewLines)
	if pos < 0 || pos > len(raw) {
		return
	}
	// The callback names the line, whether it carried the marker's byte
	// offset (the old API) or its start. Find the task marker on that line;
	// a task list item's first '[' is the marker.
	lineStart := strings.LastIndexAny(raw[:pos], "\r\n") + 1
	lineEnd := len(raw)
	if i := strings.IndexAny(raw[pos:], "\r\n"); i >= 0 {
		lineEnd = pos + i
	}
	marker := strings.IndexByte(raw[lineStart:lineEnd], '[')
	if marker < 0 {
		return
	}
	pos = lineStart + marker + 1
	if pos < 1 || pos+1 >= len(raw) || raw[pos-1] != '[' || raw[pos+1] != ']' {
		return
	}
	current := raw[pos]
	if current != ' ' && current != 'x' && current != 'X' {
		return
	}
	if (current != ' ') == checked {
		return
	}
	value := " "
	if checked {
		value = "x"
	}
	a.body = raw[:pos] + value + raw[pos+1:]
	a.previewPreserveBody = a.body
	a.markDirty()
}
