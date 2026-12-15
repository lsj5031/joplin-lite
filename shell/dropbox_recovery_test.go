package main

import (
	"errors"
	"os"
	"testing"

	jsync "github.com/lsj5031/joplin-lite/internal/sync"
)

func dropboxRecoveryDraft(t *testing.T) (*nativeApp, string) {
	t.Helper()
	a, db := openNativeTestApp(t)
	dir := t.TempDir()
	a.dropbox = vaultDropbox{dataDir: func() string { return dir }}
	a.settings = desktopSettings{Target: targetDropbox, DropboxAppKey: "key", APIToken: "test"}
	a.settingsDropboxDraft = &dropboxDone{token: &jsync.DropboxToken{AppKey: "key", AccessToken: "new"}}
	if err := db.SetSetting(settingDropboxOff, "1"); err != nil {
		t.Fatal(err)
	}
	return a, dir
}

func TestDropboxCacheRecoveryReauthorize(t *testing.T) {
	a, dir := dropboxRecoveryDraft(t)
	if err := os.WriteFile(jsync.DropboxTokenPath(dir), []byte(`{"access_token":`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.activeDropboxToken(); !errors.Is(err, jsync.ErrDropboxReauthorize) {
		t.Fatalf("expected reauthorization, got %v", err)
	}
	if err := a.applyDropboxDraft(func(desktopSettings) error { return nil }); err != nil {
		t.Fatal(err)
	}
	token, err := jsync.LoadDropboxToken(dir, "")
	if err != nil || token == nil || token.AccessToken != "new" || dropboxDisconnected(a.db) {
		t.Fatalf("replacement authorization did not persist: %v", err)
	}
}

func TestDropboxCacheRecoveryRollback(t *testing.T) {
	for _, tc := range []struct {
		name, data string
	}{
		{"truncated", "\x00{\"access_token\":\"broken\r\n"},
		{"empty", ""},
		{"unknown fields", ` {"access_token":"old", "extra":1} `},
		{"absent", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, dir := dropboxRecoveryDraft(t)
			path := jsync.DropboxTokenPath(dir)
			if tc.name != "absent" {
				if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			rejected := errors.New("settings rejected")
			err := a.applyDropboxDraft(func(desktopSettings) error {
				token, err := jsync.LoadDropboxToken(dir, "")
				if err != nil || token == nil || token.AccessToken != "new" || dropboxDisconnected(a.db) {
					t.Fatalf("apply did not see the replacement: %v", err)
				}
				return rejected
			})
			if !errors.Is(err, rejected) || !dropboxDisconnected(a.db) {
				t.Fatalf("failed to roll back rejected settings: %v", err)
			}
			got, err := os.ReadFile(path)
			if tc.name == "absent" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("new cache survived rollback: %v", err)
				}
			} else if err != nil || string(got) != tc.data {
				t.Fatalf("rollback changed the original cache: %v", err)
			}
		})
	}
}

func TestDropboxCacheRecoveryReadError(t *testing.T) {
	a, dir := dropboxRecoveryDraft(t)
	path := jsync.DropboxTokenPath(dir)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	// A disconnect would silently remove this empty directory if the read error were ignored.
	a.settingsDropboxDraft = &dropboxDone{}
	err := a.applyDropboxDraft(func(desktopSettings) error {
		t.Fatal("applied settings despite unreadable cache")
		return nil
	})
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != path {
		t.Fatalf("expected a filesystem error, got %v", err)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Fatalf("modified unreadable cache: %v", err)
	}
}
