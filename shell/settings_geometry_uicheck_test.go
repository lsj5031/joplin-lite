//go:build uicheck

package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSyncBodyFitsEachTarget checks every sync target uses the same
// fixed settings body, stays top-anchored inside it and fits without scrolling,
// and that the footer stays on its bottom edge at every size in both themes.
func TestSettingsSyncBodyFitsEachTarget(t *testing.T) {
	cases := []struct {
		name     string
		settings desktopSettings
	}{
		{"off", desktopSettings{Target: targetOff}},
		{"folder", desktopSettings{Target: targetFolder, LocalDir: "/tmp/notes"}},
		{"server", desktopSettings{Target: targetServer, ServerURL: "https://sync.example.com", Username: "u", Password: "p"}},
		{"webdav", desktopSettings{Target: targetWebDAV, WebDAVURL: "https://dav.example.com/Joplin", WebDAVUsername: "u", WebDAVPassword: "p"}},
		{"nextcloud", desktopSettings{Target: targetNextcloud, WebDAVURL: "https://cloud.example.com/remote.php/dav/files/you/Joplin", WebDAVUsername: "u", WebDAVPassword: "p"}},
		{"dropbox", desktopSettings{Target: targetDropbox, DropboxAppKey: "key", DropboxAppSecret: "secret"}},
		{"s3", desktopSettings{Target: targetS3, S3URL: "https://s3.example.invalid", S3Region: "eu-central-1", S3Bucket: "notes", S3AccessKey: "a", S3SecretKey: "s"}},
	}
	for _, size := range [][2]int{{1600, 1000}, {1280, 800}, {900, 634}} {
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
				wantH := settingsBodyHeightAt(float32(size[1]))
				if body.H != wantH {
					t.Errorf("%dx%d dark=%v %s: body height %v, want fixed %v", size[0], size[1], dark, tc.name, body.H, wantH)
				}
				if cards.Y < body.Y-0.5 || cards.Y+cards.H > body.Y+body.H+0.5 {
					t.Errorf("%dx%d dark=%v %s: cards %v do not fit inside body %v", size[0], size[1], dark, tc.name, cards, body)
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

// TestSettingsGeneralIdentityFillsTallWindow checks the General page keeps its
// identity block anchored to the page bottom at a tall window size too, and
// that the quiet state line follows the sync target and E2EE draft.
func TestSettingsGeneralIdentityFillsTallWindow(t *testing.T) {
	cases := []struct {
		name string
		s    desktopSettings
		want string
	}{
		{"off", desktopSettings{}, "Sync off · E2EE off"},
		{"off-e2ee", desktopSettings{MasterPassword: "secret"}, "Sync off · E2EE on"},
		{"dropbox", desktopSettings{Target: targetDropbox, MasterPassword: "secret"}, "Sync Dropbox · E2EE on"},
		{"keychain", desktopSettings{MasterPasswordFromKeychain: true}, "Sync off · E2EE on"},
	}
	for _, tc := range cases {
		if got := settingsIdentityState(tc.s); got != tc.want {
			t.Errorf("%s: state %q, want %q", tc.name, got, tc.want)
		}
	}
	for _, size := range [][2]int{{1280, 1100}, {1280, 800}, {900, 634}} {
		app, _ := openNativeTestApp(t)
		app.loadSettings = func() desktopSettings {
			return desktopSettings{Target: targetDropbox, APIToken: settingsToken, DropboxAppKey: "m044w3cvmxhzvop"}
		}
		app.openSettings()
		tt := ui.NewTester(app.view, size[0], size[1])
		settle(tt)
		click(t, tt, "General")
		settle(tt)
		var body, identity ui.DebugNode
		var hasBody, hasIdentity bool
		for _, n := range tt.DebugTree() {
			switch n.Key {
			case "settings-body":
				body, hasBody = n, true
			case "settings-identity":
				identity, hasIdentity = n, true
			}
		}
		if !hasBody || !hasIdentity {
			t.Fatalf("%dx%d: settings body or identity block missing", size[0], size[1])
		}
		if bottom := identity.Y + identity.H; bottom > body.Y+body.H-space1+1 || bottom < body.Y+body.H-space1-1 {
			t.Errorf("%dx%d: identity bottom %v, page content bottom %v", size[0], size[1], bottom, body.Y+body.H-space1)
		}
		if wantH := settingsBodyHeightAt(float32(size[1])); body.H != wantH {
			t.Errorf("%dx%d: General body height %v, want fixed %v", size[0], size[1], body.H, wantH)
		}
	}
}

// TestSettingsScrollbarClearanceOnOverflow forces the tallest S3 form to
// overflow at 900x600 in both themes: the normal settings scrollbar shows, and
// the clearance rule proves it stays in its reserved gutter, clear of every
// content node and the fixed title and footer.
func TestSettingsScrollbarClearanceOnOverflow(t *testing.T) {
	registerFonts()
	for _, dark := range []bool{false, true} {
		app, _ := openNativeTestApp(t)
		app.loadSettings = func() desktopSettings {
			return desktopSettings{
				Target: targetS3, APIToken: settingsToken,
				S3URL: "https://s3.example.invalid", S3Region: "eu-central-1",
				S3Bucket: "joplin-notes", S3AccessKey: "access-key", S3SecretKey: "secret-key",
			}
		}
		app.applySettings = func(s desktopSettings) error { return s.validate() }
		app.openSettings()
		app.settingsSection = settingsSectionSync
		app.dark, app.settings.Dark = dark, dark
		tt := ui.NewTester(app.view, 900, 600)
		settle(tt)
		if app.settingsScroll.MaxY <= app.settingsScroll.Y+0.5 {
			t.Fatal("S3 form did not overflow at 900x600 to show the scrollbar")
		}
		found := false
		for _, n := range tt.DebugTree() {
			if n.Key == "settings-fields" {
				found = true
				if !n.Scrollbar {
					t.Fatal("settings scrollbar is not painted while the page overflows")
				}
			}
		}
		if !found {
			t.Fatal("settings-fields missing from the layout tree")
		}
		tree := uiTree{View: "settings-sync", Size: "900x600", Theme: map[bool]string{false: "light", true: "dark"}[dark],
			Width: 900, Height: 600, Nodes: uiNodes(t, tt)}
		var res uiRuleResult
		ruleSettingsScrollbarClearance(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		if len(res.Findings) != 0 {
			t.Fatalf("settings scrollbar overlaps content: %+v", res.Findings)
		}
	}
}

// TestSettingsSidebarFixedGeometryAndNoScrollbar covers the Settings geometry
// contract: the short section rail never paints a scrollbar or overflows, and
// the dialog frame (position and size), rail width, divider x, form left edge
// and footer stay identical across General, Sync, Security and Clipper at all
// three window sizes in both themes. Shorter pages sit at the top of the fixed
// body without stretching their content.
func TestSettingsSidebarFixedGeometryAndNoScrollbar(t *testing.T) {
	for _, size := range [][2]int{{1600, 1000}, {1280, 800}, {900, 634}} {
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
				panelX, panelY, panelW, panelH float32
				bodyX, bodyY, bodyW, bodyH     float32
				navX, navY, navW               float32
				dividerX                       float32
				fieldsX                        float32
				fieldsW                        float32
				cardsX                         float32
			}
			var ref *geom
			type identityGeom struct{ x, y, w float32 }
			var identityAtGeneral, identityReturned identityGeom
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
				wantH := settingsBodyHeightAt(float32(size[1]))
				if body.H != wantH {
					t.Errorf("%dx%d dark=%v %s: body height %v, want fixed %v", size[0], size[1], dark, name, body.H, wantH)
				}
				if cards.Y < body.Y-0.5 || cards.Y+cards.H > body.Y+body.H+0.5 {
					t.Errorf("%dx%d dark=%v %s: cards %v do not fit inside body %v", size[0], size[1], dark, name, cards, body)
				}
				barLeft := fields.X + fields.W - settingsScrollStyle().TrackWidth
				if cards.X+cards.W > barLeft-space1+0.5 {
					t.Errorf("%dx%d dark=%v %s: content right %v reaches scrollbar lane %v", size[0], size[1], dark, name, cards.X+cards.W, barLeft)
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
				g := geom{panel.X, panel.Y, panel.W, panel.H, body.X, body.Y, body.W, body.H, nav.X, nav.Y, nav.W, dividerX, fields.X, fields.W, cards.X}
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
				if name == "General" {
					if body.H != wantH {
						t.Errorf("%dx%d dark=%v General: body height %v does not fill the identity page %v", size[0], size[1], dark, body.H, wantH)
					}
					var identity, version, state ui.DebugNode
					var hasIdentity, hasVersion, hasState bool
					for _, n := range nodes {
						switch n.Key {
						case "settings-identity":
							identity, hasIdentity = n, true
						case "settings-identity-version":
							version, hasVersion = n, true
						case "settings-identity-state":
							state, hasState = n, true
						}
					}
					if !hasIdentity || !hasVersion || !hasState {
						t.Fatalf("%dx%d dark=%v General: app identity block is missing", size[0], size[1], dark)
					}
					if version.Text != appVersion {
						t.Errorf("%dx%d dark=%v General: identity version %q, want %q", size[0], size[1], dark, version.Text, appVersion)
					}
					if !strings.Contains(state.Text, "Sync") || !strings.Contains(state.Text, "E2EE") {
						t.Errorf("%dx%d dark=%v General: identity state %q does not name sync and E2EE", size[0], size[1], dark, state.Text)
					}
					if identity.W != settingsCardWidth || identity.X != cards.X {
						t.Errorf("%dx%d dark=%v General: identity x %v w %v, form spine x %v w %v", size[0], size[1], dark, identity.X, identity.W, cards.X, cards.W)
					}
					if bottom := identity.Y + identity.H; bottom > body.Y+body.H-space1+1 || bottom < body.Y+body.H-space1-1 {
						t.Errorf("%dx%d dark=%v General: identity bottom %v, page content bottom %v", size[0], size[1], dark, bottom, body.Y+body.H-space1)
					}
					identityAtGeneral = identityGeom{identity.X, identity.Y, identity.W}
				}
			}
			// Switching back to General must land on the same frame and spine too.
			click(t, tt, "General")
			settle(tt)
			for _, n := range tt.DebugTree() {
				if n.Key == "settings-nav" && (n.Scrollbar || n.OverflowY) {
					t.Errorf("%dx%d dark=%v General: sidebar scroll state changed", size[0], size[1], dark)
				}
				if n.Key == "settings-body" && n.H != settingsBodyHeightAt(float32(size[1])) {
					t.Errorf("%dx%d dark=%v General: returning changed body height to %v", size[0], size[1], dark, n.H)
				}
				if n.Key == "settings-identity" {
					identityReturned = identityGeom{n.X, n.Y, n.W}
				}
			}
			if identityReturned != identityAtGeneral {
				t.Errorf("%dx%d dark=%v General: identity moved from %+v to %+v after switching sections", size[0], size[1], dark, identityAtGeneral, identityReturned)
			}
		}
	}
}
