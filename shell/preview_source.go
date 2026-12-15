package main

import (
	"encoding/hex"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"
)

// previewReplace is one substitution in the note body: the source span it
// covers and the text that stands in for it.
type previewReplace struct {
	start, end int
	text       string
}

// previewSource rewrites resource references for display. Each replacement stays
// on its original line so task clicks still address the same line in the note,
// except a text or Markdown attachment, whose block spans lines: the returned
// line map then carries the raw offset of each preview line, so a click on a
// later line still finds its own place in the note.
func previewSource(doc *parser.Document, body string, resolve func(id string) attachmentPreview) (string, []int) {
	if !strings.Contains(body, ":/") {
		return body, nil
	}
	if doc.Source() != body {
		doc.Set(body)
	}
	var reps []previewReplace
	previews := map[string]attachmentPreview{}
	preview := func(ref string) attachmentPreview {
		id, ok := previewResourceID(ref)
		if !ok {
			return attachmentPreview{}
		}
		if a, ok := previews[id]; ok {
			return a
		}
		a := resolve(id)
		previews[id] = a
		return a
	}
	replace := func(start, end int, text string) {
		if strings.ContainsAny(body[start:end], "\r\n") {
			return
		}
		reps = append(reps, previewReplace{start, end, text})
	}
	// Blocks and inlines are in source order, including list items, table
	// cells and emphasis. Only image descriptions are skipped as a subtree.
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind == parser.HTMLBlock {
			rewriteHTMLImages(body[b.Start:b.End], b.Start, false, replace)
			continue
		}
		in := doc.Inlines(i)
		linkEnd := 0
		for k := 0; k < len(in); k++ {
			n := in[k]
			switch n.Kind {
			case parser.Link:
				linkEnd = n.Next
				// Keep the author's thumbnail or HTML image inside its link.
				if !strings.HasPrefix(n.Dest, ":/") || hasImageChild(in[k+1:n.Next]) {
					break
				}
				ownLine := onlyAttachmentOnLine(body, n.Start, n.End)
				if !ownLine && (k != 0 || n.Next != len(in)) {
					break
				}
				switch a := preview(n.Dest); a.kind {
				case attachmentText, attachmentMarkdown, attachmentRow:
					if !ownLine {
						break
					}
					replace(n.Start, n.End, attachmentBlock(n.Dest, a))
					k = n.Next - 1
				case attachmentPDF:
					label := markdownText(parser.PlainText(in[k+1 : n.Next]))
					if ownLine {
						replace(n.Start, n.End, attachmentPDFBlock(n.Dest, label))
					} else {
						replace(n.Start, n.End, "[!["+label+"]("+n.Dest+")]("+n.Dest+")")
					}
					k = n.Next - 1
				}
			case parser.Image:
				if k >= linkEnd {
					switch a := preview(n.Dest); a.kind {
					case attachmentText, attachmentMarkdown:
						if onlyAttachmentOnLine(body, n.Start, n.End) {
							replace(n.Start, n.End, attachmentBlock(n.Dest, a))
						}
					case attachmentPDF, attachmentImage:
						replace(n.Start, n.End, "["+body[n.Start:n.End]+"]("+n.Dest+")")
					}
				}
				k = n.Next - 1
			case parser.HTML:
				rewriteHTMLImages(body[n.Start:n.End], n.Start, k < linkEnd, replace)
			}
		}
	}
	if len(reps) == 0 {
		return body, nil
	}
	return joinPreview(body, reps)
}

// joinPreview writes the substitutions into the body and records, for every
// preview line, the raw offset it came from. A replaced line maps wholly to the
// reference that stood there, which is where its own text lives.
func joinPreview(body string, reps []previewReplace) (string, []int) {
	var b strings.Builder
	b.Grow(len(body) + 256)
	lines := []int{0}
	prev := 0
	for _, r := range reps {
		b.WriteString(body[prev:r.start])
		lines = appendPreviewLines(lines, body[prev:r.start], prev)
		b.WriteString(r.text)
		for range strings.Count(r.text, "\n") {
			lines = append(lines, r.start)
		}
		prev = r.end
	}
	b.WriteString(body[prev:])
	lines = appendPreviewLines(lines, body[prev:], prev)
	return b.String(), lines
}

// appendPreviewLines appends the raw offset of every line a run of unchanged
// source starts, counting line ends as previewLineStart does.
func appendPreviewLines(lines []int, run string, rawStart int) []int {
	for i := 0; i < len(run); i++ {
		switch run[i] {
		case '\n':
			lines = append(lines, rawStart+i+1)
		case '\r':
			if i+1 < len(run) && run[i+1] == '\n' {
				continue
			}
			lines = append(lines, rawStart+i+1)
		}
	}
	return lines
}

// onlyAttachmentOnLine reports whether a reference is the whole line, so a
// block can take its place without disturbing a sentence, list item or table.
func onlyAttachmentOnLine(body string, start, end int) bool {
	lineStart := strings.LastIndexAny(body[:start], "\r\n") + 1
	lineEnd := len(body)
	if i := strings.IndexAny(body[end:], "\r\n"); i >= 0 {
		lineEnd = end + i
	}
	return strings.TrimSpace(body[lineStart:start]) == "" && strings.TrimSpace(body[end:lineEnd]) == ""
}

func hasImageChild(in []parser.Inline) bool {
	return slices.ContainsFunc(in, func(child parser.Inline) bool {
		return child.Kind == parser.Image || child.Kind == parser.HTML
	})
}

func previewResourceID(ref string) (string, bool) {
	id, ok := strings.CutPrefix(ref, ":/")
	if !ok || len(id) != 32 {
		return "", false
	}
	_, err := hex.DecodeString(id)
	return id, err == nil
}

// Tokenize the original bytes so quoted attributes, comments and non-image
// tags retain their HTML meaning and the edit offsets stay exact.
func rewriteHTMLImages(source string, offset int, linked bool, replace func(int, int, string)) {
	z := html.NewTokenizer(strings.NewReader(source))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return
		}
		start := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data != "img" {
			continue
		}
		var src, alt, title string
		for _, attr := range tag.Attr {
			switch attr.Key {
			case "src":
				src = attr.Val
			case "alt":
				alt = attr.Val
			case "title":
				title = attr.Val
			}
		}
		if _, ok := previewResourceID(src); !ok {
			continue
		}
		if alt == "" {
			alt = title
		}
		image := "![" + markdownText(alt) + "](" + src + ")"
		if !linked {
			image = "[" + image + "](" + src + ")"
		}
		replace(start, offset, image)
	}
}

// attachmentPDFBlock rewrites a PDF link on its own line into a block so the
// rendered page and its page controls stay together, where the note put them.
func attachmentPDFBlock(ref, alt string) string {
	alt = markdownText(alt)
	if alt == "" {
		alt = "PDF"
	}
	return "```" + attachmentPDFFence + "\n" + ref + "\n" + alt + "\n```"
}

func markdownText(text string) string {
	return strings.TrimSpace(strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "\n", " ", "\r", " ").Replace(text))
}
