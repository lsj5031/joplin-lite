package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// lectureBytes stands in for an audio file: an MP3 header, which the row shows
// without decoding anything.
var lectureBytes = []byte("ID3\x03\x00\x00\x00\x00\x00\x00\xff\xfb")

// addAttachment stores a resource with the given metadata and bytes, returning
// the reference a note writes for it.
func addAttachment(t *testing.T, app *nativeApp, id, title, mime, ext string, data []byte) string {
	t.Helper()
	if err := app.db.CreateResource(&models.Resource{ID: id, Title: title, Filename: title, Mime: mime, FileExtension: ext, Size: int64(len(data))}); err != nil {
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

func TestPreviewAttachmentUTF8Boundary(t *testing.T) {
	app, _ := openNativeTestApp(t)
	prefix := strings.Repeat("a", attachmentTextMaxBytes-1)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "unicode.txt", "text/plain", "txt", []byte(prefix+"語"))
	id := attachmentID(t, ref)
	if got := app.previewAttachment(id); got.content != prefix || got.note == "" {
		t.Fatalf("capped preview has %d bytes, notice %q", len(got.content), got.note)
	}
	for _, invalid := range []string{"abc\xe8", "abc\xff"} {
		if err := app.db.SaveResourceFile(id, []byte(invalid)); err != nil {
			t.Fatal(err)
		}
		if got := app.previewAttachment(id); got.kind != attachmentLink {
			t.Errorf("invalid UTF-8 at EOF rendered as kind %d", got.kind)
		}
	}
}

func TestPreviewAdjacentAttachmentsRefreshAfterSync(t *testing.T) {
	app, _ := openNativeTestApp(t)
	const id = "aaaabbbbccccddddeeeeffff00001111"
	audio := addAttachment(t, app, "bbbbccccddddeeeeffff000011112222", "Lecture.mp3", "audio/mpeg", "mp3", lectureBytes)
	note := addTestNote(t, app.svc, "", "Adjacent", "")
	app.showNote(note.ID)
	app.insertAttachmentRefs([]string{"[notes.txt](:/" + id + ")", "[Lecture.mp3](" + audio + ")"})
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "Open Lecture.mp3"); !ok {
		t.Fatal("the adjacent audio link did not render its Open button")
	}
	addAttachment(t, app, id, "notes.txt", "text/plain", "txt", []byte("first delivery"))
	app.refreshAfterSync()
	tt.Frame()
	if !tt.HasText("first delivery") || !tt.HasText("notes.txt") {
		t.Fatal("the synced text and its filename link did not appear")
	}
	if err := app.db.SaveResourceFile(id, []byte("second delivery")); err != nil {
		t.Fatal(err)
	}
	app.refreshAfterSync()
	tt.Frame()
	if !tt.HasText("second delivery") || tt.HasText("first delivery") {
		t.Fatal("the open note did not refresh the replaced blob")
	}
}

func TestPreviewMarkdownAttachmentKeepsLoadedImage(t *testing.T) {
	app, _ := openNativeTestApp(t)
	image := addAttachment(t, app, "bbbbccccddddeeeeffff000011112222", "sample.png", "image/png", "png", noisyPNG(t, 677, 285, 3))
	md := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "guide.md", "text/markdown", "md", []byte("![Sample]("+image+")"))
	note := addTestNote(t, app.svc, "", "Guide", "[guide.md]("+md+")")
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	if r, ok := waitForImage(t, tt, "Sample"); !ok || r.W <= 400 {
		t.Fatalf("nested image did not load: %v", r)
	}
	tt.Frame()
	if r, ok := tt.Find("Sample"); !ok || r.W <= 400 {
		t.Fatalf("nested image lost on next frame: %v", r)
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
	if preview := app.previewAttachment(attachmentID(t, pngRef)); preview.kind != attachmentImage {
		t.Fatalf("png kind = %d, want the clickable image path", preview.kind)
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
	// The image is the last block. At 1280x800 it sits below the PDF page,
	// so scroll the preview to its end before checking the image's real size.
	tt.Scroll(1000, 700, 0, 2000)
	tt.Frame()
	img, ok := waitForImage(t, tt, "Paper sample")
	if !ok || img.H < 100 {
		t.Fatalf("the image did not paint beside the text and PDF blocks: %+v", img)
	}
}

func TestPreviewAttachmentUnsupportedTypeGetsARow(t *testing.T) {
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "Lecture.mp3", "audio/mpeg", "mp3", lectureBytes)
	preview := app.previewAttachment(attachmentID(t, ref))
	if preview.kind != attachmentRow {
		t.Fatalf("kind = %d, want a file row", preview.kind)
	}
	if preview.title != "Lecture.mp3" {
		t.Fatalf("title = %q, want the file name", preview.title)
	}
	if preview.size != int64(len(lectureBytes)) {
		t.Fatalf("size = %d, want the resource size %d", preview.size, len(lectureBytes))
	}
	if preview.icon != iconMusic {
		t.Fatal("audio should carry the music glyph")
	}
}

func TestPreviewAttachmentRowIconFamilies(t *testing.T) {
	for ext, want := range map[string]*ui.SVG{
		"mp3":  iconMusic,
		"mp4":  iconFilm,
		"zip":  iconArchive,
		"docx": iconDocWord,
		"xlsx": iconDocSheet,
		"pptx": iconDocSlides,
		"epub": iconBook,
		"bin":  iconFile,
	} {
		if got := attachmentIcon(ext); got != want {
			t.Errorf("icon for %q is not its family glyph", ext)
		}
	}
}

func TestPreviewAttachmentRowsShowHumanSizes(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	small := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00000001", "Small.bin", "application/octet-stream", "bin", bytes.Repeat([]byte("x"), 512))
	medium := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00000002", "Medium.bin", "application/octet-stream", "bin", bytes.Repeat([]byte("y"), 2048))
	note := addTestNote(t, app.svc, "", "Sizes", "[Small.bin]("+small+")\n\n[Medium.bin]("+medium+")")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"Small.bin", "512 B", "Medium.bin", "2 KB"} {
		if !strings.Contains(text, want) {
			t.Fatalf("attachment row is missing %q:\n%s", want, text)
		}
	}
}

func TestPreviewAttachmentRowDrawsNameSizeAndActions(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "Lecture.mp3", "audio/mpeg", "mp3", lectureBytes)
	note := addTestNote(t, app.svc, "", "Audio", "Listen\n\n[Lecture.mp3]("+ref+")")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"Lecture.mp3", formatAttachmentSize(int64(len(lectureBytes))), "Open", "Save as"} {
		if !strings.Contains(text, want) {
			t.Fatalf("row is missing %q:\n%s", want, text)
		}
	}
}

func TestSaveAttachmentAsCopiesTheBytes(t *testing.T) {
	app, _ := openNativeTestApp(t)
	data := []byte("ID3 synthetic audio bytes")
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "Lecture.mp3", "audio/mpeg", "mp3", data)
	dest := filepath.Join(t.TempDir(), "copy.mp3")
	app.pickAttachmentSavePath = func(name string) (string, error) {
		if name != "Lecture.mp3" {
			t.Errorf("suggested name = %q, want the file name", name)
		}
		return dest, nil
	}
	app.saveAttachmentAs(attachmentID(t, ref))
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.ReadFile(dest)
		if err == nil && bytes.Equal(got, data) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the saved copy was not written: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSaveAttachmentAsCancelWritesNothing(t *testing.T) {
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "Lecture.mp3", "audio/mpeg", "mp3", []byte("ID3"))
	app.pickAttachmentSavePath = func(string) (string, error) { return "", nil }
	app.saveAttachmentAs(attachmentID(t, ref))
	time.Sleep(50 * time.Millisecond)
	if app.saveErr != "" {
		t.Fatalf("a cancelled save reported %q", app.saveErr)
	}
}

func TestFailedAttachmentCopyPreservesDestination(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "existing")
	if err := os.WriteFile(dst, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory can be opened but cannot be copied as file contents.
	if err := copyAttachmentFile(dir, dst); err == nil {
		t.Fatal("copy from a directory succeeded")
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "original" {
		t.Fatalf("destination after failed copy: %q, %v", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("unexpected files after failed copy: %v, %v", entries, err)
	}
}

// TestPreviewPlainTextAttachmentGetsTextLabel checks a plain .txt block is
// labelled "text" in its header, not left with an empty language.
func TestPreviewPlainTextAttachmentGetsTextLabel(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "notes.txt", "text/plain", "txt", []byte("alpha line\nbeta line\n"))
	preview := app.previewAttachment(attachmentID(t, ref))
	if preview.lang != "text" {
		t.Fatalf("lang = %q, want text", preview.lang)
	}
	note := addTestNote(t, app.svc, "", "Plain", "[notes.txt]("+ref+")")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(text, "text") || !strings.Contains(text, "Copy") {
		t.Fatalf("the rendered block has no text header or Copy action:\n%s", text)
	}
}

// TestPreviewShowsTheCapInTheRenderedNote checks the cap reaches the screen: a
// capped log paints its first line and the note that says the rest is cut.
func TestPreviewShowsTheCapInTheRenderedNote(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	var b strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&b, "entry %d\n", i)
	}
	ref := addAttachment(t, app, "aaaabbbbccccddddeeeeffff00001111", "server.log", "text/plain", "log", []byte(b.String()))
	note := addTestNote(t, app.svc, "", "Capped", "[server.log]("+ref+")")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(text, "entry 0") {
		t.Fatalf("the capped block is missing its first line:\n%s", text)
	}
	if !strings.Contains(text, "Showing the first 2000 lines") {
		t.Fatalf("the capped block does not say it was cut:\n%s", text)
	}
}
