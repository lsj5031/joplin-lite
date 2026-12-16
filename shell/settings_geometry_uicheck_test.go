//go:build uicheck

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSidebarFixedGeometryAndNoScrollbar covers the reported Settings
// bugs: the short section rail never paints a scrollbar or overflows, and the
// rail width, divider position, content left edge and body height stay fixed
// across every section at both window sizes and in both themes.
func TestSettingsSidebarFixedGeometryAndNoScrollbar(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {900, 600}} {
		for _, dark := range []bool{false, true} {
			app, _ := openNativeTestApp(t)
			app.loadSettings = func() desktopSettings {
				return desktopSettings{Target: targetDropbox, APIToken: settingsToken, DropboxAppKey: "m044w3cvmxhzvop"}
			}
			app.dark, app.settings.Dark = dark, dark
			app.openSettings()
			tt := ui.NewTester(app.view, size[0], size[1])
			settle(tt)
			type geom struct{ x, y, w, h, scrollX, dividerX float32 }
			var ref *geom
			for i, name := range settingsSectionNames {
				click(t, tt, name)
				settle(tt)
				nodes := tt.DebugTree()
				var body, nav, fields ui.DebugNode
				var hasBody, hasNav, hasFields bool
				for _, n := range nodes {
					switch n.Key {
					case "settings-body":
						body, hasBody = n, true
					case "settings-nav":
						nav, hasNav = n, true
					case "settings-fields":
						fields, hasFields = n, true
					}
				}
				if !hasBody || !hasNav || !hasFields {
					t.Fatalf("%dx%d dark=%v %s: missing settings layout keys", size[0], size[1], dark, name)
				}
				if nav.Scrollbar {
					t.Errorf("%dx%d dark=%v %s: settings sidebar paints a scrollbar", size[0], size[1], dark, name)
				}
				if nav.OverflowY || nav.Overflow {
					t.Errorf("%dx%d dark=%v %s: settings sidebar overflows its %v DIP box", size[0], size[1], dark, name, nav.H)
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
				g := geom{body.X, body.Y, body.W, body.H, fields.X, dividerX}
				if ref == nil {
					ref = &g
					if nav.W != settingsNavWidth {
						t.Errorf("%dx%d dark=%v %s: rail width %v, want %v", size[0], size[1], dark, name, nav.W, settingsNavWidth)
					}
					if fields.W != settingsScrollWidth {
						t.Errorf("%dx%d dark=%v %s: form width %v, want %v", size[0], size[1], dark, name, fields.W, settingsScrollWidth)
					}
					continue
				}
				if g != *ref {
					t.Errorf("%dx%d dark=%v %s: geometry moved from %+v to %+v", size[0], size[1], dark, name, *ref, g)
				}
				if i == len(settingsSectionNames)-1 {
					// Switching back to General must land on the same spine too.
					click(t, tt, "General")
					settle(tt)
					for _, n := range tt.DebugTree() {
						if n.Key == "settings-nav" && (n.Scrollbar || n.OverflowY) {
							t.Errorf("%dx%d dark=%v General: sidebar scroll state changed", size[0], size[1], dark)
						}
					}
				}
			}
		}
	}
}
