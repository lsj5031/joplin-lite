package clipper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestNoteUpdateStringFields(t *testing.T) {
	s, _ := newTestServer(t, nil)
	s.policy = NewPolicy(&config.Config{MCPAllowFolders: "*"})
	router := s.Router()
	folder := &models.Folder{Title: "Inbox"}
	if err := s.db.CreateFolder(folder); err != nil {
		t.Fatal(err)
	}
	note := &models.Note{ParentID: folder.ID, Title: "Original", Body: "Saved body", Author: "Alice", SourceURL: "https://example.org"}
	if err := s.db.CreateNote(note); err != nil {
		t.Fatal(err)
	}
	put := func(t *testing.T, payload string, want int) *models.Note {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/notes/"+note.ID+"?token="+testAPIToken, strings.NewReader(payload))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("PUT %s returned %d, want %d", payload, rec.Code, want)
		}
		saved, err := s.db.GetNote(note.ID)
		if err != nil || saved == nil {
			t.Fatalf("GetNote = %v, %v", saved, err)
		}
		return saved
	}
	for _, payload := range []string{
		`{"title":null,"body":"replacement"}`,
		`{"body":42,"title":"replacement"}`,
		`{"author":false}`, `{"source_url":[]}`, `{"parent_id":{}}`,
		`{"body_html":false,"body":"replacement"}`, `{"image_data_url":null}`, `{"base_url":1}`,
	} {
		t.Run(payload, func(t *testing.T) {
			saved := put(t, payload, http.StatusBadRequest)
			if saved.Title != note.Title || saved.Body != note.Body || saved.Author != note.Author || saved.SourceURL != note.SourceURL || saved.ParentID != note.ParentID {
				t.Errorf("invalid update changed saved note: %+v", saved)
			}
		})
	}
	saved := put(t, `{"body":"","author":"Bob","is_todo":1}`, http.StatusOK)
	if saved.Body != "" || saved.Title != note.Title || saved.Author != "Bob" || saved.IsTodo != 1 {
		t.Errorf("unexpected partial update: %+v", saved)
	}
}
