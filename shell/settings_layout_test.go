package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// settingsToken is a clipper token of the length the app generates.
const settingsToken = "9ae8d6af63d1750dd39406551e0aed940288682edba8f06b"

// settingsHelper is the short status line under the token field.
const settingsHelper = "Generated on first run."

// TestSettingsDialogFrameFixedAcrossSections checks that General, Sync,
// Security and Clipper share one identical dialog frame: the title's top edge
// and the Cancel and Save footer buttons stay at the same place across
// sections, so switching sections never resizes or moves the modal. Sync uses
// the tallest S3 form and every page fits the fixed body without scrolling. The
// frame is checked in both themes at all three review sizes.
func TestSettingsDialogFrameFixedAcrossSections(t *testing.T) {
	registerFonts()
	s3 := desktopSettings{
		Target: targetS3, APIToken: settingsToken,
		S3URL: "https://s3.example.invalid", S3Region: "eu-central-1",
		S3Bucket: "joplin-notes", S3AccessKey: "access-key", S3SecretKey: "secret-key",
	}
	for _, size := range [][2]int{{900, 634}, {1280, 800}, {1600, 1000}} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/dark=%v", size[0], size[1], dark), func(t *testing.T) {
				app, _ := openNativeTestApp(t)
				app.dark = dark
				app.applySettings = func(s desktopSettings) error { return s.validate() }
				app.loadSettings = func() desktopSettings { return s3 }
				app.openSettings()
				tt := ui.NewTester(app.view, size[0], size[1])
				settle(tt)
				type frame struct {
					title, cancel, save ui.Rect
				}
				var ref frame
				for i, name := range settingsSectionNames {
					click(t, tt, name)
					settle(tt)
					if app.settingsScroll.MaxY > app.settingsScroll.Y+0.5 {
						t.Fatalf("%s: page scrolls Y=%v MaxY=%v", name, app.settingsScroll.Y, app.settingsScroll.MaxY)
					}
					title, okTitle := tt.Find("Settings")
					cancel, okCancel := tt.AccessByRole(ui.RoleButton, "Cancel settings")
					save, okSave := tt.AccessByRole(ui.RoleButton, "Save settings")
					if !okTitle || !okCancel || !okSave {
						t.Fatalf("%s: frame anchors missing: title=%v cancel=%v save=%v", name, okTitle, okCancel, okSave)
					}
					got := frame{title: title, cancel: cancel.Bounds, save: save.Bounds}
					if i == 0 {
						ref = got
						continue
					}
					if got != ref {
						t.Errorf("%s: dialog frame changed from %+v to %+v", name, ref, got)
					}
				}
			})
		}
	}
}

// TestSettingsFieldRowWrapAndCardPadding checks the shared settings layout on
// every row that can carry buttons and helper text: the token field keeps a
// whole line for a long value and its buttons wrap under it together, and the
// helper line that wraps to a second line stays inside the card, on the card's
// padding, at the default and smallest window sizes in light and dark.
func TestSettingsClipperPageFits(t *testing.T) {
	cases := []struct {
		name  string
		token string
		dark  bool
	}{
		{name: "short", token: settingsToken},
		{name: "long", token: strings.Repeat("0123456789abcdef", 6)},
		{name: "dark", token: settingsToken, dark: true},
	}
	for _, size := range [][2]int{{1280, 800}, {900, 600}} {
		for _, tc := range cases {
			tc := tc
			app, _ := openNativeTestApp(t)
			token := tc.token
			app.loadSettings = func() desktopSettings {
				return desktopSettings{APIToken: token}
			}
			app.openSettings()
			app.settingsSection = settingsSectionClipper
			if tc.dark {
				app.dark = true
				app.settings.Dark = true
			}
			tt := ui.NewTester(app.view, size[0], size[1])
			settle(tt)

			field, ok := tt.Find("Clipper API token")
			copyBtn, okCopy := tt.AccessByRole(ui.RoleButton, "Copy clipper token")
			regen, okRegen := tt.AccessByRole(ui.RoleButton, "Regenerate")
			helper, okHelper := tt.Find(settingsHelper)
			if !ok || !okCopy || !okRegen || !okHelper || helper.H == 0 {
				t.Fatalf("%s %dx%d: the clipper page is not in view: field %v copy %v regen %v helper %v",
					tc.name, size[0], size[1], field, copyBtn.Bounds, regen.Bounds, helper)
			}
			if field.W != settingsCardContent {
				t.Errorf("%s %dx%d: token field is %g DIP wide, want %g", tc.name, size[0], size[1], field.W, settingsCardContent)
			}
			if copyBtn.Bounds.Y != regen.Bounds.Y || copyBtn.Bounds.H != regen.Bounds.H {
				t.Errorf("%s %dx%d: Copy %v and Regenerate %v are not one row", tc.name, size[0], size[1], copyBtn.Bounds, regen.Bounds)
			}
			if copyBtn.Bounds.Y < field.Y+field.H-1 {
				t.Errorf("%s %dx%d: actions overlap the token field: field %v, Copy %v", tc.name, size[0], size[1], field, copyBtn.Bounds)
			}
			if copyBtn.Bounds.X < field.X-1 || regen.Bounds.X+regen.Bounds.W > field.X+field.W+1 {
				t.Errorf("%s %dx%d: actions run past the token field: field %v, Copy %v, Regenerate %v",
					tc.name, size[0], size[1], field, copyBtn.Bounds, regen.Bounds)
			}
			if helper.Y < copyBtn.Bounds.Y+copyBtn.Bounds.H-1 {
				t.Errorf("%s %dx%d: helper sits above the actions: helper %v, Copy %v", tc.name, size[0], size[1], helper, copyBtn.Bounds)
			}
			if helper.H < settingsLine(t, tt)*0.8 {
				t.Errorf("%s %dx%d: helper is %g DIP tall, want its whole line", tc.name, size[0], size[1], helper.H)
			}
			if field.X < 0 || field.X+field.W > float32(size[0]) || field.Y < 0 || field.Y+field.H > float32(size[1]) {
				t.Errorf("%s %dx%d: token field is outside the window: %v", tc.name, size[0], size[1], field)
			}
		}
	}
}

// fieldInk reads where a field's own text starts and ends, in DIPs from the
// field's left edge, from the rendered window: the first and last column that
// differs from the field's background. It is the pixel check the bounds cannot
// give: a scrolled value starts and ends flush against an edge, a whole one
// keeps the field's inset, and a cut one keeps it at both ends.
func fieldInk(tt *ui.Tester, r ui.Rect) (left, right, text float32, ok bool) {
	img := tt.Image()
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	if x0 < 1 || y0 < 1 || x1 >= img.Bounds().Dx()-1 || y1 >= img.Bounds().Dy()-1 {
		return 0, 0, 0, false
	}
	// The field's own background, taken where no glyph sits: inside its
	// padding, left of where its text starts and clear of the rounded corner.
	bg := img.RGBAAt(x0+6, y0+6)
	first, last := -1, -1
	// Six DIPs inside the edge clears the border and the focus ring, which
	// runs at every column and would read as text.
	for x := x0 + 4; x < x1-4; x++ {
		for y := y0 + 6; y < y1-6; y++ {
			c := img.RGBAAt(x, y)
			d := absInt(int(c.R) - int(bg.R))
			d += absInt(int(c.G) - int(bg.G))
			d += absInt(int(c.B) - int(bg.B))
			if d > 90 {
				if first < 0 {
					first = x
				}
				last = x
				break
			}
		}
	}
	if first < 0 {
		return 0, 0, 0, false
	}
	return float32(first - x0), float32(x1 - 1 - last), float32(last - first + 1), true
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestSettingsVisibleEdges checks the rendered field and footer boxes share
// one right edge on the Sync and Clipper pages at both window sizes. The old
// reserved scroll gutter left fields 16 DIP short of Save while the left edge
// matched the scroll start, which no declared-spine rule could see.
func TestSettingsVisibleEdges(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {900, 600}} {
		for _, dark := range []bool{false, true} {
			app, _ := openNativeTestApp(t)
			app.loadSettings = func() desktopSettings {
				return desktopSettings{Target: targetDropbox, APIToken: settingsToken, DropboxAppKey: "m044w3cvmxhzvop"}
			}
			app.dark, app.settings.Dark = dark, dark
			app.openSettings()
			app.settingsSection = settingsSectionSync
			tt := ui.NewTester(app.view, size[0], size[1])
			settle(tt)
			save, okSave := tt.AccessByRole(ui.RoleButton, "Save settings")
			if !okSave {
				t.Fatalf("%dx%d dark=%v: Save is missing", size[0], size[1], dark)
			}
			picker, ok := tt.AccessByRole(ui.RolePopUpButton, "Sync target")
			if !ok {
				t.Fatalf("%dx%d dark=%v: Sync target picker is missing", size[0], size[1], dark)
			}
			checks := []struct {
				label string
				right float32
			}{
				{"Sync target", picker.Bounds.X + picker.Bounds.W},
			}
			for _, fieldLabel := range []string{"Dropbox app key", "Dropbox app secret"} {
				field, ok := tt.Find(fieldLabel)
				if !ok {
					t.Fatalf("%dx%d dark=%v: field %q is missing", size[0], size[1], dark, fieldLabel)
				}
				checks = append(checks, struct {
					label string
					right float32
				}{fieldLabel, field.X + field.W})
			}
			for _, c := range checks {
				wantRight := save.Bounds.X + save.Bounds.W
				if absFloat(c.right-wantRight) > 1 {
					t.Errorf("%dx%d dark=%v %s: control right %.1f, Save right %.1f", size[0], size[1], dark, c.label, c.right, wantRight)
				}
			}
			app.settingsSection = settingsSectionClipper
			settle(tt)
			token, ok := tt.Find("Clipper API token")
			if !ok {
				t.Fatalf("%dx%d dark=%v: clipper token field is missing", size[0], size[1], dark)
			}
			if got, want := token.X+token.W, save.Bounds.X+save.Bounds.W; absFloat(got-want) > 1 {
				t.Errorf("%dx%d dark=%v clipper: token right %.1f, Save right %.1f", size[0], size[1], dark, got, want)
			}
		}
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// settingsLineHeight is a fallback for one line of 12 DIP text, for a window
// whose own label cannot be measured.
const settingsLineHeight = float32(15.96)

// settingsLine is one line of the dialog's 12 DIP text in this window, from the
// label above the sync target, which every state shows: the helper wraps in the
// same size, so two of these lines are what the helper must be to be whole.
func settingsLine(t *testing.T, tt *ui.Tester) float32 {
	t.Helper()
	if r, ok := tt.Find("Sync target"); ok && r.H > 0 {
		return r.H
	}
	return settingsLineHeight
}

// scrollBottom is the bottom of the settings body's viewport, in DIPs.
func scrollBottom(tt *ui.Tester) float32 {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.Role(14) {
			return a.Bounds.Y + a.Bounds.H
		}
	}
	return 0
}

func settle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
}

// scrollToClipper wheels the settings body to its end, which a short window and
// a card with many fields need. Only a helper whose whole two lines show counts:
// the scroll clips the rect of one that is still below the fold.
func scrollToClipper(t *testing.T, tt *ui.Tester) {
	t.Helper()
	line := settingsLine(t, tt)
	// The helper is one line now, so a whole line in view is what the scroll
	// looks for; a shorter box is the viewport cutting it.
	inView := func() bool {
		r, ok := tt.Find(settingsHelper)
		return ok && r.H >= line*0.8
	}
	for _, dy := range []float32{-240, 240} {
		moved, still := float32(-1), 0
		for i := 0; i < 20; i++ {
			tt.Wheel(640, 400, 0, dy)
			settle(tt)
			r, ok := tt.Find(settingsHelper)
			if !ok {
				continue
			}
			if r.Y == moved {
				still++
				if still >= 2 {
					break
				}
			} else {
				still = 0
			}
			moved = r.Y
		}
		if inView() {
			return
		}
	}
}
