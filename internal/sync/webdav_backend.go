package sync

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lsj5031/joplin-lite/internal/config"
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
	rootEscaped string   // escaped path of root without the trailing slash
	username    string
	password    string
	target      int
	client      *http.Client
	locks       *fileLockManager
	deleteScope string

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
		return nil, fmt.Errorf("cannot parse WebDAV URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("WebDAV URL must start with http:// or https://, got %q", raw)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("WebDAV URL %q has no host", raw)
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	b := &WebDAVBackend{
		root:        u,
		rootEscaped: strings.TrimSuffix(u.EscapedPath(), "/"),
		username:    cfg.WebDAVUsername,
		password:    cfg.WebDAVPassword,
		target:      target,
		client:      &http.Client{Timeout: webDAVTimeout},
		collections: map[string]bool{},
	}
	b.locks = newFileLockManager(b, LockClientTypeCLI, "joplin-lite")
	b.deleteScope = targetScope("webdav", b.displayRoot(), cfg.WebDAVUsername)
	return b, nil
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
	entries, status, err := b.propfind(b.urlFor(""), "0")
	if err != nil {
		return err
	}
	switch status {
	case http.StatusMultiStatus, http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("WebDAV rejected the credentials for %s (status %d)", b.displayRoot(), status)
	case http.StatusNotFound:
		return fmt.Errorf("WebDAV folder %s does not exist (status 404); check the folder path", b.displayRoot())
	default:
		return fmt.Errorf("cannot read WebDAV folder %s: status %d", b.displayRoot(), status)
	}
	for _, e := range entries {
		if e.Name == "" {
			if !e.Collection {
				return fmt.Errorf("%s is a file, not a folder", b.displayRoot())
			}
			break
		}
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
	status, _, err := b.do("PUT", b.urlFor(name), content,
		map[string]string{"Content-Type": "application/octet-stream"})
	return status, err
}

// Delete removes one item. A missing item is not an error.
func (b *WebDAVBackend) Delete(path string) error {
	name, err := itemNameFromPath(path)
	if err != nil {
		return err
	}
	status, _, err := b.do("DELETE", b.urlFor(name), nil, nil)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusNotFound:
		return nil
	case status >= 200 && status < 300:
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
	case status >= 200 && status < 300:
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
		etag := ""
		for _, e := range entries {
			if e.ETag != "" {
				etag = e.ETag
				break
			}
		}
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
	headers := map[string]string{}
	if entries, status, err := b.propfind(b.urlFor("locks/"+name), "0"); err == nil &&
		(status == http.StatusMultiStatus || status == http.StatusOK) {
		for _, e := range entries {
			if e.ETag != "" {
				headers["If-Match"] = e.ETag
				break
			}
		}
	}
	status, _, err := b.do("DELETE", b.urlFor("locks/"+name), nil, headers)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusNotFound:
		return nil
	case status >= 200 && status < 300:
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
	entries, status, err := b.propfind(b.urlFor(""), "1")
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusMultiStatus, http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("WebDAV folder %s does not exist (status 404); an empty or wrong folder path would empty the library", b.displayRoot())
	default:
		return nil, fmt.Errorf("cannot list WebDAV folder %s: status %d", b.displayRoot(), status)
	}

	var items []webDAVItem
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
			items = append(items, webDAVItem{Name: e.Name, UpdatedTime: e.Modified.UnixMilli(), ETag: e.ETag})
		}
	}

	if resourceFolder {
		blobs, status, err := b.propfind(b.urlFor(".resource"), "1")
		if err != nil {
			return nil, err
		}
		if status != http.StatusMultiStatus && status != http.StatusOK {
			return nil, fmt.Errorf("cannot list %s: status %d", b.urlFor(".resource"), status)
		}
		for _, e := range blobs {
			if e.Name == "" || e.Collection {
				continue
			}
			items = append(items, webDAVItem{
				Name:        ".resource/" + e.Name,
				UpdatedTime: e.Modified.UnixMilli(),
				ETag:        e.ETag,
			})
		}
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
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
		if since > 0 && it.UpdatedTime < since-webDAVTimeSlackMs {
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
	resp := ChildrenResponse{}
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
		case http.StatusMethodNotAllowed, http.StatusMovedPermanently, http.StatusFound:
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
	if u.RawQuery != "" {
		u.RawQuery = ""
	}
	return u.String()
}

func (b *WebDAVBackend) do(method, target string, body []byte, headers map[string]string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		return 0, nil, err
	}
	if b.username != "" || b.password != "" {
		req.SetBasicAuth(b.username, b.password)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %w", method, target, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("%s %s: cannot read response: %w", method, target, err)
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
		return nil, status, fmt.Errorf("cannot read the WebDAV listing of %s: %w", target, err)
	}
	base := b.baseDirFor(target)
	out := entries[:0]
	for _, e := range entries {
		name, collection, ok := b.relName(base, e.href)
		if !ok {
			continue
		}
		e.Name, e.Collection = name, collection
		out = append(out, e)
	}
	return out, status, nil
}

// baseDirFor returns the folder the PROPFIND target sits in, relative to the
// configured root, so each href can be reduced to a name.
func (b *WebDAVBackend) baseDirFor(target string) string {
	root := strings.TrimSuffix(b.root.String(), "/")
	t := strings.TrimSuffix(target, "/")
	if t == root || !strings.HasPrefix(t, root+"/") {
		return ""
	}
	return strings.TrimPrefix(t, root+"/")
}

// relName turns an href into the path relative to baseDir. Servers are free to
// answer with an absolute URL, a path, an encoded path or a trailing slash on
// folders, so all four are handled here.
func (b *WebDAVBackend) relName(baseDir, href string) (name string, collection bool, ok bool) {
	href = strings.TrimSpace(href)
	if href == "" {
		return "", false, false
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", false, false
	}
	p := u.EscapedPath()
	if p == "" {
		return "", false, false
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	trimmed := strings.TrimSuffix(p, "/")
	collection = trimmed != p

	base := b.rootEscaped
	if baseDir != "" {
		base += "/" + escapeSegments(baseDir)
	}
	if trimmed == base {
		return "", collection, true // the listing's own folder
	}
	prefix := base + "/"
	if !strings.HasPrefix(trimmed, prefix) {
		return "", false, false
	}
	rest := trimmed[len(prefix):]
	if unescaped, err := url.PathUnescape(rest); err == nil {
		rest = unescaped
	}
	return rest, collection, true
}

func escapeSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// XML shapes. Element names are matched by local name, so a 207 body is read
// whatever namespace prefix the server chose (D:, d:, lp1:, ...).
// The root element is not named here: servers spell it with any prefix, and
// the DAV: namespace only has to match once per child element.
type davMultistatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href     string        `xml:"href"`
	Propstat []davPropstat `xml:"propstat"`
}

type davPropstat struct {
	Status string  `xml:"status"`
	Prop   davProp `xml:"prop"`
}

type davProp struct {
	ResourceType davResourceType `xml:"resourcetype"`
	LastModified string          `xml:"getlastmodified"`
	ETag         string          `xml:"getetag"`
}

type davResourceType struct {
	Names []xml.Name `xml:",any"`
}

func parseMultistatus(body []byte) ([]davEntry, error) {
	var ms davMultistatus
	if err := xml.Unmarshal(body, &ms); err != nil {
		return nil, err
	}
	out := make([]davEntry, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		if r.Href == "" {
			continue
		}
		entry := davEntry{href: r.Href}
		if prop, ok := successfulProp(r.Propstat); ok {
			for _, n := range prop.ResourceType.Names {
				if n.Local == "collection" {
					entry.Collection = true
				}
			}
			if t, err := http.ParseTime(strings.TrimSpace(prop.LastModified)); err == nil {
				entry.Modified = t.UTC()
			}
			entry.ETag = strings.TrimSpace(prop.ETag)
		}
		out = append(out, entry)
	}
	return out, nil
}

func successfulProp(stats []davPropstat) (davProp, bool) {
	for _, s := range stats {
		if s.Status == "" || strings.Contains(s.Status, " 200 ") {
			return s.Prop, true
		}
	}
	if len(stats) != 0 {
		// Servers that report a per-property 404 keep, for example, the
		// resourcetype but not the ETag. Use what is there.
		return stats[0].Prop, true
	}
	return davProp{}, false
}

func rawQueryOf(path string) string {
	if _, query, ok := strings.Cut(path, "?"); ok {
		return query
	}
	return ""
}
