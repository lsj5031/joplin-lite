package sync

import (
	"errors"
	"strings"
	"testing"

	"github.com/lsj5031/joplin-lite/internal/models"
)

func TestApplyDeltaItemDispatchesTerminalPaddedNoteType(t *testing.T) {
	db := testDB(t)
	note := &models.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Title: "Title", UpdatedTime: 1, Author: "Jane "}
	content := models.SerializeNote(note) + " \r\n"
	item := DeltaItem{ItemName: note.ID + ".md", Type: 1}
	if err := applyDeltaItem(nil, db, 9, item, []byte(content)); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetNote(note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Author != note.Author {
		t.Fatalf("expected the pulled note with author %q, got %+v", note.Author, got)
	}
	if _, err := conflictNoteRaw([]byte(content), got); err != nil {
		t.Fatal(err)
	}
}

func TestConflictNoteRawPreservesWhitespace(t *testing.T) {
	note := &models.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Title: "Title", Body: "Body", UpdatedTime: 1, Author: "\t Jane "}
	content := models.SerializeNote(note) + "\nfuture_field:  value\\n \t "
	parsed := models.DeserializeNote(content)
	raw, err := conflictNoteRaw([]byte(content), parsed)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Author != note.Author {
		t.Fatalf("author = %q, want %q", parsed.Author, note.Author)
	}
	if got := unknownNoteFields(raw)["future_field"]; got != " value\n \t " {
		t.Fatalf("unknown field = %q", got)
	}
	copyFields := noteOverrides(parsed)
	copyFields["author"] = strings.TrimSpace(parsed.Author)
	merged := raw.SerializeWithOverrides(copyFields)
	if !strings.HasSuffix(merged, "\nfuture_field:  value\\n \t ") || models.DeserializeNote(merged).Author != "Jane" {
		t.Fatalf("merge changed unknown metadata or retained stale author whitespace: %q", merged)
	}
}

func TestResolveNoteConflictKeepsUnknownWhitespaceChange(t *testing.T) {
	db := testDB(t)
	local := &models.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Title: "Title", UpdatedTime: 1, Author: "Jane "}
	localContent := models.SerializeNote(local) + "\nfuture_field: value "
	if err := db.CreateNoteAndRaw(local, []byte(localContent)); err != nil {
		t.Fatal(err)
	}
	remote := *local
	remote.UpdatedTime++
	remoteContent := models.SerializeNote(&remote) + "\nfuture_field: value"
	if err := resolveNoteConflict(db, nil, local, models.DeserializeNote(remoteContent), []byte(remoteContent)); err != nil {
		t.Fatal(err)
	}
	conflicts := conflictNoteRows(t, db)
	if len(conflicts) != 1 {
		t.Fatalf("got %d conflicts, want 1", len(conflicts))
	}
	copyRaw, _, ok, err := db.GetItemRaw(conflicts[0]["id"])
	if err != nil {
		t.Fatal(err)
	}
	if !ok || models.DeserializeNote(string(copyRaw)).Author != local.Author ||
		!strings.HasSuffix(string(copyRaw), "\nfuture_field: value ") {
		t.Fatalf("conflict copy lost metadata whitespace: %q", copyRaw)
	}
}

func TestConflictNoteRawRejectsMalformedMetadata(t *testing.T) {
	note := &models.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Title: "Title", Body: "Body", UpdatedTime: 1}
	content := models.SerializeNote(note)
	for _, test := range []struct {
		name string
		old  string
		new  string
	}{
		{"duplicate key", "author: ", "author: Jane\nauthor: Jane"},
		{"empty key", "author: ", ": "},
		{"missing separator space", "author: ", "author:"},
		{"padded key", "author: ", " author: "},
		{"shadowed title", "author: ", "title: Title"},
		{"invalid integer", "is_todo: 0", "is_todo: zero"},
		{"padded integer", "is_todo: 0", "is_todo:  0 "},
		{"nonfinite float", "order: 0", "order: NaN"},
		{"invalid timestamp", "1970-01-01T00:00:00.001Z", "tomorrow"},
		{"missing timestamp", "1970-01-01T00:00:00.001Z", ""},
		{"invalid type", "type_: 1", "type_: 1junk"},
		{"padded nonterminal type", "type_: 1", "type_: 1 \nfuture_field: value"},
		{"unaccounted trailing newline in head", "Title\n\nBody", "Title\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			malformed := strings.Replace(content, test.old, test.new, 1)
			if malformed == content {
				t.Fatal("fixture did not change")
			}
			if _, err := conflictNoteRaw([]byte(malformed), note); !errors.Is(err, errUncertainNoteConflict) {
				t.Fatalf("expected uncertain conflict, got %v", err)
			}
		})
	}
}

func TestLegacyMultilineTitlePullAndPush(t *testing.T) {
	db := testDB(t)
	local := &models.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Title: "First\nSecond\n\nFourth", Body: "local edit", UpdatedTime: 3}
	wantLocal := "Second\n\nFourth\n\nlocal edit"
	canonical := models.SerializeNote(local) + "\nfuture_field: keep "
	legacy := strings.Replace(canonical, "First\n\nSecond", "First\nSecond", 1)
	if !strings.HasPrefix(legacy, "First\nSecond\n\nFourth\n\nlocal edit\n\n") {
		t.Fatal("serializer lost title or body lines")
	}
	if err := db.CreateNoteAndRaw(local, []byte(legacy)); err != nil {
		t.Fatal(err)
	}
	if local.Title != "First" || local.Body != wantLocal {
		t.Fatal("new note was not normalized on save")
	}
	// Recreate a pre-fix database row alongside its pre-fix cache.
	if _, err := db.Exec("UPDATE notes SET title=?, body=? WHERE id=?", "First\nSecond\n\nFourth", "local edit", local.ID); err != nil {
		t.Fatal(err)
	}
	if got, changed := itemPlain(db, local.ID, local.UpdatedTime, noteOverrides(local), canonical); !changed || string(got) != canonical {
		t.Fatal("unchanged cached push did not repair only the separator")
	}
	if err := db.UpsertSyncItemAt(local.ID, models.TypeNote, 9, 1); err != nil {
		t.Fatal(err)
	}
	remote := strings.Replace(legacy, "local edit", "remote edit", 1)
	item := DeltaItem{ItemName: local.ID + ".md", Type: 1}
	if err := applyDeltaItem(nil, db, 9, item, []byte(remote)); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetNote(local.ID)
	if err != nil || got == nil || got.Title != "First" || got.Body != "Second\n\nFourth\n\nremote edit" {
		t.Fatal("remote version lost title or body lines", err)
	}
	conflicts := conflictNoteRows(t, db)
	if len(conflicts) != 1 || conflicts[0]["body"] != wantLocal {
		t.Fatal("local edit was not preserved as a conflict copy")
	}
	raw, _, _, err := db.GetItemRaw(conflicts[0]["id"])
	if err != nil || !strings.HasPrefix(string(raw), "First\n\n"+wantLocal+"\n\n") || !strings.HasSuffix(string(raw), "\nfuture_field: keep ") {
		t.Fatal("conflict copy did not preserve the note and its metadata", err)
	}
}
