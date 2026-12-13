package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// The native settings dialog persists what it changes in the vault's local
// key_values table, which already holds Joplin's app settings (schema_version
// lives there too). It never rewrites the config file — a config may be
// Joplin desktop's settings.json, which that app owns — and key_values is not
// synced, so these stay per-device settings.
//
// The master password is stored like Joplin desktop stores it in
// settings.json: locally, unencrypted at rest. It never leaves the device.
const (
	settingSyncTarget     = "desktop.sync.target"
	settingLocalDir       = "desktop.sync.2.path"
	settingServerURL      = "desktop.sync.9.path"
	settingUsername       = "desktop.sync.9.username"
	settingPassword       = "desktop.sync.9.password"
	settingWebDAVURL      = "desktop.sync.webdav.url"
	settingWebDAVUsername = "desktop.sync.webdav.username"
	settingWebDAVPassword = "desktop.sync.webdav.password"
	settingMasterPassword = "desktop.e2ee.master_password"
	settingAPIToken       = "desktop.api.token"
	settingDark           = "desktop.dark"
	settingBackdrop       = "desktop.backdrop"
)

// Sync targets the native dialog can configure. Dropbox (7) and S3 (8) need an
// OAuth app or bucket credentials, so they stay config-file work: the dialog
// names them and keeps whatever the file holds. WebDAV (6) and Nextcloud (5)
// share one folder, so they share one stored set of URL and credentials under
// the desktop.sync.webdav.* keys.
const (
	targetOff       = 0
	targetFolder    = 2
	targetNextcloud = 5
	targetWebDAV    = 6
	targetDropbox   = 7
	targetS3        = 8
	targetServer    = 9
)

// allSyncTargets is every target the dialog offers, in the order it shows them.
// It never changes: an option that came and went with the current value left
// Dropbox and S3 impossible to choose.
var allSyncTargets = []int{
	targetOff, targetFolder, targetServer, targetWebDAV, targetNextcloud, targetDropbox, targetS3,
}

// desktopSettings is the settings the native workspace can change without
// editing a config file.
type desktopSettings struct {
	Target         int
	LocalDir       string
	ServerURL      string
	Username       string
	Password       string
	WebDAVURL      string
	WebDAVUsername string
	WebDAVPassword string
	MasterPassword string
	APIToken       string
	Dark           bool
	Backdrop       string
}

// settingsFromConfig fills the dialog with the config that is actually in
// effect (file + env + stored overrides).
func settingsFromConfig(cfg *config.Config) desktopSettings {
	s := desktopSettings{
		Target:         cfg.SyncTarget,
		LocalDir:       cfg.LocalDir,
		ServerURL:      cfg.ServerURL,
		Username:       cfg.Username,
		Password:       cfg.Password,
		WebDAVURL:      cfg.WebDAVURL,
		WebDAVUsername: cfg.WebDAVUsername,
		WebDAVPassword: cfg.WebDAVPassword,
		MasterPassword: cfg.MasterPassword,
		APIToken:       cfg.APIToken,
	}
	if cfg.NoSync {
		s.Target = targetOff
	}
	return s
}

// loadStoredSettings reads the dialog's settings. The second result reports
// whether anything was stored, so a first run keeps the config file's target
// instead of silently disabling sync.
func loadStoredSettings(db *store.DB) (desktopSettings, bool, error) {
	var s desktopSettings
	s.Backdrop = loadBackdropSetting(db)
	raw, err := db.GetSetting(settingSyncTarget)
	if err != nil {
		return s, false, err
	}
	if raw == "" {
		return s, false, nil
	}
	target, err := strconv.Atoi(raw)
	if err != nil {
		return s, false, fmt.Errorf("stored sync target %q is not a number", raw)
	}
	s.Target = target
	for key, dst := range map[string]*string{
		settingLocalDir:       &s.LocalDir,
		settingServerURL:      &s.ServerURL,
		settingUsername:       &s.Username,
		settingPassword:       &s.Password,
		settingWebDAVURL:      &s.WebDAVURL,
		settingWebDAVUsername: &s.WebDAVUsername,
		settingWebDAVPassword: &s.WebDAVPassword,
		settingMasterPassword: &s.MasterPassword,
		settingAPIToken:       &s.APIToken,
	} {
		v, err := db.GetSetting(key)
		if err != nil {
			return s, false, err
		}
		*dst = v
	}
	s.Dark = loadDarkSetting(db)
	return s, true, nil
}

// loadDarkSetting reads the persisted appearance preference from key_values.
func loadDarkSetting(db *store.DB) bool {
	if db == nil {
		return false
	}
	v, err := db.GetSetting(settingDark)
	return err == nil && v == "1"
}

// saveDarkSetting stores the appearance preference in key_values.
func saveDarkSetting(db *store.DB, dark bool) error {
	if db == nil {
		return nil
	}
	val := "0"
	if dark {
		val = "1"
	}
	return db.SetSetting(settingDark, val)
}

// loadBackdropSetting reads the backdrop preset, falling back to Sage when the
// vault has none or holds a name this build does not know.
func loadBackdropSetting(db *store.DB) string {
	if db == nil {
		return "sage"
	}
	v, err := db.GetSetting(settingBackdrop)
	if err != nil {
		return "sage"
	}
	return validWash(v)
}

// save writes every field, so the dialog is the single source of truth after
// the first save and clearing a field really clears it.
func (s desktopSettings) save(db *store.DB) error {
	darkVal := "0"
	if s.Dark {
		darkVal = "1"
	}
	values := map[string]string{
		settingSyncTarget:     strconv.Itoa(s.Target),
		settingLocalDir:       strings.TrimSpace(s.LocalDir),
		settingServerURL:      strings.TrimSpace(s.ServerURL),
		settingUsername:       strings.TrimSpace(s.Username),
		settingPassword:       s.Password,
		settingWebDAVURL:      strings.TrimSpace(s.WebDAVURL),
		settingWebDAVUsername: strings.TrimSpace(s.WebDAVUsername),
		settingWebDAVPassword: s.WebDAVPassword,
		settingMasterPassword: s.MasterPassword,
		settingAPIToken:       strings.TrimSpace(s.APIToken),
		settingDark:           darkVal,
		settingBackdrop:       validWash(s.Backdrop),
	}
	for key, value := range values {
		if err := db.SetSetting(key, value); err != nil {
			return fmt.Errorf("save %s: %w", key, err)
		}
	}
	return nil
}

// applyTo overlays the settings on a loaded config. The S3/Dropbox fields are
// left untouched because the dialog does not edit them.
func (s desktopSettings) applyTo(cfg *config.Config) {
	cfg.SyncTarget = s.Target
	cfg.LocalDir = strings.TrimSpace(s.LocalDir)
	cfg.ServerURL = strings.TrimSpace(s.ServerURL)
	cfg.Username = strings.TrimSpace(s.Username)
	cfg.Password = s.Password
	cfg.WebDAVURL = strings.TrimSpace(s.WebDAVURL)
	cfg.WebDAVUsername = strings.TrimSpace(s.WebDAVUsername)
	cfg.WebDAVPassword = s.WebDAVPassword
	cfg.MasterPassword = s.MasterPassword
	cfg.APIToken = strings.TrimSpace(s.APIToken)
	cfg.NoSync = s.Target == targetOff
}

// validate rejects a save that could not sync, before anything is persisted or
// the running engine is replaced.
func (s desktopSettings) validate() error {
	switch s.Target {
	case targetOff:
	case targetFolder:
		if strings.TrimSpace(s.LocalDir) == "" {
			return fmt.Errorf("choose the folder to sync with")
		}
	case targetServer:
		if strings.TrimSpace(s.ServerURL) == "" {
			return fmt.Errorf("enter the Joplin Server URL")
		}
		if strings.TrimSpace(s.Username) == "" || s.Password == "" {
			return fmt.Errorf("enter the Joplin Server email and password")
		}
	case targetWebDAV, targetNextcloud:
		// Credentials are optional, as in the config file: a server may allow
		// anonymous access. The folder is not.
		if strings.TrimSpace(s.WebDAVURL) == "" {
			return fmt.Errorf("enter the %s folder URL", targetLabel(s.Target))
		}
	case targetDropbox, targetS3:
		// No fields of their own (OAuth app / bucket). Saving keeps the
		// target and leaves the file's values alone.
	default:
		return fmt.Errorf("sync target %d cannot be configured here", s.Target)
	}
	if strings.TrimSpace(s.APIToken) == "" {
		return fmt.Errorf("the clipper token cannot be empty")
	}
	return nil
}

// targetChoiceLabel names a target in the Sync target list. The footer says
// "Local only" for target 0; the list says Off, the word the dialog uses.
func targetChoiceLabel(target int) string {
	if target == targetOff {
		return "Off"
	}
	return targetLabel(target)
}

// targetLabel names a target for the dialog and the footer.
func targetLabel(target int) string {
	switch target {
	case targetOff:
		return "Local only"
	case targetFolder:
		return "File system"
	case targetServer:
		return "Joplin Server"
	case 5:
		return "Nextcloud"
	case 6:
		return "WebDAV"
	case 7:
		return "Dropbox"
	case 8:
		return "S3"
	}
	return fmt.Sprintf("Target %d", target)
}
