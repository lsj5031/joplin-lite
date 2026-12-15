package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// noAttachments resolves every reference to the plain link it renders today.
func noAttachments(string) attachmentPreview { return attachmentPreview{} }

// pdfAttachments resolves the ids in pdf to a page.
func pdfAttachments(pdf map[string]bool) func(string) attachmentPreview {
	return func(id string) attachmentPreview {
		if pdf[id] {
			return attachmentPreview{kind: attachmentPDF}
		}
		return attachmentPreview{}
	}
}

func TestPreviewSourceRewritesJoplinImages(t *testing.T) {
	id := "aaaabbbbccccddddeeeeffff00001111"
	doc := parser.New(parser.Default)
	// The web clipper writes images with and without alt text.
	src, _ := previewSource(doc, "before\n\n<img width=\"677\" height=\"285\" src=\":/"+id+"\"/>\n\nafter", noAttachments)
	want := "before\n\n[![](:/" + id + ")](:/" + id + ")\n\nafter"
	if src != want {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
	src, _ = previewSource(doc, "before\n\n<img width=\"677\" height=\"285\" src=\":/"+id+"\" alt=\"Shot\"/>\n\nafter", noAttachments)
	want = "before\n\n[![Shot](:/" + id + ")](:/" + id + ")\n\nafter"
	if src != want {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
}

func TestPreviewSourceKeepsCodeAndText(t *testing.T) {
	body := "```html\n<img src=\":/aaaabbbbccccddddeeeeffff00001111\"/>\n```\n\nUse <img src=\":/unknown\"/> in text."
	src, _ := previewSource(parser.New(parser.Default), body, noAttachments)
	if src != body {
		t.Fatalf("preview source = %q, want it unchanged", src)
	}
	if n := strings.Count(src, "<img"); n != 2 {
		t.Fatalf("kept %d <img> tags, want the code and the unknown resource", n)
	}
}

func TestPreviewSourceWrapsImageInSelfLink(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	const ref = ":/" + id
	images := func(string) attachmentPreview { return attachmentPreview{kind: attachmentImage} }
	got, _ := previewSource(parser.New(parser.Default), "Shot\n\n![Paper]("+ref+")", images)
	want := "Shot\n\n[![Paper](" + ref + ")](" + ref + ")"
	if got != want {
		t.Fatalf("preview source = %q, want %q", got, want)
	}
	// A linked image keeps the author's destination.
	kept := "[![Paper](" + ref + ")](elsewhere)"
	if got, _ := previewSource(parser.New(parser.Default), kept, images); got != kept {
		t.Fatalf("linked image changed: %q", got)
	}
}

func TestPreviewSourceShowsPDFLinkAsPage(t *testing.T) {
	id := "aaaabbbbccccddddeeeeffff00001111"
	body := "Reading\n\n[Field guide](:/" + id + ")\n\nDone"
	pdf := map[string]bool{id: true}
	src, _ := previewSource(parser.New(parser.Default), body, pdfAttachments(pdf))
	want := "Reading\n\n```joplin-pdf\n:/" + id + "\nField guide\n```\n\nDone"
	if src != want {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
	// A link to anything else keeps its text.
	other, _ := previewSource(parser.New(parser.Default), body, noAttachments)
	if other != body {
		t.Fatalf("preview source = %q, want the link left alone", other)
	}
}

func TestPreviewSourceNestedAttachments(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	const ref = ":/" + id
	const tag = `<IMG alt="Guide" src="` + ref + `">`
	const image = "![Guide](" + ref + ")"
	const figure = "[" + image + "](" + ref + ")"
	for _, tc := range []struct{ source, want string }{
		{"- " + tag, "- " + figure},
		{"> - [Guide](" + ref + ")", "> - " + figure},
		{"**see " + tag + "**", "**see " + figure + "**"},
		{"[" + tag + "](elsewhere)", "[" + image + "](elsewhere)"},
		{image, figure},
		{"![Guide]( " + ref + " )", "[![Guide]( " + ref + " )](" + ref + ")"},
		{figure, figure},
		{"[" + image + "](elsewhere)", "[" + image + "](elsewhere)"},
		{`see <span src="` + ref + `">text</span> ` + tag, `see <span src="` + ref + `">text</span> ` + figure},
		{"- `" + tag + "`", "- `" + tag + "`"},
	} {
		if got, _ := previewSource(parser.New(parser.Default), tc.source, pdfAttachments(map[string]bool{id: true})); got != tc.want {
			t.Errorf("source %q: got %q, want %q", tc.source, got, tc.want)
		}
	}
}

func TestPreviewSourceShowsTextAttachmentAsBlock(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	text := attachmentPreview{kind: attachmentText, content: "alpha line\nbeta line\n", lang: "log", title: "server.log"}
	body := "Notes\n\n[server.log](:/" + id + ")\n\nDone"
	src, lines := previewSource(parser.New(parser.Default), body, func(string) attachmentPreview { return text })
	if !strings.Contains(src, "```log\nalpha line\nbeta line\n```") {
		t.Fatalf("preview source = %q, want the text in a fenced block", src)
	}
	if len(lines) != strings.Count(src, "\n")+1 {
		t.Fatalf("line map has %d entries for %d preview lines", len(lines), strings.Count(src, "\n")+1)
	}
	if got, want := src, "Notes\n\n\n```log\nalpha line\nbeta line\n```\n\n[server.log](:/"+id+")\n\n\nDone"; got != want {
		t.Fatalf("preview source = %q, want %q", got, want)
	}
}

func TestPreviewSourceTextAttachmentKeepsTaskLines(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	text := attachmentPreview{kind: attachmentText, content: "one\ntwo\nthree\n"}
	body := "- [ ] before\n\n[notes.txt](:/" + id + ")\n\n- [x] after"
	src, lines := previewSource(parser.New(parser.Default), body, func(string) attachmentPreview { return text })
	if len(lines) != strings.Count(src, "\n")+1 {
		t.Fatalf("line map has %d entries for %d preview lines", len(lines), strings.Count(src, "\n")+1)
	}
	// The task after the block must still map back to its own raw line.
	at := strings.Index(src, "- [x] after")
	if at < 0 {
		t.Fatalf("preview source lost the trailing task: %q", src)
	}
	if got, want := previewSourceOffset(body, src, at, lines), strings.Index(body, "- [x] after"); got != want {
		t.Fatalf("task offset = %d, want %d", got, want)
	}
	// A marker inside the block names the link line, where no task is.
	inside := strings.Index(src, "two")
	if got := previewSourceOffset(body, src, inside, lines); got != strings.Index(body, "[notes.txt]") {
		t.Fatalf("block offset = %d, want the reference at %d", got, strings.Index(body, "[notes.txt]"))
	}
}

func TestPreviewSourceTextAttachmentStaysLinkInProse(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	text := attachmentPreview{kind: attachmentText, content: "alpha\n"}
	for _, body := range []string{
		"see [server.log](:/" + id + ") here\n",
		"- item [server.log](:/" + id + ")\n",
		"| a | [server.log](:/" + id + ") |\n",
	} {
		if got, _ := previewSource(parser.New(parser.Default), body, func(string) attachmentPreview { return text }); got != body {
			t.Errorf("source %q: got %q, want the link left alone", body, got)
		}
	}
}

func TestPreviewSourceShowsTextAttachmentImageAsBlock(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	text := attachmentPreview{kind: attachmentText, content: "alpha\n"}
	body := "![server.log](:/" + id + ")"
	src, _ := previewSource(parser.New(parser.Default), body, func(string) attachmentPreview { return text })
	if !strings.Contains(src, "```\nalpha\n```") {
		t.Fatalf("preview source = %q, want the text resource's block", src)
	}
}

func TestPreviewSourceFencesLongerThanContentBackticks(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	text := attachmentPreview{kind: attachmentMarkdown, content: "```go\nfunc main() {}\n```\n"}
	src, _ := previewSource(parser.New(parser.Default), "[guide.md](:/"+id+")", func(string) attachmentPreview { return text })
	if !strings.Contains(src, "````joplin-md\n```go\nfunc main() {}\n```\n````") {
		t.Fatalf("preview source = %q, want a fence longer than the content's", src)
	}
}

func TestPreviewSourceBlockNamesWhatItOmits(t *testing.T) {
	const id = "aaaabbbbccccddddeeeeffff00001111"
	text := attachmentPreview{kind: attachmentText, content: "alpha\n", title: "big.log", note: "Showing the first 2000 lines"}
	src, _ := previewSource(parser.New(parser.Default), "[big.log](:/"+id+")", func(string) attachmentPreview { return text })
	want := "[Showing the first 2000 lines — big.log](:/" + id + ")"
	if !strings.Contains(src, want) {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
}
