package service

import "github.com/lsj5031/joplin-lite/internal/models"

// SaveEditorText saves the draft against the current stored revision.
func (s *Service) SaveEditorText(base *models.Note, title, body string) (*models.Note, error) {
	return s.db.SaveEditorText(base, title, body)
}
