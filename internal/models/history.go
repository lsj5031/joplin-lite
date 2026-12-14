package models

// NoteHistory is a local snapshot of a note's title and body, kept before an
// edit, a move, a delete or a sync replaces them. It is a safety net on this
// device only: it is not a Joplin item, it is never serialized, and it never
// reaches the sync target.
type NoteHistory struct {
	ID     int64  `json:"id"`
	NoteID string `json:"note_id"`
	Title  string `json:"title"`
	// ParentID is the notebook the note was in, so a restore puts it back
	// there too. Rows written before this field existed carry "", and a
	// restore leaves the note in its current notebook.
	ParentID string `json:"parent_id,omitempty"`
	// Body is the full text; the list query fills Preview instead, so a
	// dialog that redraws every frame does not carry fifty bodies.
	Body        string `json:"body,omitempty"`
	Preview     string `json:"preview,omitempty"`
	Reason      string `json:"reason,omitempty"`
	CreatedTime int64  `json:"created_time"`
}
