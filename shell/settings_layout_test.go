package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// settingsToken is a clipper token of the length the app generates.
const settingsToken = "9ae8d6af63d1750dd39406551e0aed940288682edba8f06b"

// settingsHelper is the sentence under the token field, which wraps to a second
// line in the 454 DIP card.
const settingsHelper = "Generated on first run. Copy it into the Joplin Web Clipper."

// TestSettingsFieldRowWrapAndCardPadding checks the shared settings layout on
// every row that can carry buttons and helper text: the token field keeps a
// whole line for a long value and its buttons wrap under it together, and the
// helper line that wraps to a second line stays inside the card, on the card's
// padding, at the default and smallest window sizes in light and dark.
func TestSettingsFieldRowWrapAndCardPadding(t *testing.T) {
	cases := []struct {
		name  string
		token string
		set   func(*nativeApp)
		dark  bool
	}{
		{name: "off", token: settingsToken},
		{name: "s3", token: settingsToken, set: func(a *nativeApp) {
			a.settings.Target = targetS3
			a.settings.S3URL = "https://s3.example.invalid"
			a.settings.S3Region = "eu-central-1"
			a.settings.S3Bucket = "joplin-notes"
			a.settings.S3AccessKey = "AKIAIOSFODNN7EXAMPLE"
			a.settings.S3SecretKey = "wJalrXUtnFEMI7MDENGbPxRfiCYEXAMPLEKEY"
		}},
		{name: "nextcloud", token: settingsToken, set: func(a *nativeApp) {
			a.settings.Target = targetNextcloud
			a.settings.WebDAVURL = "https://cloud.example.com/remote.php/dav/files/alexandra.lovelace/Joplin"
			a.settings.WebDAVUsername = "alexandra.lovelace@example.invalid"
		}},
		{name: "dropbox-connected", token: settingsToken, set: func(a *nativeApp) {
			a.settings.Target = targetDropbox
			a.settingsDropboxConnected = true
			a.settingsDropboxAccount = "Alexandra Lovelace"
		}},
		// A value no readable size fits: it scrolls in place and stays editable.
		{name: "off-96", token: strings.Repeat("0123456789abcdef", 6)},
		{name: "off-dark", token: settingsToken, dark: true},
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
			if tc.set != nil {
				tc.set(app)
			}
			if tc.dark {
				app.dark = true
				app.settings.Dark = true
			}
			tt := ui.NewTester(app.view, size[0], size[1])
			settle(tt)
			scrollToClipper(t, tt)

			field, ok := tt.AccessByRole(ui.RoleTextField, "Clipper API token")
			copyBtn, okCopy := tt.AccessByRole(ui.RoleButton, "Copy clipper token")
			regen, okRegen := tt.AccessByRole(ui.RoleButton, "Regenerate")
			helper, okHelper := tt.Find(settingsHelper)
			if !ok || !okCopy || !okRegen || !okHelper || helper.H == 0 {
				t.Fatalf("%s %dx%d: the clipper card is not in view: field %v copy %v regen %v helper %v",
					tc.name, size[0], size[1], field.Bounds, copyBtn.Bounds, regen.Bounds, helper)
			}

			// A value that needs the whole row gets it, and both buttons wrap
			// under it together instead of taking its room.
			if len(tc.token) >= 40 {
				// A value this long leaves no room for the buttons beside it,
				// so they wrap under it instead of taking its room.
				if copyBtn.Bounds.Y < field.Bounds.Y+field.Bounds.H-1 {
					t.Errorf("%s %dx%d: Copy sits beside a field that needs the line: field %v, Copy %v",
						tc.name, size[0], size[1], field.Bounds, copyBtn.Bounds)
				}
			}
			if copyBtn.Bounds.Y != regen.Bounds.Y {
				t.Errorf("%s %dx%d: the buttons did not wrap together: Copy %v, Regenerate %v",
					tc.name, size[0], size[1], copyBtn.Bounds, regen.Bounds)
			}

			// The field is as wide as every other field on the page and its value
			// fills that width, so the glyphs start and end at the field's own
			// inset. The pixels come from a frame drawn after the scroll settled,
			// so the rect and the picture agree.
			settle(tt)
			left, right, textW, okInk := fieldInk(tt, field.Bounds)
			if !okInk {
				t.Fatalf("%s %dx%d: no glyphs in the token field %v", tc.name, size[0], size[1], field.Bounds)
			}
			// One inset at both ends: the value starts at the field's own inset
			// and never touches the far edge, so it is neither scrolled to one
			// end nor cut. A whole value fills the row, and then the two ends
			// hold one point; a value cut in the middle ends on a whole number
			// of characters, so its last one can stop a character short.
			inner := field.Bounds.W - 2*left
			slack := float32(1)
			if len(tc.token) > 80 {
				slack = 8
			}
			// A value that fits ends inside the field's own inset. A longer one
			// is editable and scrolled in place: it starts at that inset and runs
			// to the field's edge, with no ellipsis and no read-only state.
			if len(tc.token) > 80 {
				if textW < inner*0.9 {
					t.Errorf("%s %dx%d: the long value is %g DIP wide in %g DIP of room, want it filling the row",
						tc.name, size[0], size[1], textW, inner)
				}
			} else {
				if right < 6 {
					t.Errorf("%s %dx%d: the value ends %g DIP from the edge: it is scrolled or cut", tc.name, size[0], size[1], right)
				}
				if textW > inner {
					t.Errorf("%s %dx%d: the value is %g DIP wide in %g DIP of room", tc.name, size[0], size[1], textW, inner)
				}
			}
			// A whole token of the length the app makes fills the row: it is
			// not cut to an ellipsis, and its size was grown to the room.
			if len(tc.token) == 48 {
				if textW < inner*0.85 {
					t.Errorf("%s %dx%d: the value is %g DIP wide in %g DIP of room, want it filling the row",
						tc.name, size[0], size[1], textW, inner)
				}
				if textW >= inner-2 {
					if d := left - right; d > slack || d < -slack {
						t.Errorf("%s %dx%d: the value starts %g DIP in and ends %g DIP from the edge, want the same",
							tc.name, size[0], size[1], left, right)
					}
				}
			}
			if ref, ok := tt.AccessByRole(ui.RoleTextField, "E2EE master password"); ok {
				if d := field.Bounds.W - ref.Bounds.W; d > 0.5 || d < -0.5 {
					t.Errorf("%s %dx%d: the token field is %g DIP wide, the master password field %g: one width for the page",
						tc.name, size[0], size[1], field.Bounds.W, ref.Bounds.W)
				}
				if refLeft, _, _, okRef := fieldInk(tt, ref.Bounds); okRef {
					if refLeft-left > 1 || left-refLeft > 1 {
						t.Errorf("%s %dx%d: the token starts %g DIP in but the E2EE field %g DIP in: a field has its own inset",
							tc.name, size[0], size[1], left, refLeft)
					}
				}
			}
			// The helper is shown whole, one line or two, and the card's tint
			// runs on below the last one, so the text never crosses its edge.
			if helper.H < settingsLine(t, tt)*0.8 {
				t.Errorf("%s %dx%d: helper is %g DIP tall, want its whole line", tc.name, size[0], size[1], helper.H)
			}
			img := tt.Image()
			x := int(helper.X) - 6
			if x < 0 {
				t.Fatalf("%s %dx%d: helper starts at %g, before the card's padding", tc.name, size[0], size[1], helper.X)
			}
			// The card's tint has to run on below the last line. A viewport that
			// ends on that line hides the padding instead of the text, which the
			// scroll's own edge explains, so only a visible probe counts.
			if bottom := helper.Y + helper.H + 3; bottom < scrollBottom(tt)-1 {
				card := img.RGBAAt(x, int(helper.Y)-4)
				below := img.RGBAAt(x, int(bottom))
				if card != below {
					t.Errorf("%s %dx%d: the card ends above the helper's last line: card %v, below the line %v",
						tc.name, size[0], size[1], card, below)
				}
			} else {
				if top := helper.Y; top < 0 || helper.Y+helper.H > scrollBottom(tt)+1 {
					t.Errorf("%s %dx%d: the helper is cut by the fold: %v", tc.name, size[0], size[1], helper)
				}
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
