package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsInspirationLayout keeps the settings pass from drifting: one row
// per simple setting has the label and description on the left and a compact
// control flush right, long values take the full field width, and the section
// sidebar keeps one steady icon per section with a glass chosen row.
func TestSettingsInspirationLayout(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetDropbox, APIToken: settingsToken, DropboxAppKey: "m044w3cvmxhzvop"}
	}
	app.openSettings()
	tt := ui.NewTester(app.view, 1280, 800)
	settle(tt)
	click(t, tt, "General")
	settle(tt)

	save, ok := tt.AccessByRole(ui.RoleButton, "Save settings")
	if !ok {
		t.Fatal("Save is missing")
	}
	right := save.Bounds.X + save.Bounds.W

	// General: the Appearance row carries its own label and its compact
	// Light/Dark choice flush with the form's right edge. The layout carries
	// the meaning, so no helper sentence repeats the row label.
	if _, ok := tt.Find("Appearance"); !ok {
		t.Fatal("General appearance row is missing")
	}
	if _, ok := tt.Find("Choose how Joplin Lite looks."); ok {
		t.Fatal("General still carries the redundant appearance helper text")
	}
	darkRadio, okDark := tt.AccessByRole(ui.RoleRadio, "Dark")
	if !okDark {
		t.Fatal("General appearance row has no Dark radio")
	}
	if absFloat(darkRadio.Bounds.X+darkRadio.Bounds.W-right) > 1 {
		t.Errorf("General dark radio right %.1f, want form right %.1f", darkRadio.Bounds.X+darkRadio.Bounds.W, right)
	}

	// Sync: the picker and the long Dropbox fields follow the same spine; the
	// row's description stays one line and left of its control.
	click(t, tt, "Sync")
	settle(tt)
	picker, ok := tt.AccessByRole(ui.RolePopUpButton, "Sync target")
	targetDesc, okTargetDesc := tt.Find("Where your notes sync.")
	if !ok || !okTargetDesc {
		t.Fatalf("Sync target row is missing: picker=%v desc=%v", ok, okTargetDesc)
	}
	if targetDesc.H > 24 {
		t.Errorf("Sync target description height %.1f, want one line", targetDesc.H)
	}
	if absFloat(picker.Bounds.X+picker.Bounds.W-right) > 1 {
		t.Errorf("Sync target picker right %.1f, want form right %.1f", picker.Bounds.X+picker.Bounds.W, right)
	}
	if targetDesc.X+targetDesc.W > picker.Bounds.X+1 {
		t.Errorf("Sync target description %v runs into picker %v", targetDesc, picker.Bounds)
	}
	for _, label := range []string{"Dropbox app key", "Dropbox app secret"} {
		field, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%s is missing", label)
		}
		if absFloat(field.X+field.W-right) > 1 {
			t.Errorf("%s right %.1f, want form right %.1f", label, field.X+field.W, right)
		}
	}

	// Section sidebar: one steady icon per section, and the chosen row uses the
	// shared glass material rather than a flat tint or a border.
	if len(settingsSectionIcons) != len(settingsSectionNames) {
		t.Fatalf("%d section icons for %d section names", len(settingsSectionIcons), len(settingsSectionNames))
	}
	for i, icon := range settingsSectionIcons {
		if icon == nil {
			t.Fatalf("section %q has no icon", settingsSectionNames[i])
		}
	}
	dialogSrc, err := os.ReadFile("settings_dialog.go")
	if err != nil {
		t.Fatalf("read settings_dialog.go: %v", err)
	}
	if !strings.Contains(string(dialogSrc), "ui.SidebarItem(c, settingsSectionIDs[i], settingsSectionIcons[i], name)") {
		t.Error("the settings sidebar no longer gives every section its steady icon")
	}
	navSrc, err := os.ReadFile("design.go")
	if err != nil {
		t.Fatalf("read design.go: %v", err)
	}
	if strings.Contains(string(navSrc), "SidebarItemMaterial = glass.Glass{Style: glass.Regular") {
		t.Error("the settings sidebar went back to a glass chosen row")
	}
	if !strings.Contains(string(navSrc), "t.Accent = rowSelected") {
		t.Error("the chosen settings section lost its plain white ArcMD fill")
	}
}
