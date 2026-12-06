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
func testPDF(t *testing.T, extraColors ...string) []byte {
	t.Helper()
	objects := []string{"<</Type/Catalog/Pages 2 0 R>>", ""}
	var kids bytes.Buffer
	for _, rgb := range append([]string{"0 0 1"}, extraColors...) {
		page := len(objects) + 1
		fmt.Fprintf(&kids, "%d 0 R ", page)
		content := rgb + " rg 0 0 200 100 re f\n"
		objects = append(objects, fmt.Sprintf("<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]/Contents %d 0 R>>", page+1), fmt.Sprintf("<</Length %d>>stream\n%sendstream", len(content), content))
	}
	objects[1] = fmt.Sprintf("<</Type/Pages/Kids[%s]/Count %d>>", kids.String(), 1+len(extraColors))
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func TestPDFPageRenders(t *testing.T) {
	checkPDFPageRenders(t)
}

func TestPDFPageRendersWithoutUsableStdio(t *testing.T) {
	// A Windows GUI launch can leave both output handles unusable. A closed
	// file makes Stat fail on every platform, including the Linux CI runner.
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = closed, closed
	defer func() { os.Stdout, os.Stderr = stdout, stderr }()
	checkPDFPageRenders(t)
}

func checkPDFPageRenders(t *testing.T) {
	t.Helper()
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
	src, pages, err := renderer.page(f, info.Size(), 0)
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	// A 200×100 point page renders at twice the reading measure.
	if w, h := src.Size(); pages != 1 || w != pdfPageWidth || h != pdfPageWidth/2 {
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
	if err := db.SaveResourceFile(id, testPDF(t, "1 0 0")); err != nil {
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
	for _, turn := range []struct {
		button, status, disabled string
		color                    color.RGBA
	}{
		{"Next page of Field guide.pdf", "Page 2 of 2", "Next page of Field guide.pdf", color.RGBA{255, 0, 0, 255}},
		{"Previous page of Field guide.pdf", "Page 1 of 2", "Previous page of Field guide.pdf", blue},
	} {
		click(t, tt, turn.button)
		r, ok := waitForImage(t, tt, "Field guide")
		if !ok || !tt.HasText(turn.status) || tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2)) != turn.color {
			t.Fatalf("%s did not display %s", turn.button, turn.status)
		}
		if b, ok := tt.AccessByRole(ui.RoleButton, turn.disabled); !ok || !b.Disabled {
			t.Fatalf("%s should be disabled", turn.disabled)
		}
	}
	if app.body != note.Body || app.dirty {
		t.Fatal("page navigation changed the note")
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
