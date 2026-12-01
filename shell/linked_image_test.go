package main

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPreviewDrawsLinkedImage follows the clipped-note shape that hid every
// body figure: a paragraph of a data-URL image wrapped in a link. It shows as
// the image, not as its description, and clicking it opens the link.
func TestPreviewDrawsLinkedImage(t *testing.T) {
	registerFonts()
	red := color.RGBA{220, 40, 60, 255}
	dataURL := imageDataURL(t, red)
	body := "[![Linked image](" + dataURL + ")](https://example.com)\n\n" +
		"- [![List image](" + dataURL + ")](https://example.com/list)"

	tester := ui.NewTester(imagePreviewApp(t, body).previewContent, 900, 600)
	opened := 0
	for _, shot := range []struct{ label, link string }{
		{"Linked image", "https://example.com"},
		{"List image", "https://example.com/list"},
	} {
		deadline := time.Now().Add(5 * time.Second)
		painted := false
		for !painted {
			tester.Frame()
			if r, ok := tester.Find(shot.label); ok && r.W >= 60 && r.H >= 60 {
				got := color.RGBAModel.Convert(tester.Image().At(int(r.X+r.W/2), int(r.Y+r.H/2)))
				painted = got == red
			}
			if !painted && time.Now().After(deadline) {
				t.Fatalf("%s did not paint: %.160q", shot.label, body)
			}
			if !painted {
				time.Sleep(10 * time.Millisecond)
			}
		}
		r, _ := tester.Find(shot.label)
		tester.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tester.Frame()
		urls := tester.OpenedURLs()
		if len(urls) != opened+1 || urls[opened] != shot.link {
			t.Fatalf("clicking %s opened %q, want %s", shot.label, urls, shot.link)
		}
		opened++
	}
}
