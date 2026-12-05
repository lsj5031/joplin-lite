package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestPreviewSourceRewritesJoplinImages(t *testing.T) {
	id := "aaaabbbbccccddddeeeeffff00001111"
	doc := parser.New(parser.Default)
	// The web clipper writes images with and without alt text.
	src := previewSource(doc, "before\n\n<img width=\"677\" height=\"285\" src=\":/"+id+"\"/>\n\nafter", func(string) bool { return false })
	want := "before\n\n[![](:/" + id + ")](:/" + id + ")\n\nafter"
	if src != want {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
	src = previewSource(doc, "before\n\n<img width=\"677\" height=\"285\" src=\":/"+id+"\" alt=\"Shot\"/>\n\nafter", func(string) bool { return false })
	want = "before\n\n[![Shot](:/" + id + ")](:/" + id + ")\n\nafter"
	if src != want {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
}

func TestPreviewSourceKeepsCodeAndText(t *testing.T) {
	body := "```html\n<img src=\":/aaaabbbbccccddddeeeeffff00001111\"/>\n```\n\nUse <img src=\":/unknown\"/> in text."
	src := previewSource(parser.New(parser.Default), body, func(string) bool { return false })
	if src != body {
		t.Fatalf("preview source = %q, want it unchanged", src)
	}
	if n := strings.Count(src, "<img"); n != 2 {
		t.Fatalf("kept %d <img> tags, want the code and the unknown resource", n)
	}
}

func TestPreviewSourceShowsPDFLinkAsPage(t *testing.T) {
	id := "aaaabbbbccccddddeeeeffff00001111"
	body := "Reading\n\n[Field guide](:/" + id + ")\n\nDone"
	pdf := map[string]bool{id: true}
	src := previewSource(parser.New(parser.Default), body, func(got string) bool { return pdf[got] })
	want := "Reading\n\n[![Field guide](:/" + id + ")](:/" + id + ")\n\nDone"
	if src != want {
		t.Fatalf("preview source = %q, want %q", src, want)
	}
	// A link to anything else keeps its text.
	other := previewSource(parser.New(parser.Default), body, func(string) bool { return false })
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
		if got := previewSource(parser.New(parser.Default), tc.source, func(s string) bool { return s == id }); got != tc.want {
			t.Errorf("source %q: got %q, want %q", tc.source, got, tc.want)
		}
	}
}
