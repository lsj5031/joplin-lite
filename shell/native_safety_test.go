package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
	jsync "github.com/lsj5031/joplin-lite/internal/sync"
)

func TestNativeOrphanConflictPreservesVersion(t *testing.T) {
	registerFonts()
	for _, originalID := range []string{"deleted-original", ""} {
		t.Run(originalID, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			conflict := &models.Note{Title: "Recovered draft", Body: "Only remaining version", IsConflict: 1, ConflictOriginalID: originalID, IsTodo: 1}
			if err := app.svc.CreateNote(conflict); err != nil {
				t.Fatal(err)
			}
			tag := &models.Tag{Title: "Recovery"}
			if err := app.svc.CreateTag(tag); err != nil {
				t.Fatal(err)
			}
			if err := app.svc.AddTag(conflict.ID, tag.ID); err != nil {
				t.Fatal(err)
			}
			app.reloadTags()
			app.selectedNotebook = conflictsRail
			app.reloadNotes()
			tt := ui.NewTester(app.view, 1280, 800)
			click(t, tt, "Resolve conflict")
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" && originalID != "" {
				capture(t, dir, "1280x800-orphan-conflict-confirm", tt)
			}
			click(t, tt, "Keep this version")
			got, err := app.svc.GetNote(conflict.ID)
			if err != nil || got == nil || got.IsConflict != 0 || got.ConflictOriginalID != "" || got.Title != conflict.Title || got.Body != conflict.Body || got.IsTodo != 1 {
				t.Fatalf("preserved version = %#v, err %v", got, err)
			}
			if len(app.notes) != 0 {
				t.Fatalf("resolved note remains in Conflicts: %#v", app.notes)
			}
			click(t, tt, "Open notebooks")
			click(t, tt, "All notes")
			click(t, tt, "☐ Recovered draft")
			if app.body != conflict.Body || len(app.noteTags) != 1 || app.noteTags[0].ID != tag.ID {
				t.Fatalf("recovered note content/tags unavailable: %q %#v", app.body, app.noteTags)
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" && originalID != "" {
				capture(t, dir, "1280x800-orphan-conflict-preserved", tt)
			}
		})
	}
}

func TestNativeConflictFailuresKeepCopy(t *testing.T) {
	for _, failure := range []string{"read-original", "write-original", "write-orphan", "save-edits", "delete-copy"} {
		t.Run(failure, func(t *testing.T) {
			app, db := openNativeTestApp(t)
			original := addTestNote(t, app.svc, "", "Original", "Original body")
			conflict := &models.Note{Title: "Conflict", Body: "Keep this body", IsConflict: 1, ConflictOriginalID: original.ID}
			if failure == "write-orphan" {
				conflict.ConflictOriginalID = "missing"
			}
			if err := app.svc.CreateNote(conflict); err != nil {
				t.Fatal(err)
			}
			app.selectedNotebook = conflictsRail
			app.reloadNotes()
			tt := ui.NewTester(app.view, 1280, 800)
			click(t, tt, "Resolve conflict")
			if failure == "read-original" {
				// A schema read failure differs from a legitimately missing original.
				if _, err := db.Exec(`ALTER TABLE notes RENAME COLUMN body TO unavailable_body`); err != nil {
					t.Fatal(err)
				}
			} else {
				operation, id := "UPDATE", original.ID
				if failure == "write-orphan" || failure == "save-edits" {
					id = conflict.ID
				}
				if failure == "save-edits" {
					app.body = "Unsaved requested version"
					app.markDirty()
				}
				if failure == "delete-copy" {
					operation, id = "DELETE", conflict.ID
				}
				if _, err := db.Exec(fmt.Sprintf(`CREATE TRIGGER reject_resolution BEFORE %s ON notes WHEN OLD.id = '%s' BEGIN SELECT RAISE(ABORT, 'fixture write failure'); END`, operation, id)); err != nil {
					t.Fatal(err)
				}
			}
			click(t, tt, "Keep this version")
			if !tt.HasText("Could not save:") {
				t.Fatalf("resolution error was not shown: %v", tt.Texts())
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" && failure == "write-original" {
				capture(t, dir, "1280x800-conflict-write-error", tt)
			}
			if failure == "read-original" {
				if _, err := db.Exec(`ALTER TABLE notes RENAME COLUMN unavailable_body TO body`); err != nil {
					t.Fatal(err)
				}
			}
			got, err := app.svc.GetNote(conflict.ID)
			if err != nil || got == nil || got.Body != conflict.Body || got.IsConflict != 1 {
				t.Fatalf("failed resolution lost copy: %#v, err %v", got, err)
			}
			if failure == "save-edits" && app.body != "Unsaved requested version" {
				t.Fatal("failed autosave lost editor text")
			}
			if failure != "delete-copy" {
				got, err = app.svc.GetNote(original.ID)
				if err != nil || got == nil || got.Body != original.Body {
					t.Fatalf("failed resolution changed original: %#v, err %v", got, err)
				}
			}
		})
	}
}

func TestNativeKeepOriginalDeleteFailurePreservesDraft(t *testing.T) {
	app, db := openNativeTestApp(t)
	original := addTestNote(t, app.svc, "", "Original", "Original body")
	conflict := &models.Note{Title: "Conflict", Body: "Saved body", IsConflict: 1, ConflictOriginalID: original.ID}
	if err := app.svc.CreateNote(conflict); err != nil {
		t.Fatal(err)
	}
	app.selectedNotebook = conflictsRail
	app.reloadNotes()
	app.title, app.body = "Draft title", "Unsaved editor draft"
	app.markDirty()
	// Keep the draft pending across dialog frames until the explicit flush below.
	app.saveDue = time.Now().Add(time.Hour)
	if _, err := db.Exec(`CREATE TRIGGER reject_delete BEFORE DELETE ON notes BEGIN SELECT RAISE(ABORT, 'fixture delete failure'); END`); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Resolve conflict")
	click(t, tt, "Keep original")
	if !app.dirty || !strings.Contains(app.saveErr, "fixture delete failure") {
		t.Fatalf("failed delete lost dirty draft: dirty=%v error=%q", app.dirty, app.saveErr)
	}
	app.flush()
	got, err := app.svc.GetNote(conflict.ID)
	if err != nil || got == nil || got.Title != "Draft title" || got.Body != "Unsaved editor draft" || got.IsConflict != 1 {
		t.Fatalf("flush after failed delete lost draft: %#v, %v", got, err)
	}
	got, err = app.svc.GetNote(original.ID)
	if err != nil || got == nil || got.Body != original.Body {
		t.Fatalf("original changed: %#v, %v", got, err)
	}
}

func TestNativeConflictCompleteScrollableBodies(t *testing.T) {
	registerFonts()
	for _, state := range []struct {
		name  string
		width int
		dark  bool
	}{{"light", 1280, false}, {"dark", 1280, true}, {"narrow", 600, false}} {
		t.Run(state.name, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			prefix := "# Deployment plan\n\n    preserve indentation\n\n" + strings.Repeat("Shared checklist entry\n", 24)
			original := addTestNote(t, app.svc, "", "Original plan", prefix+"\nORIGINAL: deploy Friday\n")
			conflict := &models.Note{Title: "Local plan", Body: prefix + "\nCONFLICT: deploy Monday\n", IsConflict: 1, ConflictOriginalID: original.ID}
			if err := app.svc.CreateNote(conflict); err != nil {
				t.Fatal(err)
			}
			app.dark = state.dark
			app.selectedNotebook = conflictsRail
			app.reloadNotes()
			app.openResolveConflict()
			tt := ui.NewTester(app.view, state.width, 600)
			tt.Advance(300 * time.Millisecond)
			for _, body := range []string{conflict.Body, original.Body} {
				if _, ok := tt.Find(body); !ok {
					t.Fatalf("comparison omitted full formatted body %q", body)
				}
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
				capture(t, dir, "conflict-"+state.name, tt)
			}
			left, _ := tt.Find("This conflict copy")
			right, _ := tt.Find("Original note")
			panePixels := func(body string) string {
				r, _ := tt.Find(body)
				var buf bytes.Buffer
				// Exclude the scrollbar, which fades when the pointer leaves.
				if err := png.Encode(&buf, tt.Image().SubImage(image.Rect(int(r.X), int(r.Y), int(r.X+r.W)-16, int(r.Y+r.H)))); err != nil {
					t.Fatal(err)
				}
				return buf.String()
			}
			originalBefore := panePixels(original.Body)
			copyBefore := panePixels(conflict.Body)
			tt.Scroll(left.X+50, left.Y+80, 0, 2000)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			copyAfter := panePixels(conflict.Body)
			if copyAfter == copyBefore || panePixels(original.Body) != originalBefore {
				t.Fatal("scrolling the conflict must change only its own pane")
			}
			tt.Scroll(right.X+50, right.Y+80, 0, 2000)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			if panePixels(original.Body) == originalBefore || panePixels(conflict.Body) != copyAfter {
				t.Fatal("scrolling the original must change only its own pane")
			}
			for _, label := range []string{"Cancel", "Keep original", "Keep this version"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(state.width) || r.Y+r.H > 600 {
					t.Fatalf("action %s clipped: %v", label, r)
				}
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
				capture(t, dir, "conflict-"+state.name+"-scrolled", tt)
			}
		})
	}
}

func TestNativeAttachmentPasteUsesSelection(t *testing.T) {
	registerFonts()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"image", "files"} {
		for _, selection := range []string{"all", "caret", "range"} {
			t.Run(kind+"/"+selection, func(t *testing.T) {
				app, db := openNativeTestApp(t)
				note := addTestNote(t, app.svc, "", "Paste target", "αβOLD終")
				app.reloadNotes()
				app.showNote(note.ID)
				tt := ui.NewTester(app.view, 1280, 800)
				click(t, tt, "Edit")
				before, after := "", ""
				if selection == "all" {
					tt.Key(ui.Cmd, ui.KeyA)
				} else {
					tt.Key(0, ui.KeyRight)
					tt.Key(0, ui.KeyRight)
					before, after = "αβ", "OLD終"
					if selection == "range" {
						for range 3 {
							tt.Key(ui.Shift, ui.KeyRight)
						}
						after = "終"
					}
				}
				if kind == "image" {
					tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngData.Bytes()))))
				} else {
					path := filepath.Join(t.TempDir(), "paste.txt")
					if err := os.WriteFile(path, []byte("synthetic attachment"), 0o600); err != nil {
						t.Fatal(err)
					}
					data, err := transfer.FileData(path)
					if err != nil {
						t.Fatal(err)
					}
					tt.SetClipboardData(data)
				}
				tt.Key(ui.Cmd, ui.KeyV)
				tt.Frame()
				tt.Frame()
				linked, err := db.GetResourcesByNote(note.ID)
				if err != nil || len(linked) != 1 {
					t.Fatalf("pasted resources = %#v, %v", linked, err)
				}
				ref := "[paste.txt](:/" + linked[0].ID + ")"
				if kind == "image" {
					ref = "![pasted-image.png](:/" + linked[0].ID + ")"
				}
				if want := before + ref + after; app.body != want {
					t.Fatalf("pasted body = %q, want %q", app.body, want)
				}
				tt.Type("NEXT")
				app.flush()
				got, err := app.svc.GetNote(note.ID)
				if want := before + ref + "NEXT" + after; err != nil || got == nil || got.Body != want {
					t.Fatalf("typing after paste = %#v, %v, want %q", got, err, want)
				}
			})
		}
	}
}

func TestClipperTokenIsReadOnlyAndCopyable(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings { return desktopSettings{APIToken: "first-token"} }
	app.openSettings()
	app.settingsSection = settingsSectionClipper
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Copy clipper token")
	if !tt.HasText("Copied to the clipboard.") {
		t.Fatal("copy did not show a confirmation")
	}
	tt.Type("second-token")
	if app.settings.APIToken != "first-token" {
		t.Fatalf("the read-only token accepted input: %q", app.settings.APIToken)
	}
}

func TestNativeSettingsProtectPasswordsAndKeepActionsVisible(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	stored := desktopSettings{Target: targetServer, Username: "fixture@example.invalid", Password: "fixture-server-secret", MasterPassword: "fixture-master-secret", APIToken: "synthetic-clipper-token"}
	app.loadSettings = func() desktopSettings { return stored }
	app.applySettings = func(s desktopSettings) error { return s.validate() }
	app.openSettings()
	app.settingsSection = settingsSectionSync
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Advance(300 * time.Millisecond)
	var masked bytes.Buffer
	if err := png.Encode(&masked, tt.Image()); err != nil {
		t.Fatal(err)
	}
	// Equal-length secrets must produce exactly the same masked pixels.
	app.settings.Password = "changed-server-secret"
	app.settings.MasterPassword = "changed-master-secret"
	tt.Frame()
	var changed bytes.Buffer
	if err := png.Encode(&changed, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(masked.Bytes(), changed.Bytes()) {
		t.Fatal("changing hidden secrets changed the rendered settings")
	}
	if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
		capture(t, dir, "1280x800-settings-masked", tt)
	}
	click(t, tt, "Show server password")
	var revealed bytes.Buffer
	if err := png.Encode(&revealed, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(changed.Bytes(), revealed.Bytes()) {
		t.Fatal("Show server password did not reveal the field")
	}
	if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
		capture(t, dir, "1280x800-settings-revealed-synthetic", tt)
	}
	click(t, tt, "Cancel")
	app.openSettings()
	app.settingsSection = settingsSectionSync
	tt.Frame()
	if app.settingsReveal || app.settings.Password != stored.Password || app.settings.MasterPassword != stored.MasterPassword {
		t.Fatal("reopening settings did not reset reveal and restore stored values")
	}
	tt.SetSize(900, 600)
	click(t, tt, "Save")
	if !tt.HasText("Enter the Joplin Server URL.") {
		t.Fatal("missing settings validation error")
	}
	for _, label := range []string{"Save settings", "Cancel settings"} {
		r, ok := tt.Find(label)
		if !ok || r.H < 20 || r.Y < 0 || r.Y+r.H > 580 {
			t.Fatalf("%s is clipped at 900x600: %#v", label, r)
		}
	}
	if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
		capture(t, dir, "900x600-settings-error", tt)
	}
	// The clipper page is one section away, and its actions stay visible.
	app.settingsSection = settingsSectionClipper
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	for _, label := range []string{"Copy clipper token", "Save settings", "Cancel settings"} {
		r, ok := tt.Find(label)
		if !ok || r.H < 20 || r.Y < 0 || r.Y+r.H > 580 {
			t.Fatalf("%s is clipped at 900x600: %#v", label, r)
		}
	}
	if r, ok := tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || r.Bounds.H < 20 || r.Bounds.Y < 0 || r.Bounds.Y+r.Bounds.H > 580 {
		t.Fatalf("Regenerate is clipped at 900x600: %#v", r)
	}
	if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
		capture(t, dir, "900x600-settings-clipper", tt)
	}
	click(t, tt, "Cancel")
	if app.settingsOpen {
		t.Fatal("Cancel was not reachable")
	}
}

// TestNativeSettingsTargetPickerFitsTheWindow draws the Nextcloud form and its
// open Sync target list at the review size and at a narrow width: the closed
// picker, all seven options, the folder fields and the actions stay inside the
// window, and the password stays hidden.
func TestNativeSettingsTargetPickerFitsTheWindow(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	app.loadSettings = func() desktopSettings {
		return desktopSettings{
			Target: targetNextcloud, APIToken: "synthetic-clipper-token",
			WebDAVURL:      "https://cloud.example.com/remote.php/dav/files/you/Joplin",
			WebDAVUsername: "fixture@example.invalid",
			WebDAVPassword: "synthetic-webdav-secret",
		}
	}
	app.applySettings = func(s desktopSettings) error { return s.validate() }
	app.openSettings()

	for _, size := range []struct {
		name string
		w, h int
	}{
		{"1280x800-settings-nextcloud", 1280, 800},
		{"960x640-settings-nextcloud", 960, 640},
		// 900x600 is the smallest window the app opens (main.go's MinWidth and
		// MinHeight), so the list has to fit there too.
		{"900x600-settings-nextcloud", 900, 600},
	} {
		tt := ui.NewTester(app.view, size.w, size.h)
		tt.Advance(300 * time.Millisecond)
		// Closed: the control reads the target in effect.
		if _, ok := tt.AccessByRole(ui.RolePopUpButton, "Sync target"); !ok {
			t.Fatalf("no Sync target picker at %s: %v", size.name, tt.Texts())
		}
		if !tt.HasText("Nextcloud") {
			t.Fatalf("the closed picker does not read Nextcloud at %s: %v", size.name, tt.Texts())
		}
		for _, label := range []string{"Save settings", "Cancel settings"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(size.w) || r.Y < 0 || r.Y+r.H > float32(size.h) {
				t.Fatalf("%s is outside the window at %s: %#v", label, size.name, r)
			}
		}
		if tt.HasText("synthetic-webdav-secret") {
			t.Fatalf("the WebDAV password is readable at %s", size.name)
		}
		if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
			capture(t, dir, size.name, tt)
		}

		// Open: all seven options read, each whole, none of them off the window.
		openTargetPicker(t, tt)
		if options := targetOptions(tt); len(options) != len(allSyncTargets()) {
			t.Fatalf("the list at %s shows %v, want %d targets", size.name, options, len(allSyncTargets()))
		}
		for _, info := range tt.AccessAll() {
			if info.Role != ui.RoleOption || info.Bounds.W == 0 {
				continue
			}
			b := info.Bounds
			if b.X < 0 || b.X+b.W > float32(size.w) || b.Y < 0 || b.Y+b.H > float32(size.h) {
				t.Fatalf("option %s runs outside %s: %#v", info.Name, size.name, b)
			}
			if b.H < 24 {
				t.Fatalf("option %s is clipped at %s: %#v", info.Name, size.name, b)
			}
		}
		if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
			capture(t, dir, size.name+"-targets", tt)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()

		// The folder fields may start below the fold; they must scroll in.
		for i := 0; i < 4; i++ {
			if r, ok := tt.Find("Nextcloud password"); ok && r.H >= 20 {
				break
			}
			tt.Scroll(float32(size.w)/2, float32(size.h)/2, 0, 300)
			tt.Frame()
		}
		for _, label := range []string{"Nextcloud folder URL", "Nextcloud username", "Nextcloud password"} {
			if r, ok := tt.Find(label); !ok || r.H < 20 {
				t.Fatalf("%s does not scroll into view at %s: %#v", label, size.name, r)
			}
		}
		// A fresh dialog for the next size, with its scroll back at the top.
		app.settingsOpen = false
		app.openSettings()
	}

	// Dropbox adds its own app fields and the sign-in button. S3 keeps its
	// fields out of this build, which has no S3 driver.
	app.settings.Target = targetDropbox
	dav := ui.NewTester(app.view, 1280, 800)
	dav.Frame()
	for _, label := range []string{"Sync folder path", "Joplin Server URL", "WebDAV folder URL", "Nextcloud folder URL", "S3 endpoint"} {
		if _, ok := dav.Find(label); ok {
			t.Fatalf("Dropbox shows %s", label)
		}
	}
	for _, label := range []string{"Dropbox app key", "Dropbox app secret", "Connect Dropbox"} {
		if _, ok := dav.Find(label); !ok {
			t.Fatalf("Dropbox does not show %q", label)
		}
	}
	if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
		capture(t, dir, "1280x800-settings-dropbox", dav)
	}
}

// TestNativeSettingsSyncCardsFitTheWindow draws the Dropbox card with its
// sign-in and the S3 card with its connection fields at the review sizes: every
// field and action comes into view, and the secrets stay hidden.
func TestNativeSettingsSyncCardsFitTheWindow(t *testing.T) {
	registerFonts()

	for _, size := range []struct {
		name string
		w, h int
	}{{"1280x800", 1280, 800}, {"960x640", 960, 640}, {"900x600", 900, 600}} {
		t.Run(size.name, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			app.dropbox = &fakeDropbox{
				token:   &jsync.DropboxToken{AccessToken: "synthetic-access"},
				account: "Ada Lovelace",
			}
			app.loadSettings = func() desktopSettings {
				return desktopSettings{
					Target: targetDropbox, APIToken: "synthetic-clipper-token",
					DropboxAppKey: "synthetic-app-key", DropboxAppSecret: "synthetic-app-secret",
				}
			}
			app.applySettings = func(s desktopSettings) error { return s.validate() }
			app.openSettings()
			tt := ui.NewTester(app.view, size.w, size.h)
			tt.Advance(200 * time.Millisecond)

			// Scrolls the settings card until label is drawn inside the window.
			// A checkbox's own text is shorter than a field's label.
			reveal := func(label string) {
				t.Helper()
				for i := 0; i < 8; i++ {
					if r, ok := tt.Find(label); ok && r.H >= 12 && r.Y >= 0 && r.Y+r.H <= float32(size.h) {
						return
					}
					tt.Scroll(float32(size.w)/2, float32(size.h)/2, 0, 200)
					tt.Frame()
				}
				r, _ := tt.Find(label)
				t.Fatalf("%s never comes into view at %s: %#v", label, size.name, r)
			}

			for _, label := range []string{"Dropbox app key", "Dropbox app secret"} {
				if r, ok := tt.Find(label); !ok || r.H < 20 {
					t.Fatalf("%s is missing at %s: %#v", label, size.name, r)
				}
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
				capture(t, dir, size.name+"-settings-dropbox", tt)
			}
			for _, label := range []string{"Disconnect Dropbox", "Save settings", "Cancel settings"} {
				if label != "Disconnect Dropbox" {
					if r, ok := tt.Find(label); !ok || r.H < 20 || r.Y+r.H > float32(size.h) {
						t.Fatalf("%s is clipped at %s: %#v", label, size.name, r)
					}
					continue
				}
				reveal(label)
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
				capture(t, dir, size.name+"-settings-dropbox-signin", tt)
			}

			app.settingsOpen = false
			app.dropbox = nil
			app.loadSettings = func() desktopSettings {
				return desktopSettings{
					Target: targetS3, APIToken: "synthetic-clipper-token",
					S3URL: "https://s3.example.invalid", S3Region: "eu-central-1",
					S3Bucket: "joplin-notes", S3AccessKey: "synthetic-access-key",
					S3SecretKey: "synthetic-s3-secret", S3ForcePathStyle: true,
				}
			}
			app.openSettings()
			tt.Frame()
			if _, ok := tt.Find("S3 endpoint"); !ok {
				t.Fatalf("the S3 card has no endpoint field at %s: %v", size.name, tt.Texts())
			}
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
				capture(t, dir, size.name+"-settings-s3", tt)
			}
			reveal("S3 secret key")
			reveal("Path-style addressing")
			if dir := os.Getenv("NATIVE_SAFETY_CAPTURE_DIR"); dir != "" {
				capture(t, dir, size.name+"-settings-s3-bottom", tt)
			}
		})
	}
}

// TestNativeSettingsSyncFormsCompactAt900 keeps all three sync forms above the
// fold at 900x634 in both themes: short fields share a paired row, the
// connection state and Connect action live in the fixed footer beside Cancel
// and Save, and a validation error does not push the footer off the window.
func TestNativeSettingsSyncFormsCompactAt900(t *testing.T) {
	cases := []struct {
		name, target, status, action string
		settings                     desktopSettings
	}{
		{"webdav", "WebDAV", "Configured for WebDAV", "", desktopSettings{
			Target: targetWebDAV, WebDAVURL: "https://dav.example.com/notes", WebDAVUsername: "leo", WebDAVPassword: "secret",
		}},
		{"dropbox", "Dropbox", "Not connected", "Connect Dropbox", desktopSettings{
			Target: targetDropbox, DropboxAppKey: "app-key", DropboxAppSecret: "app-secret",
		}},
		{"s3", "S3", "Configured for S3", "", desktopSettings{
			Target: targetS3, S3URL: "https://s3.example.invalid", S3Region: "eu-central-1",
			S3Bucket: "joplin-notes", S3AccessKey: "access-key", S3SecretKey: "secret-key",
		}},
	}
	for _, size := range [][2]int{{900, 634}, {1280, 800}} {
		for _, dark := range []bool{false, true} {
			for _, tc := range cases {
				name := fmt.Sprintf("%s/%dx%d/dark=%v", tc.name, size[0], size[1], dark)
				app, _ := openNativeTestApp(t)
				app.dark = dark
				app.applySettings = func(s desktopSettings) error { return s.validate() }
				app.loadSettings = func() desktopSettings { return tc.settings }
				app.openSettings()
				app.settingsSection = settingsSectionSync
				tt := ui.NewTester(app.view, size[0], size[1])
				tsettle := func() {
					tt.Frame()
					tt.Advance(220 * time.Millisecond)
					tt.Frame()
					tt.Advance(220 * time.Millisecond)
					tt.Frame()
				}
				tsettle()
				if app.settingsScroll.MaxY > app.settingsScroll.Y+0.5 {
					t.Fatalf("%s: sync form scrolls Y=%v MaxY=%v", name, app.settingsScroll.Y, app.settingsScroll.MaxY)
				}
				labels := []string{tc.status, "Save settings", "Cancel settings"}
				switch tc.settings.Target {
				case targetWebDAV:
					labels = append(labels, "WebDAV folder URL", "WebDAV username", "WebDAV password")
				case targetDropbox:
					labels = append(labels, "Dropbox app key", "Dropbox app secret")
				case targetS3:
					labels = append(labels, "S3 endpoint", "S3 region", "S3 bucket", "S3 access key", "S3 secret key", "Path-style addressing")
				}
				if tc.action != "" {
					labels = append(labels, tc.action)
				}
				for _, label := range labels {
					r, ok := tt.Find(label)
					if !ok || r.H < 12 || r.Y < 0 || r.Y+r.H > float32(size[1]) {
						t.Fatalf("%s: %q not visible: %#v found=%v", name, label, r, ok)
					}
				}
				// The footer state shares a row with Save and Cancel.
				status, _ := tt.Find(tc.status)
				save, _ := tt.Find("Save settings")
				if diff := status.Y + status.H/2 - (save.Y + save.H/2); diff < -12 || diff > 12 {
					t.Fatalf("%s: footer status y=%v does not align with Save y=%v", name, status.Y, save.Y)
				}

				// A validation error line stays above the footer without
				// pushing either button off the window.
				app.settingsErr = "Enter a valid address."
				tsettle()
				for _, label := range []string{"Enter a valid address.", "Save settings", "Cancel settings"} {
					r, ok := tt.Find(label)
					if !ok || r.H < 10 || r.Y < 0 || r.Y+r.H > float32(size[1]) {
						t.Fatalf("%s: %q clipped with error: %#v found=%v", name, label, r, ok)
					}
				}
			}
		}
	}
}

// TestNativeSettingsFitsLeoLaptopHeight checks the compact settings forms at
// the real window height (~745 px content): the sync form with a long clipper
// token, the Web Clipper page and the Security page fit without scrolling on
// every platform, so the bar never paints over a card and the footer and page
// actions stay visible.
func TestNativeSettingsFitsLeoLaptopHeight(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	app.dropbox = &fakeDropbox{
		token:   &jsync.DropboxToken{AccessToken: "synthetic-access"},
		account: "Liu Shijun",
	}
	app.loadSettings = func() desktopSettings {
		return desktopSettings{
			Target: targetDropbox, APIToken: strings.Repeat("a", 90),
			DropboxAppKey: "m044w3cvmxhzvop",
		}
	}
	app.applySettings = func(s desktopSettings) error { return s.validate() }
	app.openSettings()
	app.settingsSection = settingsSectionSync
	tt := ui.NewTester(app.view, 1280, 745)
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if app.settingsScroll.MaxY > app.settingsScroll.Y+0.5 {
		t.Fatalf("sync page overflows at 745: scroll Y=%v MaxY=%v", app.settingsScroll.Y, app.settingsScroll.MaxY)
	}
	for _, label := range []string{
		"Show Dropbox app secret", "Dropbox app secret", "Disconnect Dropbox",
		"Save settings", "Cancel settings",
	} {
		r, ok := tt.Find(label)
		if !ok || r.H < 12 || r.Y < 0 || r.Y+r.H > 745 {
			t.Fatalf("%s is clipped at 1280x745: %#v, found=%v", label, r, ok)
		}
	}
	app.settingsSection = settingsSectionClipper
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if app.settingsScroll.MaxY > app.settingsScroll.Y+0.5 {
		t.Fatalf("clipper page overflows at 745: scroll Y=%v MaxY=%v", app.settingsScroll.Y, app.settingsScroll.MaxY)
	}
	for _, label := range []string{"Copy clipper token", "Save settings", "Cancel settings"} {
		r, ok := tt.Find(label)
		if !ok || r.H < 12 || r.Y < 0 || r.Y+r.H > 745 {
			t.Fatalf("%s is clipped at 1280x745: %#v, found=%v", label, r, ok)
		}
	}
	if r, ok := tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || r.Bounds.H < 12 || r.Bounds.Y < 0 || r.Bounds.Y+r.Bounds.H > 745 {
		t.Fatalf("Regenerate is clipped at 1280x745: %#v", r)
	}
	app.settingsSection = settingsSectionSecurity
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if app.settingsScroll.MaxY > app.settingsScroll.Y+0.5 {
		t.Fatalf("security page overflows at 745: scroll Y=%v MaxY=%v", app.settingsScroll.Y, app.settingsScroll.MaxY)
	}
	for _, label := range []string{
		"Show master password", "E2EE master password",
		"E2EE is off. Add a master password to encrypt synced notes.",
		"Save settings", "Cancel settings",
	} {
		r, ok := tt.Find(label)
		if !ok || r.H < 12 || r.Y < 0 || r.Y+r.H > 745 {
			t.Fatalf("%s is clipped at 1280x745: %#v, found=%v", label, r, ok)
		}
	}
}

func TestNativeHistoryClearsUnrelatedTag(t *testing.T) {
	app, _ := openNativeTestApp(t)
	alpha := addTestNote(t, app.svc, "", "Alpha", "untagged")
	beta := addTestNote(t, app.svc, "", "Beta", "tagged")
	tag := &models.Tag{Title: "Only beta"}
	if err := app.svc.CreateTag(tag); err != nil {
		t.Fatal(err)
	}
	if err := app.svc.AddTag(beta.ID, tag.ID); err != nil {
		t.Fatal(err)
	}
	app.reloadTags()
	app.selectedID = alpha.ID
	app.reloadNotes()
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Open notebooks")
	click(t, tt, "Only beta")
	if runtime.GOOS == "darwin" {
		tt.Key(ui.Cmd, ui.KeyBracketLeft)
	} else {
		tt.Key(ui.Alt, ui.KeyLeft)
	}
	if app.selectedTag != "" || app.selectedID != alpha.ID || app.selectedNote < 0 || !tt.HasText("Alpha") {
		t.Fatalf("history retained incompatible filter: tag %q, selected %q, row %d", app.selectedTag, app.selectedID, app.selectedNote)
	}
}

func TestNativeBulkMoveRefreshesCounts(t *testing.T) {
	app, _ := openNativeTestApp(t)
	inbox, target := &models.Folder{Title: "Inbox"}, &models.Folder{Title: "Target"}
	for _, folder := range []*models.Folder{inbox, target} {
		if err := app.svc.CreateNotebook(folder); err != nil {
			t.Fatal(err)
		}
	}
	addTestNote(t, app.svc, inbox.ID, "Alpha", "first")
	addTestNote(t, app.svc, inbox.ID, "Beta", "second")
	addTestNote(t, app.svc, inbox.ID, "Gamma", "stays")
	app.reloadNotebooks()
	app.selectedNotebook = inbox.ID
	app.reloadNotes()
	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Alpha")
	if err := tt.ClickWith(ui.Cmd, "Beta"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "Move selected notes")
	click(t, tt, "Move to Target")
	if app.notebookByID(inbox.ID).NoteCount != 1 || app.notebookByID(target.ID).NoteCount != 2 || len(app.notes) != 1 || app.notes[0].Title != "Gamma" {
		t.Fatalf("bulk move left stale notebook counts or rows: Inbox %#v, Target %#v, rows %#v", app.notebookByID(inbox.ID), app.notebookByID(target.ID), app.notes)
	}
}

// TestDisconnectStopsTheSyncEngine covers the disconnect: the running engine
// holds the old authorization and would write a refreshed token back.
func TestDisconnectStopsTheSyncEngine(t *testing.T) {
	app, db := openNativeTestApp(t)
	link := &fakeDropbox{token: &jsync.DropboxToken{AccessToken: "a", RefreshToken: "r"}}
	app.dropbox = link

	folder := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &backend{
		db:     db,
		cncl:   ctx,
		status: &syncStatus{metrics: newUIMetrics()},
		cfg:    &config.Config{SyncTarget: targetFolder, LocalDir: folder},
	}
	if err := b.startSyncLocked(jsync.NewLocalFolderBackend(folder)); err != nil {
		t.Fatalf("startSyncLocked: %v", err)
	}
	if b.engine == nil {
		t.Fatal("no engine to stop")
	}
	app.be = b

	app.disconnectDropbox()
	if b.engine != nil || b.syncCancel != nil {
		t.Fatal("the engine kept running after Disconnect")
	}
	if link.token != nil {
		t.Fatal("the token was not removed")
	}
}

// TestKeychainDisconnectStaysOffAfterRestart covers official Keychain mode,
// where the authorization is read from Joplin's profile on every start: a
// Disconnect must survive a restart instead of syncing again.
func TestKeychainDisconnectStaysOffAfterRestart(t *testing.T) {
	profile := syntheticOfficialProfile(t)
	cfgPath := filepath.Join(profile, "settings.json")
	if err := os.WriteFile(cfgPath, []byte(`{"sync.target":7,"api.token":"test-api-token"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	launch := launchSettings{ReuseOfficialKeychain: true,
		keychain: func() ([]byte, error) { return []byte("fake wrapping key"), nil }}
	// No sync pass here, so the fixture never contacts Dropbox.
	be, err := startBackend(cfgPath, profile, true, "127.0.0.1:0", launch)
	if err != nil {
		t.Fatal(err)
	}
	if be.cfg.DropboxAuth == "" {
		t.Fatal("the fixture did not recover the official authorization")
	}
	app, _ := openNativeTestApp(t)
	app.be, app.db = be, be.db
	app.settingsDropboxConnected = true
	app.dropbox = &fakeDropbox{token: &jsync.DropboxToken{AccessToken: "a", RefreshToken: "r"}}
	app.disconnectDropbox()
	if app.settingsDropboxErr != "" || app.settingsDropboxConnected {
		t.Fatalf("Disconnect left error %q and connected %v", app.settingsDropboxErr, app.settingsDropboxConnected)
	}
	if off, err := be.db.GetSetting(settingDropboxOff); err != nil || off != "1" {
		t.Fatalf("Disconnect did not record itself: %q %v", off, err)
	}
	be.Close()

	again, err := startBackend(cfgPath, profile, false, "127.0.0.1:0", launch)
	if err != nil {
		t.Fatalf("the app did not start after Disconnect: %v", err)
	}
	defer again.Close()
	if again.engine != nil {
		t.Fatal("a restart after Disconnect started syncing again")
	}
	if again.cfg.SyncTarget != 7 || again.Settings().Target != 7 {
		t.Fatal("a restart after Disconnect hid the target from Settings")
	}
}

// TestDisconnectStateFailureIsNotReportedAsDone covers the write that makes a
// Keychain-mode Disconnect stick: when it fails, the footer must say so.
func TestDisconnectStateFailureIsNotReportedAsDone(t *testing.T) {
	app, db := openNativeTestApp(t)
	app.dropbox = &fakeDropbox{token: &jsync.DropboxToken{AccessToken: "a", RefreshToken: "r"}}
	app.settingsDropboxConnected = true
	app.be = &backend{launch: launchSettings{ReuseOfficialKeychain: true}, cncl: context.Background(),
		status: &syncStatus{metrics: newUIMetrics()}}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	app.disconnectDropbox()
	if app.settingsDropboxErr == "" {
		t.Fatal("a failed Disconnect state write was reported as done")
	}
	if app.settingsDropboxConnected {
		t.Fatal("the card still says connected after the token went")
	}
	if app.dropbox.(*fakeDropbox).token != nil {
		t.Fatal("the state write ran before the token was removed")
	}
}

// TestSampleNotebookOpensTheTourOnce covers the one automatic tour: it opens
// when the sample notebook is made from the card, never again by itself, and
// Help still opens it without clearing that record.
func TestSampleNotebookOpensTheTourOnce(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.welcomeOpen = true
	app.startSampleNotebook()
	if app.welcomeOpen {
		t.Fatal("the card stayed open after the sample notebook")
	}
	if !app.tourOpen || app.tourStep != 0 {
		t.Fatal("the tour did not open after the sample notebook")
	}
	// Closing it early must not bring it back.
	app.tourOpen = false
	restart := newNativeApp(app.db)
	restart.welcomeCheck()
	restart.tourOfferCheck()
	if restart.tourOpen {
		t.Fatal("the tour opened again on its own after a restart")
	}
	// Help opens it at any time and keeps the record.
	item := menuItemNamed(t, restart.appMenu(), "Quick Tour")
	item.Click(item, nil)
	if !restart.tourOpen {
		t.Fatal("Help ▸ Quick Tour stopped working")
	}
	if state, err := app.db.GetSetting(settingTourState); err != nil || state != tourSeen {
		t.Fatalf("Help changed the tour record to %q (%v)", state, err)
	}
	third := newNativeApp(app.db)
	third.welcomeCheck()
	third.tourOfferCheck()
	if third.tourOpen {
		t.Fatal("the tour opened by itself after Help had opened it")
	}
}

// TestTourOfferWaitsForAnOpenDialog covers the deferral: a dialog that is
// already open wins, and the offer is made on the next start.
func TestTourOfferWaitsForAnOpenDialog(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.welcomeOpen, app.historyOpen = true, true
	app.startSampleNotebook()
	if app.tourOpen {
		t.Fatal("the tour stacked on an open dialog")
	}
	if state, err := app.db.GetSetting(settingTourState); err != nil || state != tourPending {
		t.Fatalf("a blocked offer was not left pending: %q (%v)", state, err)
	}
	app.historyOpen = false
	next := newNativeApp(app.db)
	next.welcomeCheck()
	next.tourOfferCheck()
	if !next.tourOpen {
		t.Fatal("the deferred tour did not open on the next start")
	}
}

// TestModalsBlockMenuActions covers the menu bar, which still works while a
// dialog is open: a menu action must not change the vault behind the dialog.
func TestModalsBlockMenuActions(t *testing.T) {
	dialogs := []struct {
		name string
		set  func(*nativeApp, bool)
	}{
		{"note history", func(a *nativeApp, on bool) { a.historyOpen = on }},
		{"quick tour", func(a *nativeApp, on bool) { a.tourOpen = on }},
		{"markdown import", func(a *nativeApp, on bool) { a.mdImportOpen = on }},
	}
	for _, d := range dialogs {
		app, _ := openNativeTestApp(t)
		item := menuItemNamed(t, app.appMenu(), "New Tag…")
		d.set(app, true)
		item.Click(item, nil)
		if app.tagOpen {
			t.Fatalf("%s: a menu action ran behind the dialog", d.name)
		}
		d.set(app, false)
		item.Click(item, nil)
		if !app.tagOpen {
			t.Fatalf("%s: the menu action stayed blocked after the dialog closed", d.name)
		}
	}
}

// menuItemNamed finds a menu item by its label, in any submenu.
func menuItemNamed(t *testing.T, m *mygo.Menu, label string) *mygo.MenuItem {
	t.Helper()
	var walk func([]*mygo.MenuItem) *mygo.MenuItem
	walk = func(items []*mygo.MenuItem) *mygo.MenuItem {
		for _, item := range items {
			if item.Label == label && item.Click != nil {
				return item
			}
			if found := walk(item.Submenu); found != nil {
				return found
			}
		}
		return nil
	}
	if item := walk(m.Items()); item != nil {
		return item
	}
	t.Fatalf("no menu item %q", label)
	return nil
}

// TestLongClipperTokenStaysEditable covers a token too long to fit: the field
// must show it in full and take input, not turn read-only.
// TestLongClipperTokenStaysReadOnlyAndCopyable covers a token too long to fit:
// the row keeps the whole value for Copy, and the token stays read-only.
func TestLongClipperTokenStaysReadOnlyAndCopyable(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	long := strings.Repeat("k7Qm2Xz9", 24)
	app.loadSettings = func() desktopSettings { return desktopSettings{Target: targetOff, APIToken: long} }
	app.openSettings()
	app.settingsSection = settingsSectionClipper
	if app.settings.APIToken != long {
		t.Fatal("the dialog did not load the whole token")
	}
	tt := ui.NewTester(app.view, 1280, 800)
	if _, ok := tt.Find("Clipper API token"); !ok {
		t.Fatal("the token field is not reachable")
	}
	click(t, tt, "Copy clipper token")
	if !app.settingsCopied {
		t.Fatal("Copy did not use the whole token")
	}
	tt.Click("Clipper API token")
	tt.Type("Z")
	if app.settings.APIToken != long {
		t.Fatalf("a long token refused to stay read-only: %d characters", len(app.settings.APIToken))
	}
}

// TestRestartAfterDisconnectShowsNoFailure covers the next start: the recorded
// Disconnect keeps the target from running, so the footer has nothing to
// report and says Not synced yet.
func TestRestartAfterDisconnectShowsNoFailure(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	body := `{"sync.target":7,"sync.7.appKey":"fixture-key","api.token":"t"}`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "vault")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	be, err := startBackend(cfgPath, dataDir, false, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if line := syncNoticeFor(be.SyncState()).Line; line != "Dropbox needs reauthorization" {
		t.Fatalf("the fixture footer reads %q", line)
	}
	app, _ := openNativeTestApp(t)
	app.be, app.db = be, be.db
	app.dropbox = &fakeDropbox{token: &jsync.DropboxToken{AccessToken: "a", RefreshToken: "r"}}
	app.disconnectDropbox()
	be.Close()

	again, err := startBackend(cfgPath, dataDir, false, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.engine != nil {
		t.Fatal("a restart after Disconnect started syncing")
	}
	if line := syncNoticeFor(again.SyncState()).Line; line != "Not synced yet" {
		t.Fatalf("the footer reads %q after a restart", line)
	}
}

// TestStartupWithoutADropboxTokenStartsLocal covers a vault that was
// disconnected: the app must open, say what to do, and keep the notes local.
func TestStartupWithoutADropboxTokenStartsLocal(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	body := `{"sync.target":7,"sync.7.appKey":"fixture-key","api.token":"t"}`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "vault")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := startBackend(cfgPath, dataDir, false, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("a disconnected Dropbox vault did not start: %v", err)
	}
	defer b.Close()
	if b.engine != nil {
		t.Fatal("sync started without a token")
	}
	if got := b.SyncState(); got.Kind != syncFailureAuth {
		t.Fatalf("footer kind = %v, want the reauthorization notice", got.Kind)
	}
}

// TestCancelAfterSignInKeepsTheOldAccount covers a staged account switch.
func TestCancelAfterSignInKeepsTheOldAccount(t *testing.T) {
	app, _ := openNativeTestApp(t)
	draft := desktopSettings{Target: targetDropbox, DropboxAppKey: "fixture-key", APIToken: "token-1"}
	app.loadSettings = func() desktopSettings { return draft }
	app.applySettings = func(s desktopSettings) error {
		draft = s
		return nil
	}
	old := &jsync.DropboxToken{AccessToken: "old-access", RefreshToken: "old-refresh"}
	link := &fakeDropbox{token: old, account: "Ada Lovelace"}
	app.dropbox = link
	app.openURL = func(*ui.Context, string) {}

	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	waitForText(t, tt, "Connected as Ada Lovelace")

	// Disconnect, then sign in as someone else, then cancel: the account the
	// dialog opened with must come back.
	click(t, tt, "Disconnect Dropbox")
	tt.Frame()
	link.account = "Grace Hopper"
	click(t, tt, "Connect Dropbox")
	waitForText(t, tt, "Connected as Grace Hopper")
	if link.token != old {
		t.Fatal("sign-in changed the saved account before Save")
	}

	click(t, tt, "Cancel")
	tt.Frame()
	if link.token == nil || link.token.AccessToken != "old-access" {
		t.Fatalf("Cancel left the new account connected: %+v", link.token)
	}
}

// slowDropbox holds the account lookup until the test releases it.
type slowDropbox struct {
	fakeDropbox
	release chan struct{}
}

func (s *slowDropbox) Account(ctx context.Context, token *jsync.DropboxToken) (string, error) {
	<-s.release
	return s.fakeDropbox.Account(ctx, token)
}

// TestLateAccountLookupDoesNotReconnect covers a slow lookup: its answer must
// not flip the card back to connected after Disconnect.
func TestLateAccountLookupDoesNotReconnect(t *testing.T) {
	app, db := openNativeTestApp(t)
	draft := desktopSettings{Target: targetDropbox, DropboxAppKey: "fixture-key", APIToken: "token-1"}
	app.loadSettings = func() desktopSettings { return draft }
	app.applySettings = func(s desktopSettings) error {
		draft = s
		return nil
	}
	link := &slowDropbox{
		fakeDropbox: fakeDropbox{token: &jsync.DropboxToken{AccessToken: "a"}, account: "Ada Lovelace"},
		release:     make(chan struct{}),
	}
	app.dropbox = link

	tt := ui.NewTester(app.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Disconnect Dropbox")
	tt.Frame()
	close(link.release)
	for i := 0; i < 100; i++ {
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if app.settingsDropboxConnected {
		t.Fatal("a late lookup reconnected the card")
	}
	if got, _ := db.GetSetting(settingDropboxAccount); got != "" {
		t.Fatalf("a late lookup wrote the account back: %q", got)
	}
}

func TestCancelFirstDropboxSignIn(t *testing.T) {
	a, db := openNativeTestApp(t)
	a.loadSettings = func() desktopSettings {
		return desktopSettings{Target: targetDropbox, DropboxAppKey: "fixture-key", APIToken: "test"}
	}
	link := &fakeDropbox{account: "New account"}
	a.dropbox = link
	a.openURL = func(*ui.Context, string) {}
	tt := ui.NewTester(a.view, 1280, 800)
	click(t, tt, "Settings")
	click(t, tt, "Connect Dropbox")
	waitForText(t, tt, "Connected as New account")
	click(t, tt, "Cancel")
	tt.Frame()
	name, err := db.GetSetting(settingDropboxAccount)
	if err != nil || name != "" || link.token != nil || a.settingsDropboxDraft != nil {
		t.Fatalf("cancel retained first sign-in, name=%q err=%v", name, err)
	}
}

func TestCancelPreservesRefreshedDropboxToken(t *testing.T) {
	a, db := openNativeTestApp(t)
	dir := t.TempDir()
	a.dropbox = vaultDropbox{dataDir: func() string { return dir }}
	for key, value := range map[string]string{settingDropboxAccount: "account", settingDropboxID: "dbid:1"} {
		if err := db.SetSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	put := func(value string) {
		t.Helper()
		if err := jsync.SaveDropboxToken(dir, &jsync.DropboxToken{AccountID: "dbid:1", AccessToken: value, RefreshToken: value}); err != nil {
			t.Fatal(err)
		}
	}
	put("prior")
	tt := ui.NewTester(a.view, 1280, 800)
	click(t, tt, "Settings")
	put("rotated")
	click(t, tt, "Cancel")
	tt.Frame()
	tok, err := jsync.LoadDropboxToken(dir, "")
	if err != nil || tok == nil || tok.RefreshToken != "rotated" {
		t.Fatalf("Cancel lost the rotated token: %v", err)
	}
}

type delayedDropbox struct {
	fakeDropbox
	release chan struct{}
}

func (d *delayedDropbox) Connect(ctx context.Context, key, secret string, open func(string)) (*jsync.DropboxToken, string, error) {
	<-d.release // Deliberately ignore cancellation, including a late browser URL.
	return d.fakeDropbox.Connect(ctx, key, secret, open)
}
func TestDropboxLateSignInAfterCancel(t *testing.T) {
	a, _ := openNativeTestApp(t)
	link := &delayedDropbox{release: make(chan struct{})}
	a.dropbox = link
	a.openURL = func(*ui.Context, string) { t.Fatal("opened cancelled sign-in") }
	a.openSettings()
	a.settings.DropboxAppKey = "key"
	a.connectDropbox()
	reply := a.settingsDropboxDone
	a.cancelDropbox()
	close(link.release)
	select {
	case <-reply:
	case <-time.After(3 * time.Second):
		t.Fatal("no reply")
	}
	a.pollDropbox(nil)
	if link.token != nil || a.settingsDropboxDraft != nil || a.settingsDropboxConnected {
		t.Fatal("cancelled authorization replaced credentials")
	}
}

func TestDropboxKeychainAccountIdentity(t *testing.T) {
	a, db := openNativeTestApp(t)
	cached := &jsync.DropboxToken{AccountID: "old"}
	link := &fakeDropbox{token: cached, account: "Official"}
	a.dropbox = link
	a.be = &backend{launch: launchSettings{ReuseOfficialKeychain: true}, cfg: &config.Config{DropboxAuth: `{"access_token":"synthetic","account_id":"official"}`}}
	if err := db.SetSetting(settingDropboxID, "old"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSetting(settingDropboxAccount, "Old"); err != nil {
		t.Fatal(err)
	}
	a.openSettings()
	if !a.settingsDropboxConnected || a.settingsDropboxAccount == "Old" {
		t.Fatal("used cached account instead of Keychain")
	}
	stale := a.settingsDropboxName
	a.disconnectDropbox()
	a.connectDropbox()
	if a.settingsDropboxDraft == nil || a.settingsDropboxDraft.token.AccountID != "official" || link.url != "" {
		t.Fatal("reconnect did not use official identity")
	}
	if stale == a.settingsDropboxName {
		t.Fatal("reused old lookup channel")
	}
	a.cancelDropbox()
	if link.token != cached {
		t.Fatal("Keychain mode changed the on-disk credential")
	}
}

func TestDropboxFailedSaveKeepsLatestCredentials(t *testing.T) {
	a, db := openNativeTestApp(t)
	if err := db.SetSetting(settingDropboxOff, "1"); err != nil {
		t.Fatal(err)
	}
	link := &fakeDropbox{}
	a.dropbox = link
	a.openSettings()
	a.settings = desktopSettings{Target: targetDropbox, DropboxAppKey: "key", APIToken: "test"}
	a.settingsDropboxDraft = &dropboxDone{token: &jsync.DropboxToken{AccountID: "new"}}
	rotated := &jsync.DropboxToken{RefreshToken: "rotated"}
	link.token = rotated
	err := a.applyDropboxDraft(func(desktopSettings) error {
		if link.token.AccountID != "new" || dropboxDisconnected(db) {
			t.Fatal("apply did not see the new credentials")
		}
		return fmt.Errorf("save failed")
	})
	if err == nil || link.token != rotated || !dropboxDisconnected(db) {
		t.Fatal("failed Save lost the prior authorization state")
	}
}
