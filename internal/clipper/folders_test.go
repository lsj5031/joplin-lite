package clipper

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// A notebook that still holds notes must not be deleted through the Data API.
// Deleting only the folder row leaves its notes pointing at a notebook that no
// longer exists, so every one of them drops out of the notebook views. The
// delete is refused, and both the notebook and its notes stay.
func TestDeleteFolderRefusesNonEmptyNotebook(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	s := NewServer(db, testAPIToken, testAPIKey, nil, NewPolicy(&config.Config{MCPAllowFolders: "*"}), nil)
	ts := httptest.NewServer(s.Router())
	t.Cleanup(ts.Close)

	nb := &models.Folder{Title: "Inbox"}
	if err := s.db.CreateFolder(nb); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	note := &models.Note{ParentID: nb.ID, Title: "letter", Body: "text"}
	if err := s.db.CreateNote(note); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	status, body := doReq(t, http.MethodDelete, ts.URL+"/folders/"+nb.ID+"?token="+testAPIToken, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("DELETE a notebook with notes = %d %s, want 400", status, body)
	}
	var reply struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || reply.Error == "" {
		t.Fatalf("DELETE error body = %s, want a JSON error that says the notebook is not empty", body)
	}

	status, body = doReq(t, http.MethodGet, ts.URL+"/folders/"+nb.ID+"/notes?token="+testAPIToken, nil)
	if status != http.StatusOK {
		t.Fatalf("GET the notebook's notes = %d %s", status, body)
	}
	var page struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatalf("notebook notes body = %q (err=%v)", body, err)
	}
	for _, item := range page.Items {
		if item["id"] == note.ID {
			return
		}
	}
	t.Fatalf("notebook no longer lists note %q after the refused delete: %v", note.ID, page.Items)
}
