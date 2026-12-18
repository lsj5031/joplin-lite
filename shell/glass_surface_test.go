package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const (
	// glassSeparationMin is the summed RGB distance that keeps the note list
	// apart from the card and the search field in both themes.
	glassSeparationMin = 24
	// Dark pane fills stay near kero's charcoal and neutral: the pane ceiling
	// and the field ceiling keep the glass shader's lift from turning them
	// gray-green again, and greenExcess caps any leftover green cast.
	darkPaneMaxChannel = 0x34
	darkFieldMaxChannel = 0x3A
	glassGreenExcess   = 2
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
		"func glassPaneSurface(p ui.Element, surface, tint ui.Color) ui.Element",
		"glass.Glass{Style: glass.Regular, Tint: glassTint(tint), Clarity: glassPaneClarity}",
		"glassPaneSurface(cardShell(p), glassRailTone, glassRailTint)",
		"glassPaneSurface(cardShell(p), glassListTone, glassListTint)",
		"glassPaneSurface(cardShell(p), glassCardTone, glassCardTint)",
		"fieldFill = glassFieldTint.Alpha(glassTintAmount)",
		"Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassWellTint)})",
		"func floatingSurface(p ui.Element) ui.Element",
		"p.Shadow(0, 14, 34, -6, glassShadow)",
		"func glassBanner(p ui.Element) ui.Element",
		"glassSurface(p, glassRaisedTone, glassRaisedTint).Radius(radiusControl).NoShadow()",
		"func errorBanner(p ui.Element) ui.Element",
		"glassSurface(p, errorSurface, errorSurface).Radius(radiusControl).NoShadow()",
		"func arcGlassFinish(p ui.Element, radius float32) ui.Element",
		"BorderLinearGradient(glassRimGradient())",
		"painter.FillGradient(r, glassSheenGradient(), radius)",
		"Angle: 145",
		"Angle: 135",
		"btn.Background(bg).Material(glass.Glass{Style: glass.Regular, Tint: tint, Interactive: true})",
		"func metaPillGroup(c *ui.Context, key string) ui.Element",
		"return ui.Row(c.Key(key)).AlignItems(ui.Center).Gap(space2)",
		"metaPillRadius = metaPillHeight / 2",
		"p.FillRadii(r, radii, g.shown)",
		"glass.ScrollEdge{",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("design.go lost the shared glass recipe %q", want)
		}
	}
	for _, gone := range []string{"edgeRail", "edgeList", "edgeEditor", "glass.NewGroup("} {
		if strings.Contains(src, gone) {
			t.Errorf("design.go brought back the old per-pane edge %q", gone)
		}
	}
	for _, gone := range []string{".Border(1, glassEdge)", ".Border(1, fieldEdge)", "glass.Glass{Style: glass.Regular, Tint: g.shown}", "applyRaisedShadow", "applyFloatingShadow"} {
		if strings.Contains(src, gone) {
			t.Errorf("design.go brought back a legacy glass border/shadow %q", gone)
		}
	}
	// ArcMD keeps ONE floating shadow recipe in the design: no second stacked
	// shadow token on glass layers.
	if strings.Count(src, "p.Shadow(0, 14, 34, -6, glassShadow)") != 1 {
		t.Error("floatingSurface must paint the single ArcMD (0,14,34,-6) shadow")
	}
	workspace, err := os.ReadFile("workspace.go")
	if err != nil {
		t.Fatalf("read workspace.go: %v", err)
	}
	for _, gone := range []string{".Shadow(", "Border(1, glassEdge)"} {
		if strings.Contains(string(workspace), gone) {
			t.Errorf("workspace.go brought back a custom glass border/shadow %q", gone)
		}
	}
	// The only glass border left is the focused search edge, not a resting pane.
	if got := strings.Count(string(workspace), "Border(1, routeBlue)"); got != 1 {
		t.Errorf("workspace.go paints %d route-blue glass borders, want only the focused search edge", got)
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
		// Sample the search field where it actually sits: Windows keeps it in
		// the integrated title bar while the other platforms put it above the
		// note list. Stay at its right interior, clear of placeholder text and
		// the shortcut badge.
		search, ok := tt.Find("Search notes")
		if !ok || search.W <= 0 || search.H <= 0 {
			t.Fatalf("dark=%v: search field is missing: %+v, found=%v", dark, search, ok)
		}
		searchPx := colorAtPoint(tt, search.X+search.W-6, search.Y+search.H/2)
		if d := colorDistance(listPx, cardPx); d < glassSeparationMin {
			t.Errorf("dark=%v: list %v and card %v are too close (distance %d)", dark, listPx, cardPx, d)
		}
		if d := colorDistance(listPx, searchPx); d < glassSeparationMin {
			t.Errorf("dark=%v: list %v and search field %v are too close (distance %d)", dark, listPx, searchPx, d)
		}
		if dark {
			for _, p := range []struct {
				name string
				c    [3]uint8
				max  uint8
			}{
				{"list", listPx, darkPaneMaxChannel},
				{"card", cardPx, darkPaneMaxChannel},
				{"search field", searchPx, darkFieldMaxChannel},
			} {
				if p.c[0] > p.max || p.c[1] > p.max || p.c[2] > p.max {
					t.Errorf("dark: %s %v is lighter than the kero charcoal ceiling %#x", p.name, p.c, p.max)
				}
				if int(p.c[1])-max(int(p.c[0]), int(p.c[2])) > glassGreenExcess {
					t.Errorf("dark: %s %v is still green (G over R/B by more than %d)", p.name, p.c, glassGreenExcess)
				}
			}
		}
	}
	applyPalette(false)
}
