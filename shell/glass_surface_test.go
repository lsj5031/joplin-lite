package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func colorAtPoint(tt *ui.Tester, x, y float32) [3]uint8 {
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1280
	r, g, b, _ := img.RGBAAt(int(x*scale), int(y*scale)).RGBA()
	return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

func colorDistance(a, b [3]uint8) int {
	d := 0
	for i := range a {
		v := int(a[i]) - int(b[i])
		if v < 0 {
			v = -v
		}
		d += v
	}
	return d
}

// TestGlassSurfacesShareOneRecipe keeps the workspace on one surface language.
// The rail, note list, note card and search field paint the shared glass
// helper and edge, the palette tones stay apart in both themes, and the
// rendered list, card and search field do not collapse into one off-white.
func TestGlassSurfacesShareOneRecipe(t *testing.T) {
	design, err := os.ReadFile("design.go")
	if err != nil {
		t.Fatalf("read design.go: %v", err)
	}
	src := string(design)
	for _, want := range []string{
		"func glassSurface(p ui.Element, surface, tint ui.Color) ui.Element",
		"glass.Glass{Style: glass.Regular, Tint: glassTint(tint)}",
		"glassSurface(cardShell(p), glassRailTone, glassRailTint)",
		"glassSurface(cardShell(p), glassListTone, glassListTint)",
		"glassSurface(cardShell(p), glassCardTone, glassCardTint)",
		"fieldFill = glassFieldTint.Alpha(glassTintAmount)",
		"Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassWellTint)})",
		"glassSurface(p, glassRaisedTone, glassRaisedTint).Border(1, glassEdge).Radius(radiusControl)",
		"btn.Background(bg).Material(glass.Glass{Style: glass.Regular, Tint: glassTint(bg)})",
		"Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRailTint)})",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("design.go lost the shared glass recipe %q", want)
		}
	}
	for _, gone := range []string{"edgeRail", "edgeList", "edgeEditor"} {
		if strings.Contains(src, gone) {
			t.Errorf("design.go brought back the old per-pane edge %q", gone)
		}
	}

	registerFonts()
	app, _ := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Glass card", "A short body for the glass surface check.")
	app.reloadNotes()
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	for _, dark := range []bool{false, true} {
		app.dark = dark
		applyPalette(dark)
		app.settings.Dark = dark
		if glassListTone == glassCardTone || glassListTone == glassRailTone {
			t.Fatalf("dark=%v: glass surface tones are not separate: rail=%v list=%v card=%v",
				dark, glassRailTone, glassListTone, glassCardTone)
		}
		settle(tt)
		listPx := colorAtPoint(tt, 150, 500)
		cardPx := colorAtPoint(tt, 900, 400)
		searchPx := colorAtPoint(tt, 200, 75)
		if d := colorDistance(listPx, cardPx); d < 24 {
			t.Errorf("dark=%v: list %v and card %v are too close (distance %d)", dark, listPx, cardPx, d)
		}
		if d := colorDistance(listPx, searchPx); d < 24 {
			t.Errorf("dark=%v: list %v and search field %v are too close (distance %d)", dark, listPx, searchPx, d)
		}
	}
	applyPalette(false)
}
