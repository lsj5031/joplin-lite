package sync

import (
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

type editDuringPutBackend struct {
	*LocalFolderBackend
	edit func() error
}

func (b *editDuringPutBackend) Put(path string, content []byte) error {
	if b.edit != nil && strings.HasSuffix(path, ".md:/content") {
		edit := b.edit
		b.edit = nil
		if err := edit(); err != nil {
			return err
		}
	}
	return b.LocalFolderBackend.Put(path, content)
}

func TestEditDuringUploadIsPushedOnNextSync(t *testing.T) {
	db := testDB(t)
	note := &models.Note{Title: "Draft", Body: "first version", UpdatedTime: 1772000000000}
	if err := db.CreateNote(note); err != nil {
		t.Fatal(err)
	}
	backend := &editDuringPutBackend{NewLocalFolderBackend(t.TempDir()), func() error {
		note.Body = "saved while uploading"
		return db.UpdateNote(note)
	}}
	engine := NewEngine(backend, db, "")
	for _, want := range []string{"first version", "saved while uploading"} {
		if err := engine.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
		data, err := backend.Get("/api/items/root:/" + note.ID + ".md:/content")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Fatalf("remote note missing %q: %s", want, data)
		}
	}
}
