package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DropboxAccount names the Dropbox account a token authorizes, as the app's
// own account page shows it.
type DropboxAccount struct {
	Name  string // display name, "Ada Lovelace"
	Email string
}

// FetchDropboxAccount asks Dropbox which account the token belongs to. It is
// what the Settings dialog shows once a connection is authorized, so the user
// can see that the right account answered.
func FetchDropboxAccount(ctx context.Context, token *DropboxToken) (DropboxAccount, error) {
	var account DropboxAccount
	if token == nil || token.AccessToken == "" {
		return account, errors.New("no Dropbox token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.dropboxapi.com/2/users/get_current_account", nil)
	if err != nil {
		return account, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return account, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return account, err
	}
	if resp.StatusCode != http.StatusOK {
		// The body may hold request ids; keep it out of the message.
		return account, fmt.Errorf("Dropbox account lookup failed (status %d)", resp.StatusCode)
	}
	var raw struct {
		Name struct {
			DisplayName string `json:"display_name"`
		} `json:"name"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return account, fmt.Errorf("cannot read the Dropbox account: %w", err)
	}
	account.Name = strings.TrimSpace(raw.Name.DisplayName)
	account.Email = strings.TrimSpace(raw.Email)
	return account, nil
}
