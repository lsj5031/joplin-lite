package main

import (
	"bytes"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// testPDF returns a one-page PDF of a solid blue page, 200×100 points.
func testPDF(t *testing.T) []byte {
	t.Helper()
	content := "0 0 1 rg 0 0 200 100 re f\n"
	objects := []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]/Contents 4 0 R>>",
		fmt.Sprintf("<</Length %d>>stream\n%sendstream", len(content), content),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<</Size 5/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref)
	return b.Bytes()
}

func TestPDFPageRenders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blue.pdf")
	if err := os.WriteFile(path, testPDF(t), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	var renderer pdfRenderer
	src, err := renderer.page(f, info.Size())
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	// A 200×100 point page renders at twice the reading measure.
	if w, h := src.Size(); w != pdfPageWidth || h != pdfPageWidth/2 {
		t.Fatalf("page size = %dx%d, want %dx%d", w, h, pdfPageWidth, pdfPageWidth/2)
	}
}

func TestPreviewShowsJoplinHTMLImage(t *testing.T) {
	registerFonts()
	app, db := openNativeTestApp(t)
	id := "7d19c35c185943b290d8a21fad79305b"
	if err := db.CreateResource(&models.Resource{ID: id, Mime: "image/png", FileExtension: "png"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveResourceFile(id, noisyPNG(t, 677, 285, 3)); err != nil {
		t.Fatal(err)
	}
	body := "before\n\n<img width=\"677\" height=\"285\" src=\":/" + id + "\" alt=\"Paper sample\"/>\n\nafter"
	note := addTestNote(t, app.svc, "", "Clipper note", body)
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	if r, ok := waitForImage(t, tt, "Paper sample"); !ok || r.W <= 400 {
		t.Fatalf("clipper image did not paint: rect=%#v found=%v", r, ok)
	}
	if tt.HasText("<img") {
		t.Fatal("the raw <img> tag still shows as text")
	}
}

func TestPreviewShowsPDFAttachment(t *testing.T) {
	registerFonts()
	app, db := openNativeTestApp(t)
	id := "8e29d46d2960543ca9e9b32f2e81406c"
	if err := db.CreateResource(&models.Resource{ID: id, Title: "Field guide.pdf", Mime: "application/pdf", FileExtension: "pdf"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveResourceFile(id, testPDF(t)); err != nil {
		t.Fatal(err)
	}
	note := addTestNote(t, app.svc, "", "Reading list", "[Field guide](:/"+id+")")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	r, ok := waitForImage(t, tt, "Field guide")
	if !ok || r.W <= 400 {
		t.Fatalf("PDF attachment did not paint its page: rect=%#v found=%v", r, ok)
	}
	// The page is painted, not shown as its link text: its rectangle is the
	// blue page the test PDF fills.
	frame := tt.Image()
	blue := color.RGBA{0, 0, 255, 255}
	if got := color.RGBAModel.Convert(frame.At(int(r.X+r.W/2), int(r.Y+r.H/2))); got != blue {
		t.Fatalf("PDF page painted %v at its center, want %v", got, blue)
	}
}

// waitForImage renders frames until the image labelled label paints at its
// own size, rather than as the small placeholder shown while it loads.
func waitForImage(t *testing.T, tt *ui.Tester, label string) (ui.Rect, bool) {
	t.Helper()
	var last ui.Rect
	found := false
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if r, ok := tt.Find(label); ok && r.W > 0 {
			if r.W > 400 {
				return r, true
			}
			last, found = r, true
		}
		if time.Now().After(deadline) {
			return last, found
		}
		time.Sleep(10 * time.Millisecond)
	}
}
