package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// Note history is the local safety net: before a save replaces a note's title
// or body, before a move or a delete, and before a sync overwrites the local
// text, the version that is about to be lost is copied into
// `jl_note_history`. The copies stay on this device and sync never sees them.

// historyStamp names when a snapshot was taken: today and yesterday by name,
// then the date.
func historyStamp(ms int64) string {
	t := time.UnixMilli(ms).Local()
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return "Today " + t.Format("15:04")
	case !t.Before(today.AddDate(0, 0, -1)):
		return "Yesterday " + t.Format("15:04")
	default:
		return noteDate(ms) + " " + t.Format("15:04")
	}
}

// historyTitle is the snapshot's name in the list.
func historyTitle(h *models.NoteHistory) string {
	if title := strings.TrimSpace(h.Title); title != "" {
		return title
	}
	return "Untitled"
}

var (
	historyImage = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)?`)
	historyLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)?`)
	historyMark  = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__|~~([^~]+)~~|\*([^*\s][^*]*?)\*`)
	historyHead  = regexp.MustCompile(`(^| )#{1,6} +`)
	historyQuote = regexp.MustCompile(`(^| )>+ +`)
)

// historyBody is the selected version's text with Markdown markers rendered
// down to the words a reader would see. It keeps the line breaks, unlike the
// one-line list preview.
func historyBody(h *models.NoteHistory) string {
	text := strings.ReplaceAll(h.Body, "\r\n", "\n")
	text = historyImage.ReplaceAllString(text, "$1")
	text = historyLink.ReplaceAllString(text, "$1")
	text = historyMark.ReplaceAllStringFunc(text, func(m string) string { return strings.Trim(m, "*_~") })
	text = strings.ReplaceAll(text, "`", "")
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		line = historyHead.ReplaceAllString(line, "$1")
		line = historyQuote.ReplaceAllString(line, "$1")
		out = append(out, line)
	}
	text = strings.TrimSpace(strings.Join(out, "\n"))
	if text == "" {
		return "(Empty note)"
	}
	return text
}

// historyPreview is the snapshot's one-line body preview, with Markdown
// markers rendered down to the words a reader would see.
func historyPreview(h *models.NoteHistory) string {
	text := strings.ReplaceAll(h.Preview, "\r\n", " ")
	text = historyImage.ReplaceAllString(text, "$1")
	text = historyLink.ReplaceAllString(text, "$1")
	text = historyMark.ReplaceAllStringFunc(text, func(m string) string { return strings.Trim(m, "*_~") })
	text = strings.ReplaceAll(text, "`", "")
	text = strings.Join(strings.Fields(strings.ReplaceAll(text, "\n", " ")), " ")
	text = historyHead.ReplaceAllString(text, "$1")
	text = historyQuote.ReplaceAllString(text, "$1")
	text = strings.TrimSpace(text)
	if text == "" {
		return "(Empty note)"
	}
	return clip(text, 60)
}

// openHistory saves the open note, then loads its snapshots newest first. The
// save keeps the version it replaces, so the text on screen is the newest
// state even when it was never written before. The note as it stands is
// remembered, so a restore can tell that something changed meanwhile.
func (a *nativeApp) openHistory() {
	if a.note == nil {
		return
	}
	a.flush()
	a.historyOpen = true
	a.historyPick = nil
	a.historyErr = ""
	a.historyBase = *a.note
	a.loadHistory()
}

// historyChanged reports whether the stored note no longer matches the one the
// history dialog opened with: a save, a sync or a move landed in between.
func (a *nativeApp) historyChanged() bool {
	if a.note == nil || a.db == nil {
		return false
	}
	cur, err := a.db.GetNote(a.note.ID)
	if err != nil || cur == nil {
		return true
	}
	base := &a.historyBase
	return cur.ID != base.ID || cur.Title != base.Title || cur.Body != base.Body || cur.ParentID != base.ParentID
}

// rebaseHistory takes the note as it stands now as the dialog's reference, so
// the list can be read again with the newer versions in it.
func (a *nativeApp) rebaseHistory() {
	if a.note == nil || a.db == nil {
		return
	}
	if cur, err := a.db.GetNote(a.note.ID); err == nil && cur != nil {
		a.historyBase = *cur
	}
	a.historyPick = nil
	a.historyErr = ""
	a.loadHistory()
}

// draftName names the unsaved editor text in a confirmation: its first line,
// or the note's title when the body is empty.
func (a *nativeApp) draftName() string {
	line := strings.TrimSpace(a.body)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if line == "" {
		line = strings.TrimSpace(a.title)
	}
	if line == "" {
		return "this note"
	}
	return "“" + clip(line, 40) + "”"
}

func (a *nativeApp) loadHistory() {
	a.historyItems = nil
	if a.note == nil || a.db == nil {
		return
	}
	items, err := a.db.ListNoteHistory(a.note.ID)
	if err != nil {
		a.historyErr = err.Error()
		return
	}
	a.historyItems = items
}

// pickHistory opens one snapshot with its full text.
func (a *nativeApp) pickHistory(h *models.NoteHistory) {
	if a.db == nil {
		return
	}
	full, err := a.db.GetNoteHistory(h.ID)
	if err != nil {
		a.historyErr = err.Error()
		return
	}
	if full == nil {
		a.historyErr = "That version is no longer on this device."
		a.loadHistory()
		return
	}
	a.historyPick = full
}

// restoreHistory writes a snapshot's title, body and notebook onto the open
// note. It refuses when the note changed after the dialog opened, and asks
// first when the editor holds a draft that a failed save never stored. The
// store keeps the text being replaced in history and writes both changes in
// one transaction, so a restore can itself be undone.
func (a *nativeApp) restoreHistory(h *models.NoteHistory) {
	if a.note == nil || h == nil || h.NoteID != a.note.ID {
		return
	}
	if a.historyBase.ID == "" {
		// Reached without the dialog: the note as it is now is the reference,
		// because nothing can have changed since.
		a.historyBase = *a.note
	}
	if a.historyChanged() {
		a.historyErr = "This note changed since this dialog opened. Nothing was restored."
		return
	}
	bodyDraft := a.dirty && a.body != a.note.Body
	titleDraft := a.dirty && a.title != a.note.Title
	if bodyDraft || titleDraft {
		a.draftRestore = h
		a.draftRestoreWhat = draftRestorePhrase(titleDraft, bodyDraft)
		a.confirmRestoreDraft = true
		// The question takes the screen: two dialogs stacked leaves the ask
		// behind the version list, where it cannot be read or answered.
		a.historyOpen = false
		return
	}
	a.applyRestore(h)
}

// draftRestorePhrase names the parts of the draft a restore would replace, so
// the question can say which changed.
func draftRestorePhrase(title, body bool) string {
	switch {
	case title && body:
		return "the title and body"
	case title:
		return "the title"
	default:
		return "the body"
	}
}

// applyRestore writes the chosen version, after every guard has passed.
func (a *nativeApp) applyRestore(h *models.NoteHistory) {
	if a.note == nil || h == nil || h.NoteID != a.note.ID || a.db == nil {
		return
	}
	cur, err := a.db.GetNote(a.note.ID)
	if err != nil || cur == nil {
		a.saveErr = "That note is no longer on this device."
		a.historyOpen = false
		return
	}
	var draft *models.Note
	if a.dirty && (a.body != cur.Body || a.title != cur.Title) {
		draft = &models.Note{Title: a.title, Body: a.body}
	}
	n := *cur
	n.Title, n.Body = h.Title, h.Body
	moved := false
	if h.ParentID != "" && h.ParentID != n.ParentID {
		if folder, err := a.db.GetFolder(h.ParentID); err == nil && folder != nil {
			n.ParentID = h.ParentID
			moved = true
		}
	}
	if err := a.svc.RestoreNoteIfUnchanged(&n, &a.historyBase, draft); err != nil {
		a.historyOpen = true
		a.historyErr = err.Error()
		return
	}
	// Include metadata changed while the restore was in flight.
	if latest, err := a.db.GetNote(n.ID); err == nil && latest != nil {
		n = *latest
	}
	a.note = &n
	// What the person now sees is the reference for the next restore.
	a.historyBase = n
	a.title, a.body = n.Title, n.Body
	a.dirty = false
	a.savedAt = time.Now()
	a.saveErr = ""
	a.paletteEntries = nil
	a.historyOpen = false
	a.historyPick = nil
	a.confirmRestoreDraft = false
	a.draftRestore = nil
	a.draftRestoreWhat = ""
	a.queueToast(ui.Toast{
		ID:      "history-restore-" + n.ID,
		Title:   "Restored version from " + historyStamp(h.CreatedTime) + ". The replaced text is in note history.",
		Type:    "success",
		Timeout: 6 * time.Second,
	})
	a.requestSync()
	a.reloadNoteTags()
	// The list follows the restore the same way it follows a save.
	if moved {
		a.reloadNotebooks()
		if a.searchApplied != "" {
			a.reloadNoteRows()
		} else {
			a.reloadNotes()
		}
		return
	}
	if a.searchApplied != "" {
		if a.reloadNoteRows() {
			a.selectedNote = a.rowOf(n.ID)
		}
	} else if i := a.rowOf(n.ID); i >= 0 {
		row := a.notes[i]
		row.Title = n.Title
		row.Excerpt = excerpt(n.Body)
		row.UpdatedTime = n.UpdatedTime
	}
}

// restoreDraftMessage words the question about an unsaved draft, naming the
// parts of it a restore would replace.
func restoreDraftMessage(name, what string) string {
	return "The editor holds unsaved changes to " + name + " that could not be saved: " + what + ". Restoring writes over them. The draft is kept in note history first."
}

// restoreDraftDialog asks before a restore writes over a draft that a failed
// save left in the editor. The draft and the parts it changed are named.
func (a *nativeApp) restoreDraftDialog(c *ui.Context, t *ui.Theme) {
	if !a.confirmRestoreDraft || a.draftRestore == nil {
		return
	}
	question := restoreDraftMessage(a.draftName(), a.draftRestoreWhat)
	choice := a.confirmDialog(c, "restore-draft", dangerTheme, &a.confirmRestoreDraft,
		"Replace the unsaved draft?",
		question,
		"Restore anyway")
	if choice != 0 && choice != 1 {
		return
	}
	h := a.draftRestore
	a.confirmRestoreDraft = false
	a.draftRestore = nil
	a.draftRestoreWhat = ""
	if choice == 1 {
		a.applyRestore(h)
	} else {
		a.historyOpen = true
	}
}

// historyDialog lists a note's saved versions newest first, and shows the
// chosen one read-only with Restore.
func (a *nativeApp) historyDialog(c *ui.Context, t *ui.Theme) {
	a.modal(c, "history", &a.historyOpen, func() {
		width, _ := c.Size()
		readWidth := min(560, width-80)
		listWidth := min(250, readWidth-120)
		ui.Text(c, "Note history").FontSize(sizeBody).Bold()
		ui.Text(c, "A copy is kept here before a save, move, delete, restore or sync changes the note. Copies stay on this device and never sync.").
			MaxWidth(readWidth).TextColor(inkSoft)
		if a.historyErr != "" {
			ui.Text(c, a.historyErr).MaxWidth(readWidth).FontSize(sizeSmall).TextColor(signalRed)
		} else if a.historyChanged() {
			ui.Text(c, "This note changed since this dialog opened.").
				MaxWidth(readWidth).FontSize(sizeSmall).TextColor(signalRed)
		}

		ui.Row(c).Width(readWidth).Gap(space3).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(listWidth).Shrink(0).Children(func() {
				if len(a.historyItems) == 0 {
					ui.Text(c, "No earlier versions yet.").FontSize(sizeSmall).TextColor(inkSoft).Padding(space2, space1)
					return
				}
				ui.Scroll(c.Key("history-list")).MaxHeight(300).Children(func() {
					ui.Column(c).Gap(0).Children(func() {
						for _, h := range a.historyItems {
							h := h
							chosen := a.historyPick != nil && a.historyPick.ID == h.ID
							row := ui.ButtonBase(c.Key(fmt.Sprintf("history:%d", h.ID))).AlignItems(ui.Center).
								Padding(space2, space2).Radius(radiusControl).Cursor(ui.CursorPointer).
								Role(ui.RoleOption).Label(historyStamp(h.CreatedTime) + " " + historyTitle(h)).
								Checked(chosen)
							if row.Clicked() {
								a.pickHistory(h)
							}
							// The same pill the note list uses, so one row of a list
							// never feels dead beside the others.
							chosenPill(row, chosen, true, row.Hovered(), row.Pressed())
							row.Children(func() {
								metaColor := inkSoft
								if chosen {
									// Secondary ink can fall below the small-text
									// floor on the chosen fill; use primary ink there.
									metaColor = inkNavy
								}
								ui.Column(c).Gap(0).Grow(1).MinWidth(0).Children(func() {
									name := ui.Text(c, historyTitle(h)).FontSize(sizeUI).
										TextColor(inkNavy).SingleLine().MinWidth(0)
									if chosen {
										name.Bold()
									}
									ui.Text(c, historyStamp(h.CreatedTime)).Font(fontMono).
										FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(metaColor).SingleLine()
									ui.Text(c, historyPreview(h)).FontSize(sizeSmall).
										TextColor(metaColor).SingleLine().MinWidth(0)
								})
							})
						}
					})
				})
			})

			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				if a.historyPick == nil {
					if len(a.historyItems) > 0 {
						ui.Text(c, "Pick a version to read it.").FontSize(sizeSmall).TextColor(inkSoft)
					}
					return
				}
				h := a.historyPick
				preview := ui.Column(c).Padding(space2, space3).Gap(space2)
				wellCard(preview)
				preview.Children(func() {
					ui.Text(c, historyStamp(h.CreatedTime)).Font(fontMono).FontFeatures("tnum").
						FontSize(sizeMonoSm).TextColor(inkSoft)
					ui.Text(c, historyTitle(h)).FontSize(sizeUI).Bold().SingleLine().MinWidth(0)
					body := historyBody(h)
					ui.Scroll(c.Key("history-body")).MaxHeight(220).Children(func() {
						ui.Text(c, body).Font(fontSans).FontSize(sizeUI).FixedLineHeight(gridLineHeight(sizeUI)).
							TextColor(inkNavy).Selectable()
					})
				})
			})
		})

		ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
			if actionButton(c, "Close").AutoFocus().Clicked() {
				a.historyOpen = false
				a.historyPick = nil
			}
			if a.historyChanged() {
				// The newer text is the one to keep: offer it instead of a
				// restore that would write over work made after this opened.
				if actionButton(c, "Show the newer versions").Clicked() {
					a.rebaseHistory()
				}
			} else if a.historyPick != nil {
				if dialogPrimary(c, "Restore this version", actionTheme).Clicked() {
					a.restoreHistory(a.historyPick)
				}
			}
		})
		if c.Shortcut(0, ui.KeyEscape) {
			a.historyOpen = false
			a.historyPick = nil
		}
	})
}
