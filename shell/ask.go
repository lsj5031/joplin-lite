package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/lsj5031/joplin-lite/internal/assistant"
)

const (
	askPanelWidth = 400
	askMinWidth   = 320
	askMaxWidth   = 620
)

// askState is UI-thread state for the Ask panel. Assistant events arrive on a
// background goroutine; onAskEvent posts them here with mygo.RunOnMain.
type askState struct {
	open          bool
	width         float32
	input         string
	scope         int // 0 note, 1 notebook, 2 vault
	includeDesc   bool
	questionFocus ui.Handle
	bodyFocus     ui.Handle
	titleFocus    ui.Handle
	searchFocus   ui.Handle
	returnFocus   *ui.Handle
	list          ui.ListState
	historyScroll ui.ScrollState
	showThinking  bool

	busy         bool
	runID        string
	answer       string
	thinking     string
	activity     string
	err          string
	notice       string
	announcement string // terminal run event; never streamed answer/thinking text

	messages       []assistant.Message
	citations      []assistant.Citation
	// pendingCitations wait for the run to finish: applying them mid-stream
	// rewrites text already parsed and restarts the answer's stream.
	pendingCitations []assistant.Citation
	citationStatus   map[string]bool
	conversationID string
	conversations  []assistant.ConversationSummary

	historyOpen bool
	historyBusy bool
	historyErr  string
	renameID    string
	renameText  string
	chatDeletes int

	settingsOpen bool
	settings     assistant.Settings
	key          string
	rememberKey  bool
	contextText  string
	maxText      string
	settingsErr  string
	invalidField string // key of the connection field rejected by draft validation
	focusInvalid bool   // the invalid field has not taken the focus yet
	testNotice   string
	testing      bool
	connection   string
	connected    bool

	md      markdown.Options
	mdTheme markdown.Theme
}

func newAskState() askState {
	s := assistant.DefaultSettings()
	return askState{
		width:          askPanelWidth,
		settings:       s,
		contextText:    strconv.Itoa(s.ContextWindow),
		maxText:        strconv.Itoa(s.MaxOutput),
		citationStatus: make(map[string]bool),
	}
}

func (a *nativeApp) toggleAsk() {
	a.ask.open = !a.ask.open
	if a.ask.open {
		if a.narrow {
			a.railOpen = false
		}
		a.focusBody, a.focusSearch = false, false
		a.refreshAsk()
		a.ask.questionFocus.Focus()
	} else {
		a.ask.historyOpen = false
		a.ask.questionFocus.CancelFocus()
		if a.ask.returnFocus != nil {
			a.ask.returnFocus.Focus()
		}
	}
}

// Text editors take Ctrl+Shift+A as Select All before window shortcuts.
// Route only Ask's exact chord here, preserving ordinary editing keys.
func (a *nativeApp) askToggleKey(k ui.TextKey) bool {
	if k.Mods != ui.Cmd|ui.Shift || k.Key != ui.KeyA {
		return false
	}
	a.toggleAsk()
	return true
}

func (a *nativeApp) askEditorFocus(e ui.Element, focus *ui.Handle) {
	e.Bind(focus).OnTextKey(a.askToggleKey)
	if !a.ask.open && e.Focused() {
		a.ask.returnFocus = focus
	}
}

func (a *nativeApp) askManager() *assistant.Manager {
	if a.be == nil {
		return nil
	}
	return a.be.AskManager()
}

func (a *nativeApp) refreshAsk() {
	mgr := a.askManager()
	if mgr == nil {
		a.ask.err = "Ask is unavailable in this build."
		return
	}
	id := mgr.CurrentConversationID()
	snapshot := mgr.Snapshot(id)
	if a.ask.conversationID != snapshot.ConversationID {
		// Another chat starts at its own place; its list follows the end.
		a.ask.list = ui.ListState{}
	}
	if a.ask.conversationID != snapshot.ConversationID && snapshot.Scope != nil {
		// Reopening history restores its evidence boundary. Ordinary editor
		// navigation still determines the next request's scope in askScope.
		scope := *snapshot.Scope
		a.ask.includeDesc = scope.IncludeDescendants
		switch scope.Kind {
		case "note":
			a.ask.scope = 0
			if a.note == nil || a.note.ID != scope.NoteID {
				a.openExternalNote(scope.NoteID)
			}
		case "notebook":
			a.ask.scope = 1
			if a.selectedNotebook != scope.NotebookID {
				a.flush()
				if !a.dirty {
					a.selectedNotebook, a.selectedTag, a.query = scope.NotebookID, "", ""
					a.reloadNotes()
				}
			}
		case "vault":
			a.ask.scope = 2
		}
	}
	a.ask.conversationID = snapshot.ConversationID
	a.ask.messages = snapshot.Messages
	a.ask.conversations = mgr.ListConversations()
	a.ask.busy = snapshot.Running
	if !snapshot.Running {
		a.ask.runID = ""
	}
	a.ask.citationStatus = make(map[string]bool)
	for _, message := range snapshot.Messages {
		for _, citation := range message.Citations {
			current, err := mgr.CitationCurrent(citation)
			if err == nil {
				a.ask.citationStatus[askCitationKey(citation)] = current
			}
		}
	}
}

func (a *nativeApp) onAskEvent(event assistant.Event) {
	mygo.RunOnMain(func() {
		a.applyAskEvent(event)
	})
}

func (a *nativeApp) applyAskEvent(event assistant.Event) {
	if event.Type != "run.started" && event.RunID != "" {
		if a.ask.runID == "" || event.RunID != a.ask.runID {
			return // a late event from a previous run cannot overwrite this chat
		}
	}
	switch event.Type {
	case "run.started":
		a.ask.runID = event.RunID
		a.ask.busy = true
		a.ask.answer = ""
		a.ask.thinking = ""
		a.ask.showThinking = false
		a.ask.activity = "Starting"
		a.ask.err = ""
		a.ask.citations = nil
		a.ask.pendingCitations = nil
		a.refreshAsk()
	case "activity.updated":
		if event.Activity != nil && event.Activity.Active > 0 {
			a.ask.activity = event.Activity.Label
		} else {
			a.ask.activity = ""
		}
	case "answer.delta":
		a.ask.answer += event.Text
		a.ask.activity = ""
	case "thinking.delta":
		a.ask.thinking += event.Text
		// Keep a bounded tail so a long reasoning trace cannot grow the
		// panel's memory without limit.
		if excess := len(a.ask.thinking) - 24000; excess > 0 {
			a.ask.thinking = a.ask.thinking[excess:]
		}
		a.ask.activity = ""
	case "answer.snapshot":
		if event.Text != "" || a.ask.answer == "" {
			a.ask.answer = event.Text
		}
	case "citation.resolved":
		if event.Citation != nil {
			found := false
			for _, citation := range a.ask.pendingCitations {
				if citation.Token == event.Citation.Token {
					found = true
					break
				}
			}
			if !found {
				a.ask.pendingCitations = append(a.ask.pendingCitations, *event.Citation)
			}
		}
	case "run.completed":
		a.ask.announcement = "Ask response ready"
		a.ask.busy = false
		a.ask.activity = ""
		a.ask.runID = ""
		// One finished answer, with its citations applied once, so the stream
		// does not restart for every citation that arrives.
		a.ask.citations = nil
		if len(event.Citations) > 0 {
			a.ask.citations = event.Citations
		} else {
			a.ask.citations = a.ask.pendingCitations
		}
		a.ask.pendingCitations = nil
		a.refreshAsk()
		a.ask.answer = ""
		a.ask.thinking = ""
		a.ask.citations = nil
	case "run.cancelled":
		a.ask.announcement = "Ask stopped"
		a.ask.busy = false
		a.ask.activity = ""
		a.ask.runID = ""
		a.ask.notice = "Stopped."
		a.refreshAsk()
		a.ask.answer = ""
		a.ask.thinking = ""
	case "run.failed":
		a.ask.announcement = "Ask failed: " + event.Message
		a.ask.busy = false
		a.ask.activity = ""
		a.ask.runID = ""
		a.ask.err = event.Message
		a.refreshAsk()
		a.ask.answer = ""
		a.ask.thinking = ""
	case "conversation.reset":
		a.ask.messages = nil
		a.ask.answer = ""
		a.ask.thinking = ""
		a.ask.citations = nil
		a.ask.pendingCitations = nil
		a.ask.busy = false
		a.ask.activity = ""
	}
	if a.invalidate != nil {
		a.invalidate()
	}
}

func (a *nativeApp) askScope() (assistant.Scope, error) {
	switch a.ask.scope {
	case 0:
		if a.note == nil {
			return assistant.Scope{}, fmt.Errorf("open a note first, or choose another Ask scope")
		}
		return assistant.Scope{Kind: "note", NoteID: a.note.ID}, nil
	case 1:
		if a.selectedNotebook == "" || a.selectedNotebook == conflictsRail {
			return assistant.Scope{}, fmt.Errorf("choose a notebook first, or ask across all notes")
		}
		return assistant.Scope{Kind: "notebook", NotebookID: a.selectedNotebook, IncludeDescendants: a.ask.includeDesc}, nil
	default:
		return assistant.Scope{Kind: "vault"}, nil
	}
}

func (a *nativeApp) askSend() {
	if a.ask.busy || a.ask.historyBusy {
		return
	}
	mgr := a.askManager()
	if mgr == nil {
		a.ask.err = "Ask is unavailable in this build."
		return
	}
	if !mgr.Configured() {
		a.openAskSettings()
		a.ask.settingsErr = "Connect a model endpoint to start asking."
		return
	}
	question := strings.TrimSpace(a.ask.input)
	if question == "" {
		return
	}
	scope, err := a.askScope()
	if err != nil {
		a.ask.err = err.Error()
		return
	}
	// The scoped reader sees saved notes, so an unsaved draft is written first
	// through the normal editor path. The agent never receives a save tool.
	a.flush()
	handle, err := mgr.Start(assistant.AskRequest{ConversationID: a.ask.conversationID, Text: question, Scope: scope})
	if err != nil {
		a.ask.err = err.Error()
		return
	}
	a.ask.input = ""
	a.ask.err = ""
	a.ask.notice = ""
	if handle.ConversationID != a.ask.conversationID {
		a.ask.notice = "Scope changed. Started a new chat; the previous one is in History."
	}
	a.ask.runID = handle.ID
	a.ask.busy = true
	a.ask.answer = ""
	a.ask.thinking = ""
	a.ask.activity = "Starting"
	a.ask.citations = nil
	a.ask.list.ScrollToEnd()
	a.refreshAsk()
	// Start already recorded the user message; refreshAsk brought it back.
	if _, active := mgr.ActiveRun(); active {
		a.ask.runID = handle.ID
		a.ask.busy = true
	} else {
		// A storage failure can terminate the run before Start returns.
		a.ask.runID = ""
		a.ask.busy = false
		a.ask.activity = ""
	}
}

// resetAskConversation preserves the old scope's chat and starts a new thread;
// an old answer can never become evidence for a different note boundary.
func (a *nativeApp) resetAskConversation() {
	if len(a.ask.messages) == 0 {
		a.ask.notice = ""
		return
	}
	a.newAskChat("Scope changed. Started a new chat; the previous one is in History.")
}

func (a *nativeApp) currentAskTitle() string {
	title := ""
	for _, conversation := range a.ask.conversations {
		if conversation.ConversationID == a.ask.conversationID {
			title = conversation.Title
			break
		}
	}
	if strings.TrimSpace(title) == "" {
		for _, message := range a.ask.messages {
			if message.Role == "user" && strings.TrimSpace(message.Text) != "" {
				return clip(strings.Join(strings.Fields(message.Text), " "), 42)
			}
		}
		return "New chat"
	}
	return title
}

func (a *nativeApp) newAskChat(notice string) {
	if a.ask.historyBusy {
		return
	}
	mgr := a.askManager()
	if mgr == nil {
		return
	}
	if _, active := mgr.ActiveRun(); active {
		a.ask.err = "Stop the current Ask run before starting a new chat."
		return
	}
	a.ask.historyOpen = false
	a.ask.historyBusy = true
	a.ask.historyErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		snapshot, err := mgr.NewConversation(ctx)
		mygo.RunOnMain(func() {
			a.ask.historyBusy = false
			if err != nil {
				a.ask.historyErr = err.Error()
			} else {
				a.ask.messages = snapshot.Messages
				a.ask.answer = ""
				a.ask.thinking = ""
				a.ask.citations = nil
				a.ask.pendingCitations = nil
				a.ask.err = ""
				a.ask.notice = notice
				a.refreshAsk()
			}
			if a.invalidate != nil {
				a.invalidate()
			}
		})
	}()
}

func (a *nativeApp) selectAskChat(id string) {
	mgr := a.askManager()
	if mgr == nil || id == a.ask.conversationID {
		a.ask.historyOpen = false
		return
	}
	if _, active := mgr.ActiveRun(); active {
		a.ask.historyErr = "Stop the current Ask run before switching chats."
		return
	}
	a.ask.historyOpen = false
	a.ask.historyBusy = true
	a.ask.historyErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		snapshot, err := mgr.SelectConversation(ctx, id)
		mygo.RunOnMain(func() {
			a.ask.historyBusy = false
			if err != nil {
				a.ask.historyErr = err.Error()
			} else {
				a.ask.messages = snapshot.Messages
				a.ask.answer = ""
				a.ask.thinking = ""
				a.ask.citations = nil
				a.ask.pendingCitations = nil
				// The error that made this switch necessary no longer applies.
				a.ask.err = ""
				a.ask.notice = "Loaded saved chat."
				a.refreshAsk()
			}
			if a.invalidate != nil {
				a.invalidate()
			}
		})
	}()
}

func (a *nativeApp) renameAskChat() {
	mgr := a.askManager()
	if mgr == nil || a.ask.renameID == "" {
		return
	}
	if err := mgr.RenameConversation(a.ask.renameID, a.ask.renameText); err != nil {
		a.ask.historyErr = err.Error()
		return
	}
	a.ask.renameID = ""
	a.ask.renameText = ""
	a.ask.historyErr = ""
	a.refreshAsk()
}

// deleteAskChat deletes at once and offers the undo in a toast: losing a
// conversation is rare enough that a confirmation would be one more dialog for
// a mistake the undo already covers.
func (a *nativeApp) deleteAskChat() {
	mgr := a.askManager()
	if mgr == nil || a.ask.conversationID == "" {
		return
	}
	if _, active := mgr.ActiveRun(); active {
		a.ask.historyErr = "Stop the current Ask run before deleting a chat."
		return
	}
	id := a.ask.conversationID
	a.ask.historyOpen = false
	a.ask.historyBusy = true
	a.ask.historyErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		trash, snapshot, err := mgr.TrashConversation(ctx, id)
		mygo.RunOnMain(func() {
			a.finishAskChatDelete(trash, snapshot, err)
			if a.invalidate != nil {
				a.invalidate()
			}
		})
	}()
}

// finishAskChatDelete applies a delete that finished off the UI thread.
func (a *nativeApp) finishAskChatDelete(trash assistant.ConversationTrash, snapshot assistant.ConversationSnapshot, err error) {
	a.ask.historyBusy = false
	if err != nil {
		// The delete can land before switching away from the chat fails. The
		// trash still restores what was removed, so its undo must survive.
		if trash.ConversationID != "" {
			a.offerChatUndo(trash)
			a.ask.err = "The chat was deleted, but Ask could not leave it: " + err.Error()
		} else {
			a.ask.historyErr = err.Error()
		}
		return
	}
	a.ask.messages = snapshot.Messages
	a.ask.answer = ""
	a.ask.thinking = ""
	a.ask.citations = nil
	a.ask.notice = "Chat deleted."
	a.refreshAsk()
	a.offerChatUndo(trash)
}

// offerChatUndo puts the deleted chat in a toast. Each toast owns the trash
// it restores, so a second delete never rewrites the first toast's undo.
func (a *nativeApp) offerChatUndo(trash assistant.ConversationTrash) {
	a.ask.chatDeletes++
	seq := a.ask.chatDeletes
	a.queueToast(ui.Toast{
		ID:      fmt.Sprintf("ask-chat-delete-%d", seq),
		Title:   "Chat deleted",
		Type:    "success",
		Action:  "Undo",
		Timeout: 5 * time.Second,
		OnAction: func() {
			a.restoreAskChat(trash)
		},
	})
	a.ask.announcement = "Chat deleted. Undo is in the toast."
}

// restoreAskChat puts a trashed chat back and shows it again. The restore is
// one small transaction, so it runs now and cannot be lost to a later failure.
// Opening the restored chat can start its runtime, so that runs off the UI
// thread.
func (a *nativeApp) restoreAskChat(trash assistant.ConversationTrash) {
	mgr := a.askManager()
	if mgr == nil {
		return
	}
	if err := mgr.RestoreConversation(trash); err != nil {
		a.finishAskChatRestore(err)
		return
	}
	a.finishAskChatRestore(nil)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		snapshot, err := mgr.SelectConversation(ctx, trash.ConversationID)
		mygo.RunOnMain(func() {
			if err != nil {
				a.ask.err = "Chat restored, but it could not be opened: " + err.Error()
				if a.invalidate != nil {
					a.invalidate()
				}
				return
			}
			a.ask.messages = snapshot.Messages
			a.ask.answer, a.ask.thinking, a.ask.citations = "", "", nil
			a.ask.notice = "Chat restored."
			if a.invalidate != nil {
				a.invalidate()
			}
		})
	}()
}

// finishAskChatRestore applies a restore that finished off the UI thread.
func (a *nativeApp) finishAskChatRestore(err error) {
	if err != nil {
		// The toast is gone by now, so the failure belongs on the visible
		// status line, not inside a closed history menu.
		a.ask.historyErr = err.Error()
		a.ask.err = "Could not restore the chat: " + err.Error()
		a.ask.notice = ""
		return
	}
	a.ask.err = ""
	a.refreshAsk()
	a.ask.notice = "Chat restored."
	a.ask.announcement = "Chat restored"
}

func (a *nativeApp) askStop() {
	mgr := a.askManager()
	if mgr == nil || a.ask.runID == "" {
		return
	}
	if err := mgr.Cancel(a.ask.runID); err != nil {
		a.ask.err = err.Error()
	}
}

func (a *nativeApp) openAskSettings() {
	mgr := a.askManager()
	if mgr == nil {
		return
	}
	settings := mgr.Settings()
	a.ask.settings = settings
	a.ask.key = settings.APIKey
	a.ask.rememberKey = settings.RememberKey
	a.ask.contextText = strconv.Itoa(settings.ContextWindow)
	a.ask.maxText = strconv.Itoa(settings.MaxOutput)
	a.ask.invalidField = ""
	a.ask.settingsErr = ""
	a.ask.testNotice = ""
	a.ask.testing = false
	a.ask.settingsOpen = true
}

// markInvalid names the field that rejected the draft, so the dialog can move
// the focus to it once it has been built with the error.
func (a *nativeApp) markInvalid(key string) {
	a.ask.invalidField = key
	a.ask.focusInvalid = key != ""
}

func (a *nativeApp) askSettingsDraft() (assistant.Settings, error) {
	a.ask.invalidField, a.ask.focusInvalid = "", false
	settings := a.ask.settings
	settings.APIKey = strings.TrimSpace(a.ask.key)
	settings.RememberKey = a.ask.rememberKey
	contextWindow, err := strconv.Atoi(strings.TrimSpace(a.ask.contextText))
	if err != nil {
		a.markInvalid("ask-context")
		return settings, fmt.Errorf("context window must be a number")
	}
	maxOutput, err := strconv.Atoi(strings.TrimSpace(a.ask.maxText))
	if err != nil {
		a.markInvalid("ask-max-output")
		return settings, fmt.Errorf("maximum output must be a number")
	}
	settings.ContextWindow = contextWindow
	settings.MaxOutput = maxOutput
	settings.Normalize()
	if err := settings.Validate(); err != nil {
		// Settings.Validate returns plain errors. Associate its field-specific
		// messages here and leave provider or transport failures on the form.
		switch message := err.Error(); {
		case strings.HasPrefix(message, "the model base URL "):
			a.markInvalid("ask-base-url")
		case strings.HasPrefix(message, "the model ID "):
			a.markInvalid("ask-model-id")
		case strings.HasPrefix(message, "the context window "):
			a.markInvalid("ask-context")
		case strings.HasPrefix(message, "the maximum output "):
			a.markInvalid("ask-max-output")
		}
		return settings, err
	}
	return settings, nil
}

func (a *nativeApp) testAskSettings() {
	if a.ask.testing {
		return
	}
	mgr := a.askManager()
	if mgr == nil {
		return
	}
	settings, err := a.askSettingsDraft()
	if err != nil {
		a.ask.settingsErr = err.Error()
		return
	}
	a.ask.testing = true
	a.ask.settingsErr = ""
	a.ask.testNotice = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		err := mgr.TestConnection(ctx, settings)
		mygo.RunOnMain(func() {
			a.ask.testing = false
			a.ask.connected = err == nil
			a.ask.connection = "Last test: connected to " + settings.ModelID + " · " + time.Now().Format("15:04")
			if err != nil {
				a.ask.settingsErr = err.Error()
				a.ask.invalidField = ""
				a.ask.connection = "Last test failed · " + clip(err.Error(), 110)
			} else {
				a.ask.testNotice = "Connection succeeded. Save to use this endpoint."
				if a.ask.settingsOpen {
					a.ask.announcement = a.ask.testNotice
				}
			}
			if a.invalidate != nil {
				a.invalidate()
			}
		})
	}()
}

func (a *nativeApp) saveAskSettings() {
	mgr := a.askManager()
	if mgr == nil {
		return
	}
	settings, err := a.askSettingsDraft()
	if err != nil {
		a.ask.settingsErr = err.Error()
		return
	}
	if err := mgr.ApplySettings(settings); err != nil {
		a.ask.settingsErr = err.Error()
		return
	}
	a.ask.settings = mgr.Settings()
	a.ask.settingsOpen = false
	a.ask.settingsErr = ""
	a.ask.testNotice = ""
	if settings.RememberKey {
		a.ask.notice = "Model connection saved. The API key is in your OS keychain."
	} else {
		a.ask.notice = "Model connection saved. The API key is kept for this session only."
	}
	a.ask.connection = "Connection saved; run Test connection to verify it."
	a.ask.connected = false
}

func (a *nativeApp) askSettingsDialog(c *ui.Context, t *ui.Theme) {
	a.modal(c, "ask-settings", &a.ask.settingsOpen, func() {
		var invalid ui.Element
		// The form opens on the field that needs work: the one validation
		// rejected, else the endpoint every other field depends on.
		focusKey := a.ask.invalidField
		if focusKey == "" {
			focusKey = "ask-base-url"
		}
		field := func(key string, value *string) ui.Element {
			input := ui.TextInput(c.Key(key), value)
			if key == a.ask.invalidField {
				if input.Changed() {
					a.ask.invalidField, a.ask.settingsErr = "", ""
				} else {
					invalid = input
				}
			}
			if key == focusKey {
				input.AutoFocus()
			}
			return input
		}
		ui.Text(c, "Ask model connection").FontSize(sizeBody).Bold()
		ui.Text(c, "Questions and the note passages the agent reads are sent to this model endpoint, even when Joplin sync uses end-to-end encryption. The API key is never written to the note database.").
			FontSize(sizeSmall).TextColor(inkSoft).MaxWidth(460)
		ui.Scroll(c.Key("ask-settings-fields")).Width(480).MaxHeight(330).Children(func() {
			label(c, "Base URL (OpenAI-compatible, usually ends in /v1)")
			field("ask-base-url", &a.ask.settings.BaseURL).
				Label("Base URL (OpenAI-compatible, usually ends in /v1)").
				Placeholder("http://127.0.0.1:8080/v1").
				Width(460)
			label(c, "Model ID")
			field("ask-model-id", &a.ask.settings.ModelID).
				Label("Model ID").
				Placeholder("model-name").
				Width(460)
			label(c, "API key (optional for local endpoints)")
			ui.TextInput(c.Key("ask-api-key"), &a.ask.key).
				Label("API key (optional for local endpoints)").
				Placeholder("leave empty for a keyless local endpoint").
				Password().
				Width(460)
			ui.Checkbox(c, &a.ask.rememberKey, "Remember API key in the OS keychain")
			ui.Text(c, "Use this only on a trusted device. Leaving it off keeps the key in memory for this session only.").
				FontSize(sizeSmall).TextColor(inkSoft).MaxWidth(460)
			ui.Row(c).Gap(8).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					label(c, "Context window (tokens)")
					field("ask-context", &a.ask.contextText).
						Label("Context window (tokens)").Width(210)
				})
				ui.Column(c).Gap(4).Children(func() {
					label(c, "Max output (tokens)")
					field("ask-max-output", &a.ask.maxText).
						Label("Max output (tokens)").Width(210)
				})
			})
			ui.Text(c, "Only the configured scheme, host, port and API base path are allowed. Redirects are rejected; no web tools are installed.").
				FontSize(sizeSmall).TextColor(inkSoft).MaxWidth(460)
		})
		// AutoFocus fires only in the frame a field appears; validation names
		// the field after that, so move the focus to it here.
		if a.ask.focusInvalid && invalid.Valid() {
			invalid.Focus()
			a.ask.focusInvalid = false
		}
		if a.ask.testing {
			ui.Text(c, "Testing the configured endpoint…").FontSize(sizeSmall).TextColor(inkSoft)
		}
		if a.ask.testNotice != "" {
			ui.Text(c, a.ask.testNotice).FontSize(sizeSmall).TextColor(inkNavy).MaxWidth(460)
		}
		if a.ask.settingsErr != "" {
			message := ui.Text(c, a.ask.settingsErr).FontSize(sizeSmall).TextColor(signalRed).MaxWidth(460).Role(ui.RoleAlert)
			if invalid.Valid() {
				invalid.Invalid(true).ErrorMessage(message)
			}
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if actionButton(c, "Cancel").Clicked() {
				a.ask.settingsOpen = false
			}
			if actionButton(c, "Test connection").Clicked() {
				a.testAskSettings()
			}
			if dialogPrimary(c, "Save connection", actionTheme).Clicked() {
				a.saveAskSettings()
			}
		})
	})
}

// askPanel is the collapsible native Ask surface. It never renders HTML; the
// answer is text and verified citations are buttons that open their note.
func (a *nativeApp) askPanel(c *ui.Context, width float32) {
	panel := ui.Column(c).Shrink(0)
	innerWidth := max(1, width-28)
	if a.narrow {
		panel.Grow(1).MinWidth(0).Clip().BorderWidth(1, 0, 0, 0).BorderColor(hairline)
	} else {
		panel.Width(width).Grow(1).MinHeight(0)
		// Same floating card treatment as the editor pane.
		elevateCard(panel)
	}
	idle := a.askIdle()
	panel.Children(func() {
		a.askHeader(c, innerWidth)
		a.askScopeRow(c, innerWidth)
		if idle {
			a.askEmpty(c, innerWidth)
		} else {
			a.askTranscript(c, innerWidth)
		}
		a.askStatusLine(c, innerWidth)
		a.askComposer(c, innerWidth)
	})
	// The panel is a working surface, so Escape leaves it the way the Close
	// button does. The history popover registers its own Escape first; a dialog
	// owns the keys while it is open.
	if !a.ask.historyOpen && !a.modalOpen() && c.Shortcut(0, ui.KeyEscape) {
		a.toggleAsk()
	}
}

// askHeader names the surface and the chat being read. Its management actions
// are the same quiet 28 DIP icon buttons the list and editor headers use, so a
// 400 DIP reading pane is not a row of text links.
func (a *nativeApp) askHeader(c *ui.Context, innerWidth float32) {
	var historyButton ui.Element
	ui.Row(c).Height(44).Shrink(0).Padding(0, 10, 0, 14).AlignItems(ui.Center).Gap(2).Children(func() {
		ui.Text(c, "Ask").FontSize(scaledText(c, 18)).TextColor(inkNavy)
		if title := a.currentAskTitle(); title != "New chat" && (len(a.ask.messages) > 0 || a.ask.answer != "") {
			ui.Text(c, title).FontSize(sizeSmall).TextColor(inkSoft).
				SingleLine().MinWidth(0).Shrink(1).Padding(0, 0, 0, 8)
		}
		ui.Spacer(c)
		historyButton = iconButton(c, "ask-history", iconHistory, "History", "Open saved Ask chats")
		if historyButton.Clicked() {
			a.ask.historyOpen = !a.ask.historyOpen
		}
		if iconButton(c, "ask-new", iconPlus, "New", "Start a new Ask chat").Clicked() {
			a.ask.historyOpen = false
			a.newAskChat("Started a new chat.")
		}
		if iconButton(c, "ask-model", iconLink, "Model…", "Connect or edit the model endpoint").Clicked() {
			a.openAskSettings()
		}
		if iconButton(c, "ask-close", iconClose, "Close Ask", "Close the Ask panel").Clicked() {
			a.toggleAsk()
		}
		a.askHistoryMenu(c, historyButton, innerWidth)
	})
}

// askScopeRow is the one control that decides which notes a question may read.
// The caveat it used to print above every answer belongs to the empty state,
// where it is read once.
func (a *nativeApp) askScopeRow(c *ui.Context, innerWidth float32) {
	ui.Column(c).Shrink(0).Padding(0, 14, 8, 14).Gap(6).Children(func() {
		if segmentedControl(c, "Search scope", &a.ask.scope, "This note", "Notebook", "All notes") {
			a.resetAskConversation()
		}
		if a.ask.scope == 1 {
			ui.Checkbox(c, &a.ask.includeDesc, "Include sub-notebooks")
		}
		if a.ask.connection != "" {
			color := inkSoft
			if !a.ask.connected {
				color = amberInk
			}
			// A status line, not the panel's content: one line keeps a long
			// connection failure from pushing the composer off a short window
			// at enlarged text. The full message stays in the tooltip.
			ui.Text(c, a.ask.connection).FontSize(sizeLabel).TextColor(color).
				SingleLine().MaxWidth(innerWidth).Tooltip(a.ask.connection)
		}
	})
}

// askIdle reports a panel with nothing in it yet: no turn, no live answer and
// no run activity, so the first-run surface replaces the transcript.
func (a *nativeApp) askIdle() bool {
	return len(a.ask.messages) == 0 && a.ask.answer == "" && a.ask.thinking == "" && a.ask.activity == ""
}

// askEmpty is the first-run surface of the panel: what Ask reads, and the one
// caveat that has to be said. It is the list and editor empty state's
// vocabulary — a centred statement, never a blank column.
func (a *nativeApp) askEmpty(c *ui.Context, innerWidth float32) {
	measure := max(160, innerWidth-32)
	ui.Column(c).Grow(1).MinHeight(0).Justify(ui.Center).Children(func() {
		ui.Scroll(c.Key("ask-empty")).Shrink(1).MinHeight(0).AlignItems(ui.Center).
			Gap(6).Padding(24).Children(func() {
			ui.Text(c, "Answers cite notes in the selected scope.").
				FontSize(sizeUI).TextColor(inkSoft).MaxWidth(measure).TextAlign(ui.Center)
			ui.Text(c, "Ask skips unreadable notes and conflicts. Your notes stay unchanged.").
				FontSize(sizeLabel).TextColor(inkSoft).MaxWidth(measure).TextAlign(ui.Center)
		})
	})
}

// askTranscript is the running conversation as a MyGO list: stored turns, the
// reasoning fold, the live answer and the activity line. The list builds only
// the rows in view and follows the end until the reader scrolls up.
func (a *nativeApp) askTranscript(c *ui.Context, innerWidth float32) {
	rows := a.askRows()
	a.ask.list.Key = func(i int) any { return rows[i] }
	a.ask.list.FollowEnd = true
	a.ask.list.FollowAnimation = &ui.Smooth
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.List(c, &a.ask.list, len(rows), func(i int) {
			a.askRow(c, rows[i], innerWidth)
		}).Grow(1).MinHeight(0).Padding(0, 14, 10, 14).Gap(10).Justify(ui.End)
		// Answers scroll under the scope row; fade the cut the way the preview
		// fades under the editor header instead of slicing a line in half.
		if !a.ask.list.AtEnd() && !c.Preferences().ReduceTransparency {
			ui.Box(c.Key("ask-edge")).Absolute().Top(0).Left(0).Right(0).Height(16).PassThrough().
				Material(glass.ScrollEdge{Background: paperRaised})
		}
	})
}

// askRows names the rows of the transcript this frame. A key follows its item
// as rows come and grow, so streaming does not rebuild the turns above it.
func (a *nativeApp) askRows() []string {
	rows := make([]string, 0, len(a.ask.messages)+3)
	for i := range a.ask.messages {
		rows = append(rows, "turn:"+strconv.Itoa(i))
	}
	if a.ask.thinking != "" {
		rows = append(rows, "reasoning")
	}
	if a.ask.answer != "" {
		// The live row carries the key its stored turn gets when the run
		// finishes, so finishing keeps the element instead of rebuilding it.
		rows = append(rows, "turn:"+strconv.Itoa(len(a.ask.messages)))
	}
	if a.ask.activity != "" {
		rows = append(rows, "activity")
	}
	return rows
}

// askRow builds one row of the transcript.
func (a *nativeApp) askRow(c *ui.Context, id string, innerWidth float32) {
	switch {
	case strings.HasPrefix(id, "turn:"):
		index, err := strconv.Atoi(strings.TrimPrefix(id, "turn:"))
		if err != nil {
			return
		}
		if index == len(a.ask.messages) {
			a.askAnswerHeader(c, a.ask.answer, "live", !a.ask.busy)
			a.askAnswer(c, a.ask.answer, a.ask.citations, "live", innerWidth, a.ask.busy)
			a.askCitationButtons(c, a.ask.citations, innerWidth)
			return
		}
		if index < len(a.ask.messages) {
			a.askTurn(c, index, a.ask.messages[index], innerWidth)
		}
	case id == "reasoning":
		a.askReasoning(c, innerWidth)
	case id == "activity":
		ui.Text(c, a.ask.activity+"…").FontSize(sizeSmall).TextColor(amberInk)
	}
}

// askStatusLine is the one feedback line between the transcript and the
// composer. A failed run or a notice stays in view there, never below the fold
// of a long answer.
func (a *nativeApp) askStatusLine(c *ui.Context, innerWidth float32) {
	if a.ask.err == "" && a.ask.notice == "" {
		return
	}
	ui.Column(c).Shrink(0).Padding(0, 14, 2, 14).Gap(2).Children(func() {
		if a.ask.err != "" {
			// A long failure shows in full, wrapped, rather than cut to one line.
			// The run's live announcement says it once; an alert region would
			// announce the same words again.
			ui.Text(c, a.ask.err).FontSize(sizeSmall).TextColor(signalRed).
				MaxWidth(innerWidth).Tooltip(a.ask.err)
		}
		if a.ask.notice != "" {
			ui.Text(c, a.ask.notice).FontSize(sizeSmall).TextColor(inkSoft).
				SingleLine().MaxWidth(innerWidth).Tooltip(a.ask.notice)
		}
	})
}

// askTurn renders one stored turn. A question sits on the same sunken tonal
// surface the app uses for its input tracks, so the answer beneath it reads as
// the reply rather than as more of the same paragraph.
func (a *nativeApp) askTurn(c *ui.Context, index int, message assistant.Message, innerWidth float32) {
	switch message.Role {
	case "assistant":
		a.askAnswerHeader(c, message.Text, strconv.Itoa(index), true)
		a.askAnswer(c, message.Text, message.Citations, strconv.Itoa(index), innerWidth, false)
		a.askCitationButtons(c, message.Citations, innerWidth)
	case "error":
		ui.Text(c, "Could not answer").FontSize(sizeSmall).Bold().TextColor(signalRed)
		ui.Text(c, message.Text).FontSize(scaledText(c, 15)).LineHeight(1.5).
			TextColor(signalRed).MaxWidth(innerWidth)
	default:
		ui.Text(c, "You").FontSize(sizeSmall).Bold().TextColor(inkSoft)
		ui.Column(c).Width(innerWidth).Background(paperSunken).Radius(radiusControl).
			Padding(8, 10).Children(func() {
			ui.Text(c, message.Text).Font(fontSans).FontSize(scaledText(c, 15)).LineHeight(1.5).
				TextColor(inkNavy).MaxWidth(innerWidth - 20)
		})
	}
}

// askReasoning keeps a long trace collapsed to one control, and shows it on a
// sunken block so it can never be mistaken for the answer.
func (a *nativeApp) askReasoning(c *ui.Context, innerWidth float32) {
	caption := "Show reasoning"
	if a.ask.showThinking {
		caption = "Hide reasoning"
	}
	ui.Row(c).Children(func() {
		if chromeButton(c, caption).Clicked() {
			a.ask.showThinking = !a.ask.showThinking
		}
	})
	if !a.ask.showThinking {
		return
	}
	ui.Column(c).Width(innerWidth).Background(paperSunken).Radius(radiusControl).
		Padding(10).Children(func() {
		ui.Scroll(c.Key("ask-reasoning")).MaxHeight(140).Children(func() {
			ui.Text(c, a.ask.thinking).FontSize(sizeSmall).LineHeight(1.45).
				TextColor(inkSoft).MaxWidth(innerWidth - 20)
		})
	})
}

// askComposer is the question surface: a sunken input track, the same shape and
// fill as the scope control above it, closed by one quiet action row.
func (a *nativeApp) askComposer(c *ui.Context, innerWidth float32) {
	ui.Column(c).Shrink(0).BorderWidth(1, 0, 0, 0).BorderColor(hairline.Alpha(0.65)).
		Padding(8, 14, 12, 14).Gap(6).Children(func() {
		if !a.askIdle() && !a.ask.list.AtEnd() {
			ui.Row(c).Justify(ui.Center).Children(func() {
				if chromeButton(c, "Jump to latest").Clicked() {
					a.ask.list.ScrollToEnd()
				}
			})
		}
		box := ui.Column(c.Key("ask-question-box")).Width(innerWidth).Background(paperSunken).
			Radius(radiusControl+2).Border(1, hairline)
		var focused bool
		box.Children(func() {
			// The question is composed at the size it will be read back, like
			// the editor's own writing and preview.
			area := ui.TextArea(c.Key("ask-input"), &a.ask.input).
				Bind(&a.ask.questionFocus).
				Placeholder("Ask across your notes…").
				Label("Question").
				Font(fontSans).
				FontSize(scaledText(c, 15)).
				LineHeight(1.45).
				Height(72).
				Padding(8, 10).
				Background(ui.Transparent).
				Border(0, ui.Transparent).
				FillWidth()
			area.OnTextKey(a.askToggleKey)
			if area.Shortcut(ui.Cmd, ui.KeyEnter) {
				a.askSend()
			}
			focused = area.Focused()
		})
		if focused {
			box.Border(1, routeBlue)
		}
		ui.Row(c.Key("ask-composer-actions")).Gap(8).AlignItems(ui.Center).Children(func() {
			mgr := a.askManager()
			connected := mgr != nil && mgr.Configured()
			if connected && !a.ask.busy {
				kbdHint(c, shortcutKey("Enter"))
			}
			ui.Spacer(c)
			if a.ask.busy {
				if chromeButton(c, "Stop").Clicked() {
					a.askStop()
				}
			}
			if !connected {
				if primaryAction(c, "Connect model").Clicked() {
					a.openAskSettings()
				}
				return
			}
			if primaryAction(c, "Send").KeyShortcuts(ui.Cmd, ui.KeyEnter).Disabled(a.ask.busy || a.ask.historyBusy || strings.TrimSpace(a.ask.input) == "").Clicked() {
				a.askSend()
			}
		})
	})
}

func (a *nativeApp) openAskCitation(citation assistant.Citation) {
	if citation.NoteID == "" {
		return
	}
	if mgr := a.askManager(); mgr != nil {
		current, err := mgr.CitationCurrent(citation)
		if err != nil {
			a.ask.err = err.Error()
			return
		}
		if !current {
			a.ask.notice = "Note changed since this answer. Saved excerpt: " + citation.Excerpt
			return
		}
	}
	if a.note != nil && a.note.ID == citation.NoteID {
		return
	}
	if note, err := a.svc.GetNote(citation.NoteID); err == nil && note != nil {
		if !a.noteInRows(citation.NoteID) {
			a.query = ""
			a.selectedNotebook = ""
			a.selectedTag = ""
			if note.IsConflict != 0 {
				a.selectedNotebook = conflictsRail
			}
			a.reloadNotes()
		}
		a.showNote(citation.NoteID)
		a.remember(citation.NoteID)
		return
	}
	a.ask.err = "That cited note is no longer available on this device."
}
