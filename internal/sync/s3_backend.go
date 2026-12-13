//go:build s3

package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/s3"
)

// s3Objects is the object-store surface the backend needs (satisfied by
// *s3.Client; tests use an in-memory fake).
type s3Objects interface {
	GetObject(ctx context.Context, key string) ([]byte, error)
	PutObject(ctx context.Context, key string, body []byte) error
	DeleteObject(ctx context.Context, key string) error
	ListObjects(ctx context.Context, prefix, continuationToken string, maxKeys int32) (keys []string, updatedTimes []int64, nextToken string, err error)
}

// S3Backend implements SyncBackend by translating Joplin Server-style API paths
// to S3 operations. Compatible with AWS S3 and S3-compatible storage (e.g. MinIO).
// Locks use the shared flat-file protocol under locks/ (like Dropbox and the
// local folder target).
type S3Backend struct {
	client      s3Objects
	target      int
	locks       *fileLockManager
	deleteScope string
}

func newS3Backend(client s3Objects) *S3Backend {
	b := &S3Backend{client: client, target: 8}
	b.locks = newFileLockManager(b, LockClientTypeCLI, "joplin-lite")
	return b
}

// S3Available reports whether this build includes the S3 driver.
const S3Available = true

// NewS3Backend creates an S3 sync backend. Credentials come from env vars (if set) or
// sync.8.username and sync.8.password in the Joplin config, matching Joplin Server config.
func NewS3Backend(cfg *config.Config) (*S3Backend, error) {
	ctx := context.Background()
	client, err := s3.NewClient(ctx, s3.Config{
		Bucket:          cfg.S3Bucket,
		Region:          cfg.S3Region,
		Endpoint:        cfg.S3URL,
		ForcePathStyle:  cfg.S3ForcePathStyle,
		AccessKeyID:     cfg.S3AccessKey,
		SecretAccessKey: cfg.S3SecretKey,
	})
	if err != nil {
		return nil, err
	}
	b := newS3Backend(client)
	b.deleteScope = targetScope("s3", cfg.S3URL, cfg.S3Bucket, cfg.S3Region, cfg.S3AccessKey, strconv.FormatBool(cfg.S3ForcePathStyle))
	return b, nil
}

func (b *S3Backend) remoteDeleteScope() string { return b.deleteScope }

// Authenticate is a no-op for S3 (credentials from env).
func (b *S3Backend) Authenticate() error { return nil }

// IsAuthenticated is always true for S3 once the client is created.
func (b *S3Backend) IsAuthenticated() bool { return true }

// AcquireLock acquires the flat-file SYNC lock (ErrExclusiveLock when another
// client holds an active EXCLUSIVE lock).
func (b *S3Backend) AcquireLock() (interface{}, error) {
	return b.locks.Acquire()
}

// ReleaseLock releases our lock.
func (b *S3Backend) ReleaseLock(lock interface{}) error {
	if lock == nil {
		return nil
	}
	return b.locks.Release()
}

// RefreshLock refreshes our held lock while it is still active.
func (b *S3Backend) RefreshLock(lock interface{}) error {
	if lock == nil {
		return nil
	}
	return b.locks.Refresh()
}

// lockStore implementation (flat-file lock protocol over S3 objects).

func (b *S3Backend) getLock(name string) ([]byte, error) {
	return b.client.GetObject(context.Background(), "locks/"+name)
}

func (b *S3Backend) putLock(name string, data []byte) error {
	return b.client.PutObject(context.Background(), "locks/"+name, data)
}

func (b *S3Backend) deleteLock(name string) error {
	// S3 delete is idempotent — a missing lock file is fine.
	return b.client.DeleteObject(context.Background(), "locks/"+name)
}

func (b *S3Backend) listLocks() ([]LockFile, error) {
	var out []LockFile
	token := ""
	for {
		keys, times, next, err := b.client.ListObjects(context.Background(), "locks/", token, 1000)
		if err != nil {
			return nil, err
		}
		for i, k := range keys {
			name := strings.TrimPrefix(k, "locks/")
			if name == k || strings.Contains(name, "/") {
				continue
			}
			var ts int64
			if i < len(times) {
				ts = times[i]
			}
			out = append(out, LockFile{Name: name, UpdatedTime: ts})
		}
		if next == "" {
			return out, nil
		}
		token = next
	}
}

// SyncTarget returns 8 (S3).
func (b *S3Backend) SyncTarget() int { return b.target }

// Get implements SyncBackend by parsing path and calling S3 GetObject or listing.
func (b *S3Backend) Get(path string) ([]byte, error) {
	path, rawQuery, _ := strings.Cut(path, "?")
	key, op := b.parsePath(path)
	if key == "" && op == "delta" {
		return b.getDelta(rawQuery)
	}
	if key == "" && op == "children" {
		return b.getChildren(rawQuery)
	}
	if key != "" && op == "content" {
		key = b.decodeKey(key)
		return b.client.GetObject(context.Background(), key)
	}
	return nil, fmt.Errorf("unsupported S3 path: %s", path)
}

// Put implements SyncBackend by parsing path and calling S3 PutObject.
func (b *S3Backend) Put(path string, content []byte) error {
	key, op := b.parsePath(path)
	if key == "" || op != "content" {
		return fmt.Errorf("unsupported S3 put path: %s", path)
	}
	key = b.decodeKey(key)
	return b.client.PutObject(context.Background(), key, content)
}

// Delete implements SyncBackend by parsing path and calling S3 DeleteObject.
func (b *S3Backend) Delete(path string) error {
	key, op := b.parsePath(path)
	if key == "" || op != "content" {
		return fmt.Errorf("unsupported S3 delete path: %s", path)
	}
	key = b.decodeKey(key)
	return b.client.DeleteObject(context.Background(), key)
}

// isSystemPath reports whether an object key is target bookkeeping rather
// than a sync item (mirrors LocalFolderBackend.listItems).
func isSystemPath(key string) bool {
	return key == "info.json" ||
		strings.HasPrefix(key, "locks/") ||
		strings.HasPrefix(key, "temp/") ||
		strings.HasPrefix(key, ".sync/")
}

// decodeKey reverses url.PathEscape so the S3 key matches the key in the bucket.
func (b *S3Backend) decodeKey(key string) string {
	u, err := url.PathUnescape(key)
	if err != nil {
		return key
	}
	return u
}

// parsePath extracts key and operation from paths like:
//   - /api/items/root:/:/delta -> ("", "delta")
//   - /api/items/root:/:/children -> ("", "children")
//   - /api/items/root:/info.json:/content -> ("info.json", "content")
//   - /api/items/root:/abc123.md:/content -> ("abc123.md", "content")
func (b *S3Backend) parsePath(path string) (key, op string) {
	const prefix = "/api/items/root:/"
	if !strings.HasPrefix(path, prefix) {
		return "", ""
	}
	rest := path[len(prefix):]
	parts := strings.SplitN(rest, ":/", 2)
	if len(parts) < 2 {
		return "", ""
	}
	key = strings.TrimSuffix(parts[0], ":")
	op = parts[1]
	if op == "content" || strings.HasSuffix(op, ":/content") {
		return parts[0], "content"
	}
	if key == "" || key == ":" {
		key = ""
		if op == "delta" || strings.HasSuffix(rest, "delta") {
			return "", "delta"
		}
		if op == "children" || strings.HasSuffix(rest, "children") {
			return "", "children"
		}
	}
	return "", ""
}

// s3DeltaCursorPrefix versions the persisted S3 delta cursor. The cursor
// is a composite "v2:<sinceTs>:<maxTs>:<continuationToken>": sinceTs is the
// timestamp floor to emit from (0 on a first sync), maxTs the newest object
// time seen in this pass. A completed pass persists (maxTs, maxTs, "") so the
// next sync lists pages but emits only newer objects - previously the final
// page's empty continuation token was persisted as the cursor, so EVERY
// sync re-listed the whole library and re-downloaded every object's
// content before the apply step's stale check discarded it (10k GETs for a
// no-change sync). Legacy raw continuation tokens (mid-pass crash cursors
// from older builds) parse as sinceTs=0 with the whole string as the token.
// Emission is at-least-once: objects at or after sinceTs-overlap are
// re-emitted and dropped by the apply step's updated_time check, which
// covers S3 LastModified's ~1s granularity at page boundaries.
const s3DeltaCursorPrefix = "v2:"
const s3DeltaOverlapMs = 2000

func parseS3DeltaCursor(cursor string) (sinceTs, maxTs int64, token string) {
	rest, ok := strings.CutPrefix(cursor, s3DeltaCursorPrefix)
	if !ok {
		return 0, 0, cursor
	}
	parts := strings.SplitN(rest, ":", 3)
	if len(parts) != 3 {
		return 0, 0, cursor
	}
	sinceTs, err1 := strconv.ParseInt(parts[0], 10, 64)
	maxTs, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, cursor
	}
	return sinceTs, maxTs, parts[2]
}

func encodeS3DeltaCursor(sinceTs, maxTs int64, token string) string {
	return fmt.Sprintf("%s%d:%d:%s", s3DeltaCursorPrefix, sinceTs, maxTs, token)
}

func (b *S3Backend) getDelta(rawQuery string) ([]byte, error) {
	var cursor string
	if rawQuery != "" {
		vals, _ := url.ParseQuery(rawQuery)
		cursor = vals.Get("cursor")
	}
	sinceTs, _, token := parseS3DeltaCursor(cursor)
	keys, updatedTimes, nextToken, err := b.client.ListObjects(context.Background(), "", token, 1000)
	if err != nil {
		return nil, err
	}
	items := make([]DeltaItem, 0, len(keys))
	var maxTs int64
	for i, k := range keys {
		if isSystemPath(k) {
			continue // system objects (locks, info) never move the cursor
		}
		ts := int64(0)
		if i < len(updatedTimes) {
			ts = updatedTimes[i]
		}
		if ts > maxTs {
			maxTs = ts
		}
		if sinceTs > 0 && ts < sinceTs-s3DeltaOverlapMs {
			continue // already applied by an earlier pass; listing only
		}
		items = append(items, DeltaItem{
			ItemName:    k,
			Type:        1, // put
			UpdatedTime: ts,
		})
	}
	nextCursor := encodeS3DeltaCursor(sinceTs, maxTs, nextToken)
	if nextToken == "" {
		nextCursor = encodeS3DeltaCursor(maxTs, maxTs, "")
	}
	resp := DeltaResponse{
		Items:   items,
		Cursor:  nextCursor,
		HasMore: nextToken != "",
	}
	return json.Marshal(resp)
}

func (b *S3Backend) getChildren(rawQuery string) ([]byte, error) {
	var cursor string
	if rawQuery != "" {
		vals, _ := url.ParseQuery(rawQuery)
		cursor = vals.Get("cursor")
	}
	keys, _, nextToken, err := b.client.ListObjects(context.Background(), "", cursor, 1000)
	if err != nil {
		return nil, err
	}
	items := make([]ChildItem, 0, len(keys))
	for _, k := range keys {
		if isSystemPath(k) {
			continue
		}
		items = append(items, ChildItem{Name: k})
	}
	resp := ChildrenResponse{
		Items:   items,
		Cursor:  nextToken,
		HasMore: nextToken != "",
	}
	return json.Marshal(resp)
}
