package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestPreviewDrawsInlineImages covers the shapes a clipped note writes beyond
// figures of their own: a bitmap within a sentence, an SVG emoji within one,
// and an avatar within a link that also holds its author's name. All paint as
// images instead of showing their description as text, and the avatar keeps
// its link.
func TestPreviewDrawsInlineImages(t *testing.T) {
	registerFonts()
	red := color.RGBA{220, 40, 60, 255}
	magenta := color.RGBA{255, 0, 255, 255}
	green := color.RGBA{30, 160, 90, 255}
	body := "Text before ![Red inline](" + imageDataURL(t, red) + ") and after, with ![Magenta emoji](" + svgDataURL(t, magenta) + ") in it.\n\n" +
		"[Author name\n\\\n![Green avatar](" + imageDataURL(t, green) + ")](https://example.com/profile)\n\n" +
		"[@author](/author)"

	tt := ui.NewTester(imagePreviewApp(t, body).previewContent, 900, 600)
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if countColor(tt.Image(), red) >= 100 && countColor(tt.Image(), green) >= 100 && countColor(tt.Image(), magenta) >= 100 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("inline images did not paint: red=%d green=%d magenta=%d text=%.160q",
				countColor(tt.Image(), red), countColor(tt.Image(), green), countColor(tt.Image(), magenta), body)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, alt := range []string{"[Red inline]", "[Magenta emoji]", "[Green avatar]"} {
		if tt.HasText(alt) {
			t.Errorf("%s still shows as text after its image painted", alt)
		}
	}
	// An image inside a link is drawn by the paragraph, not an element of
	// its own, so click where it painted.
	x, y, ok := colorPoint(tt.Image(), green)
	if !ok {
		t.Fatal("cannot find the painted avatar")
	}
	tt.ClickAt(float32(x+2), float32(y+2))
	tt.Frame()
	if opened := tt.OpenedURLs(); len(opened) != 1 || opened[0] != "https://example.com/profile" {
		t.Fatalf("clicking the avatar opened %q, want the author's link", opened)
	}
}

// imagePreviewApp builds the native preview over body, decoding the images it
// embeds as the app does.
func imagePreviewApp(t *testing.T, body string) *nativeApp {
	t.Helper()
	return &nativeApp{body: body, md: &markdown.Options{LoadImage: func(ref string) (ui.ImageSource, error) {
		mime, data, err := decodeImageDataURL(ref)
		if err != nil {
			return nil, err
		}
		return decodeImageData(data, mime)
	}}}
}

func imageDataURL(t *testing.T, c color.Color) string {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(picture, picture.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
}

func svgDataURL(t *testing.T, c color.RGBA) string {
	t.Helper()
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 36 36"><rect width="36" height="36" fill="#%02x%02x%02x"/></svg>`, c.R, c.G, c.B)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

// countColor counts the pixels of img drawn in want.
func countColor(img *image.RGBA, want color.RGBA) int {
	n := 0
	forEachPixel(img, func(x, y int) bool {
		if isColor(img.At(x, y), want) {
			n++
		}
		return true
	})
	return n
}

// colorPoint returns where img first draws want, to click what has no
// element of its own: an image drawn by a paragraph's text.
func colorPoint(img *image.RGBA, want color.RGBA) (int, int, bool) {
	var px, py int
	found := false
	forEachPixel(img, func(x, y int) bool {
		if isColor(img.At(x, y), want) {
			px, py, found = x, y, true
			return false
		}
		return true
	})
	return px, py, found
}

func forEachPixel(img *image.RGBA, fn func(x, y int) bool) {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if !fn(x, y) {
				return
			}
		}
	}
}

func isColor(c color.Color, want color.RGBA) bool {
	r, g, b, a := c.RGBA()
	return a != 0 && uint8(r>>8) == want.R && uint8(g>>8) == want.G && uint8(b>>8) == want.B
}
