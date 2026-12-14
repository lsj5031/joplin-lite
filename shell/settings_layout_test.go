package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// settingsToken is a clipper token of the length the app generates.
const settingsToken = "9ae8d6af63d1750dd39406551e0aed940288682edba8f06b"

// settingsHelper is the sentence under the token field, which wraps to a second
// line in the 454 DIP card.
const settingsHelper = "Generated on first run. Copy it into the Joplin Web Clipper; saving signs out any old token."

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
				if field.Bounds.W < settingsCardContent-1 {
					t.Errorf("%s %dx%d: token field is %g DIP wide, want the whole %g DIP row",
						tc.name, size[0], size[1], field.Bounds.W, settingsCardContent)
				}
				if copyBtn.Bounds.Y < field.Bounds.Y+field.Bounds.H-1 {
					t.Errorf("%s %dx%d: Copy sits beside a field that needs the line: field %v, Copy %v",
						tc.name, size[0], size[1], field.Bounds, copyBtn.Bounds)
				}
			}
			if copyBtn.Bounds.Y != regen.Bounds.Y {
				t.Errorf("%s %dx%d: the buttons did not wrap together: Copy %v, Regenerate %v",
					tc.name, size[0], size[1], copyBtn.Bounds, regen.Bounds)
			}

			// The helper wraps to two lines, and the card's tint runs on below
			// the last one, so the text never crosses the card's edge.
			if helper.H < settingsLine(t, tt)*1.5 {
				t.Errorf("%s %dx%d: helper is %g DIP tall, want its whole two lines", tc.name, size[0], size[1], helper.H)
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
	inView := func() bool {
		r, ok := tt.Find(settingsHelper)
		return ok && r.H >= line*1.5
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
