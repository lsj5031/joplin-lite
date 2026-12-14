package main

import (
	"fmt"
	"log/slog"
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

// historyPreview is the snapshot's one-line body preview.
func historyPreview(h *models.NoteHistory) string {
	text := strings.TrimSpace(strings.ReplaceAll(h.Preview, "\n", " "))
	if text == "" {
		return "(Empty note)"
	}
	return clip(text, 60)
}

// snapshotNote keeps the version a change is about to replace. A failure is
// logged rather than shown: history is a safety net, so it must never block
// the save it protects.
func (a *nativeApp) snapshotNote(noteID, title, body, reason string) {
	if a.db == nil || noteID == "" {
		return
	}
	if err := a.db.SnapshotNote(noteID, title, body, reason); err != nil {
		slog.Warn("note history snapshot failed", "note", noteID, "reason", reason, "err", err)
	}
}

// openHistory saves the open note, then loads its snapshots newest first. The
// save keeps the version it replaces, so the text on screen is the newest
// state even when it was never written before.
func (a *nativeApp) openHistory() {
	if a.note == nil {
		return
	}
	a.flush()
	a.historyOpen = true
	a.historyPick = nil
	a.historyErr = ""
	a.loadHistory()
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

// restoreHistory writes a snapshot's title and body onto the open note. The
// text being replaced is snapshotted first, so a restore can itself be
// undone. The note is then saved like any edit and syncs the same way.
func (a *nativeApp) restoreHistory(h *models.NoteHistory) {
	if a.note == nil || h == nil || h.NoteID != a.note.ID {
		return
	}
	a.snapshotNote(a.note.ID, a.title, a.body, "restore")
	n := *a.note
	n.Title, n.Body = h.Title, h.Body
	if err := a.svc.UpdateNote(&n); err != nil {
		a.saveErr = err.Error()
		return
	}
	a.note = &n
	a.title, a.body = n.Title, n.Body
	a.dirty = false
	a.savedAt = time.Now()
	a.saveErr = ""
	a.paletteEntries = nil
	a.historyOpen = false
	a.historyPick = nil
	// The list row follows the restore the same way it follows a save.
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

// historyDialog lists a note's saved versions newest first, and shows the
// chosen one read-only with Restore.
func (a *nativeApp) historyDialog(c *ui.Context, t *ui.Theme) {
	a.modal(c, "history", &a.historyOpen, func() {
		width, _ := c.Size()
		readWidth := min(560, width-80)
		listWidth := min(250, readWidth-120)
		ui.Text(c, "Note history").FontSize(sizeBody).Bold()
		ui.Text(c, "The note is copied here before a save, a move, a delete or a sync changes it. These copies stay on this device and are not part of sync.").
			MaxWidth(readWidth).TextColor(inkSoft)
		if a.historyErr != "" {
			ui.Text(c, a.historyErr).MaxWidth(readWidth).FontSize(sizeSmall).TextColor(signalRed)
		}

		ui.Row(c).Width(readWidth).Gap(10).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(listWidth).Shrink(0).Children(func() {
				if len(a.historyItems) == 0 {
					ui.Text(c, "No earlier versions yet.").FontSize(sizeSmall).TextColor(inkSoft).Padding(8, 2)
					return
				}
				ui.Scroll(c.Key("history-list")).MaxHeight(300).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						for _, h := range a.historyItems {
							h := h
							chosen := a.historyPick != nil && a.historyPick.ID == h.ID
							row := ui.Row(c.Key(fmt.Sprintf("history:%d", h.ID))).AlignItems(ui.Center).
								Padding(6, 8).Radius(radiusControl).Cursor(ui.CursorPointer).
								Role(ui.RoleOption).Label(historyStamp(h.CreatedTime) + " " + historyTitle(h)).
								Checked(chosen)
							if chosen {
								row.Background(paperSunken).Border(1, hairline)
							}
							if row.Clicked() {
								a.pickHistory(h)
							}
							row.Children(func() {
								ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
									name := ui.Text(c, historyTitle(h)).FontSize(sizeUI).
										TextColor(inkNavy).SingleLine().MinWidth(0)
									if chosen {
										name.Bold()
									}
									ui.Text(c, historyStamp(h.CreatedTime)).Font(fontMono).
										FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(inkSoft).SingleLine()
									ui.Text(c, historyPreview(h)).FontSize(sizeSmall).
										TextColor(inkSoft).SingleLine().MinWidth(0)
								})
							})
						}
					})
				})
			})

			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				if a.historyPick == nil {
					ui.Text(c, "Pick a version to read it.").FontSize(sizeSmall).TextColor(inkSoft)
					return
				}
				h := a.historyPick
				ui.Column(c).Padding(10, 12).Gap(6).Background(paperSunken).
					Border(1, hairline).Radius(radiusControl).Children(func() {
					ui.Text(c, historyStamp(h.CreatedTime)).Font(fontMono).FontFeatures("tnum").
						FontSize(sizeMonoSm).TextColor(inkSoft)
					ui.Text(c, historyTitle(h)).FontSize(sizeUI).Bold().SingleLine().MinWidth(0)
					body := h.Body
					if strings.TrimSpace(body) == "" {
						body = "(Empty note)"
					}
					ui.Scroll(c.Key("history-body")).MaxHeight(220).Children(func() {
						ui.Text(c, body).Font(fontMono).FontSize(sizeMonoSm).LineHeight(1.45).
							TextColor(inkSoft).Selectable()
					})
				})
			})
		})

		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if actionButton(c, "Close").AutoFocus().Clicked() {
				a.historyOpen = false
				a.historyPick = nil
			}
			if a.historyPick != nil {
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
