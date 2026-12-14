package sync

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

type childrenPages struct {
	mockBackend
	pages []string
}

func (b *childrenPages) Get(path string) ([]byte, error) {
	if len(b.pages) == 0 {
		return []byte(`{"items":[]}`), nil
	}
	page := b.pages[0]
	b.pages = b.pages[1:]
	return []byte(page), nil
}

func TestChildrenRejectIncompleteInventory(t *testing.T) {
	db := testDB(t)
	f := &models.Folder{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Title: "Keep"}
	if err := db.CreateFolder(f); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertSyncItem(f.ID, models.TypeFolder, 9); err != nil {
		t.Fatal(err)
	}
	const first = `{"items":[],"has_more":true,"cursor":"a"}`
	const second = `{"items":[],"has_more":true,"cursor":"b"}`
	for _, last := range []string{`null`, `{}`, `{"items":null}`, `{"items":{}}`, `{"items":[null]}`, `{"items":[{"id":"unknown"}]}`, `{"items":[],"has_more":true}`, `{"items":[],"has_more":null}`, first, second} {
		b := &childrenPages{pages: []string{first, second, last}}
		if err := PullMissingItems(b, db); err == nil {
			t.Fatalf("accepted incomplete page %s", last)
		}
		if got, err := db.GetFolder(f.ID); err != nil || got == nil {
			t.Fatalf("lost folder after %s: %v", last, err)
		}
		if point, err := db.GetSyncItem(f.ID, 9); err != nil || point == nil {
			t.Fatalf("lost sync point after %s: %v", last, err)
		}
	}
	const root = "/api/items/root:/:/children"
	b := &mockBackend{responses: map[string][]byte{
		root:                         []byte(`{"items":[],"has_more":true,"cursor":"a+b/="}`),
		root + "?cursor=a%2Bb%2F%3D": []byte(`{"items":[{"name":"info.json"},{"name":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.md","updated_time":123}],"has_more":false}`),
	}}
	if err := PullMissingItems(b, db); err != nil {
		t.Fatal(err)
	}
	if got, err := db.GetFolder(f.ID); err != nil || got == nil {
		t.Fatalf("lost listed folder: %v", err)
	}
	if err := PullMissingItems(&childrenPages{}, db); err != nil {
		t.Fatal(err)
	}
	if got, err := db.GetFolder(f.ID); err != nil || got != nil {
		t.Fatalf("explicit empty inventory did not prune: %v", err)
	}
}

func TestChildrenEmptyInventories(t *testing.T) {
	b, _, closeServer := newTestDropbox(t)
	defer closeServer()
	for _, backend := range []SyncBackend{NewLocalFolderBackend(t.TempDir()), b} {
		if err := PullMissingItems(backend, testDB(t)); err != nil {
			t.Fatalf("%T: %v", backend, err)
		}
	}
}

func TestChildrenDropboxPagination(t *testing.T) {
	for _, persist := range []bool{true, false} {
		for _, bad := range []string{`{"entries":null,"cursor":"b","has_more":false}`, `{"entries":[],"cursor":"a","has_more":true}`} {
			t.Run(fmt.Sprintf("persist=%v/%s", persist, bad), func(t *testing.T) {
				var calls atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch calls.Add(1) {
					case 1:
						fmt.Fprint(w, `{"entries":[],"cursor":"a","has_more":true}`)
					case 2:
						fmt.Fprint(w, bad)
					default:
						fmt.Fprint(w, `{"entries":[],"cursor":"done","has_more":false}`)
					}
				}))
				defer srv.Close()
				b := newDropboxBackend(nil, &DropboxToken{AccessToken: "test"}, t.TempDir())
				b.apiBase, b.contentBase = srv.URL, srv.URL
				db := testDB(t)
				if persist {
					defer b.BeginSync(context.Background(), db)()
				}
				if err := PullMissingItems(b, db); err == nil || calls.Load() != 2 {
					t.Fatalf("calls=%d err=%v", calls.Load(), err)
				}
			})
		}
	}
}
