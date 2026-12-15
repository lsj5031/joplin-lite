package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

func TestRestartAuthFailurePreservesPendingDeletes(t *testing.T) {
	clearS3TestEnv(t)
	cfg := writeDesktopConfig(t, fmt.Sprintf("sync:\n  target: 2\n  local_dir: %q\n", filepath.ToSlash(t.TempDir())))
	for _, settings := range []desktopSettings{
		{Target: targetS3, S3Bucket: "notes", APIToken: "token"},
		{Target: targetDropbox, DropboxAppKey: "fixture-key", APIToken: "token"},
	} {
		t.Run(targetLabel(settings.Target), func(t *testing.T) {
			vault := t.TempDir()
			func() {
				db, err := store.Open(vault)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				t.Setenv("AWS_ACCESS_KEY_ID", "previous-account")
				t.Setenv("AWS_SECRET_ACCESS_KEY", "previous-secret")
				if err := settings.save(db); err != nil {
					t.Fatal(err)
				}
				if _, err := db.SelectDeleteTarget(settings.Target, "previous-scope"); err != nil {
					t.Fatal(err)
				}
				if err := db.AddDeletedItem("pending", models.TypeNote, settings.Target); err != nil {
					t.Fatal(err)
				}
				if err := db.SetSyncCursor("previous-cursor"); err != nil {
					t.Fatal(err)
				}
			}()
			clearS3TestEnv(t)
			be, err := startBackend(cfg, vault, false, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer be.Close()
			if be.engine != nil || be.SyncState().Err == "" || be.Settings().Target != settings.Target {
				t.Fatalf("expected paused sync, got %+v", be.SyncState())
			}
			if rows, err := be.db.PushableDeletedItems(settings.Target, "previous-scope"); err != nil || len(rows) != 1 || rows[0].ItemID != "pending" {
				t.Errorf("pending deletions after restart = %v, %v", rows, err)
			}
			if cursor, err := be.db.GetSyncCursor(); err != nil || cursor != "previous-cursor" {
				t.Errorf("cursor after restart = %q, %v", cursor, err)
			}
		})
	}
}

func TestDesktopSettingsSaveRollsBackBatch(t *testing.T) {
	clearS3TestEnv(t)
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	before := desktopSettings{Target: targetDropbox, DropboxAppKey: "original", APIToken: "old"}
	if err := before.save(db); err != nil {
		t.Fatal(err)
	}
	// Reject a late field after the attempted change of account and target.
	if _, err := db.Exec(`CREATE TRIGGER reject_settings BEFORE INSERT ON key_values
		WHEN NEW.key = 'desktop.sync.webdav.username'
		BEGIN SELECT RAISE(ABORT, 'rejected settings'); END`); err != nil {
		t.Fatal(err)
	}
	after := desktopSettings{Target: targetS3, S3Bucket: "notes", S3AccessKey: "key", S3SecretKey: "secret", APIToken: "new"}
	if err := after.save(db); err == nil || !strings.Contains(err.Error(), "rejected settings") {
		t.Fatalf("expected rejected settings, got %v", err)
	}
	if got, ok, err := loadStoredSettings(db); err != nil || !ok || got != before {
		t.Errorf("prior settings did not survive failed save: present=%v, err=%v", ok, err)
	}
	if hash, err := db.GetSetting(settingS3KeyHash); err != nil || hash != "" {
		t.Errorf("S3 account hash survived failed save: %q, %v", hash, err)
	}
}

func TestDropboxDisconnectAllowsFolderSaveAndRestart(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(cfg, []byte(`{"sync.target":7,"sync.7.appKey":"fixture-key","api.token":"t"}`), 0600); err != nil {
		t.Fatal(err)
	}
	vault := filepath.Join(t.TempDir(), "vault")
	be, err := startBackend(cfg, vault, false, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer be.Close()
		if err := be.db.SetSetting(settingDropboxOff, "1"); err != nil {
			t.Fatal(err)
		}
		if err := be.ApplySettings(desktopSettings{Target: targetFolder, LocalDir: t.TempDir(), APIToken: "token"}); err != nil {
			t.Fatal(err)
		}
		waitDesktopSync(t, be, time.Time{})
	}()
	again, err := startBackend(cfg, vault, false, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if !dropboxDisconnected(again.db) || again.engine == nil || again.cfg.SyncTarget != targetFolder {
		t.Fatal("folder engine or Dropbox disconnect state lost on restart")
	}
}

func clearS3TestEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"AWS_ACCESS_KEY_ID", "ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "SECRET_ACCESS_KEY"} {
		t.Setenv(k, "")
	}
}

func TestS3RestartKeepsSavedTargetLocal(t *testing.T) {
	clearS3TestEnv(t)
	cfg := writeDesktopConfig(t, fmt.Sprintf("sync:\n  target: 2\n  local_dir: %q\n", filepath.ToSlash(t.TempDir())))
	vault := filepath.Join(t.TempDir(), "vault")
	be, err := startBackend(cfg, vault, false, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_ACCESS_KEY_ID", "first")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-secret")
	s := desktopSettings{Target: targetS3, S3Bucket: "notes", S3URL: "http://127.0.0.1:1", APIToken: "token"}
	err = s.save(be.db)
	be.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "different"} {
		t.Setenv("AWS_ACCESS_KEY_ID", key)
		again, err := startBackend(cfg, vault, false, "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		got := again.Settings()
		if again.engine != nil || got.Target != targetS3 || got.S3Bucket != s.S3Bucket || got.S3AccessKey != "" || got.S3SecretKey != "" || !strings.Contains(again.SyncState().Err, "S3") {
			t.Errorf("expected saved S3 profile with sync paused, got target %d, state %+v", got.Target, again.SyncState())
		}
		again.Close()
	}
}

func TestS3MixedCredentialSources(t *testing.T) {
	clearS3TestEnv(t)
	s := desktopSettings{Target: targetS3, S3Bucket: "notes", APIToken: "token", S3AccessKey: "profile"}
	t.Setenv("SECRET_ACCESS_KEY", "secret")
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SECRET_ACCESS_KEY", "")
	t.Setenv("ACCESS_KEY_ID", "environment")
	s.S3AccessKey, s.S3SecretKey = "", "secret"
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	s.S3AccessKey = "profile"
	if err := s.validate(); err == nil {
		t.Fatal("environment switched the configured account")
	}
}
