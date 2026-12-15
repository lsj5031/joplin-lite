package service

import "github.com/lsj5031/joplin-lite/internal/models"

// MoveNote returns nil if the note no longer belongs to from.
func (s *Service) MoveNote(id, from, to string) (*models.Note, error) {
	return s.db.MoveNote(id, from, to)
}

func (s *Service) SetTodo(id string, on bool) (*models.Note, error) {
	return s.db.SetTodo(id, on)
}

func (s *Service) SetTodoCompleted(id string, done bool) (*models.Note, error) {
	return s.db.SetTodoCompleted(id, done)
}
