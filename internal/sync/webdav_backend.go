package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// WebDAVBackend implements SyncBackend over a WebDAV collection: Joplin's
// "WebDAV" target (6) and "Nextcloud" target (5), which speak the same
// protocol. It uses the Joplin Server-style paths the engine already sends and
// maps them onto files inside the configured folder:
//
//	/api/items/root:/<name>:/content -> <root>/<name>
//	/api/items/root:/:/delta         -> listing of <root> (plus .resource/)
//	/api/items/root:/:/children      -> listing of <root> (plus .resource/)
//
// Locks use Joplin's flat-file protocol under locks/ (like the local folder
// target), written with If-None-Match / If-Match against the server's ETag.
type WebDAVBackend struct {
	root        *url.URL // configured folder, always with a trailing slash
	username    string
	password    string
	target      int
	client      *http.Client
	locks       *fileLockManager
	deleteScope string
	// The engine serializes passes. Only item transfers run concurrently,
	// after the inventory for that pass has been built.
	inSync    bool
	inventory []webDAVItem

	mu            sync.Mutex
	collections   map[string]bool // folders this process created or confirmed
	noETagWarned  bool
	authenticated bool
}

// webDAVTimeSlackMs is the at-least-once overlap applied to the delta cursor.
// WebDAV's Last-Modified has one-second resolution, so items written around a
// pass boundary are re-emitted; the apply step drops what it already has.
const webDAVTimeSlackMs = 2000

// webDAVTimeout bounds one request. Resource blobs travel over the same
// connection, so it matches the Joplin Server client's patience rather than a
// metadata-only budget.
const webDAVTimeout = 120 * time.Second

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>` +
	`<propfind xmlns="DAV:"><prop><resourcetype/><getlastmodified/><getetag/></prop></propfind>`

// NewWebDAVBackend creates a WebDAV backend for sync target 6 (WebDAV) or 5
// (Nextcloud). The URL, username and password come from the profile's own
// sync.6.* / sync.5.* keys.
func NewWebDAVBackend(cfg *config.Config) (*WebDAVBackend, error) {
	target := cfg.SyncTarget
	if target != 5 && target != 6 {
		target = 6
	}
	raw := strings.TrimSpace(cfg.WebDAVURL)
	if raw == "" {
		return nil, fmt.Errorf("sync target %d needs the WebDAV folder URL (sync.%d.url)", target, target)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("cannot parse WebDAV URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("WebDAV URL must start with http:// or https://")
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("WebDAV URL has no host")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	b := &WebDAVBackend{
		root:     u,
		username: cfg.WebDAVUsername,
		password: cfg.WebDAVPassword,
		target:   target,
		client: &http.Client{
			Timeout: webDAVTimeout,
			// Automatic redirects can turn a PUT into a successful GET of a login page.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		collections: map[string]bool{},
	}
	b.locks = newFileLockManager(b, LockClientTypeCLI, "joplin-lite")
	// A query may select a different tenant. Hash it as part of the remote
	// identity, while keeping query strings and userinfo out of diagnostics.
	identity := *u
	identity.User, identity.Fragment, identity.RawFragment = nil, "", ""
	user := cfg.WebDAVUsername
	if user == "" && cfg.WebDAVPassword == "" && u.User != nil {
		user = u.User.Username()
	}
	b.deleteScope = targetScope("webdav", identity.String(), user)
	return b, nil
}

// BeginSync shares one validated snapshot between delta and reconciliation.
// A listing is never reused across passes, even after a failed sync.
func (b *WebDAVBackend) BeginSync(context.Context, *store.DB) func() {
	b.inSync, b.inventory = true, nil
	return func() { b.inSync, b.inventory = false, nil }
}

// remoteDeleteScope identifies the folder this backend writes to, so a target
// switch never authorizes deleting another remote's items.
func (b *WebDAVBackend) remoteDeleteScope() string { return b.deleteScope }

// SyncTarget returns the id the profile asked for: 6 for WebDAV, 5 for
// Nextcloud. The engine keys its sync_items and delete bookkeeping on it, so a
// profile that already synced with official Joplin keeps the same scope.
func (b *WebDAVBackend) SyncTarget() int { return b.target }

func (b *WebDAVBackend) IsAuthenticated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.authenticated
}

// Authenticate checks the folder with a Depth: 0 PROPFIND: bad credentials and
// a wrong folder fail here instead of looking like an empty remote.
func (b *WebDAVBackend) Authenticate() error {
	_, status, err := b.propfind(b.urlFor(""), "0")
	if err != nil {
		return err
	}
	switch status {
	case http.StatusMultiStatus, http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("WebDAV rejected the credentials (status %d)", status)
	case http.StatusNotFound:
		return fmt.Errorf("WebDAV folder does not exist (status 404); check the folder path")
	default:
		return fmt.Errorf("cannot read WebDAV folder: status %d", status)
	}
	b.mu.Lock()
	b.authenticated = true
	b.mu.Unlock()
	return nil
}

// AcquireLock takes the flat-file SYNC lock under locks/.
func (b *WebDAVBackend) AcquireLock() (interface{}, error) {
	return b.locks.Acquire()
}

// ReleaseLock deletes our lock file.
func (b *WebDAVBackend) ReleaseLock(lock interface{}) error {
	if lock == nil {
		return nil
	}
	return b.locks.Release()
}

// RefreshLock rewrites our lock while it is still active.
func (b *WebDAVBackend) RefreshLock(lock interface{}) error {
	if lock == nil {
		return nil
	}
	return b.locks.Refresh()
}

// Get returns item content, a delta or a children listing. A missing item
// returns nil, nil — the same "may not exist yet" convention as the other
// flat-file targets.
func (b *WebDAVBackend) Get(path string) ([]byte, error) {
	if strings.Contains(path, ":/delta") {
		return b.delta(rawQueryOf(path))
	}
	if strings.Contains(path, ":/children") {
		return b.children()
	}
	name, err := itemNameFromPath(path)
	if err != nil {
		return nil, err
	}
	status, data, err := b.do("GET", b.urlFor(name), nil, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusOK:
		return data, nil
	case status == http.StatusNotFound:
		return nil, nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return nil, fmt.Errorf("WebDAV rejected the credentials for %s (status %d)", name, status)
	}
	return nil, fmt.Errorf("GET %s: status %d", name, status)
}

// Put writes one item, creating any missing parent collection with MKCOL
// first (resource blobs live in .resource/).
func (b *WebDAVBackend) Put(path string, content []byte) error {
	name, err := itemNameFromPath(path)
	if err != nil {
		return err
	}
	if err := b.ensureCollections(name); err != nil {
		return err
	}
	status, err := b.write(name, content)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		// The parent was removed between MKCOL and PUT (another client cleaned
		// up): create it again and retry once.
		b.forgetCollections(name)
		if err := b.ensureCollections(name); err != nil {
			return err
		}
		if status, err = b.write(name, content); err != nil {
			return err
		}
	}
	if status == http.StatusOK || status == http.StatusCreated || status == http.StatusNoContent {
		return nil
	}
	return fmt.Errorf("PUT %s: status %d", name, status)
}

func (b *WebDAVBackend) write(name string, content []byte) (int, error) {
	headers := b.itemConditions(name)
	headers["Content-Type"] = "application/octet-stream"
	status, _, err := b.do("PUT", b.urlFor(name), content, headers)
	return status, err
}

// Where supported, refuse to overwrite a peer's edit made after our pull.
// info.json and locks have separate protocols and are absent from inventory.
func (b *WebDAVBackend) itemConditions(name string) map[string]string {
	headers := make(map[string]string)
	if b.inventory == nil || !isWebDAVItem(name) {
		return headers
	}
	i := sort.Search(len(b.inventory), func(i int) bool { return b.inventory[i].Name >= name })
	if i == len(b.inventory) || b.inventory[i].Name != name {
		headers["If-None-Match"] = "*"
	} else if etag := b.inventory[i].ETag; etag != "" && !strings.HasPrefix(etag, "W/") {
		headers["If-Match"] = etag
	}
	return headers
}

// Delete removes one item. A missing item is not an error.
func (b *WebDAVBackend) Delete(path string) error {
	name, err := itemNameFromPath(path)
	if err != nil {
		return err
	}
	status, _, err := b.do("DELETE", b.urlFor(name), nil, b.itemConditions(name))
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusNotFound:
		return nil
	case status == http.StatusOK || status == http.StatusNoContent:
		return nil
	}
	return fmt.Errorf("DELETE %s: status %d", name, status)
}

// lockStore implementation (flat-file lock protocol over WebDAV).

func (b *WebDAVBackend) getLock(name string) ([]byte, error) {
	status, data, err := b.do("GET", b.urlFor("locks/"+name), nil, nil)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		return data, nil
	case http.StatusNotFound:
		return nil, nil
	}
	return nil, fmt.Errorf("GET lock %s: status %d", name, status)
}

// putLock writes a lock file with a conditional request, so two clients cannot
// both create the same lock: If-None-Match: * when the file is absent, If-Match
// with the current ETag when it exists.
func (b *WebDAVBackend) putLock(name string, data []byte) error {
	if err := b.ensureCollections("locks/" + name); err != nil {
		return err
	}
	headers, err := b.lockPrecondition(name)
	if err != nil {
		return err
	}
	status, _, err := b.do("PUT", b.urlFor("locks/"+name), data, headers)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusOK || status == http.StatusCreated || status == http.StatusNoContent:
		return nil
	case status == http.StatusPreconditionFailed:
		return fmt.Errorf("cannot write lock %s: another client changed it (status 412)", name)
	case status == http.StatusPreconditionRequired:
		return fmt.Errorf("cannot write lock %s: the server requires a precondition (status 428)", name)
	}
	return fmt.Errorf("PUT lock %s: status %d", name, status)
}

// lockPrecondition reads the lock file's ETag and builds the matching
// precondition. A server that returns no ETag cannot enforce If-Match, so the
// write falls back to the local folder's last-writer-wins semantics with one
// warning — locking is never silently skipped.
func (b *WebDAVBackend) lockPrecondition(name string) (map[string]string, error) {
	entries, status, err := b.propfind(b.urlFor("locks/"+name), "0")
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusMultiStatus || status == http.StatusOK:
		if len(entries) != 1 || entries[0].Name != "" || entries[0].Collection || entries[0].Modified.IsZero() {
			return nil, fmt.Errorf("cannot verify lock %s: expected a dated lock file", name)
		}
		etag := entries[0].ETag
		if etag == "" {
			b.warnNoETag()
			return nil, nil
		}
		return map[string]string{"If-Match": etag}, nil
	case status == http.StatusNotFound:
		return map[string]string{"If-None-Match": "*"}, nil
	}
	return nil, fmt.Errorf("cannot read lock %s: status %d", name, status)
}

// deleteLock deletes our lock file, matching the ETag we read so a lock another
// client refreshed in the meantime is left in place.
func (b *WebDAVBackend) deleteLock(name string) error {
	headers, err := b.lockPrecondition(name)
	if err != nil {
		return err
	}
	if headers["If-None-Match"] == "*" {
		return nil // Already absent. A subsequent DELETE could remove a new lock.
	}
	status, _, err := b.do("DELETE", b.urlFor("locks/"+name), nil, headers)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusNotFound:
		return nil
	case status == http.StatusOK || status == http.StatusNoContent:
		return nil
	case status == http.StatusPreconditionFailed:
		return fmt.Errorf("lock %s changed while it was held; leaving it in place", name)
	}
	return fmt.Errorf("DELETE lock %s: status %d", name, status)
}

func (b *WebDAVBackend) listLocks() ([]LockFile, error) {
	entries, status, err := b.propfind(b.urlFor("locks"), "1")
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusNotFound:
		return nil, nil
	case status != http.StatusMultiStatus && status != http.StatusOK:
		return nil, fmt.Errorf("cannot list locks: status %d", status)
	}
	var out []LockFile
	for _, e := range entries {
		if e.Collection || e.Name == "" {
			continue
		}
		name := strings.TrimPrefix(e.Name, "locks/")
		if strings.Contains(name, "/") {
			continue // not a lock file directly inside locks/
		}
		if _, recognized := parseLockFileName(name); !recognized {
			continue
		}
		if e.Modified.IsZero() {
			return nil, fmt.Errorf("lock %s has missing or invalid getlastmodified", name)
		}
		out = append(out, LockFile{Name: name, UpdatedTime: e.Modified.UnixMilli()})
	}
	return out, nil
}

func (b *WebDAVBackend) warnNoETag() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.noETagWarned {
		return
	}
	b.noETagWarned = true
	slog.Warn("WebDAV server returns no ETag; lock writes are not conditional and follow the local folder rules",
		"folder", b.displayRoot())
}

// Listing.

// webDAVItem is one sync item as listed on the target.
type webDAVItem struct {
	Name        string
	UpdatedTime int64  // Last-Modified in unix milliseconds, 0 when absent
	ETag        string // as returned by the server, "" when absent
}

// listItems reads the folder inventory: Depth: 1 on the root, then Depth: 1
// inside .resource/ for attachment blobs (Joplin keeps them there).
func (b *WebDAVBackend) listItems() ([]webDAVItem, error) {
	if b.inventory != nil {
		return b.inventory, nil
	}
	entries, status, err := b.propfind(b.urlFor(""), "1")
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusMultiStatus, http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("WebDAV folder %s does not exist (status 404)", b.displayRoot())
	default:
		return nil, fmt.Errorf("cannot list WebDAV folder %s: status %d", b.displayRoot(), status)
	}

	items := make([]webDAVItem, 0, len(entries))
	resourceFolder := false
	for _, e := range entries {
		if e.Name == "" {
			continue // the folder itself
		}
		if e.Collection {
			if e.Name == ".resource" {
				resourceFolder = true
			}
			continue // locks/, temp/ and other folders hold no items
		}
		if isWebDAVItem(e.Name) {
			// Metadata has its own revision inside the file. Fetch it on every
			// pass if the server cannot tell us when the file changed.
			var modified int64
			if !e.Modified.IsZero() {
				modified = e.Modified.UnixMilli()
			}
			items = append(items, webDAVItem{Name: e.Name, UpdatedTime: modified, ETag: e.ETag})
		}
	}

	if resourceFolder {
		blobs, status, err := b.propfind(b.urlFor(".resource"), "1")
		if err != nil {
			return nil, err
		}
		if status != http.StatusMultiStatus && status != http.StatusOK {
			return nil, fmt.Errorf("cannot list .resource: status %d", status)
		}
		for _, e := range blobs {
			if e.Name == "" || e.Collection {
				continue
			}
			// Blob conflict resolution relies on the server's mtime.
			if e.Modified.IsZero() {
				return nil, fmt.Errorf("WebDAV item .resource/%s has missing or invalid getlastmodified", e.Name)
			}
			items = append(items, webDAVItem{
				Name:        ".resource/" + e.Name,
				UpdatedTime: e.Modified.UnixMilli(),
				ETag:        e.ETag,
			})
		}
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	if b.inSync {
		b.inventory = items
	}
	return items, nil
}

// isWebDAVItem mirrors the local folder target: note metadata is <id>.md,
// attachments are .resource/<id>, and info.json / locks / temp are bookkeeping.
func isWebDAVItem(name string) bool {
	if name == "info.json" || strings.HasSuffix(name, "/") {
		return false
	}
	return strings.HasSuffix(name, ".md") || strings.HasPrefix(name, ".resource/")
}

// delta emulates the server delta API from Last-Modified, with at-least-once
// delivery around the cursor (WebDAV timestamps have one-second resolution).
// Deletions are not visible here; the reconcile pass handles them, exactly as
// on the file system target.
func (b *WebDAVBackend) delta(rawQuery string) ([]byte, error) {
	since := int64(0)
	if rawQuery != "" {
		if vals, err := url.ParseQuery(rawQuery); err == nil {
			since, _ = strconv.ParseInt(strings.TrimSpace(vals.Get("cursor")), 10, 64)
		}
	}
	all, err := b.listItems()
	if err != nil {
		return nil, err
	}
	maxTs := since
	resp := DeltaResponse{}
	for _, it := range all {
		if it.UpdatedTime > maxTs {
			maxTs = it.UpdatedTime
		}
		if since > 0 && it.UpdatedTime != 0 && it.UpdatedTime < since-webDAVTimeSlackMs {
			continue // applied by an earlier pass
		}
		resp.Items = append(resp.Items, DeltaItem{
			ID:          strings.TrimSuffix(it.Name, ".md"),
			ItemName:    it.Name,
			Type:        1, // PUT
			UpdatedTime: it.UpdatedTime,
			Revision:    it.ETag,
		})
	}
	resp.Cursor = strconv.FormatInt(maxTs, 10)
	return json.Marshal(resp)
}

func (b *WebDAVBackend) children() ([]byte, error) {
	all, err := b.listItems()
	if err != nil {
		return nil, err
	}
	resp := ChildrenResponse{Items: make([]ChildItem, 0, len(all))}
	for _, it := range all {
		resp.Items = append(resp.Items, ChildItem{
			ID:   strings.TrimSuffix(it.Name, ".md"),
			Name: it.Name,
		})
	}
	return json.Marshal(resp)
}

// Collections.

func (b *WebDAVBackend) collectionReady(dir string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.collections[dir]
}

func (b *WebDAVBackend) markCollection(dir string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.collections[dir] = true
}

func (b *WebDAVBackend) forgetCollections(name string) {
	dir := path.Dir(name)
	b.mu.Lock()
	defer b.mu.Unlock()
	for dir != "." && dir != "/" {
		delete(b.collections, dir)
		dir = path.Dir(dir)
	}
}

// ensureCollections creates every missing folder above name, outermost first,
// so a PUT into .resource/ or locks/ works on a fresh target. Servers answer
// MKCOL with 405 when the folder is already there.
func (b *WebDAVBackend) ensureCollections(name string) error {
	dir := path.Dir(name)
	if dir == "." || dir == "/" {
		return nil
	}
	built := ""
	for _, seg := range strings.Split(dir, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if built == "" {
			built = seg
		} else {
			built += "/" + seg
		}
		if b.collectionReady(built) {
			continue
		}
		status, _, err := b.do("MKCOL", b.urlFor(built), nil, nil)
		if err != nil {
			return err
		}
		switch status {
		case http.StatusCreated, http.StatusOK, http.StatusNoContent:
		case http.StatusMethodNotAllowed:
			// Already a collection (RFC 4918 allows 405 here).
		default:
			return fmt.Errorf("cannot create WebDAV folder %s: status %d", built, status)
		}
		b.markCollection(built)
	}
	return nil
}

// HTTP and XML plumbing.

func (b *WebDAVBackend) urlFor(name string) string {
	u := *b.root
	if name == "" {
		return u.String()
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + name
	return u.String()
}

// displayRoot is the folder URL for messages, without any credentials a user
// may have pasted into it.
func (b *WebDAVBackend) displayRoot() string {
	u := *b.root
	u.User = nil
	u.RawQuery, u.Fragment, u.RawFragment = "", "", ""
	u.ForceQuery = false
	return u.String()
}

func (b *WebDAVBackend) do(method, target string, body []byte, headers map[string]string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		return 0, nil, fmt.Errorf("WebDAV %s: invalid request", method)
	}
	if b.username != "" || b.password != "" {
		req.SetBasicAuth(b.username, b.password)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		// url.Error and nested Location parsing errors can include credentials.
		// Keep only a real network cause for classification and details; any
		// other cause may quote the URL, so report the sanitized message alone.
		var cause error
		if e, ok := err.(*url.Error); ok {
			var opErr *net.OpError
			var dnsErr *net.DNSError
			if errors.As(err, &opErr) || errors.As(err, &dnsErr) {
				cause = e.Err
			}
			if e.Timeout() {
				if cause != nil {
					return 0, nil, fmt.Errorf("WebDAV %s %s: request timed out: %w", method, b.displayRoot(), cause)
				}
				return 0, nil, fmt.Errorf("WebDAV %s %s: request timed out", method, b.displayRoot())
			}
		}
		if cause != nil {
			return 0, nil, fmt.Errorf("WebDAV %s %s: request failed: %w", method, b.displayRoot(), cause)
		}
		return 0, nil, fmt.Errorf("WebDAV %s %s: request failed", method, b.displayRoot())
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 301, 302, 303, 307, 308:
		// Some DAV servers canonicalize collection paths. Retry only the
		// original URL with a slash appended, retaining method and credentials.
		if (method == "MKCOL" || method == "PROPFIND") && !strings.HasSuffix(req.URL.Path, "/") && resp.StatusCode != 303 {
			next, err := resp.Location()
			if err == nil && next.Scheme == req.URL.Scheme && next.Host == req.URL.Host && next.EscapedPath() == req.URL.EscapedPath()+"/" && next.RawQuery == req.URL.RawQuery {
				resp.Body.Close()
				u := *req.URL
				u.Path += "/"
				if u.RawPath != "" {
					u.RawPath += "/"
				}
				return b.do(method, u.String(), body, headers)
			}
		}
		return resp.StatusCode, nil, fmt.Errorf("WebDAV %s: unexpected redirect (status %d)", method, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("WebDAV %s %s: cannot read response", method, b.displayRoot())
	}
	return resp.StatusCode, data, nil
}

// davEntry is one PROPFIND response: the folder itself when Name is empty.
type davEntry struct {
	href       string // href as the server sent it
	Name       string // path relative to the search start, unescaped
	Collection bool
	Modified   time.Time
	ETag       string
}

// propfind lists target at the given depth. It returns the raw status so
// callers can tell "not there" (404) from "cannot read" (401, 5xx).
func (b *WebDAVBackend) propfind(target, depth string) ([]davEntry, int, error) {
	status, body, err := b.do("PROPFIND", target, []byte(propfindBody), map[string]string{
		"Depth":         depth,
		"Content-Type":  `application/xml; charset="utf-8"`,
		"Accept":        "application/xml, text/xml",
		"Cache-Control": "no-cache",
	})
	if err != nil {
		return nil, status, err
	}
	if status != http.StatusMultiStatus && status != http.StatusOK {
		return nil, status, nil
	}
	entries, err := parseMultistatus(body)
	if err != nil {
		return nil, status, err
	}
	// Missing children authorize deletions. Never return a partial inventory.
	base := b.baseDirFor(target)
	seen := make(map[string]bool, len(entries))
	for i := range entries {
		e := &entries[i]
		name, slash, ok := b.relName(base, e.href)
		if !ok || seen[name] || (depth == "0" && name != "") {
			return nil, status, fmt.Errorf("unexpected or duplicate WebDAV listing entry")
		}
		if name == ".resource" && !e.Collection {
			return nil, status, fmt.Errorf("incomplete WebDAV .resource collection metadata")
		}
		if slash && !e.Collection {
			return nil, status, fmt.Errorf("inconsistent WebDAV collection metadata")
		}
		if name == "" && (depth == "1" || base == "") && !e.Collection {
			return nil, status, fmt.Errorf("WebDAV target is not a folder")
		}
		seen[name] = true
		e.Name = name
	}
	if !seen[""] {
		return nil, status, fmt.Errorf("WebDAV listing omitted the requested target")
	}
	return entries, status, nil
}

// baseDirFor returns the decoded target relative to the configured root.
func (b *WebDAVBackend) baseDirFor(target string) string {
	u, err := url.Parse(target)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(u.Path, b.root.Path), "/")
}

// relName accepts only the requested target and its immediate children.
func (b *WebDAVBackend) relName(baseDir, href string) (name string, collection bool, ok bool) {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil || u.Path == "" || u.Fragment != "" || u.User != nil ||
		strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") || strings.ContainsAny(u.Path, "\\\x00") {
		return "", false, false
	}
	if (u.IsAbs() || u.Host != "") && (!strings.EqualFold(u.Host, b.root.Host) || u.Scheme != b.root.Scheme) {
		return "", false, false
	}
	p := u.Path
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	base := strings.TrimSuffix(b.root.Path, "/")
	if baseDir != "" {
		base += "/" + baseDir
	}
	collection = strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")
	if p == base || (baseDir == "" && p == base+"/") {
		return "", collection, true
	}
	name, ok = strings.CutPrefix(p, base+"/")
	return name, collection, ok && name != "" && name != "." && name != ".." && !strings.Contains(name, "/")
}

// Match the DAV namespace independently of the server's chosen prefix.
type davMultistatus struct {
	XMLName   xml.Name      `xml:"DAV: multistatus"`
	Responses []davResponse `xml:"DAV: response"`
	Other     []xml.Name    `xml:",any"`
}

type davResponse struct {
	Href     []string      `xml:"DAV: href"`
	Status   *string       `xml:"DAV: status"`
	Propstat []davPropstat `xml:"DAV: propstat"`
}

type davPropstat struct {
	Status string   `xml:"DAV: status"`
	Prop   *davProp `xml:"DAV: prop"`
}

type davProp struct {
	ResourceType *davResourceType `xml:"DAV: resourcetype"`
	LastModified string           `xml:"DAV: getlastmodified"`
	ETag         string           `xml:"DAV: getetag"`
}

type davResourceType struct {
	Collection *struct{} `xml:"DAV: collection"`
}

func parseMultistatus(body []byte) ([]davEntry, error) {
	var ms davMultistatus
	invalid := fmt.Errorf("invalid or incomplete WebDAV listing")
	decoder := xml.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&ms); err != nil || len(ms.Responses) == 0 {
		return nil, invalid
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, invalid
		}
		switch v := token.(type) {
		case xml.Comment, xml.ProcInst:
		case xml.CharData:
			if len(bytes.TrimSpace(v)) != 0 {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
	}
	for _, n := range ms.Other {
		if n.Local == "response" || n.Local == "error" {
			return nil, invalid
		}
	}
	out := make([]davEntry, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		prop, ok := successfulProp(r.Propstat)
		if !ok || r.Status != nil || len(r.Href) != 1 || strings.TrimSpace(r.Href[0]) == "" {
			return nil, invalid
		}
		entry := davEntry{href: r.Href[0], ETag: strings.TrimSpace(prop.ETag)}
		entry.Collection = prop.ResourceType != nil && prop.ResourceType.Collection != nil
		if t, err := http.ParseTime(strings.TrimSpace(prop.LastModified)); err == nil {
			entry.Modified = t.UTC()
		}
		out = append(out, entry)
	}
	return out, nil
}

func successfulProp(stats []davPropstat) (davProp, bool) {
	var result davProp
	var success bool
	for _, s := range stats {
		fields := strings.Fields(s.Status)
		if len(fields) < 2 || s.Prop == nil {
			return davProp{}, false
		}
		if _, _, ok := http.ParseHTTPVersion(fields[0]); !ok {
			return davProp{}, false
		}
		if fields[1] == "404" && s.Prop.ResourceType == nil {
			continue
		}
		if fields[1] != "200" {
			return davProp{}, false
		}
		success = true
		if s.Prop.ResourceType != nil {
			result.ResourceType = s.Prop.ResourceType
		}
		if s.Prop.LastModified != "" {
			result.LastModified = s.Prop.LastModified
		}
		if s.Prop.ETag != "" {
			result.ETag = s.Prop.ETag
		}
	}
	return result, success
}

func rawQueryOf(path string) string {
	if _, query, ok := strings.Cut(path, "?"); ok {
		return query
	}
	return ""
}
