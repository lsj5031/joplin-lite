package main

import (
	"encoding/hex"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"
)

// previewSource rewrites resource references for display. Each replacement stays
// on its original line so task clicks still address the same line in the note.
func previewSource(doc *parser.Document, body string, isPDF func(id string) bool) string {
	if !strings.Contains(body, ":/") {
		return body
	}
	doc.Set(body)
	var result strings.Builder
	prev := 0
	replace := func(start, end int, text string) {
		if strings.ContainsAny(body[start:end], "\r\n") {
			return
		}
		result.WriteString(body[prev:start])
		result.WriteString(text)
		prev = end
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
				if k == 0 && n.Next == len(in) && previewPDF(n.Dest, isPDF) && !slices.ContainsFunc(in[1:], func(child parser.Inline) bool {
					return child.Kind == parser.Image || child.Kind == parser.HTML
				}) {
					label := markdownText(parser.PlainText(in[1:]))
					replace(n.Start, n.End, "[!["+label+"]("+n.Dest+")]("+n.Dest+")")
					k = n.Next - 1
				}
			case parser.Image:
				if k >= linkEnd && previewPDF(n.Dest, isPDF) {
					replace(n.Start, n.End, "["+body[n.Start:n.End]+"]("+n.Dest+")")
				}
				k = n.Next - 1
			case parser.HTML:
				rewriteHTMLImages(body[n.Start:n.End], n.Start, k < linkEnd, replace)
			}
		}
	}
	if prev == 0 {
		return body
	}
	result.WriteString(body[prev:])
	return result.String()
}

func previewResourceID(ref string) (string, bool) {
	id, ok := strings.CutPrefix(ref, ":/")
	if !ok || len(id) != 32 {
		return "", false
	}
	_, err := hex.DecodeString(id)
	return id, err == nil
}

func previewPDF(ref string, isPDF func(string) bool) bool {
	id, ok := previewResourceID(ref)
	return ok && isPDF(id)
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

func markdownText(text string) string {
	return strings.TrimSpace(strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "\n", " ", "\r", " ").Replace(text))
}
