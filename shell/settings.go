package main

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/s3"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// boolSetting is a checkbox as the key_values table stores it.
func boolSetting(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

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
	settingDropboxKey     = "desktop.sync.7.appKey"
	settingDropboxSecret  = "desktop.sync.7.appSecret"
	settingDropboxAccount = "desktop.sync.7.account"
	// settingDropboxOff records that Disconnect was used in official Keychain
	// mode, where the authorization is read from Joplin's profile on every
	// start. Until a new sign-in it keeps the app local-only.
	settingDropboxOff     = "desktop.sync.7.disconnected"
	settingS3URL          = "desktop.sync.8.url"
	settingS3Region       = "desktop.sync.8.region"
	settingS3Bucket       = "desktop.sync.8.path"
	settingS3AccessKey    = "desktop.sync.8.accessKey"
	settingS3SecretKey    = "desktop.sync.8.secretKey"
	settingS3KeyHash      = "desktop.sync.8.accessKeyHash"
	settingS3PathStyle    = "desktop.sync.8.forcePathStyle"
	settingMasterPassword = "desktop.e2ee.master_password"
	settingAPIToken       = "desktop.api.token"
	settingDark           = "desktop.dark"
)

// Sync targets the native dialog can configure. WebDAV (6) and Nextcloud (5)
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

// allSyncTargets is every target the dialog offers, in the order it shows them:
// Off, File system, Joplin Server, WebDAV, Nextcloud, Dropbox and S3.
func allSyncTargets() []int {
	return []int{targetOff, targetFolder, targetServer, targetWebDAV, targetNextcloud, targetDropbox, targetS3}
}

// desktopSettings is the settings the native workspace can change without
// editing a config file.
type desktopSettings struct {
	Target           int
	LocalDir         string
	ServerURL        string
	Username         string
	Password         string
	WebDAVURL        string
	WebDAVUsername   string
	WebDAVPassword   string
	DropboxAppKey    string
	DropboxAppSecret string
	S3URL            string
	S3Region         string
	S3Bucket         string
	S3AccessKey      string
	S3SecretKey      string
	S3ForcePathStyle bool
	MasterPassword   string
	// MasterPasswordFromKeychain reports that the real master password was
	// recovered from Joplin's Keychain and stays in memory only. It is a
	// display state, never persisted or copied into MasterPassword.
	MasterPasswordFromKeychain bool
	APIToken                   string
	Dark                       bool
}

// settingsFromConfig fills the dialog with the config that is actually in
// effect (file + env + stored overrides).
func settingsFromConfig(cfg *config.Config) desktopSettings {
	s := desktopSettings{
		Target:           cfg.SyncTarget,
		LocalDir:         cfg.LocalDir,
		ServerURL:        cfg.ServerURL,
		Username:         cfg.Username,
		Password:         cfg.Password,
		WebDAVURL:        cfg.WebDAVURL,
		WebDAVUsername:   cfg.WebDAVUsername,
		WebDAVPassword:   cfg.WebDAVPassword,
		DropboxAppKey:    cfg.DropboxAppKey,
		DropboxAppSecret: cfg.DropboxAppSecret,
		S3URL:            cfg.S3URL,
		S3Region:         cfg.S3Region,
		S3Bucket:         cfg.S3Bucket,
		S3AccessKey:      cfg.S3AccessKey,
		S3SecretKey:      cfg.S3SecretKey,
		S3ForcePathStyle: cfg.S3ForcePathStyle,
		MasterPassword:   cfg.MasterPassword,
		APIToken:         cfg.APIToken,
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
		settingDropboxKey:     &s.DropboxAppKey,
		settingDropboxSecret:  &s.DropboxAppSecret,
		settingS3URL:          &s.S3URL,
		settingS3Region:       &s.S3Region,
		settingS3Bucket:       &s.S3Bucket,
		settingS3AccessKey:    &s.S3AccessKey,
		settingS3SecretKey:    &s.S3SecretKey,
		settingMasterPassword: &s.MasterPassword,
		settingAPIToken:       &s.APIToken,
	} {
		v, err := db.GetSetting(key)
		if err != nil {
			return s, false, err
		}
		*dst = v
	}
	if raw, err := db.GetSetting(settingS3PathStyle); err != nil {
		return s, false, err
	} else {
		s.S3ForcePathStyle = raw == "1"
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

// save writes every field, so the dialog is the single source of truth after
// the first save and clearing a field really clears it. In official Keychain
// mode MasterPassword is always empty in the draft, so this stores an empty
// overlay value and never touches the real password held in memory.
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
		settingDropboxKey:     strings.TrimSpace(s.DropboxAppKey),
		settingDropboxSecret:  s.DropboxAppSecret,
		settingS3URL:          strings.TrimSpace(s.S3URL),
		settingS3Region:       strings.TrimSpace(s.S3Region),
		settingS3Bucket:       strings.TrimSpace(s.S3Bucket),
		settingS3AccessKey:    strings.TrimSpace(s.S3AccessKey),
		settingS3SecretKey:    s.S3SecretKey,
		settingS3PathStyle:    boolSetting(s.S3ForcePathStyle),
		settingAPIToken:       strings.TrimSpace(s.APIToken),
		settingDark:           darkVal,
	}
	values[settingMasterPassword] = s.MasterPassword
	if s.Target == targetS3 {
		// Detect a changed environment account without persisting its credentials.
		key, _ := s3.ResolveCredentials(values[settingS3AccessKey], s.S3SecretKey)
		values[settingS3KeyHash] = s3KeyHash(key)
	}
	return db.SetSettings(values)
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
	cfg.DropboxAppKey = strings.TrimSpace(s.DropboxAppKey)
	cfg.DropboxAppSecret = s.DropboxAppSecret
	cfg.S3URL = strings.TrimSpace(s.S3URL)
	cfg.S3Region = strings.TrimSpace(s.S3Region)
	cfg.S3Bucket = strings.TrimSpace(s.S3Bucket)
	cfg.S3AccessKey = strings.TrimSpace(s.S3AccessKey)
	cfg.S3SecretKey = s.S3SecretKey
	cfg.S3ForcePathStyle = s.S3ForcePathStyle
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
			return fmt.Errorf("Choose the folder to sync with.")
		}
	case targetServer:
		if strings.TrimSpace(s.ServerURL) == "" {
			return fmt.Errorf("Enter the Joplin Server URL.")
		}
		if strings.TrimSpace(s.Username) == "" || s.Password == "" {
			return fmt.Errorf("Enter the Joplin Server email and password.")
		}
	case targetWebDAV, targetNextcloud:
		// Credentials are optional, as in the config file: a server may allow
		// anonymous access. The folder is not.
		if strings.TrimSpace(s.WebDAVURL) == "" {
			return fmt.Errorf("Enter the %s folder URL.", targetLabel(s.Target))
		}
	case targetDropbox:
		// The app secret is optional: Dropbox accepts a PKCE client without
		// one. Sign-in itself is the Connect button, not a save.
		if strings.TrimSpace(s.DropboxAppKey) == "" {
			return fmt.Errorf("Enter the Dropbox app key.")
		}
	case targetS3:
		if strings.TrimSpace(s.S3Bucket) == "" {
			return fmt.Errorf("Enter the S3 bucket.")
		}
		if err := validateS3Credentials(strings.TrimSpace(s.S3AccessKey), s.S3SecretKey, ""); err != nil {
			return err
		}
	default:
		return fmt.Errorf("Sync target %d cannot be configured here.", s.Target)
	}
	if strings.TrimSpace(s.APIToken) == "" {
		return fmt.Errorf("The clipper token cannot be empty.")
	}
	return nil
}

func s3KeyHash(key string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
}

func validateS3Credentials(access, secret, savedHash string) error {
	key, password := s3.ResolveCredentials(access, secret)
	if strings.TrimSpace(key) == "" || strings.TrimSpace(password) == "" {
		return fmt.Errorf("Enter the S3 access key and secret key.")
	}
	if access != "" && access != key {
		return fmt.Errorf("The environment S3 access key conflicts with the configured key.")
	}
	if savedHash != "" && savedHash != s3KeyHash(key) {
		return fmt.Errorf("S3 access key changed; check the account and save Settings to resume sync")
	}
	return nil
}

// complete reports whether a stored overlay holds what its own target needs.
// An older version could save a target before its fields existed, and applying
// that over a working config file would leave the app unable to start.
func (s desktopSettings) complete() bool {
	switch s.Target {
	case targetOff:
		return true
	case targetFolder:
		return strings.TrimSpace(s.LocalDir) != ""
	case targetServer:
		return strings.TrimSpace(s.ServerURL) != ""
	case targetWebDAV, targetNextcloud:
		return strings.TrimSpace(s.WebDAVURL) != ""
	case targetDropbox:
		return strings.TrimSpace(s.DropboxAppKey) != ""
	case targetS3:
		// Credentials can disappear between launches. Keep this bucket selected
		// so a missing key never activates the config file's unrelated target.
		return strings.TrimSpace(s.S3Bucket) != ""
	}
	return false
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
