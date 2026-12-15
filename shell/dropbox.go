package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	jsync "github.com/lsj5031/joplin-lite/internal/sync"
)

// dropboxDone is what a finished sign-in reports to the dialog.
type dropboxDone struct {
	token   *jsync.DropboxToken
	account string
	err     error
}

// dropboxLink is what the Settings dialog needs of sync target 7: the token the
// vault holds, the OAuth sign-in through the browser, and the way back out.
// The real one talks to Dropbox; the tests replace it.
type dropboxLink interface {
	// Token is the stored authorization, or nil when the vault has none.
	Token(ctx context.Context) (*jsync.DropboxToken, error)
	// Connect runs the authorization flow, returning a draft only.
	// The UI commits the token on Save.
	Connect(ctx context.Context, appKey, appSecret string, open func(url string)) (*jsync.DropboxToken, string, error)
	// Account names the account a stored token belongs to, for a profile that
	// connected before the name was kept.
	Account(ctx context.Context, token *jsync.DropboxToken) (string, error)
	// Disconnect forgets the stored authorization.
	Disconnect(ctx context.Context) error
	// Store replaces the authorization or removes it for a nil token.
	Store(ctx context.Context, token *jsync.DropboxToken) error
}

// vaultDropbox keeps the authorization in the vault's data dir, where the sync
// backend already looks for dropbox_token.json. Credentials never pass through
// the config file or the log.
type vaultDropbox struct {
	dataDir func() string
}

func (d vaultDropbox) Token(context.Context) (*jsync.DropboxToken, error) {
	dir := d.dataDir()
	if dir == "" {
		return nil, nil
	}
	return jsync.LoadDropboxToken(dir, "")
}

func (d vaultDropbox) Connect(ctx context.Context, appKey, appSecret string, open func(string)) (*jsync.DropboxToken, string, error) {
	dir := d.dataDir()
	if dir == "" {
		return nil, "", errors.New("this vault has no data dir to store the Dropbox token in")
	}
	key := strings.TrimSpace(appKey)
	if key == "" {
		return nil, "", errors.New("enter the Dropbox app key")
	}
	oauth := jsync.NewDropboxOAuth(key, appSecret)
	token, err := jsync.RunDropboxOAuthFlowOn(ctx, oauth, nil, func(url string) {
		if open != nil {
			open(url)
		}
	})
	if err != nil {
		return nil, "", err
	}
	// The account name is what the dialog shows; without it the account id
	// still says which account answered.
	name := token.AccountID
	if account, err := jsync.FetchDropboxAccount(ctx, token); err == nil {
		if account.Name != "" {
			name = account.Name
		} else if account.Email != "" {
			name = account.Email
		}
	}
	return token, name, ctx.Err()
}

func (d vaultDropbox) Account(ctx context.Context, token *jsync.DropboxToken) (string, error) {
	account, err := jsync.FetchDropboxAccount(ctx, token)
	if err != nil {
		return "", err
	}
	if account.Name != "" {
		return account.Name, nil
	}
	return account.Email, nil
}

func (d vaultDropbox) Store(_ context.Context, token *jsync.DropboxToken) error {
	dir := d.dataDir()
	if dir == "" {
		return nil
	}
	if token == nil {
		return d.Disconnect(context.Background())
	}
	return jsync.SaveDropboxToken(dir, token)
}

func (d vaultDropbox) Disconnect(context.Context) error {
	dir := d.dataDir()
	if dir == "" {
		return nil
	}
	return removeDropboxCache(dir)
}

func removeDropboxCache(dir string) error {
	if err := os.Remove(jsync.DropboxTokenPath(dir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Reauthorization must work even when the old token cannot be decoded. Keep
// the exact cache in memory and pin its location across a settings change.
func (d vaultDropbox) snapshotCache() (func() error, error) {
	dir := d.dataDir()
	if dir == "" {
		return nil, errors.New("this vault has no data dir to store the Dropbox token in")
	}
	data, err := os.ReadFile(jsync.DropboxTokenPath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return func() error { return removeDropboxCache(dir) }, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read Dropbox token cache: %w", err)
	}
	return func() error {
		// Match SaveDropboxToken's private, atomic replacement on rollback.
		f, err := os.CreateTemp(dir, ".dropbox-token-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		if _, err = f.Write(data); err == nil {
			err = f.Sync()
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		return os.Rename(f.Name(), jsync.DropboxTokenPath(dir))
	}, nil
}

func snapshotDropbox(ctx context.Context, link dropboxLink) (func() error, error) {
	if cache, ok := link.(interface{ snapshotCache() (func() error, error) }); ok {
		return cache.snapshotCache()
	}
	previous, err := link.Token(ctx)
	if err != nil {
		return nil, err
	}
	return func() error { return link.Store(ctx, previous) }, nil
}

const settingDropboxID = settingDropboxAccount + ".id"

func (a *nativeApp) officialDropbox() bool {
	return a.be != nil && a.be.launch.ReuseOfficialKeychain
}

// Match the backend: official credentials live only in memory and ignore the cache.
func (a *nativeApp) activeDropboxToken() (*jsync.DropboxToken, error) {
	if !a.officialDropbox() {
		token, err := a.dropbox.Token(context.Background())
		if err != nil || token != nil {
			return token, err
		}
	}
	if a.be != nil {
		a.be.syncMu.Lock()
		defer a.be.syncMu.Unlock()
		if a.be.cfg != nil {
			return jsync.LoadDropboxToken("", a.be.cfg.DropboxAuth)
		}
	}
	return nil, nil
}

func (a *nativeApp) showDropboxAccount(token *jsync.DropboxToken) {
	a.settingsDropboxConnected = true
	a.settingsDropboxErr = ""
	a.settingsDropboxAccount = a.storedDropboxAccount(token)
	if a.settingsDropboxAccount == "" {
		a.nameDropboxAccount(token)
	}
}

// The backend reads the token and disconnect flag during ApplySettings. Snapshot
// them only after any previous engine has finished persisting a rotated token.
func (a *nativeApp) applyDropboxDraft(apply func(desktopSettings) error) (saveErr error) {
	draft := a.settingsDropboxDraft
	if draft == nil {
		return apply(a.settings)
	}
	if err := a.settings.validate(); err != nil {
		return err
	}
	official := a.officialDropbox()
	if !official && draft.token != nil && draft.token.AppKey != "" && draft.token.AppKey != strings.TrimSpace(a.settings.DropboxAppKey) {
		return errors.New("Dropbox app key changed. Disconnect and sign in again")
	}
	oldOff, err := a.db.GetSetting(settingDropboxOff)
	if err != nil {
		return err
	}
	off := ""
	if draft.token == nil {
		off = "1"
	}
	ctx := context.Background()
	var restore, resume func() error
	if !official {
		resume = a.be.pauseDropboxSync()
		defer func() {
			if saveErr != nil && resume != nil {
				saveErr = errors.Join(saveErr, resume())
			}
		}()
		restore, err = snapshotDropbox(ctx, a.dropbox)
		if err != nil {
			return err
		}
		if err = a.dropbox.Store(ctx, draft.token); err != nil {
			return err
		}
	}
	if err = a.db.SetSetting(settingDropboxOff, off); err == nil {
		if err = apply(a.settings); err != nil {
			err = errors.Join(err, a.db.SetSetting(settingDropboxOff, oldOff))
		}
	}
	if err != nil {
		if restore != nil {
			if restoreErr := restore(); restoreErr != nil {
				resume = nil
				err = errors.Join(err, fmt.Errorf("cannot restore Dropbox token cache: %w", restoreErr))
			}
		}
		return err
	}
	// Cache only a name bound to a stable account ID. A cache miss simply
	// triggers a fresh lookup. Never associate a previous name with a new ID.
	id, name := "", ""
	if draft.token != nil && draft.token.AccountID != "" {
		id, name = draft.token.AccountID, a.settingsDropboxAccount
	}
	if a.db.SetSetting(settingDropboxID, "") == nil && a.db.SetSetting(settingDropboxAccount, name) == nil {
		_ = a.db.SetSetting(settingDropboxID, id)
	}
	return nil
}

// Only a running Dropbox engine can write back an old refresh token. On a
// rejected Save restart that generation unless a later change superseded it.
func (b *backend) pauseDropboxSync() func() error {
	if b == nil {
		return nil
	}
	b.syncMu.Lock()
	running := b.cfg != nil && b.cfg.SyncTarget == targetDropbox && b.syncDone != nil
	gen := b.syncGen
	b.syncMu.Unlock()
	if !running {
		return nil
	}
	b.StopSync()
	return func() error {
		b.syncMu.Lock()
		defer b.syncMu.Unlock()
		if b.closed || b.syncGen != gen+1 || dropboxDisconnected(b.db) {
			return nil
		}
		remote, err := newSyncBackend(b.cfg)
		if err != nil {
			return err
		}
		return b.startSyncLocked(remote)
	}
}
