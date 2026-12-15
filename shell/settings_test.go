package main

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/store"
)

func TestDesktopSettingsRoundTrip(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "vault"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer db.Close()

	if _, ok, err := loadStoredSettings(db); err != nil || ok {
		t.Fatalf("fresh vault: ok=%v err=%v, want no stored settings", ok, err)
	}

	saved := desktopSettings{
		Target:         targetServer,
		ServerURL:      " https://sync.example.com ",
		Username:       "me@example.com",
		Password:       "secret",
		MasterPassword: "  spaced master  ",
		APIToken:       "token-1",
	}
	if err := saved.save(db); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, ok, err := loadStoredSettings(db)
	if err != nil || !ok {
		t.Fatalf("load: ok=%v err=%v", ok, err)
	}
	// Trimmed fields are trimmed; secrets keep their bytes.
	want := saved
	want.ServerURL = "https://sync.example.com"
	if got != want {
		t.Fatalf("loaded = %+v, want %+v", got, want)
	}

	// A later save rewrites every field, so clearing one really clears it.
	if err := (desktopSettings{Target: targetOff, MasterPassword: "m", APIToken: "token-2"}).save(db); err != nil {
		t.Fatalf("second save: %v", err)
	}
	got, _, err = loadStoredSettings(db)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Target != targetOff || got.ServerURL != "" || got.Password != "" || got.APIToken != "token-2" {
		t.Fatalf("after clearing = %+v", got)
	}
}

func TestDesktopSettingsValidate(t *testing.T) {
	base := desktopSettings{Target: targetFolder, LocalDir: "/tmp/sync", APIToken: "token"}
	cases := []struct {
		name string
		s    desktopSettings
		ok   bool
	}{
		{"local only", desktopSettings{Target: targetOff, APIToken: "token"}, true},
		{"file system", base, true},
		{"folder without path", desktopSettings{Target: targetFolder, APIToken: "token"}, false},
		{"server without url", desktopSettings{Target: targetServer, Username: "u", Password: "p", APIToken: "token"}, false},
		{"server without credentials", desktopSettings{Target: targetServer, ServerURL: "https://x", APIToken: "token"}, false},
		{"server", desktopSettings{Target: targetServer, ServerURL: "https://x", Username: "u", Password: "p", APIToken: "token"}, true},
		{"empty clipper token", desktopSettings{Target: targetOff, APIToken: "  "}, false},
		// Dropbox needs the app key its sign-in runs with.
		{"dropbox without app key", desktopSettings{Target: 7, APIToken: "token"}, false},
		{"dropbox", desktopSettings{Target: 7, DropboxAppKey: "key", APIToken: "token"}, true},
		{"unknown target", desktopSettings{Target: 4, APIToken: "token"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.s.validate()
			if tc.ok && err != nil {
				t.Fatalf("validate = %v, want nil", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("validate accepted invalid settings")
			}
		})
	}

	for _, key := range []string{"AWS_ACCESS_KEY_ID", "ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "SECRET_ACCESS_KEY"} {
		t.Setenv(key, "")
	}
	for _, tc := range []struct {
		name string
		s    desktopSettings
		ok   bool
	}{
		// An empty endpoint means AWS's own, so only the bucket and the key
		// pair are needed.
		{"s3 without endpoint", desktopSettings{Target: 8, APIToken: "token", S3Bucket: "b", S3AccessKey: "a", S3SecretKey: "s"}, true},
		{"s3 without bucket", desktopSettings{Target: 8, APIToken: "token", S3URL: "https://x", S3AccessKey: "a", S3SecretKey: "s"}, false},
		{"s3 without keys", desktopSettings{Target: 8, APIToken: "token", S3URL: "https://x", S3Bucket: "b"}, false},
		{"s3", desktopSettings{Target: 8, APIToken: "token", S3URL: "https://x", S3Bucket: "b", S3AccessKey: "a", S3SecretKey: "s"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.s.validate(); (err == nil) != tc.ok {
				t.Fatalf("validate = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestDesktopSettingsApplyToConfig(t *testing.T) {
	cfg := &config.Config{SyncTarget: 8, S3Bucket: "bucket", S3Region: "region"}
	settingsFromConfig(cfg).applyTo(cfg)
	if cfg.SyncTarget != 8 || cfg.S3Bucket != "bucket" || cfg.S3Region != "region" {
		t.Fatalf("applyTo dropped the file-configured S3 fields: %+v", cfg)
	}

	desktopSettings{Target: targetFolder, LocalDir: " /vault/sync ", APIToken: "t"}.applyTo(cfg)
	if cfg.SyncTarget != targetFolder || cfg.LocalDir != "/vault/sync" || cfg.NoSync {
		t.Fatalf("applyTo folder = %+v", cfg)
	}

	desktopSettings{Target: targetOff, APIToken: "t"}.applyTo(cfg)
	if !cfg.NoSync || cfg.SyncTarget != targetOff {
		t.Fatalf("local-only applyTo = %+v", cfg)
	}

	// settingsFromConfig reports a -no-sync run as local only.
	if got := settingsFromConfig(cfg); got.Target != targetOff {
		t.Fatalf("settingsFromConfig(-no-sync) target = %d", got.Target)
	}
}

// TestS3SettingsAcceptEnvCredentialsAndDefaultEndpoint covers a profile that
// takes its key pair from the environment and leaves the endpoint to AWS. The
// driver supports both, and the dialog used to refuse them.
func TestS3SettingsAcceptEnvCredentialsAndDefaultEndpoint(t *testing.T) {
	for _, key := range []string{"AWS_ACCESS_KEY_ID", "ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "SECRET_ACCESS_KEY"} {
		t.Setenv(key, "")
	}
	s := desktopSettings{Target: targetS3, S3Bucket: "notes", APIToken: "token-1"}
	if err := s.validate(); err == nil {
		t.Fatal("an S3 profile with no key pair and no environment credentials saved")
	}
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-secret")
	if err := s.validate(); err != nil {
		t.Fatalf("environment credentials were refused: %v", err)
	}
	if strings.TrimSpace(s.S3URL) != "" {
		t.Fatalf("the test profile has an endpoint: %q", s.S3URL)
	}
}

// TestIncompleteStoredSettingsKeepTheConfigTarget covers an upgrade: an older
// version stored a target before its fields existed, and applying that over a
// working config file used to stop the app from starting.
func TestIncompleteStoredSettingsKeepTheConfigTarget(t *testing.T) {
	cfg := &config.Config{SyncTarget: 6, WebDAVURL: "https://dav.example.com/x", APIToken: "from-config"}
	overlayStoredSettings(cfg, desktopSettings{Target: 6, APIToken: "from-dialog"})
	if cfg.SyncTarget != 6 || cfg.WebDAVURL != "https://dav.example.com/x" {
		t.Fatalf("the incomplete overlay blanked the config: target=%d url=%q", cfg.SyncTarget, cfg.WebDAVURL)
	}
	if cfg.APIToken != "from-dialog" {
		t.Fatalf("the overlay's token was dropped: %q", cfg.APIToken)
	}

	// A complete overlay still wins, so clearing a field in the dialog clears it.
	cfg = &config.Config{SyncTarget: 6, WebDAVURL: "https://old.example.com/x"}
	overlayStoredSettings(cfg, desktopSettings{Target: targetFolder, LocalDir: "/tmp/notes"})
	if cfg.SyncTarget != targetFolder || cfg.LocalDir != "/tmp/notes" || cfg.WebDAVURL != "" {
		t.Fatalf("a complete overlay did not apply: %+v", cfg)
	}
}

// Every validation message is a sentence: a capital first letter and a full
// stop. The dialog shows these strings as they are.
func TestSettingsValidationMessagesAreSentences(t *testing.T) {
	cases := []desktopSettings{
		{Target: targetOff},
		{Target: targetFolder},
		{Target: targetServer},
		{Target: targetWebDAV},
		{Target: targetNextcloud},
		{Target: targetDropbox},
		{Target: targetS3},
		{Target: 99},
	}
	for _, s := range cases {
		err := s.validate()
		if err == nil {
			t.Fatalf("target %d validated with no error", s.Target)
		}
		msg := err.Error()
		first := []rune(msg)[0]
		if !unicode.IsUpper(first) || !strings.HasSuffix(msg, ".") {
			t.Errorf("target %d message %q is not a sentence", s.Target, msg)
		}
	}
}
