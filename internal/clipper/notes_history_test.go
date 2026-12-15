package clipper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestClipperNoteHistory(t *testing.T) {
	s, _ := newTestServer(t, nil)
	s.policy = NewPolicy(&config.Config{MCPAllowFolders: "*"})
	router := s.Router()
	n := &models.Note{Title: "Original", Body: "first"}
	if err := s.db.CreateNote(n); err != nil {
		t.Fatal(err)
	}
	request := func(method, payload string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, "/notes/"+n.ID+"?token="+testAPIToken, strings.NewReader(payload))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s returned %d: %s", method, rec.Code, rec.Body)
		}
	}
	if _, err := s.db.Exec("CREATE TRIGGER block_history BEFORE INSERT ON jl_note_history BEGIN SELECT RAISE(ABORT, 'blocked'); END"); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPut, `{"body":"lost"}`, http.StatusInternalServerError)
	request(http.MethodDelete, "", http.StatusInternalServerError)
	if _, err := s.db.Exec("DROP TRIGGER block_history"); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPut, `{"body":"second"}`, http.StatusOK)
	request(http.MethodDelete, "", http.StatusOK)
	h, err := s.db.ListNoteHistory(n.ID)
	if err != nil || len(h) != 2 || h[0].Preview != "second" || h[0].Reason != "delete" || h[1].Preview != "first" || h[1].Reason != "edit" {
		t.Fatalf("Clipper history = %v, %v", h, err)
	}
}
