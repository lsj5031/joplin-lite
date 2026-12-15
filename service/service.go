// Package service is the typed API seam for the native MyGO shell. Pure Go
// over the store — core principle 4: the backend stays a headless,
// independently testable Go service and the shell is only a shell.
//
// Request/response types are JSON-serializable on purpose: this is the
// bindings contract the native workspace consumes. Settings (sync target,
// master password, clipper token) are wired by the shell as well, because they
// need the runtime config and the sync engine, not just the store.
package service

import (
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// Service is the typed UI API over the local store.
type Service struct {
	db *store.DB
}

// New creates a Service over an open store.
func New(db *store.DB) *Service {
	return &Service{db: db}
}

// Page is the pagination request for list calls.
type Page struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// NoteFilter selects a note list. ListNoteSummaries combines the filters.
// For full notes, ListNotes gives Query precedence over ConflictOnly and FolderID.
type NoteFilter struct {
	FolderID     string `json:"folder_id,omitempty"`
	TagID        string `json:"tag_id,omitempty"`
	Query        string `json:"query,omitempty"`
	ConflictOnly bool   `json:"conflict_only,omitempty"`
	// Sort is the list order: "" / "updated-desc" (default), "updated-asc",
	// "created-desc", "created-asc", "title-asc" or "title-desc".
	Sort string `json:"sort,omitempty"`
	Page Page   `json:"page"`
	// Cursor is the page position for ListNoteSummaries (empty = first
	// page). The page/offset fields remain for the full-note Data API.
	Cursor string `json:"cursor,omitempty"`
}

// NotePage is a page of notes.
type NotePage struct {
	Notes   []*models.Note `json:"notes"`
	HasMore bool           `json:"has_more"`
}

// ListNotes lists notes per the filter (newest first).
func (s *Service) ListNotes(f NoteFilter) (NotePage, error) {
	var (
		notes   []*models.Note
		hasMore bool
		err     error
	)
	switch {
	case f.Query != "":
		notes, hasMore, err = s.db.SearchNotes(f.Query, f.Page.Limit, f.Page.Offset)
	case f.ConflictOnly:
		notes, hasMore, err = s.db.ListConflictNotes(f.Page.Limit, f.Page.Offset)
	case f.FolderID != "":
		notes, hasMore, err = s.db.ListNotesByFolder(f.FolderID, false, "", "", f.Page.Limit, f.Page.Offset)
	default:
		notes, hasMore, err = s.db.ListNotes("", "", false, f.Page.Limit, f.Page.Offset)
	}
	if err != nil {
		return NotePage{}, err
	}
	if notes == nil {
		notes = []*models.Note{}
	}
	return NotePage{Notes: notes, HasMore: hasMore}, nil
}

// SummaryPage is a page of list rows. It is the list DTO for
// the UI shell: bodies are deliberately absent and fetched per selection.
type SummaryPage struct {
	Notes      []*models.NoteSummary `json:"notes"`
	HasMore    bool                  `json:"has_more"`
	NextCursor string                `json:"next_cursor,omitempty"`
}

// ListNoteSummaries lists note rows without bodies. Browsing pages by keyset
// (the sort's column plus id), so page N does not scan N×limit rows. Search pages by offset over at most 500 results. Query, FolderID, TagID and ConflictOnly are
// ANDed.
func (s *Service) ListNoteSummaries(f NoteFilter) (SummaryPage, error) {
	q := store.NoteQuery{
		FolderID:         f.FolderID,
		TagID:            f.TagID,
		Query:            f.Query,
		WithMatchSnippet: f.Query != "",
		ConflictOnly:     f.ConflictOnly,
		Sort:             store.ParseNoteSort(f.Sort),
	}
	notes, hasMore, next, err := s.db.ListNoteSummaries(q, f.Page.Limit, f.Cursor)
	if err != nil {
		return SummaryPage{}, err
	}
	if notes == nil {
		notes = []*models.NoteSummary{}
	}
	return SummaryPage{Notes: notes, HasMore: hasMore, NextCursor: next}, nil
}

// Search is shorthand for ListNotes with a query.
func (s *Service) Search(query string, p Page) (NotePage, error) {
	return s.ListNotes(NoteFilter{Query: query, Page: p})
}

// ConflictNotes is shorthand for the conflict-notes view.
func (s *Service) ConflictNotes(p Page) (NotePage, error) {
	return s.ListNotes(NoteFilter{ConflictOnly: true, Page: p})
}

// GetNote returns a note (nil when missing).
func (s *Service) GetNote(id string) (*models.Note, error) {
	return s.db.GetNote(id)
}

// CreateNote creates a note (timestamps/ID are filled in when empty).
func (s *Service) CreateNote(n *models.Note) error {
	return s.db.CreateNote(n)
}

// UpdateNote updates a note (updated_time is stamped by the store).
func (s *Service) UpdateNote(n *models.Note) error {
	return s.db.UpdateNote(n)
}

// DeleteNote deletes a note; the deletion propagates on the next sync.
func (s *Service) DeleteNote(id string) error {
	return s.db.DeleteNote(id)
}

// DeleteNoteWithDraft keeps any unsaved editor text before deletion.
func (s *Service) DeleteNoteWithDraft(id string, draft *models.Note) error {
	return s.db.DeleteNoteWithDraft(id, draft)
}

// RestoreNote writes an older version onto a note. The version it replaces
// goes into local history in the same transaction, so no text is lost.
func (s *Service) RestoreNote(n *models.Note, reason string) error {
	return s.db.RestoreNote(n, reason)
}

// RestoreNoteIfUnchanged protects the editor draft and checks the stored note
// against the version seen when history opened.
func (s *Service) RestoreNoteIfUnchanged(n, base, draft *models.Note) error {
	return s.db.RestoreNoteIfUnchanged(n, base, draft)
}
