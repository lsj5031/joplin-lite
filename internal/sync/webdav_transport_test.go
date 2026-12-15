package sync

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestWebDAVRedirectFailsSync(t *testing.T) {
	var redirect atomic.Bool
	redirect.Store(true)
	s, b := inventoryServer(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/login" {
			t.Error("followed login redirect")
			return true
		}
		if redirect.Load() && r.Method == "PUT" && strings.HasSuffix(r.URL.Path, ".md") {
			http.Redirect(w, r, "/login", 302)
			return true
		}
		return false
	})
	db := testDB(t)
	n := &models.Note{Title: "Draft", Body: "retry this upload"}
	if err := db.CreateNote(n); err != nil {
		t.Fatal(err)
	}
	engine := NewEngine(b, db, "")
	if err := engine.Sync(t.Context()); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("expected redirected upload failure, got %v", err)
	}
	redirect.Store(false)
	if err := engine.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if data, ok := s.read(n.ID + ".md"); !ok || !strings.Contains(string(data), n.Body) {
		t.Fatal("draft was lost instead of being uploaded on retry")
	}
}

func TestWebDAVTransportErrors(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("expected sanitized error, got %v", err)
		}
	}
	for _, raw := range []string{"https://secret@host/%zz", "ftp://secret@host", "https:///secret"} {
		_, err := NewWebDAVBackend(&config.Config{WebDAVURL: raw})
		check(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/%zzsecret")
		w.WriteHeader(302)
	}))
	defer s.Close()
	b, err := NewWebDAVBackend(&config.Config{WebDAVURL: strings.Replace(s.URL, "http://", "http://secret:secret@", 1) + "/notes?token=secret#secret"})
	if err != nil {
		t.Fatal(err)
	}
	if b.displayRoot() != s.URL+"/notes/" {
		t.Fatal(b.displayRoot())
	}
	check(b.Authenticate())
}

func TestWebDAVTransportStatus(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/locks":
			http.Redirect(w, r, "/locks/", 301)
		case "/locks/":
			if r.Method != "MKCOL" {
				t.Error(r.Method)
			}
			w.WriteHeader(201)
		case "/.resource":
			http.Redirect(w, r, "/login", 302)
		case "/login":
			t.Error("followed redirect")
		default:
			w.WriteHeader(207)
		}
	}))
	defer s.Close()
	b, err := NewWebDAVBackend(&config.Config{WebDAVURL: s.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.ensureCollections("locks/a"); err != nil {
		t.Fatal(err)
	}
	if b.ensureCollections(".resource/a") == nil || b.collectionReady(".resource") {
		t.Error("accepted redirected MKCOL")
	}
	if b.Delete("/api/items/root:/a.md:/content") == nil {
		t.Error("accepted DELETE multistatus")
	}
}

func TestWrapAuthErrorLeavesNetworkCauseReadable(t *testing.T) {
	netErr := fmt.Errorf("WebDAV PROPFIND /notes/: request failed: %w",
		&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")})
	if got := wrapAuthError(netErr); got != netErr {
		t.Fatalf("network error was wrapped as auth: %v", got)
	}
	existing := errors.New("authentication failed: already labelled")
	if got := wrapAuthError(existing); got != existing {
		t.Fatalf("existing auth prefix was doubled: %v", got)
	}
	auth := errors.New("WebDAV rejected the credentials (status 401)")
	if got := wrapAuthError(auth); got.Error() != "authentication failed: "+auth.Error() {
		t.Fatalf("credential error = %q", got)
	}
}
