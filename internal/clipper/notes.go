package clipper

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

func (s *Server) handleListNotes(w http.ResponseWriter, r *http.Request) {
	p := parsePagination(r)
	includeConflicts := r.URL.Query().Get("include_conflicts") == "1"

	// Summary mode: list rows only, keyset-paginated. The Data API still gets
	// full notes below because its clients expect body on /notes.
	if p.Summary {
		q := store.NoteQuery{
			FolderID:         r.URL.Query().Get("parent_id"),
			TagID:            r.URL.Query().Get("tag_id"),
			Query:            r.URL.Query().Get("query"),
			IncludeConflicts: includeConflicts,
		}
		sums, hasMore, next, err := s.db.ListNoteSummaries(q, p.Limit, p.Cursor)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeCursorPage(w, sums, hasMore, next)
		return
	}

	notes, hasMore, err := s.db.ListNotes(p.OrderBy, p.OrderDir, includeConflicts, p.Limit, p.offset())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if notes == nil {
		notes = []*models.Note{}
	}
	writePaginated(w, notes, hasMore, p.Fields)
}

func (s *Server) handleGetNote(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	note, err := s.db.GetNote(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if note == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	p := parsePagination(r)
	filterSingleItem(w, note, p.Fields)
}

// createNoteRequest is the body for POST /notes; note fields plus optional tag_ids.
type createNoteRequest struct {
	models.Note
	TagIDs       []string `json:"tag_ids"`
	BodyHTML     string   `json:"body_html"`
	ImageDataURL string   `json:"image_data_url"`
	BaseURL      string   `json:"base_url"`
}

func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	var req createNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	note := &req.Note

	// A note must live in a real notebook (or the root); never store an orphan.
	// This runs before the policy check so a bad parent is a 400 even when an
	// allow-list would otherwise refuse the write as read-only.
	var folderTitle string
	if note.ParentID != "" {
		f, _ := s.db.GetFolder(note.ParentID)
		if f == nil {
			writeError(w, http.StatusBadRequest, "parent folder not found: "+note.ParentID)
			return
		}
		folderTitle = f.Title
	}
	if s.policy != nil {
		if !s.policy.CanCreateNoteInFolderOrEmpty(note.ParentID, folderTitle) {
			writeError(w, http.StatusForbidden, "folder is read-only: create notes only in writable folders")
			return
		}
	} else {
		writeError(w, http.StatusForbidden, "folder is read-only: configure GOJOPLIN_MCP_ALLOW_FOLDERS to allow mutations")
		return
	}

	// Validate tag_ids against policy
	for _, tagID := range req.TagIDs {
		if tagID == "" {
			continue
		}
		tag, _ := s.db.GetTag(tagID)
		if tag == nil {
			writeError(w, http.StatusBadRequest, "tag not found: "+tagID)
			return
		}
		if !s.policy.CanAttachTag(tag.ID, tag.Title) {
			writeError(w, http.StatusForbidden, "tag "+tag.Title+" not in writable list")
			return
		}
	}

	// Handle body_html conversion. The web clipper sends page images as URLs;
	// fetch them now so the note keeps the bytes when the URL is gated later.
	if req.BodyHTML != "" {
		md, err := htmlToMarkdown(req.BodyHTML)
		if err != nil {
			writeError(w, http.StatusBadRequest, "HTML conversion failed: "+err.Error())
			return
		}
		note.Body = inlineClippedImages(r.Context(), md, firstNonEmpty(req.BaseURL, note.SourceURL))
	}
	if req.ImageDataURL != "" {
		note.Body = prependDataImage(note.Body, req.ImageDataURL)
	}

	if err := s.db.CreateNote(note); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	note.Type_ = models.TypeNote

	// Assign tags if tag_ids provided
	for _, tagID := range req.TagIDs {
		if tagID == "" {
			continue
		}
		if err := s.db.AddNoteTag(note.ID, tagID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to add tag: "+err.Error())
			return
		}
	}

	s.triggerSync()
	writeJSON(w, http.StatusOK, note)
}

func (s *Server) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	existing, err := s.db.GetNote(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	if s.policy != nil {
		var folderTitle string
		if existing.ParentID != "" {
			if f, _ := s.db.GetFolder(existing.ParentID); f != nil {
				folderTitle = f.Title
			}
		}
		if !s.policy.CanUpdateNoteInFolder(existing.ParentID, folderTitle) {
			writeError(w, http.StatusForbidden, "note's folder is read-only")
			return
		}
	} else {
		writeError(w, http.StatusForbidden, "folder is read-only: configure GOJOPLIN_MCP_ALLOW_FOLDERS")
		return
	}

	// Decode the update fields
	var updates map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	// Validate before applying any fields. An explicit empty string clears a
	// value, but null and other non-strings must never do so.
	text := make(map[string]string)
	for _, key := range []string{"title", "body", "body_html", "base_url", "image_data_url", "parent_id", "source_url", "author"} {
		if v, present := updates[key]; present {
			value, ok := v.(string)
			if !ok {
				writeError(w, http.StatusBadRequest, key+" must be a string")
				return
			}
			text[key] = value
		}
	}

	if v, ok := text["title"]; ok {
		existing.Title = v
	}
	if v, ok := text["body"]; ok {
		existing.Body = v
	}
	if html := text["body_html"]; html != "" {
		md, err := htmlToMarkdown(html)
		if err != nil {
			writeError(w, http.StatusBadRequest, "HTML conversion failed: "+err.Error())
			return
		}
		existing.Body = inlineClippedImages(r.Context(), md, firstNonEmpty(text["base_url"], existing.SourceURL))
	}
	if dataURL := text["image_data_url"]; dataURL != "" {
		existing.Body = prependDataImage(existing.Body, dataURL)
	}
	if parentID, ok := text["parent_id"]; ok {
		var parentTitle string
		if parentID != "" {
			f, _ := s.db.GetFolder(parentID)
			if f == nil {
				writeError(w, http.StatusBadRequest, "parent folder not found: "+parentID)
				return
			}
			parentTitle = f.Title
		}
		// A move must land in a writable folder too; checking only the note's
		// current folder would let an allow-list client move a note into a
		// read-only notebook (or the root) and keep writing to it.
		if s.policy != nil && !s.policy.CanCreateNoteInFolderOrEmpty(parentID, parentTitle) {
			writeError(w, http.StatusForbidden, "target folder is read-only")
			return
		}
		existing.ParentID = parentID
	}
	if v, ok := updates["is_todo"]; ok {
		if n, ok := v.(float64); ok {
			existing.IsTodo = int(n)
		}
	}
	if v, ok := updates["todo_due"]; ok {
		if n, ok := v.(float64); ok {
			existing.TodoDue = int64(n)
		}
	}
	if v, ok := updates["todo_completed"]; ok {
		if n, ok := v.(float64); ok {
			existing.TodoCompleted = int64(n)
		}
	}
	if v, ok := text["source_url"]; ok {
		existing.SourceURL = v
	}
	if v, ok := text["author"]; ok {
		existing.Author = v
	}
	if v, ok := updates["markup_language"]; ok {
		if n, ok := v.(float64); ok {
			existing.MarkupLanguage = int(n)
		}
	}
	if v, ok := updates["order"]; ok {
		if n, ok := v.(float64); ok {
			existing.Order = n
		}
	}

	if err := s.db.UpdateNote(existing); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.triggerSync()
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	note, _ := s.db.GetNote(id)
	if note != nil && s.policy != nil {
		var folderTitle string
		if note.ParentID != "" {
			if f, _ := s.db.GetFolder(note.ParentID); f != nil {
				folderTitle = f.Title
			}
		}
		if !s.policy.CanUpdateNoteInFolder(note.ParentID, folderTitle) {
			writeError(w, http.StatusForbidden, "note's folder is read-only")
			return
		}
	} else if note != nil && s.policy == nil {
		writeError(w, http.StatusForbidden, "folder is read-only: configure GOJOPLIN_MCP_ALLOW_FOLDERS")
		return
	}
	if err := s.db.DeleteNote(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.triggerSync()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleGetNoteTags(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	tags, err := s.db.GetNoteTagsByNote(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tags == nil {
		tags = []*models.Tag{}
	}

	p := parsePagination(r)
	start := p.offset()
	if start > len(tags) {
		start = len(tags)
	}
	end := start + p.Limit
	if end > len(tags) {
		end = len(tags)
	}
	writePaginated(w, tags[start:end], end < len(tags), p.Fields)
}

func (s *Server) handleGetNoteResources(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	resources, err := s.db.GetResourcesByNote(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if resources == nil {
		resources = []*models.Resource{}
	}

	p := parsePagination(r)
	writePaginated(w, resources, false, p.Fields)
}
