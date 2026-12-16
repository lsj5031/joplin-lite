package main

import (
	"os"
	"strings"
	"testing"
)

// TestHomepageStaysSteadyOnSlowPhone checks the release label keeps its slot,
// every focus stop gets the accent ring, and the lower screenshots wait until
// the reader scrolls to them.
func TestHomepageStaysSteadyOnSlowPhone(t *testing.T) {
	html, err := os.ReadFile("site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile("site/style.css")
	if err != nil {
		t.Fatal(err)
	}
	page, style := string(html), string(css)
	for _, want := range []string{
		`loading="lazy" decoding="async"`,
		`requestIdleCallback(ask, { timeout: 2000 })`,
		`window.addEventListener("load", later)`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the homepage is missing %s", want)
		}
	}
	for _, want := range []string{
		`:focus-visible {`,
		`outline: 2px solid var(--accent);`,
		`.download > span { white-space: nowrap; }`,
		`min-width: 6ch;`,
	} {
		if !strings.Contains(style, want) {
			t.Errorf("the homepage style is missing %s", want)
		}
	}
}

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
