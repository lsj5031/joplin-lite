package main

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestControlColorFeedback(t *testing.T) {
	for _, name := range []string{"Action", "Primary", "Chrome", "Icon", "Toolbar", "Footer", "Apply saved search Work", "Save current search", "Second", "Pill"} {
		t.Run(name, func(t *testing.T) {
			app := &nativeApp{query: "tag:work", savedSearches: []savedSearch{{Name: "Work", Query: "tag:work"}}}
			selected := 0
			chosen := false
			tt := ui.NewTester(func(c *ui.Context) {
				applyPalette(false)
				applyDesignPreferences(c)
				c.SetTheme(designTheme())
				ui.Column(c).Fill().Background(paperSunken).Padding(10).AlignItems(ui.Start).Children(func() {
					switch name {
					case "Action":
						actionButton(c, name).Label(name)
					case "Primary":
						primaryAction(c, name).Label(name)
					case "Chrome":
						chromeButton(c, name).Label(name)
					case "Icon":
						iconButton(c, name, iconPlus, name, "")
					case "Toolbar":
						toolbarIconButton(c, name, iconPlus, "New", name, "")
					case "Footer":
						footerAction(c, name, "")
					case "Second":
						segmentedControl(c, "Pick", &selected, "First", name)
					case "Pill":
						row := ui.Row(c.Key(name)).Size(80, 28).Radius(radiusControl).Label(name)
						chosenPill(row, chosen, true, row.Hovered(), false)
					default:
						ui.Column(c).Background(paperRaised).Children(func() { app.savedSearchMenu(c, c.Theme()) })
					}
				})
			}, 270, 170)
			r, ok := tt.Find(name)
			if !ok {
				t.Fatalf("missing %q", name)
			}
			x, y := r.X+r.W-5, r.Y+r.H/2
			pixel := func() color.RGBA { return tt.Image().RGBAAt(int(x), int(y)) }
			transition := func(phase string, trigger func()) {
				t.Helper()
				rest := pixel()
				trigger()
				start := pixel()
				tt.Advance(34 * time.Millisecond)
				mid := pixel()
				tt.Advance(180 * time.Millisecond)
				end := pixel()
				t.Logf("%s at (%d,%d) %v → %v → %v → %v", phase, int(x), int(y), rest, start, mid, end)
				if start != rest || mid == rest || mid == end || rest == end {
					t.Errorf("%s lacks a continuous color transition", phase)
				}
				if tt.FramePending() {
					t.Errorf("%s kept requesting frames after settling", phase)
				}
			}
			switch name {
			case "Pill":
				transition("select", func() { chosen = true; tt.Frame() })
				transition("deselect", func() { chosen = false; tt.Frame() })
			case "Second":
				transition("select", func() { selected = 1; tt.Frame() })
				transition("deselect", func() { selected = 0; tt.Frame() })
			default:
				transition("hover", func() { tt.Move(x, y) })
				transition("press", func() { tt.Press(x, y) })
			}
		})
	}
}

// Press feedback changes the fill inside the button when Reduce Motion is on.
func TestToolbarPressWithReducedMotion(t *testing.T) {
	for _, name := range []string{"Icon", "Toolbar"} {
		t.Run(name, func(t *testing.T) {
			tt := ui.NewTesterWith(func(c *ui.Context) {
				c.SetTheme(designTheme())
				ui.Column(c).Fill().Padding(10).AlignItems(ui.Start).Background(paperSunken).Children(func() {
					if name == "Icon" {
						iconButton(c, name, iconPlus, name, "")
					} else {
						toolbarIconButton(c, name, iconPlus, "New", name, "")
					}
				})
			}, 100, 50, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			r, ok := tt.Find(name)
			if !ok {
				t.Fatal("missing button")
			}
			x, y := int(r.X), int(r.Y+r.H/2)
			tt.Move(float32(x+4), float32(y))
			tt.Advance(200 * time.Millisecond)
			outside := tt.Image().RGBAAt(x-1, y)
			hover := tt.Image().RGBAAt(x+4, y)
			tt.Press(float32(x+4), float32(y))
			tt.Advance(34 * time.Millisecond)
			mid := tt.Image().RGBAAt(x+4, y)
			tt.Advance(180 * time.Millisecond)
			pressed := tt.Image().RGBAAt(x+4, y)
			if hover == mid || mid == pressed || hover == pressed {
				t.Fatalf("missing reduced-motion color feedback: %v → %v → %v", hover, mid, pressed)
			}
			if got := tt.Image().RGBAAt(x-1, y); got != outside || tt.FramePending() {
				t.Fatalf("reduced-motion press expanded or failed to settle: exterior %v → %v", outside, got)
			}
		})
	}
}

// A selected row keeps its final tint at once when Reduce Motion is on: the
// custom flat fill paint is the one transition MyGO cannot switch off for us.
func TestChosenPillRespectsReduceMotion(t *testing.T) {
	chosen := false
	tt := ui.NewTesterWith(func(c *ui.Context) {
		applyPalette(false)
		applyDesignPreferences(c)
		c.SetTheme(designTheme())
		ui.Column(c).Fill().Background(paperSunken).Padding(10).AlignItems(ui.Start).Children(func() {
			row := ui.Row(c.Key("pill")).Size(80, 28).Radius(radiusControl).Label("pill")
			chosenPill(row, chosen, true, false, false)
		})
	}, 100, 60, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	r, ok := tt.Find("pill")
	if !ok {
		t.Fatal("missing pill")
	}
	x, y := int(r.X+r.W-5), int(r.Y+r.H/2)
	chosen = true
	tt.Frame()
	tt.Advance(34 * time.Millisecond)
	mid := tt.Image().RGBAAt(x, y)
	tt.Advance(200 * time.Millisecond)
	end := tt.Image().RGBAAt(x, y)
	if mid != end {
		t.Fatalf("reduced-motion selection still animated: %v → %v", mid, end)
	}
	if tt.FramePending() {
		t.Fatal("reduced-motion selection kept requesting frames")
	}
}
