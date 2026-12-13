package config

import (
	"strings"
	"testing"
)

// A profile that already syncs with official Joplin stores the WebDAV folder
// under the number it uses (6 = WebDAV, 5 = Nextcloud), so the keys are read
// from that number and no renumbering is needed.
func TestLoadWebDAVProfile(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		target   int
		url      string
		user     string
		pass     string
	}{
		{
			name:     "target 6 uses sync.6 keys",
			settings: `{"sync.target":6,"sync.6.url":"https://dav.example.com/Joplin","sync.6.username":"alice","sync.6.password":"pw"}`,
			target:   6,
			url:      "https://dav.example.com/Joplin",
			user:     "alice",
			pass:     "pw",
		},
		{
			name:     "target 6 accepts the folder key Joplin writes",
			settings: `{"sync.target":6,"sync.6.path":"https://dav.example.com/Joplin","sync.6.username":"alice","sync.6.password":"pw"}`,
			target:   6,
			url:      "https://dav.example.com/Joplin",
			user:     "alice",
			pass:     "pw",
		},
		{
			name:     "target 5 uses sync.5 keys",
			settings: `{"sync.target":5,"sync.5.path":"https://cloud.example.com/remote.php/dav/files/alice/Joplin","sync.5.username":"alice","sync.5.password":"pw"}`,
			target:   5,
			url:      "https://cloud.example.com/remote.php/dav/files/alice/Joplin",
			user:     "alice",
			pass:     "pw",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := loadFromJoplinJSON([]byte(tt.settings))
			if err != nil {
				t.Fatalf("loadFromJoplinJSON: %v", err)
			}
			if cfg.SyncTarget != tt.target {
				t.Fatalf("SyncTarget = %d, want %d", cfg.SyncTarget, tt.target)
			}
			if cfg.WebDAVURL != tt.url {
				t.Fatalf("WebDAVURL = %q, want %q", cfg.WebDAVURL, tt.url)
			}
			if cfg.WebDAVUsername != tt.user || cfg.WebDAVPassword != tt.pass {
				t.Fatalf("credentials = %q / %q", cfg.WebDAVUsername, cfg.WebDAVPassword)
			}
			if err := validateConfig(cfg); err != nil {
				t.Fatalf("an existing WebDAV profile must validate: %v", err)
			}
		})
	}
}

func TestLoadYAMLWebDAV(t *testing.T) {
	t.Setenv("DAV_PASSWORD", "from-env")
	cfg, err := loadFromYAML([]byte(`
sync:
  target: 6
  webdav:
    url: "https://dav.example.com/Joplin"
    username: "alice"
    password: "${DAV_PASSWORD}"
`))
	if err != nil {
		t.Fatalf("loadFromYAML: %v", err)
	}
	if cfg.SyncTarget != 6 || cfg.WebDAVURL != "https://dav.example.com/Joplin" {
		t.Fatalf("WebDAV settings not loaded: %+v", cfg)
	}
	if cfg.WebDAVUsername != "alice" || cfg.WebDAVPassword != "from-env" {
		t.Fatalf("credentials = %q / %q", cfg.WebDAVUsername, cfg.WebDAVPassword)
	}
	if err := validateConfig(cfg); err != nil {
		t.Fatalf("validateConfig: %v", err)
	}
}

func TestValidateConfigWebDAV(t *testing.T) {
	t.Run("missing folder URL", func(t *testing.T) {
		for _, target := range []int{5, 6} {
			err := validateConfig(&Config{SyncTarget: target})
			if err == nil || !strings.Contains(err.Error(), "url") {
				t.Fatalf("target %d without a folder URL = %v, want a url error", target, err)
			}
		}
	})
	t.Run("unsupported target names WebDAV and Nextcloud", func(t *testing.T) {
		err := validateConfig(&Config{SyncTarget: 4})
		if err == nil {
			t.Fatal("expected an error for sync target 4")
		}
		for _, want := range []string{"WebDAV 6", "Nextcloud 5"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("message %q does not mention %q", err, want)
			}
		}
	})
}
