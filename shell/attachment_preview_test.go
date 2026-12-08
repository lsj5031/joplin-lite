package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// addAttachment stores a resource with the given metadata and bytes, returning
// the reference a note writes for it.
func addAttachment(t *testing.T, app *nativeApp, id, title, mime, ext string, data []byte) string {
	t.Helper()
	if err := app.db.CreateResource(&models.Resource{ID: id, Title: title, Filename: title, Mime: mime, FileExtension: ext}); err != nil {
		t.Fatalf("CreateResource: %v", err)
	}
	if err := app.db.SaveResourceFile(id, data); err != nil {
		t.Fatalf("SaveResourceFile: %v", err)
	}
	return ":/" + id
}

// attachmentID is the resource id behind a note reference.
func attachmentID(t *testing.T, ref string) string {
	t.Helper()
	id, ok := previewResourceID(ref)
	if !ok {
		t.Fatalf("%q is not a resource reference", ref)
	}
	return id
}

func TestPreviewAttachmentCapsLinesAndSaysSo(t *testing.T) {
	app, _ := openNativeTestApp(t)
	var b strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "server.log", "text/plain", "log", []byte(b.String()))
	preview := app.previewAttachment(attachmentID(t, ref))
	if preview.kind != attachmentText {
		t.Fatalf("kind = %d, want a text block", preview.kind)
	}
	if got := strings.Count(preview.content, "\n"); got != attachmentTextMaxLines {
		t.Fatalf("block holds %d lines, want %d", got, attachmentTextMaxLines)
	}
	if strings.Contains(preview.content, "line 2999") {
		t.Fatal("block kept the end of a capped file")
	}
	if want := "Showing the first 2000 lines"; preview.note != want {
		t.Fatalf("note = %q, want %q", preview.note, want)
	}
}

func TestPreviewAttachmentCapsBytesAndSaysSo(t *testing.T) {
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "dump.txt", "text/plain", "txt", bytes.Repeat([]byte("x"), attachmentTextMaxBytes+4096))
	preview := app.previewAttachment(attachmentID(t, ref))
	if preview.kind != attachmentText {
		t.Fatalf("kind = %d, want a text block", preview.kind)
	}
	if len(preview.content) > attachmentTextMaxBytes {
		t.Fatalf("block holds %d bytes, want at most %d", len(preview.content), attachmentTextMaxBytes)
	}
	if want := "Showing the first 256 KB"; preview.note != want {
		t.Fatalf("note = %q, want %q", preview.note, want)
	}
}

func TestPreviewAttachmentBinaryTextFallsBackToLink(t *testing.T) {
	app, _ := openNativeTestApp(t)
	// A .txt whose bytes are a PNG: the name is not evidence enough.
	data := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01")
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "broken.txt", "text/plain", "txt", data)
	if preview := app.previewAttachment(attachmentID(t, ref)); preview.kind != attachmentLink {
		t.Fatalf("kind = %d, want the plain link", preview.kind)
	}
	note := addTestNote(t, app.svc, "", "Misnamed", "[broken.txt]("+ref+")")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if !tt.HasText("broken.txt") {
		t.Fatal("the fallback link is missing from the preview")
	}
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "PNG") {
		t.Fatal("the preview painted binary bytes")
	}
}

func TestPreviewAttachmentSniffsUnextendedText(t *testing.T) {
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "Makefile", "application/octet-stream", "", []byte("all:\n\tgo build ./...\n"))
	if preview := app.previewAttachment(attachmentID(t, ref)); preview.kind != attachmentText {
		t.Fatalf("kind = %d, want a text block from the bytes", preview.kind)
	}
}

func TestPreviewAttachmentMarkdownUsesTheNoteView(t *testing.T) {
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "guide.md", "text/markdown", "md", []byte("# Guide\n\nBody text.\n"))
	preview := app.previewAttachment(attachmentID(t, ref))
	if preview.kind != attachmentMarkdown || !strings.Contains(preview.content, "# Guide") {
		t.Fatalf("preview = %+v, want the Markdown view", preview)
	}
	src, _ := previewSource(parser.New(parser.Default), "See\n\n[guide.md]("+ref+")", app.previewAttachment)
	if !strings.Contains(src, "```joplin-md\n# Guide\n\nBody text.\n```") {
		t.Fatalf("preview source = %q, want a nested Markdown block", src)
	}
}

func TestPreviewAttachmentLeavesDeliberateTypesAlone(t *testing.T) {
	app, _ := openNativeTestApp(t)
	text := []byte("rm -rf /\n")
	for i, tc := range []struct{ title, mime, ext string }{
		{"install.sh", "application/x-sh", "sh"},
		{"page.html", "text/html", "html"},
		{"mail.eml", "message/rfc822", "eml"},
		{"Inter.ttf", "font/ttf", "ttf"},
		{"tool.exe", "application/octet-stream", "exe"},
	} {
		ref := addAttachment(t, app, fmt.Sprintf("%032d", i+1), tc.title, tc.mime, tc.ext, text)
		if preview := app.previewAttachment(attachmentID(t, ref)); preview.kind != attachmentLink {
			t.Errorf("%s: kind = %d, want the plain link", tc.title, preview.kind)
		}
	}
}

func TestPreviewAttachmentKeepsPDFAndImages(t *testing.T) {
	app, _ := openNativeTestApp(t)
	pdfRef := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "guide.pdf", "application/pdf", "pdf", testPDF(t))
	if preview := app.previewAttachment(attachmentID(t, pdfRef)); preview.kind != attachmentPDF {
		t.Fatalf("pdf kind = %d, want a page", preview.kind)
	}
	pngRef := addAttachment(t, app, "bbbbccccddddeeeeffff000011112222", "shot.png", "image/png", "png", noisyPNG(t, 40, 40, 2))
	if preview := app.previewAttachment(attachmentID(t, pngRef)); preview.kind != attachmentLink {
		t.Fatalf("png kind = %d, want the image path to keep it", preview.kind)
	}
}

func TestPreviewAttachmentEmptyFileIsLink(t *testing.T) {
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "empty.txt", "text/plain", "txt", nil)
	if preview := app.previewAttachment(attachmentID(t, ref)); preview.kind != attachmentLink {
		t.Fatalf("kind = %d, want the plain link", preview.kind)
	}
}

// TestPreviewShowsTextAttachmentBesidePDFAndImage pins the three paths together:
// a text block paints, and the PDF and image beside it still render.
func TestPreviewShowsTextAttachmentBesidePDFAndImage(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	textRef := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "server.log", "text/plain", "log", []byte("alpha line\nbeta line\n"))
	pdfRef := addAttachment(t, app, "bbbbccccddddeeeeffff000011112222", "Field guide.pdf", "application/pdf", "pdf", testPDF(t))
	imageRef := addAttachment(t, app, "ccccddddeeeeffff000011112222aaaa", "Paper sample.png", "image/png", "png", noisyPNG(t, 677, 285, 3))
	body := "[server.log](" + textRef + ")\n\n[Field guide](" + pdfRef + ")\n\n![Paper sample](" + imageRef + ")"
	note := addTestNote(t, app.svc, "", "Mixed attachments", body)
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"alpha line", "beta line"} {
		if !strings.Contains(text, want) {
			t.Fatalf("preview is missing %q:\n%s", want, text)
		}
	}
	if _, ok := waitForImage(t, tt, "Field guide"); !ok {
		t.Fatal("the PDF page did not paint beside the text block")
	}
	if _, ok := waitForImage(t, tt, "Paper sample"); !ok {
		t.Fatal("the image did not paint beside the text block")
	}
}
