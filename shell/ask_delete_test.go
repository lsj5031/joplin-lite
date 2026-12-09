package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/assistant"
)

// Deleting a chat happens at once, and its toast puts the chat back: the undo
// carries its own chat and five seconds, without a confirmation dialog.
func TestAskChatDeleteOffersUndo(t *testing.T) {
	app, db := openNativeTestApp(t)
	mgr, err := assistant.NewManager(db, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = mgr.Close(ctx)
	})
	app.be = &backend{ask: mgr}
	ctx := context.Background()
	first, err := mgr.NewConversation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.NewConversation(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SelectConversation(ctx, first.ConversationID); err != nil {
		t.Fatal(err)
	}
	app.ask.open = true
	app.refreshAsk()
	trash, snapshot, err := mgr.TrashConversation(ctx, first.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	app.finishAskChatDelete(trash, snapshot, nil)
	if len(app.pendingToasts) != 1 {
		t.Fatalf("delete queued %d toasts", len(app.pendingToasts))
	}
	toast := app.pendingToasts[0]
	if toast.Title != "Chat deleted" || toast.Action != "Undo" || toast.Timeout != 5*time.Second || toast.OnAction == nil {
		t.Fatalf("delete toast = %+v", toast)
	}
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Chat deleted") {
		t.Fatalf("delete shows no toast: %v", tt.Texts())
	}
	// The toast's own Undo restores the chat it removed, messages or not.
	toast.OnAction()
	if app.ask.notice != "Chat restored." {
		t.Fatalf("restore notice = %q", app.ask.notice)
	}
	found := false
	for _, conversation := range mgr.ListConversations() {
		if conversation.ConversationID == first.ConversationID {
			found = true
		}
	}
	if !found {
		t.Fatal("Undo did not restore the chat")
	}
}
