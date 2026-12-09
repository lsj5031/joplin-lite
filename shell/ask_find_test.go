package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/assistant"
	"github.com/lsj5031/joplin-lite/service"
)

// Escape leaves Ask the way its Close button does, and gives the editor back.
func TestAskEscapeClosesPanel(t *testing.T) {
	app, db := openNativeTestApp(t)
	note := addTestNote(t, service.New(db), "", "Escape fixture", "Body text.")
	app.showNote(note.ID)
	app.editing, app.focusBody = true, true
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	if !app.ask.open {
		t.Fatal("Ask did not open")
	}
	tt.Key(0, ui.KeyEscape)
	if app.ask.open {
		t.Fatal("Escape did not close Ask")
	}
	if !tt.Focused("Note body") {
		t.Fatal("closing Ask with Escape did not restore editor focus")
	}
}

// The answer header copies the answer's Markdown and says so.
func TestAskAnswerCopyWritesClipboard(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.ask.open = true
	app.ask.messages = []assistant.Message{{Role: "assistant", Text: "A cached answer."}}
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if err := tt.Click("Copy answer"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "A cached answer." {
		t.Fatalf("clipboard holds %q", got)
	}
	if !tt.HasText("Answer copied") {
		t.Fatalf("no copy toast: %v", tt.Texts())
	}
}

// A rejected draft moves the focus to the field that failed, after the dialog
// is already mounted, not only when it opens.
func TestAskSettingsMovesFocusToRejectedField(t *testing.T) {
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
	app.ask.open = true
	app.openAskSettings()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	app.ask.contextText = "many tokens"
	tt.Frame()
	if err := tt.Click("Save connection"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.ask.invalidField != "ask-context" {
		t.Fatalf("validation reported %q", app.ask.invalidField)
	}
	if !tt.Focused("Context window (tokens)") {
		t.Fatal("the rejected field did not take the focus")
	}
}

// The chosen chat takes the focus as the history popover opens, so the arrows
// work without Tab first.
func TestAskHistoryFocusesChosenChat(t *testing.T) {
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
	if err := mgr.RenameConversation(first.ConversationID, "Earlier chat"); err != nil {
		t.Fatal(err)
	}
	second, err := mgr.NewConversation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.RenameConversation(second.ConversationID, "Current chat"); err != nil {
		t.Fatal(err)
	}
	app.ask.open = true
	app.refreshAsk()
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	if err := tt.Click("History"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("Current chat") {
		t.Fatal("the chosen chat did not take the focus as the popover opened")
	}
}

// The dialog opens on the field that needs work.
func TestAskSettingsFocusesField(t *testing.T) {
	for _, tc := range []struct {
		name, invalid, field string
	}{
		{"base url", "", "Base URL (OpenAI-compatible, usually ends in /v1)"},
		{"invalid field", "ask-context", "Context window (tokens)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := openNativeTestApp(t)
			app.ask.open = true
			app.ask.settingsOpen = true
			app.ask.invalidField = tc.invalid
			tt := ui.NewTester(app.view, 1280, 800)
			tt.Frame()
			if !tt.Focused(tc.field) {
				t.Fatalf("%s did not take focus", tc.field)
			}
		})
	}
}
