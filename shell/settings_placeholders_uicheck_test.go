//go:build uicheck

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSecretPlaceholdersOnEveryTarget checks the laid-out input nodes,
// not just the source: every empty password or secret field across the sync
// targets paints a placeholder, and the E2EE field keeps its own.
func TestSettingsSecretPlaceholdersOnEveryTarget(t *testing.T) {
	registerFonts()
	for _, tc := range []struct {
		name        string
		target      int
		key         string
		placeholder string
	}{
		{"server", targetServer, "settings-pass", "Leave empty to keep the saved password"},
		{"webdav", targetWebDAV, "settings-webdav-pass", "Leave empty to keep the saved password"},
		{"nextcloud", targetNextcloud, "settings-webdav-pass", "Leave empty to keep the saved password"},
		{"dropbox", targetDropbox, "settings-dropbox-secret", "Leave empty to keep the saved secret"},
		{"s3", targetS3, "settings-s3-secret", "Leave empty to keep the saved secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			app.loadSettings = func() desktopSettings {
				return desktopSettings{Target: tc.target, APIToken: "synthetic-clipper-token"}
			}
			app.applySettings = func(s desktopSettings) error { return s.validate() }
			app.openSettings()
			app.settingsSection = settingsSectionSync
			tt := ui.NewTester(app.view, 1280, 800)
			tt.Frame()
			tt.Advance(220 * time.Millisecond)
			tt.Frame()
			seen := map[string]bool{}
			for _, n := range tt.DebugTree() {
				if n.Key != tc.key {
					continue
				}
				if !n.Placeholder || n.InkText != tc.placeholder {
					t.Fatalf("%s %s placeholder = %q (shown=%v), want %q", tc.name, n.Key, n.InkText, n.Placeholder, tc.placeholder)
				}
				seen[n.Key] = true
			}
			app.settingsSection = settingsSectionSecurity
			tt.Frame()
			tt.Advance(220 * time.Millisecond)
			tt.Frame()
			for _, n := range tt.DebugTree() {
				if n.Key != "settings-e2ee" {
					continue
				}
				if !n.Placeholder || n.InkText != "Leave empty when E2EE is off" {
					t.Fatalf("%s settings-e2ee placeholder = %q (shown=%v)", tc.name, n.InkText, n.Placeholder)
				}
				seen[n.Key] = true
			}
			if !seen[tc.key] || !seen["settings-e2ee"] {
				t.Fatalf("%s secret fields missing from the tree: seen=%v", tc.name, seen)
			}
			// Filled secrets show their value, not a placeholder.
			app.settingsOpen = false
			app.loadSettings = func() desktopSettings {
				s := desktopSettings{Target: tc.target, APIToken: "synthetic-clipper-token"}
				switch tc.target {
				case targetServer:
					s.Password = "filled-secret"
				case targetWebDAV, targetNextcloud:
					s.WebDAVPassword = "filled-secret"
				case targetDropbox:
					s.DropboxAppSecret = "filled-secret"
				case targetS3:
					s.S3SecretKey = "filled-secret"
				}
				return s
			}
			app.openSettings()
			app.settingsSection = settingsSectionSync
			tt2 := ui.NewTester(app.view, 1280, 800)
			tt2.Frame()
			tt2.Advance(220 * time.Millisecond)
			tt2.Frame()
			for _, n := range tt2.DebugTree() {
				if n.Key == tc.key && strings.Contains(n.InkText, "Leave empty") {
					t.Fatalf("%s filled secret still shows placeholder %q", tc.name, n.InkText)
				}
			}
		})
	}
}
