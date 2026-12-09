package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/lsj5031/joplin-lite/internal/assistant"
)

const askCitationScheme = "ask-cite:"

func askCitationKey(citation assistant.Citation) string {
	return citation.NoteID + "\x00" + citation.Version
}

func (a *nativeApp) askMarkdownOptions(c *ui.Context) *markdown.Options {
	a.ask.mdTheme = markdown.Theme{
		Font:         fontSans,
		CodeFont:     fontMono,
		FontSize:     scaledText(c, 15),
		LineHeight:   1.55,
		BlockSpacing: 0.8,
		StrongWeight: 600,
		// Answers sit in a narrow panel: headings step down gently instead
		// of the 1.6em default, which would shout at 15 DIP.
		Headings: [6]markdown.HeadingStyle{
			{Size: 1.25, Weight: 600, Color: inkNavy, Top: 1.1, Bottom: 0.4},
			{Size: 1.15, Weight: 600, Color: inkNavy, Top: 1.0, Bottom: 0.4},
			{Size: 1.05, Weight: 600, Color: inkNavy, Top: 0.9, Bottom: 0.35},
			{Size: 1.0, Weight: 600, Color: inkNavy, Top: 0.8, Bottom: 0.3},
			{Size: 1.0, Weight: 600, Color: inkSoft, Top: 0.8, Bottom: 0.3},
			{Size: 0.95, Weight: 600, Color: inkSoft, Top: 0.8, Bottom: 0.3},
		},
		Text:           inkNavy,
		Muted:          inkSoft,
		Link:           routeBlue,
		Strong:         inkNavy,
		Code:           inkNavy,
		CodeBackground: paperSunken,
		QuoteBar:       hairline,
		QuoteText:      inkSoft,
		Rule:           hairline,
	}
	a.ask.md.Theme = &a.ask.mdTheme
	a.ask.md.OnLink = a.openAskMarkdownLink
	return &a.ask.md
}

// askCitationMarkdown turns only verified citation tokens into links. Unknown
// tokens remain visible as plain text, so a model cannot invent a clickable
// source by writing [E99].
func askCitationMarkdown(text string, citations []assistant.Citation, ref string) string {
	for _, citation := range citations {
		if citation.Token == "" {
			continue
		}
		text = strings.ReplaceAll(text,
			"["+citation.Token+"]",
			"[["+citation.Token+"]](ask-cite:"+ref+":"+citation.Token+")",
		)
	}
	return text
}

// askAnswer shows an answer. A live one streams: markdown.Stream parses only
// the text appended since the last frame and fades it in as it comes. A
// finished one shows as a view, whose text the reader can select and copy.
func (a *nativeApp) askAnswer(c *ui.Context, text string, citations []assistant.Citation, ref string, width float32, streaming bool) {
	source := askCitationMarkdown(text, citations, ref)
	ui.Column(c).Width(width).Children(func() {
		if streaming {
			markdown.Stream(c, source, a.askMarkdownOptions(c)).MaxWidth(width)
			return
		}
		markdown.View(c, source, a.askMarkdownOptions(c)).MaxWidth(width)
	})
}

// askAnswerHeader labels an answer and offers its Markdown, as the panes offer
// theirs: one quiet icon button with the answer's text on the clipboard. A
// live answer gets the button only once it has finished and holds text.
func (a *nativeApp) askAnswerHeader(c *ui.Context, text, ref string, finished bool) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, "Answer").FontSize(sizeSmall).Bold().TextColor(inkNavy)
		ui.Spacer(c)
		if !finished || strings.TrimSpace(text) == "" {
			return
		}
		if iconButton(c, "ask-copy:"+ref, iconCopy, "Copy answer", "Copy this answer as Markdown").Clicked() {
			c.WriteClipboard(text)
			// The toast announces itself; the same words are not announced twice.
			a.queueToast(ui.Toast{ID: "ask-copy", Title: "Answer copied", Type: "success", Timeout: 4 * time.Second})
		}
	})
}

func (a *nativeApp) askCitationStale(citation assistant.Citation) bool {
	current, known := a.ask.citationStatus[askCitationKey(citation)]
	return known && !current
}

// askCitationButtons lists the verified sources of an answer as the editor
// header's own pills: a chip that hugs its text, wraps onto a second line when
// a 400 DIP panel runs out of room, and opens the same note as the inline
// token in the answer. Full-width buttons made sources look like form actions.
func (a *nativeApp) askCitationButtons(c *ui.Context, citations []assistant.Citation, width float32) {
	if len(citations) == 0 {
		return
	}
	ui.Text(c, "Sources").FontSize(sizeSmall).Bold().TextColor(inkSoft)
	stale := 0
	ui.Row(c).Wrap().GapX(6).GapY(4).Width(width).Children(func() {
		for _, citation := range citations {
			text := fmt.Sprintf("[%s] %s", citation.Token, clip(citation.Title, 30))
			name := "Source " + citation.Token + ": " + citation.Title
			if a.askCitationStale(citation) {
				text += " · changed"
				name += ", changed since this answer"
				stale++
			}
			if toolbarIconButton(c, "cite:"+citation.Token, iconNotes, text, name, citation.Excerpt).MaxWidth(width).Clicked() {
				a.openAskCitation(citation)
			}
		}
	})
	if stale > 0 {
		ui.Text(c, "A cited note changed since this answer. Open it to review the current text; the saved excerpt is shown on the source.").
			FontSize(sizeSmall).TextColor(amberInk).MaxWidth(width)
	}
}

func (a *nativeApp) openAskMarkdownLink(link string) {
	rest, ok := strings.CutPrefix(link, askCitationScheme)
	if !ok {
		a.openLink(link)
		return
	}
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return
	}
	ref, token := parts[0], parts[1]
	var citations []assistant.Citation
	if ref == "live" {
		citations = a.ask.citations
	} else if index, err := strconv.Atoi(ref); err == nil && index >= 0 && index < len(a.ask.messages) {
		citations = a.ask.messages[index].Citations
	}
	for _, citation := range citations {
		if citation.Token == token {
			a.openAskCitation(citation)
			return
		}
	}
}

// History opens immediately for this frequent keyboard action. Only its chat
// list scrolls; management actions stay within the window below it.
func (a *nativeApp) askHistoryMenu(c *ui.Context, anchor ui.Element, width float32) {
	menuWidth := min(300, width-8)
	_, height := c.Size()
	ui.PopoverBase(c, anchor, &a.ask.historyOpen, func(panel ui.Element) {
		panelStyle(panel, menuWidth).Padding(6).Gap(2)
		// Up and Down move between the chats, as in the app's other menus.
		panel.Role(ui.RoleMenu).Label("Chats").FocusGroup(ui.Vertical)
		// The arrows work at once: the chosen chat has the focus as the popover
		// opens, as the app's other menus give it to their chosen row.
		opened := ui.Local(panel, "opened", func() bool { return false })
		defer func() {
			*opened = true
			if panel.OverlayShortcut(0, ui.KeyEscape) {
				a.ask.historyOpen = false
				anchor.Focus()
			}
		}()
		label(c, "Chats")
		if a.ask.historyBusy {
			ui.Text(c, "Loading…").FontSize(sizeSmall).TextColor(inkSoft).Padding(4, 6)
			return
		}
		ui.Scroll(c.Key("ask-history-list")).TrackScroll(&a.ask.historyScroll).
			MaxHeight(min(280, max(80, height-360))).Shrink(1).Children(func() {
			for _, conversation := range a.ask.conversations {
				title := conversation.Title
				if strings.TrimSpace(title) == "" {
					title = "New chat"
				}
				chosen := conversation.ConversationID == a.ask.conversationID
				row := menuRow(c, "ask-chat:"+conversation.ConversationID, chosen).Label(title).Tooltip(title)
				if chosen && !*opened {
					row.Focus()
				}
				row.Children(func() {
					ui.Text(c, title).MaxWidth(menuWidth - 46).Grow(1)
					if chosen {
						ui.Text(c, "✓").TextColor(violet)
					}
				})
				if row.Clicked() {
					a.selectAskChat(conversation.ConversationID)
				}
				if conversation.Preview != "" {
					ui.Text(c, clip(strings.Join(strings.Fields(conversation.Preview), " "), 54)).
						FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Padding(0, 10, 0, 6)
				}
			}
		})
		ui.Divider(c)
		if menuItem(c, "ask-chat:new", "New chat", false) {
			a.newAskChat("Started a new chat.")
		}
		if a.ask.historyErr != "" {
			ui.Text(c, a.ask.historyErr).FontSize(sizeSmall).TextColor(signalRed).MaxWidth(menuWidth - 12)
		}
		if a.ask.renameID != "" {
			ui.Text(c, "Rename chat").FontSize(sizeSmall).Bold().TextColor(inkSoft).Padding(4, 6, 0, 6)
			ui.TextInput(c.Key("ask-rename-title"), &a.ask.renameText).
				Label("Chat title").Width(menuWidth - 12)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if actionButton(c, "Cancel").Clicked() {
					a.ask.renameID = ""
					a.ask.renameText = ""
				}
				if dialogPrimary(c, "Save title", actionTheme).Clicked() {
					a.renameAskChat()
				}
			})
		} else if menuItem(c, "ask-chat:rename", "Rename current chat…", false) {
			a.ask.renameID = a.ask.conversationID
			a.ask.renameText = a.currentAskTitle()
		}
		if menuItem(c, "ask-chat:delete", "Delete current chat…", false) {
			a.deleteAskChat()
		}
	})
}
