package sync

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/config"
)

func TestWebDAVUndatedDelta(t *testing.T) {
	s := newDAVFake(t, "/notes")
	s.addFile("note.md", []byte("edit"), time.Time{})
	b := newWebDAVTestBackend(t, s)
	const cursor = "1772000000000"
	data, err := b.delta("cursor=" + cursor)
	if err != nil {
		t.Fatal(err)
	}
	var delta DeltaResponse
	if err := json.Unmarshal(data, &delta); err != nil || len(delta.Items) != 1 || delta.Items[0].ItemName != "note.md" || delta.Cursor != cursor {
		t.Fatalf("undated edit skipped or cursor changed: %s (%v)", data, err)
	}
	s.addDir(".resource")
	s.addFile(".resource/blob", []byte("blob"), time.Time{})
	if _, err := b.delta("cursor=" + cursor); err == nil {
		t.Fatal("accepted an undated attachment without a conflict timestamp")
	}
}

func TestWebDAVLockRejectsIncompleteWrites(t *testing.T) {
	for _, status := range []int{http.StatusAccepted, http.StatusMultiStatus} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s, b := inventoryServer(t, func(w http.ResponseWriter, r *http.Request) bool {
				if r.Method == "PUT" || r.Method == "DELETE" {
					w.WriteHeader(status)
					return true
				}
				return false
			})
			const name = "1_3_client.json"
			s.addDir("locks")
			s.addFile("locks/"+name, nil, time.Now())
			if b.putLock(name, []byte("{}")) == nil || b.deleteLock(name) == nil {
				t.Fatalf("accepted incomplete lock mutation (%d)", status)
			}
		})
	}
}

func TestWebDAVUndatedLock(t *testing.T) {
	s := newDAVFake(t, "/notes")
	s.addDir("locks")
	s.addFile("locks/other.json", nil, time.Time{})
	b := newWebDAVTestBackend(t, s)
	if _, err := b.listLocks(); err != nil {
		t.Fatal(err)
	}
	s.addFile("locks/2_1_other.json", nil, time.Time{})
	if _, err := b.AcquireLock(); err == nil {
		t.Fatal("ignored undated exclusive lock")
	}
}

func TestWebDAVDeleteRequiresLockRead(t *testing.T) {
	for _, status := range []int{404, 503, 207} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "PROPFIND" {
					t.Errorf("unexpected %s", r.Method)
				}
				w.WriteHeader(status)
			}))
			defer s.Close()
			b, err := NewWebDAVBackend(&config.Config{SyncTarget: 6, WebDAVURL: s.URL + "/notes"})
			if err != nil {
				t.Fatal(err)
			}
			if err := b.deleteLock("1_1_client.json"); (err == nil) != (status == 404) {
				t.Fatalf("status %d: %v", status, err)
			}
		})
	}
}
