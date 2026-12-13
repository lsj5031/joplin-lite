package sync

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// davFake is a small WebDAV server for the backend tests: Basic auth, MKCOL,
// PUT, GET, DELETE and PROPFIND over one folder. It is deliberately strict
// about the parts the backend relies on (a missing parent refuses a PUT, an
// existing folder answers MKCOL with 405) and configurable where real servers
// differ (namespace prefix, href form, ETags).
type davFake struct {
	root   string // unescaped folder path, e.g. "/remote.php/dav/files/user/Joplin Notes"
	user   string
	pass   string
	prefix string // XML namespace prefix, "d" or "lp1"
	// absolute hrefs (http://host/path) or path-only hrefs.
	absolute bool
	etags    bool

	dirs   map[string]bool
	files  map[string]*davFakeFile
	seq    int
	now    time.Time
	log    []string // "MKCOL .resource", "PUT a.md If-None-Match:*", ...
	bumpOn string   // a PROPFIND for this path changes its ETag afterwards
	server *httptest.Server
	mu     sync.Mutex
}

type davFakeFile struct {
	data []byte
	mod  time.Time
	etag string
}

func newDAVFake(t *testing.T, root string) *davFake {
	t.Helper()
	s := &davFake{
		root:   root,
		prefix: "d",
		etags:  true,
		dirs:   map[string]bool{"": true},
		files:  map[string]*davFakeFile{},
		now:    time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	}
	s.server = httptest.NewServer(s)
	t.Cleanup(s.server.Close)
	return s
}

// urlFor is what the config holds: the folder URL as a user would paste it
// (the space is not escaped here on purpose).
func (s *davFake) urlFor() string { return s.server.URL + s.root }

func (s *davFake) addDir(rel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirs[rel] = true
}

func (s *davFake) addFile(rel string, data []byte, mod time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	s.files[rel] = &davFakeFile{data: append([]byte(nil), data...), mod: mod, etag: fmt.Sprintf(`"e%d"`, s.seq)}
}

func (s *davFake) read(rel string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[rel]
	if !ok {
		return nil, false
	}
	return append([]byte(nil), f.data...), true
}

func (s *davFake) exists(rel string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.files[rel]
	return ok
}

func (s *davFake) logLines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.log...)
}

func parentOf(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return ""
}

func (s *davFake) rel(p string) (string, bool) {
	if p == s.root {
		return "", true
	}
	if !strings.HasPrefix(p, s.root+"/") {
		return "", false
	}
	return strings.TrimPrefix(p, s.root+"/"), true
}

// escapeHref percent-encodes each segment of a path, as servers do.
func escapeHref(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (s *davFake) href(rel string, collection bool) string {
	p := s.root + "/"
	if rel != "" {
		p += rel
	}
	if collection {
		p += "/"
	}
	p = escapeHref(p)
	if s.absolute {
		return s.server.URL + p
	}
	return p
}

func (s *davFake) buildMultistatus(entries []string) string {
	n := s.prefix
	if n == "" {
		n = "d"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	fmt.Fprintf(&b, `<%s:multistatus xmlns:%s="DAV:">`+"\n", n, n)
	for _, rel := range entries {
		isDir := s.dirs[rel]
		fmt.Fprintf(&b, "  <%s:response>\n    <%s:href>%s</%s:href>\n", n, n, s.href(rel, isDir), n)
		fmt.Fprintf(&b, "    <%s:propstat>\n      <%s:prop>\n", n, n)
		if isDir {
			fmt.Fprintf(&b, "        <%s:resourcetype><%s:collection/></%s:resourcetype>\n", n, n, n)
		} else {
			fmt.Fprintf(&b, "        <%s:resourcetype/>\n", n)
		}
		if f, ok := s.files[rel]; ok && rel != "" {
			fmt.Fprintf(&b, "        <%s:getlastmodified>%s</%s:getlastmodified>\n",
				n, f.mod.UTC().Format(http.TimeFormat), n)
			if s.etags {
				fmt.Fprintf(&b, "        <%s:getetag>%s</%s:getetag>\n", n, f.etag, n)
			}
			fmt.Fprintf(&b, "        <%s:getcontentlength>%d</%s:getcontentlength>\n", n, len(f.data), n)
		}
		fmt.Fprintf(&b, "      </%s:prop>\n      <%s:status>HTTP/1.1 200 OK</%s:status>\n    </%s:propstat>\n", n, n, n, n)
		fmt.Fprintf(&b, "  </%s:response>\n", n)
	}
	fmt.Fprintf(&b, "</%s:multistatus>\n", n)
	return b.String()
}

func (s *davFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.user != "" {
		user, pass, ok := r.BasicAuth()
		if !ok || user != s.user || pass != s.pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="webdav"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	rel, ok := s.rel(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	switch r.Method {
	case "PROPFIND":
		if file, isFile := s.files[rel]; isFile && rel != "" {
			body := s.buildMultistatus([]string{rel})
			if s.bumpOn == rel {
				s.seq++
				file.etag = fmt.Sprintf(`"e%d"`, s.seq)
			}
			w.Header().Set("Content-Type", `application/xml; charset="utf-8"`)
			w.WriteHeader(http.StatusMultiStatus)
			io.WriteString(w, body)
			return
		}
		if !s.dirs[rel] {
			http.NotFound(w, r)
			return
		}
		entries := []string{rel}
		if r.Header.Get("Depth") != "0" {
			for d := range s.dirs {
				if d != "" && parentOf(d) == rel {
					entries = append(entries, d)
				}
			}
			for f := range s.files {
				if parentOf(f) == rel {
					entries = append(entries, f)
				}
			}
		}
		sort.Strings(entries)
		body := s.buildMultistatus(entries)
		if s.bumpOn == rel {
			s.seq++
			if f, ok := s.files[rel]; ok {
				f.etag = fmt.Sprintf(`"e%d"`, s.seq)
			}
		}
		s.log = append(s.log, "PROPFIND "+rel+" depth="+r.Header.Get("Depth"))
		w.Header().Set("Content-Type", `application/xml; charset="utf-8"`)
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, body)

	case "MKCOL":
		parent := parentOf(rel)
		if rel == "" || !s.dirs[parent] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if s.dirs[rel] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		s.dirs[rel] = true
		s.log = append(s.log, "MKCOL "+rel)
		w.WriteHeader(http.StatusCreated)

	case "PUT":
		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read body", http.StatusInternalServerError)
			return
		}
		if !s.dirs[parentOf(rel)] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		existing := s.files[rel]
		cond := ""
		if inm := r.Header.Get("If-None-Match"); inm != "" {
			if inm == "*" && existing != nil {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			cond = "If-None-Match:" + inm
		}
		if im := r.Header.Get("If-Match"); im != "" {
			if existing == nil || existing.etag != im {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			cond += "If-Match:" + im
		}
		s.seq++
		// Lock files are judged by their modified time against a 3-minute TTL,
		// so a write always carries the current time.
		s.now = time.Now()
		s.files[rel] = &davFakeFile{data: data, mod: s.now, etag: fmt.Sprintf(`"e%d"`, s.seq)}
		s.log = append(s.log, "PUT "+rel+" "+cond)
		w.WriteHeader(http.StatusCreated)

	case "GET":
		f, ok := s.files[rel]
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.log = append(s.log, "GET "+rel)
		w.WriteHeader(http.StatusOK)
		w.Write(f.data)

	case "DELETE":
		file := s.files[rel]
		if file == nil {
			http.NotFound(w, r)
			return
		}
		if match := r.Header.Get("If-Match"); (match != "" && match != file.etag) || r.Header.Get("If-None-Match") == "*" {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		delete(s.files, rel)
		s.log = append(s.log, "DELETE "+rel)
		w.WriteHeader(http.StatusNoContent)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func newWebDAVTestBackend(t *testing.T, s *davFake) *WebDAVBackend {
	t.Helper()
	target := 6
	b, err := NewWebDAVBackend(&config.Config{
		SyncTarget:     target,
		WebDAVURL:      s.urlFor(),
		WebDAVUsername: s.user,
		WebDAVPassword: s.pass,
	})
	if err != nil {
		t.Fatalf("NewWebDAVBackend: %v", err)
	}
	return b
}

func TestWebDAVBackendAuthenticate(t *testing.T) {
	tests := []struct {
		name    string
		root    string
		pass    string
		wantErr string
	}{
		{name: "right credentials", root: "/notes/joplin", pass: "secret"},
		{name: "wrong password", root: "/notes/joplin", pass: "nope", wantErr: "rejected the credentials"},
		{name: "folder does not exist", root: "/notes/mistyped", pass: "secret", wantErr: "does not exist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newDAVFake(t, "/notes/joplin")
			s.user, s.pass = "alice", "secret"
			b, err := NewWebDAVBackend(&config.Config{
				SyncTarget:     6,
				WebDAVURL:      s.server.URL + tt.root,
				WebDAVUsername: "alice",
				WebDAVPassword: tt.pass,
			})
			if err != nil {
				t.Fatalf("NewWebDAVBackend: %v", err)
			}
			err = b.Authenticate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Authenticate: %v", err)
				}
				if !b.IsAuthenticated() {
					t.Fatal("IsAuthenticated is false after a successful check")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Authenticate = %v, want an error containing %q", err, tt.wantErr)
			}
			if b.IsAuthenticated() {
				t.Fatal("a failed check must not mark the backend authenticated")
			}
		})
	}
}

func TestWebDAVBackendSyncTargetKeepsProfileNumber(t *testing.T) {
	tests := []struct {
		profile int
		want    int
	}{
		{profile: 6, want: 6},
		{profile: 5, want: 5},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("profile %d", tt.profile), func(t *testing.T) {
			b, err := NewWebDAVBackend(&config.Config{
				SyncTarget: tt.profile,
				WebDAVURL:  "https://cloud.example.com/remote.php/dav/files/alice/Joplin",
			})
			if err != nil {
				t.Fatalf("NewWebDAVBackend: %v", err)
			}
			if got := b.SyncTarget(); got != tt.want {
				t.Fatalf("SyncTarget() = %d, want %d", got, tt.want)
			}
			if b.remoteDeleteScope() == "" {
				t.Fatal("the backend has no delete scope")
			}
		})
	}
	if _, err := NewWebDAVBackend(&config.Config{SyncTarget: 6}); err == nil ||
		!strings.Contains(err.Error(), "sync.6.url") {
		t.Fatalf("a missing folder URL must name the config key, got %v", err)
	}
}

func TestWebDAVBackendCreatesParentCollections(t *testing.T) {
	const blobID = "0123456789abcdef0123456789abcdef"
	tests := []struct {
		name      string
		item      string
		wantMKCOL string
	}{
		{name: "root item needs no MKCOL", item: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.md"},
		{name: "attachment blob creates .resource", item: ".resource/" + blobID, wantMKCOL: ".resource"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newDAVFake(t, "/dav/joplin")
			b := newWebDAVTestBackend(t, s)
			if err := b.Authenticate(); err != nil {
				t.Fatalf("Authenticate: %v", err)
			}
			path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(tt.item))
			if err := b.Put(path, []byte("payload")); err != nil {
				t.Fatalf("Put: %v", err)
			}
			if got, ok := s.read(tt.item); !ok || string(got) != "payload" {
				t.Fatalf("server content = %q (present=%v), want the pushed bytes", got, ok)
			}
			lines := s.logLines()
			if tt.wantMKCOL == "" {
				for _, line := range lines {
					if strings.HasPrefix(line, "MKCOL") {
						t.Fatalf("unexpected MKCOL for a root item: %v", lines)
					}
				}
				return
			}
			mkcolAt, putAt := -1, -1
			for i, line := range lines {
				if line == "MKCOL "+tt.wantMKCOL {
					mkcolAt = i
				}
				if strings.HasPrefix(line, "PUT "+tt.item+" ") {
					putAt = i
				}
			}
			if mkcolAt < 0 {
				t.Fatalf("no MKCOL %s was sent: %v", tt.wantMKCOL, lines)
			}
			if putAt < 0 || putAt < mkcolAt {
				t.Fatalf("the folder must exist before the PUT: %v", lines)
			}
			// A second item in the same folder must not repeat the MKCOL.
			second := ".resource/" + strings.Repeat("b", 32)
			if err := b.Put(fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(second)), []byte("x")); err != nil {
				t.Fatalf("second Put: %v", err)
			}
			count := 0
			for _, line := range s.logLines() {
				if line == "MKCOL "+tt.wantMKCOL {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("MKCOL %s sent %d times, want 1", tt.wantMKCOL, count)
			}
		})
	}
}

func TestWebDAVBackendListing(t *testing.T) {
	const (
		noteID     = "0d28d893565c4b2989301f2259164273"
		resourceID = "0123456789abcdef0123456789abcdef"
	)
	modified := time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)
	styles := []struct {
		name     string
		prefix   string
		absolute bool
	}{
		{name: "path hrefs with d prefix", prefix: "d"},
		{name: "absolute hrefs with lp1 prefix", prefix: "lp1", absolute: true},
	}
	for _, style := range styles {
		t.Run(style.name, func(t *testing.T) {
			s := newDAVFake(t, "/remote.php/dav/files/alice/Joplin Notes")
			s.prefix, s.absolute = style.prefix, style.absolute
			s.addDir(".resource")
			s.addDir("locks")
			s.addDir("temp")
			s.addDir("other")
			s.addFile(noteID+".md", []byte("note"), modified)
			s.addFile(".resource/"+resourceID, []byte("blob"), modified.Add(time.Minute))
			s.addFile("info.json", []byte("{}"), modified)
			s.addFile("locks/1_3_desktop.json", []byte(`{"type":1}`), modified)
			s.addFile("temp/scratch", []byte("x"), modified)
			s.addFile("other/ignored.md", []byte("x"), modified)

			b := newWebDAVTestBackend(t, s)
			if err := b.Authenticate(); err != nil {
				t.Fatalf("Authenticate: %v", err)
			}

			raw, err := b.Get("/api/items/root:/:/children")
			if err != nil {
				t.Fatalf("children: %v", err)
			}
			var children ChildrenResponse
			if err := json.Unmarshal(raw, &children); err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, c := range children.Items {
				names = append(names, c.Name)
			}
			sort.Strings(names)
			want := []string{".resource/" + resourceID, noteID + ".md"}
			if strings.Join(names, ",") != strings.Join(want, ",") {
				t.Fatalf("children = %v, want %v", names, want)
			}

			raw, err = b.Get("/api/items/root:/:/delta")
			if err != nil {
				t.Fatalf("delta: %v", err)
			}
			var delta DeltaResponse
			if err := json.Unmarshal(raw, &delta); err != nil {
				t.Fatal(err)
			}
			if len(delta.Items) != 2 {
				t.Fatalf("delta items = %+v, want the note and the blob", delta.Items)
			}
			byName := map[string]DeltaItem{}
			for _, it := range delta.Items {
				byName[it.ItemName] = it
			}
			note, ok := byName[noteID+".md"]
			if !ok {
				t.Fatalf("delta has no note: %+v", delta.Items)
			}
			if note.UpdatedTime != modified.UnixMilli() {
				t.Fatalf("note updated_time = %d, want the Last-Modified value %d", note.UpdatedTime, modified.UnixMilli())
			}
			if note.Revision == "" {
				t.Fatal("delta item carries no ETag as its revision")
			}
			if blob := byName[".resource/"+resourceID]; blob.UpdatedTime != modified.Add(time.Minute).UnixMilli() {
				t.Fatalf("blob updated_time = %d", blob.UpdatedTime)
			}
			if delta.Cursor == "" {
				t.Fatal("delta returned no cursor")
			}

			// A second pass at the new cursor must not re-send the whole
			// library: only the boundary window (one second here) may repeat.
			raw, err = b.Get("/api/items/root:/:/delta?cursor=" + url.QueryEscape(delta.Cursor))
			if err != nil {
				t.Fatalf("delta with cursor: %v", err)
			}
			var next DeltaResponse
			if err := json.Unmarshal(raw, &next); err != nil {
				t.Fatal(err)
			}
			for _, it := range next.Items {
				if it.ItemName == noteID+".md" {
					t.Fatalf("the note older than the cursor was sent again: %+v", next.Items)
				}
			}
		})
	}
}

func TestWebDAVBackendRefusesStaleConditionalLockWrite(t *testing.T) {
	s := newDAVFake(t, "/dav/joplin")
	b := newWebDAVTestBackend(t, s)
	if err := b.Authenticate(); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	lock, err := b.AcquireLock()
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	name := lockFileName(lock.(*Lock))
	before, ok := s.read("locks/" + name)
	if !ok {
		t.Fatalf("lock file locks/%s was not created", name)
	}
	conditional := false
	for _, line := range s.logLines() {
		if strings.HasPrefix(line, "PUT locks/"+name) && strings.Contains(line, "If-None-Match:*") {
			conditional = true
		}
	}
	if !conditional {
		t.Fatalf("the new lock was written without If-None-Match: %v", s.logLines())
	}

	// Another client refreshes the same lock between our ETag read and write.
	s.mu.Lock()
	s.bumpOn = "locks/" + name
	s.mu.Unlock()
	err = b.RefreshLock(lock)
	if err == nil {
		t.Fatal("a stale If-Match must not overwrite the lock")
	}
	if !strings.Contains(err.Error(), "412") {
		t.Fatalf("refresh error = %v, want the refused conditional write", err)
	}
	if after, _ := s.read("locks/" + name); !bytes.Equal(before, after) {
		t.Fatal("the refused write still replaced the lock content")
	}
	s.mu.Lock()
	s.bumpOn = ""
	s.mu.Unlock()
	if err := b.ReleaseLock(lock); err != nil {
		t.Fatalf("ReleaseLock: %v", err)
	}
	if s.exists("locks/" + name) {
		t.Fatal("the lock file was left behind after release")
	}
}

func TestWebDAVBackendWithoutETagsKeepsLocking(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s := newDAVFake(t, "/dav/joplin")
	s.etags = false
	b := newWebDAVTestBackend(t, s)
	if err := b.Authenticate(); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	lock, err := b.AcquireLock()
	if err != nil {
		t.Fatalf("AcquireLock without ETags: %v", err)
	}
	if err := b.RefreshLock(lock); err != nil {
		t.Fatalf("RefreshLock without ETags: %v", err)
	}
	if err := b.ReleaseLock(lock); err != nil {
		t.Fatalf("ReleaseLock without ETags: %v", err)
	}
	if warnings := strings.Count(logs.String(), "no ETag"); warnings != 1 {
		t.Fatalf("logged %d no-ETag warnings, want exactly 1:\n%s", warnings, logs.String())
	}

	// The flat-file protocol still applies: a foreign active EXCLUSIVE lock
	// refuses the sync instead of being ignored.
	other := newWebDAVTestBackend(t, s)
	s.mu.Lock()
	s.seq++
	s.files["locks/2_1_desktop.json"] = &davFakeFile{
		data: []byte(`{"type":2}`),
		mod:  time.Now(),
		etag: `"e-exclusive"`,
	}
	s.mu.Unlock()
	if _, err := other.AcquireLock(); !strings.Contains(fmt.Sprint(err), "exclusive lock") {
		t.Fatalf("AcquireLock = %v, want an exclusive-lock refusal", err)
	}
}

func TestWebDAVBackendEndToEndSync(t *testing.T) {
	s := newDAVFake(t, "/remote.php/dav/files/alice/Joplin")
	s.user, s.pass = "alice", "secret"
	ctx := t.Context()

	const (
		folderID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1"
		noteID   = "0d28d893565c4b2989301f2259164273"
		base     = int64(1772000000000)
	)

	openStore := func() *store.DB {
		db, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	dbA, dbB := openStore(), openStore()
	engA := NewEngine(newWebDAVTestBackend(t, s), dbA, "")
	engB := NewEngine(newWebDAVTestBackend(t, s), dbB, "")

	if err := dbA.CreateFolder(&models.Folder{
		ID: folderID, Title: "WebDAV", CreatedTime: base, UpdatedTime: base,
		UserCreatedTime: base, UserUpdatedTime: base,
	}); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	note := &models.Note{
		ID: noteID, ParentID: folderID, Title: "On WebDAV", Body: "hello from webdav",
		MarkupLanguage: 1, CreatedTime: base, UpdatedTime: base,
		UserCreatedTime: base, UserUpdatedTime: base,
	}
	if err := dbA.CreateNote(note); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	if err := engA.Sync(ctx); err != nil {
		t.Fatalf("A sync (push): %v", err)
	}
	pushed, ok := s.read(noteID + ".md")
	if !ok {
		t.Fatal("the note was not written to the WebDAV folder")
	}
	if want := models.SerializeNote(note); string(pushed) != want {
		t.Fatalf("pushed bytes != canonical serialization:\n got: %q\nwant: %q", pushed, want)
	}
	if _, ok := s.read("info.json"); !ok {
		t.Fatal("info.json was not written to the WebDAV folder")
	}

	if err := engB.Sync(ctx); err != nil {
		t.Fatalf("B sync (pull): %v", err)
	}
	got, err := dbB.GetNote(noteID)
	if err != nil || got == nil {
		t.Fatalf("B did not pull the note (note=%v err=%v)", got, err)
	}
	if got.Body != "hello from webdav" {
		t.Fatalf("B pulled body %q", got.Body)
	}

	// The delete leg proves the profile keeps its own target scope: a delete
	// queued under target 6 is allowed to reach this folder.
	if err := dbA.DeleteNote(noteID); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	if err := engA.Sync(ctx); err != nil {
		t.Fatalf("A sync (delete): %v", err)
	}
	if s.exists(noteID + ".md") {
		t.Fatal("the deleted note is still on the WebDAV folder")
	}
	if err := engB.Sync(ctx); err != nil {
		t.Fatalf("B sync (prune): %v", err)
	}
	pruned, err := dbB.GetNote(noteID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if pruned != nil {
		t.Fatalf("B kept a note that is gone from the target: %+v", pruned)
	}
	for _, line := range s.logLines() {
		if strings.Contains(line, "DELETE locks/") {
			return // both passes released their lock
		}
	}
	t.Fatal("no sync lock was released after the passes")
}
