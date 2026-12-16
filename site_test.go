package main

import (
	"os"
	"strings"
	"testing"
)

// TestHomepageShowsPromoFilmAboveDemo checks the fframes promo is the first
// film on the page, above the older demo, and that every asset it names is
// present and not empty.
func TestHomepageShowsPromoFilmAboveDemo(t *testing.T) {
	html, err := os.ReadFile("site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(html)
	promo := strings.Index(page, `class="demo promo"`)
	demo := strings.Index(page, `class="demo"`)
	if promo < 0 {
		t.Fatal("the promo film is missing")
	}
	if demo < 0 || promo > demo {
		t.Fatal("the promo film is not above the demo")
	}
	for _, want := range []string{
		`poster="img/promo-poster.webp"`,
		`src="promo.webm"`,
		`src="promo.mp4"`,
		`src="promo.vtt"`,
		`aria-label="Promo film for Joplin Lite`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the promo film is missing %s", want)
		}
	}
	for _, path := range []string{
		"site/promo.mp4",
		"site/promo.webm",
		"site/promo.vtt",
		"site/img/promo-poster.webp",
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("%s is empty", path)
		}
	}
}
