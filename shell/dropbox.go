package main

import (
	"context"
	"errors"
	"os"
	"strings"

	jsync "github.com/lsj5031/joplin-lite/internal/sync"
)

// dropboxDone is what a finished sign-in reports to the dialog.
type dropboxDone struct {
	account string
	err     error
}

// dropboxLink is what the Settings dialog needs of sync target 7: the token the
// vault holds, the OAuth sign-in through the browser, and the way back out.
// The real one talks to Dropbox; the tests replace it.
type dropboxLink interface {
	// Token is the stored authorization, or nil when the vault has none.
	Token(ctx context.Context) (*jsync.DropboxToken, error)
	// Connect runs the authorization flow, opens the browser with open, stores
	// the token and returns the name of the account it authorized.
	Connect(ctx context.Context, appKey, appSecret string, open func(url string)) (string, error)
	// Account names the account a stored token belongs to, for a profile that
	// connected before the name was kept.
	Account(ctx context.Context, token *jsync.DropboxToken) (string, error)
	// Disconnect forgets the stored authorization.
	Disconnect(ctx context.Context) error
	// Restore puts back an authorization the dialog held, or removes the
	// stored one when token is nil.
	Restore(ctx context.Context, token *jsync.DropboxToken) error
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

func (d vaultDropbox) Connect(ctx context.Context, appKey, appSecret string, open func(string)) (string, error) {
	dir := d.dataDir()
	if dir == "" {
		return "", errors.New("this vault has no data dir to store the Dropbox token in")
	}
	key := strings.TrimSpace(appKey)
	if key == "" {
		return "", errors.New("enter the Dropbox app key")
	}
	oauth := jsync.NewDropboxOAuth(key, appSecret)
	token, err := jsync.RunDropboxOAuthFlowOn(ctx, oauth, nil, func(url string) {
		if open != nil {
			open(url)
		}
	})
	if err != nil {
		return "", err
	}
	if err := jsync.SaveDropboxToken(dir, token); err != nil {
		return "", err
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
	return name, nil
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

func (d vaultDropbox) Restore(_ context.Context, token *jsync.DropboxToken) error {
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
	if err := os.Remove(jsync.DropboxTokenPath(dir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
