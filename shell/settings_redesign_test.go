package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSectionsKeyboard checks the sectioned dialog's keyboard contract:
// focus starts on the section's first control, Tab stays in the open section,
// Return saves from a field, Escape closes, and switching sections moves focus
// to the new section's first control.
func TestSettingsSectionsKeyboard(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetDropbox, APIToken: "synthetic-clipper-token", DropboxAppKey: "synthetic-app-key"}
	}
	app.applySettings = func(s desktopSettings) error { return s.validate() }
	app.openSettings()
	tt := ui.NewTester(app.view, 1280, 800)
	settle(tt)
	click(t, tt, "General")
	settle(tt)

	if !tt.HasText("General") || !tt.HasText("Appearance") {
		t.Fatalf("the General page is missing; texts = %q", tt.Texts())
	}
	if !tt.Focused("Light") {
		t.Fatal("opening Settings did not focus the first General control")
	}

	click(t, tt, "Sync")
	settle(tt)
	if !tt.HasText("Sync target") {
		t.Fatalf("the Sync page is missing; texts = %q", tt.Texts())
	}
	if !tt.Focused("Sync target") {
		t.Fatal("switching to Sync did not focus its first control")
	}
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if !tt.Focused("Dropbox app key") {
		t.Fatal("Tab did not move from the target picker to the app key")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if app.settingsOpen {
		t.Fatal("Return in a field did not save and close Settings")
	}

	app.openSettings()
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if app.settingsOpen {
		t.Fatal("Escape did not close Settings")
	}

	app.openSettings()
	settle(tt)
	click(t, tt, "Security")
	settle(tt)
	if !tt.HasText("E2EE master password") {
		t.Fatalf("the Security page is missing; texts = %q", tt.Texts())
	}
	if !tt.Focused("E2EE master password") {
		t.Fatal("switching to Security did not focus the master password field")
	}

	click(t, tt, "Clipper")
	settle(tt)
	if !tt.HasText("Copy clipper token") {
		t.Fatalf("the Clipper page is missing; texts = %q", tt.Texts())
	}
	if !tt.Focused("Copy clipper token") {
		t.Fatal("switching to Clipper did not focus Copy")
	}
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if !tt.Focused("Regenerate") {
		t.Fatal("Tab did not move from Copy to Regenerate")
	}
}
