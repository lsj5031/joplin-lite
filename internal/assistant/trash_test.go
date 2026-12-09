package assistant

import (
	"context"
	"testing"
)

// Two trashed chats keep their own content: an undo returns the chat it
// removed, and never the other one's messages.
func TestTrashConversationRestoresItsOwnMessages(t *testing.T) {
	db := openTestVault(t)
	m, err := NewManager(db, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	ctx := context.Background()

	m.asst.appendMessage(defaultConversationID, "user", "keep this question")
	m.asst.appendMessage(defaultConversationID, "assistant", "keep this answer")
	if err := m.asst.renameConversation(defaultConversationID, "Kept chat"); err != nil {
		t.Fatal(err)
	}
	// A second chat, so the two trashes interleave.
	second, err := m.NewConversation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	secondID := second.ConversationID
	m.asst.appendMessage(secondID, "user", "second question")

	// A run belongs to the chat's history, so the undo restores it too.
	if err := m.asst.saveRun("run-1", defaultConversationID, "req-1", Scope{}, "done", "an answer"); err != nil {
		t.Fatal(err)
	}

	firstTrash, _, err := m.TrashConversation(ctx, defaultConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(firstTrash.Messages) != 2 || firstTrash.Title != "Kept chat" {
		t.Fatalf("first trash lost content: %+v", firstTrash)
	}
	if len(firstTrash.Runs) != 1 || firstTrash.Runs[0].ID != "run-1" {
		t.Fatalf("first trash lost its runs: %+v", firstTrash.Runs)
	}
	secondTrash, _, err := m.TrashConversation(ctx, secondID)
	if err != nil {
		t.Fatal(err)
	}
	if len(secondTrash.Messages) != 1 || secondTrash.Messages[0].Text != "second question" {
		t.Fatalf("second trash lost content: %+v", secondTrash)
	}

	if err := m.RestoreConversation(firstTrash); err != nil {
		t.Fatal(err)
	}
	if err := m.RestoreConversation(secondTrash); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SelectConversation(ctx, firstTrash.ConversationID); err != nil {
		t.Fatal(err)
	}
	snapshot := m.Snapshot("")
	if len(snapshot.Messages) != 2 || snapshot.Messages[0].Text != "keep this question" || snapshot.Messages[1].Text != "keep this answer" {
		t.Fatalf("restored first chat = %+v", snapshot.Messages)
	}
	if _, err := m.SelectConversation(ctx, secondTrash.ConversationID); err != nil {
		t.Fatal(err)
	}
	snapshot = m.Snapshot("")
	if len(snapshot.Messages) != 1 || snapshot.Messages[0].Text != "second question" {
		t.Fatalf("restored second chat = %+v", snapshot.Messages)
	}
	var status, answer string
	if err := m.asst.db.QueryRow(`SELECT status, answer FROM jl_ask_runs WHERE id = 'run-1'`).Scan(&status, &answer); err != nil {
		t.Fatalf("the undo did not restore the chat's run: %v", err)
	}
	if status != "done" || answer != "an answer" {
		t.Fatalf("restored run = %q %q", status, answer)
	}
	// A second restore of the same trash must not overwrite the chat.
	if err := m.RestoreConversation(firstTrash); err == nil {
		t.Fatal("restoring over an existing chat must fail")
	}
}
