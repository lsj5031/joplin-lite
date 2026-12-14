package sync

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func inventoryServer(t *testing.T, override func(http.ResponseWriter, *http.Request) bool) (*davFake, *WebDAVBackend) {
	s := newDAVFake(t, "/notes")
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !override(w, r) {
			s.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(proxy.Close)
	b, err := NewWebDAVBackend(&config.Config{SyncTarget: 6, WebDAVURL: proxy.URL + s.root})
	if err != nil {
		t.Fatal(err)
	}
	return s, b
}

func TestWebDAVInventoryPreservesNote(t *testing.T) {
	const noteID = "0d28d893565c4b2989301f2259164273"
	var bad atomic.Bool
	s, b := inventoryServer(t, func(w http.ResponseWriter, r *http.Request) bool {
		if bad.Load() && r.Method == "PROPFIND" && r.URL.Path == "/notes/" && r.Header.Get("Depth") == "1" {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<html><body>Sign in</body></html>")
			return true
		}
		return false
	})
	db := testDB(t)
	ts := time.Now().Add(-time.Hour).UnixMilli()
	n := &models.Note{ID: noteID, Title: "abc", Body: "xyz", CreatedTime: ts, UpdatedTime: ts, UserCreatedTime: ts, UserUpdatedTime: ts, MarkupLanguage: 1}
	s.addFile(noteID+".md", []byte(models.SerializeNote(n)), time.Now())
	eng := NewEngine(b, db, "")
	if err := eng.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := db.GetNote(noteID); got == nil || err != nil {
		t.Fatal("initial sync failed", err)
	}
	bad.Store(true)
	syncErr := eng.Sync(t.Context())
	got, err := db.GetNote(noteID)
	if got == nil || err != nil || syncErr == nil {
		t.Errorf("sync err=%v local exists=%v read err=%v remote exists=%v", syncErr, got != nil, err, s.exists(noteID+".md"))
	}
}

func TestWebDAVInventory(t *testing.T) {
	const start = `<multistatus xmlns="DAV:">`
	const end = `</multistatus>`
	const self = `<response><href>/notes</href><propstat><prop><resourcetype><collection/></resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat><propstat><prop><getetag/></prop><status>HTTP/1.1 404 Missing</status></propstat></response>`
	const child = `<response><href>/notes/a%20b.md</href><propstat><prop><resourcetype/></prop><status>HTTP/1.1 200 OK</status></propstat></response>`
	for name, body := range map[string]string{
		"valid":                      start + self + child + end,
		"missing":                    start + child + end,
		"incomplete resource folder": start + self + strings.Replace(child, "a%20b.md", ".resource/", 1) + end,
		"wrong":                      start + strings.Replace(self, "/notes", "/other", 1) + end,
		"file":                       start + strings.Replace(self, "<collection/>", "", 1) + end,
		"dropped":                    start + self + strings.Replace(child, "/notes", "/other", 1) + end,
		"failed":                     start + self + strings.Replace(child, "200", "403", 1) + end,
		"status":                     start + self + `<response><href>/notes/a.md</href><status>HTTP/1.1 403 Forbidden</status></response>` + end,
		"malformed":                  start + self + end + `<private`,
		"namespace":                  start + self + `<response xmlns="other"/>` + end,
	} {
		t.Run(name, func(t *testing.T) {
			_, b := inventoryServer(t, func(w http.ResponseWriter, r *http.Request) bool {
				w.WriteHeader(207)
				io.WriteString(w, body)
				return true
			})
			entries, _, err := b.propfind(b.urlFor(""), "1")
			if name == "valid" {
				if err != nil || len(entries) != 2 || !entries[0].Collection || entries[1].Name != "a b.md" {
					t.Fatalf("entries=%v err=%v", entries, err)
				}
				return
			}
			if err == nil || entries != nil || strings.Contains(err.Error(), b.root.Host) {
				t.Fatalf("entries=%v err=%v", entries, err)
			}
		})
	}
}

func TestWebDAVSnapshotProtectsPeerChanges(t *testing.T) {
	s := newDAVFake(t, "/notes")
	s.addDir(".resource")
	s.addFile("existing.md", []byte("before"), time.Now())
	b := newWebDAVTestBackend(t, s)
	finish := b.BeginSync(t.Context(), nil)
	if _, err := b.delta(""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.children(); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"", ".resource"} {
		if count := strings.Count(strings.Join(s.logLines(), "\n"), "PROPFIND "+folder+" depth=1"); count != 1 {
			t.Fatalf("folder %q listed %d times, want one inventory per sync", folder, count)
		}
	}
	for _, name := range []string{"existing.md", "new.md"} {
		s.addFile(name, []byte("peer edit"), time.Now())
		path := "/api/items/root:/" + name + ":/content"
		err := b.Put(path, []byte("local edit"))
		if err == nil || !strings.Contains(err.Error(), "412") {
			t.Fatalf("overwrote %s after the listing: %v", name, err)
		}
		if err := b.Delete(path); err == nil || !strings.Contains(err.Error(), "412") {
			t.Fatalf("deleted %s after the listing: %v", name, err)
		}
		if data, ok := s.read(name); !ok || string(data) != "peer edit" {
			t.Fatalf("peer change to %s lost", name)
		}
	}
	finish()
	if items, err := b.listItems(); err != nil || len(items) != 2 {
		t.Fatalf("snapshot survived the pass: %v, %v", items, err)
	}
}

func TestWebDAVDeleteScopeIsolatesAccounts(t *testing.T) {
	backend := func(raw string) *WebDAVBackend {
		b, err := NewWebDAVBackend(&config.Config{SyncTarget: 6, WebDAVURL: raw})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := backend("https://alice:old@example.org/notes?tenant=one")
	if first.deleteScope != backend("https://alice:new@example.org/notes?tenant=one").deleteScope {
		t.Fatal("changing a password changed the sync target")
	}
	for _, raw := range []string{"https://bob@example.org/notes?tenant=one", "https://alice@example.org/notes?tenant=two"} {
		db := testDB(t)
		other := backend(raw)
		if err := SelectTarget(db, first); err != nil {
			t.Fatal(err)
		}
		if err := db.AddDeletedItem(models.NewID(), models.TypeNote, 6); err != nil {
			t.Fatal(err)
		}
		if rows, err := db.PushableDeletedItems(6, first.deleteScope); err != nil || len(rows) != 1 {
			t.Fatalf("pending deletions before switch: %v, %v", rows, err)
		}
		if err := SelectTarget(db, other); err != nil {
			t.Fatal(err)
		}
		if rows, err := db.PushableDeletedItems(6, other.deleteScope); err != nil || len(rows) != 0 {
			t.Fatalf("deletion crossed accounts: %v, %v", rows, err)
		}
	}
}
