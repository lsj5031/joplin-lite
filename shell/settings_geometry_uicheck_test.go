//go:build uicheck

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSyncBodyFitsEachTarget checks the sync page's height follows each
// target's fields without a hollow gap, and the dialog keeps its rail, footer
// and bottom edge at both sizes in both themes.
func TestSettingsSyncBodyFitsEachTarget(t *testing.T) {
	cases := []struct {
		name     string
		settings desktopSettings
		fit      bool
	}{
		{"off", desktopSettings{Target: targetOff}, false},
		{"folder", desktopSettings{Target: targetFolder, LocalDir: "/tmp/notes"}, false},
		{"server", desktopSettings{Target: targetServer, ServerURL: "https://sync.example.com", Username: "u", Password: "p"}, true},
		{"webdav", desktopSettings{Target: targetWebDAV, WebDAVURL: "https://dav.example.com/Joplin", WebDAVUsername: "u", WebDAVPassword: "p"}, true},
		{"nextcloud", desktopSettings{Target: targetNextcloud, WebDAVURL: "https://cloud.example.com/remote.php/dav/files/you/Joplin", WebDAVUsername: "u", WebDAVPassword: "p"}, true},
		{"dropbox", desktopSettings{Target: targetDropbox, DropboxAppKey: "key", DropboxAppSecret: "secret"}, true},
		{"s3", desktopSettings{Target: targetS3, S3URL: "https://s3.example.invalid", S3Region: "eu-central-1", S3Bucket: "notes", S3AccessKey: "a", S3SecretKey: "s"}, true},
	}
	for _, size := range [][2]int{{1280, 800}, {900, 634}} {
		for _, dark := range []bool{false, true} {
			for _, tc := range cases {
				app, _ := openNativeTestApp(t)
				st := tc.settings
				app.loadSettings = func() desktopSettings { return st }
				app.dark, app.settings.Dark = dark, dark
				app.openSettings()
				app.settingsSection = settingsSectionSync
				tt := ui.NewTester(app.view, size[0], size[1])
				settle(tt)
				var body, cards, nav, actions, panel ui.DebugNode
				var ok [5]bool
				for _, n := range tt.DebugTree() {
					switch {
					case n.Key == "settings-body":
						body, ok[0] = n, true
					case n.Key == "settingsCards":
						cards, ok[1] = n, true
					case n.Key == "settings-nav":
						nav, ok[2] = n, true
					case n.Key == "settings-actions":
						actions, ok[3] = n, true
					case n.Role == "dialog" && n.Overlay:
						panel, ok[4] = n, true
					}
				}
				if !ok[0] || !ok[1] || !ok[2] || !ok[3] || !ok[4] {
					t.Fatalf("%dx%d dark=%v %s: missing sync layout keys", size[0], size[1], dark, tc.name)
				}
				if nav.Scrollbar || nav.OverflowY {
					t.Errorf("%dx%d dark=%v %s: rail overflows its %v box", size[0], size[1], dark, tc.name, nav.H)
				}
				if body.H+0.5 < cards.H || (tc.fit && body.H-cards.H > 4) {
					t.Errorf("%dx%d dark=%v %s: body %v with cards %v leaves %v", size[0], size[1], dark, tc.name, body.H, cards.H, body.H-cards.H)
				}
				if d := (actions.Y + actions.H) - (panel.Y + panel.H - panel.Pad[2]); d < -1 || d > 1 {
					t.Errorf("%dx%d dark=%v %s: footer is %v off the dialog bottom edge", size[0], size[1], dark, tc.name, d)
				}
				if app.settingsScroll.MaxY > app.settingsScroll.Y+0.5 {
					t.Errorf("%dx%d dark=%v %s: sync form scrolls Y=%v MaxY=%v", size[0], size[1], dark, tc.name, app.settingsScroll.Y, app.settingsScroll.MaxY)
				}
			}
		}
	}
}

// TestSettingsSidebarFixedGeometryAndNoScrollbar covers the Settings geometry
// contract: the short section rail never paints a scrollbar or overflows, and
// the dialog left edge, rail width, divider x and form left edge stay locked
// across every section at both window sizes and in both themes. The dialog
// height follows each section's content, so the body height may change, while
// the footer stays on the dialog's bottom edge.
func TestSettingsSidebarFixedGeometryAndNoScrollbar(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {900, 634}} {
		for _, dark := range []bool{false, true} {
			app, _ := openNativeTestApp(t)
			app.loadSettings = func() desktopSettings {
				return desktopSettings{Target: targetDropbox, APIToken: settingsToken, DropboxAppKey: "m044w3cvmxhzvop"}
			}
			app.dark, app.settings.Dark = dark, dark
			app.openSettings()
			tt := ui.NewTester(app.view, size[0], size[1])
			settle(tt)
			type geom struct {
				panelX, panelY, panelW float32
				bodyX, bodyY, bodyW    float32
				navX, navY, navW       float32
				dividerX               float32
				fieldsX                float32
				fieldsW                float32
			}
			var ref *geom
			heights := map[string]float32{}
			for _, name := range settingsSectionNames {
				click(t, tt, name)
				settle(tt)
				nodes := tt.DebugTree()
				var body, nav, fields, actions, panel, cards ui.DebugNode
				var hasBody, hasNav, hasFields, hasActions, hasPanel, hasCards bool
				for _, n := range nodes {
					switch {
					case n.Key == "settings-body":
						body, hasBody = n, true
					case n.Key == "settings-nav":
						nav, hasNav = n, true
					case n.Key == "settings-fields":
						fields, hasFields = n, true
					case n.Key == "settings-actions":
						actions, hasActions = n, true
					case n.Key == "settingsCards":
						cards, hasCards = n, true
					case n.Role == "dialog" && n.Overlay:
						panel, hasPanel = n, true
					}
				}
				if !hasBody || !hasNav || !hasFields || !hasActions || !hasPanel || !hasCards {
					t.Fatalf("%dx%d dark=%v %s: missing settings layout keys", size[0], size[1], dark, name)
				}
				if nav.Scrollbar {
					t.Errorf("%dx%d dark=%v %s: settings sidebar paints a scrollbar", size[0], size[1], dark, name)
				}
				if nav.OverflowY || nav.Overflow {
					t.Errorf("%dx%d dark=%v %s: settings sidebar overflows its %v DIP box", size[0], size[1], dark, name, nav.H)
				}
				if fields.OverflowY && name != "Sync" {
					t.Errorf("%dx%d dark=%v %s: short section scrolls its content", size[0], size[1], dark, name)
				}
				if body.H+0.5 < cards.H {
					t.Errorf("%dx%d dark=%v %s: body height %v is shorter than its %v content", size[0], size[1], dark, name, body.H, cards.H)
				}
				// Every page fits its own rows with at most one 4px grid step of
				// air; General is floored by the four-row rail height.
				if name != "General" && body.H-cards.H > 4 {
					t.Errorf("%dx%d dark=%v %s: body height %v leaves %v blank under %v content", size[0], size[1], dark, name, body.H, body.H-cards.H, cards.H)
				}
				dividerX := float32(-1)
				for _, n := range nodes {
					if n.Parent == body.ID && n.W == 1 && n.H > 0 {
						dividerX = n.X
						break
					}
				}
				if dividerX < 0 {
					t.Fatalf("%dx%d dark=%v %s: settings divider is missing", size[0], size[1], dark, name)
				}
				g := geom{panel.X, panel.Y, panel.W, body.X, body.Y, body.W, nav.X, nav.Y, nav.W, dividerX, fields.X, fields.W}
				if ref == nil {
					ref = &g
					if nav.W != settingsNavWidth {
						t.Errorf("%dx%d dark=%v %s: rail width %v, want %v", size[0], size[1], dark, name, nav.W, settingsNavWidth)
					}
					if fields.W != settingsScrollWidth {
						t.Errorf("%dx%d dark=%v %s: form width %v, want %v", size[0], size[1], dark, name, fields.W, settingsScrollWidth)
					}
				} else if g != *ref {
					t.Errorf("%dx%d dark=%v %s: locked horizontal geometry moved from %+v to %+v", size[0], size[1], dark, name, *ref, g)
				}
				footerBottom := actions.Y + actions.H
				panelBottom := panel.Y + panel.H - panel.Pad[2]
				if d := footerBottom - panelBottom; d < -1 || d > 1 {
					t.Errorf("%dx%d dark=%v %s: footer bottom %v, dialog content bottom %v (diff %v)", size[0], size[1], dark, name, footerBottom, panelBottom, d)
				}
				heights[name] = body.H
			}
			if syncH := heights["Sync"]; syncH > 0 {
				for _, name := range []string{"General", "Security", "Clipper"} {
					if heights[name] >= syncH {
						t.Errorf("%dx%d dark=%v %s: body height %v is not shorter than Sync %v", size[0], size[1], dark, name, heights[name], syncH)
					}
				}
			}
			// Switching back to General must land on the same spine too.
			click(t, tt, "General")
			settle(tt)
			for _, n := range tt.DebugTree() {
				if n.Key == "settings-nav" && (n.Scrollbar || n.OverflowY) {
					t.Errorf("%dx%d dark=%v General: sidebar scroll state changed", size[0], size[1], dark)
				}
				if n.Key == "settings-body" && n.H != heights["General"] {
					t.Errorf("%dx%d dark=%v General: returning changed body height from %v to %v", size[0], size[1], dark, heights["General"], n.H)
				}
			}
		}
	}
}
