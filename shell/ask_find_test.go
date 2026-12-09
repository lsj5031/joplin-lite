package main

import (
	"testing"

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
