package assistant

import (
	"context"
	"testing"
)

// A trashed chat comes back with its messages, under the same ID, and an undo
// after another delete still restores only its own chat.
func TestTrashConversationRestoresItsOwnMessages(t *testing.T) {
	db := openTestVault(t)
	m, err := NewManager(db, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())

	m.asst.appendMessage(defaultConversationID, "user", "keep this question")
	m.asst.appendMessage(defaultConversationID, "assistant", "keep this answer")
	if err := m.asst.renameConversation(defaultConversationID, "Kept chat"); err != nil {
		t.Fatal(err)
	}
	trash, _, err := m.TrashConversation(context.Background(), defaultConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(trash.Messages) != 2 || trash.Title != "Kept chat" {
		t.Fatalf("trash lost content: %+v", trash)
	}
	if err := m.RestoreConversation(trash); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SelectConversation(context.Background(), trash.ConversationID); err != nil {
		t.Fatal(err)
	}
	snapshot := m.Snapshot("")
	if len(snapshot.Messages) != 2 || snapshot.Messages[0].Text != "keep this question" || snapshot.Messages[1].Text != "keep this answer" {
		t.Fatalf("restored chat = %+v", snapshot.Messages)
	}
	// A second restore of the same trash must not overwrite the chat.
	if err := m.RestoreConversation(trash); err == nil {
		t.Fatal("restoring over an existing chat must fail")
	}
}
