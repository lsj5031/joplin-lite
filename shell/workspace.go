package main

import (
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
	"github.com/lsj5031/joplin-lite/service"
)

// Field Notes workspace: sage navigation beside a paper editor, with notebook
// management on demand. Shared typography and palette live in design.go.

const navRowHeight = float32(32)

const contentMeasure = float32(700)

func (a *nativeApp) contentPadding() float32 {
	if a.narrow || (a.panes.editor > 0 && a.panes.editor < 600) {
		return surfaceInsetCompact
	}
	return surfaceInsetWide
}

const minEditorWidth = float32(360)

// paneWidths are the widths available this frame. Divider preferences survive a
// smaller window, so expanding it restores the user's layout.
type paneWidths struct {
	rail, list, editor float32
}

func (a *nativeApp) fitPanes(width float32) {
	if narrow := width < narrowWidth; narrow != a.narrow {
		a.narrow = narrow
		a.paletteEntries = nil
	}
	// The cards sit inside the window's own gap, and the gaps between them are
	// the resize handles. Both are reserved before the widths split, so the
	// editor's reading measure matches the card it is drawn in.
	width -= 2 * cardGap
	room := width
	p := paneWidths{list: a.listW}
	if a.narrow {
		a.panes = paneWidths{list: width, editor: width}
		return
	}
	room -= cardGap // list divider
	if a.railOpen {
		room -= cardGap // rail divider
		p.rail = min(a.railW, room-listMinWidth-minEditorWidth)
		room -= p.rail
	}
	p.list = min(p.list, room-minEditorWidth)
	p.editor = room - p.list
	a.panes = p
}

// Announce transitions, not every frame or streaming token. Snapshot keys may
// include timestamps/revisions while the spoken text stays short and useful.
func (a *nativeApp) announceWorkspaceStatus(c *ui.Context) {
	initial := a.announcedStatus == nil
	if initial {
		a.announcedStatus = make(map[string]string)
	}
	announce := func(channel, key, text string, important bool) {
		if a.announcedStatus[channel] != key && text != "" && (!initial || important) {
			c.Announce(text)
		}
		a.announcedStatus[channel] = key
	}
	if a.saveErr != "" {
		announce("save", a.saveErr, a.statusText(), true)
	} else if !a.dirty && !a.savedAt.IsZero() {
		announce("save", a.savedAt.String(), "Note saved", false)
	}
	st := a.syncState()
	notice := syncNoticeFor(st)
	if st.Running || st.Pending {
		announce("sync", "running", "Syncing notes", false)
	} else {
		announce("sync", fmt.Sprintf("%d:%s:%s", st.Revision, st.Last, notice.Line+notice.Hint),
			strings.TrimSpace(notice.Line+". "+notice.Hint), st.Err != "")
	}
	backup, _ := a.backupStatus()
	if a.backupBusy != "" {
		backup = "Import or export in progress"
	}
	announce("backup", backup, backup, a.backupErr != "")
	announce("move", a.moveNotice, a.moveNotice, false)
}

// boolF is a bool as the 0/1 an animation moves by.
func boolF(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// view builds the workspace.
func (a *nativeApp) view(c *ui.Context) {
	defer a.metrics.observe(spanUIFrame, time.Now())
	if a.invalidate == nil {
		a.invalidate = c.Services().Invalidate
	}
	// DESIGN.md's palette and type scale, applied to every widget.
	applyPalette(a.dark)
	applyDesignPreferences(c)
	c.SetTheme(designTheme())
	// Draw popup context menus in the window so they use the same quiet menu
	// recipe as the app's own menus instead of the system's heavier panels.
	c.SetMenuPresentation(ui.PopoverMenus)
	defer a.announceWorkspaceStatus(c)
	if a.pendingOpen != "" {
		c.OpenURL(a.pendingOpen)
		a.pendingOpen = ""
	}
	t := c.Theme()
	// A rename is a text field in a sidebar row. Any surface that takes the
	// keyboard closes it first and writes the name, rather than leaving the
	// field armed behind a dialog or a menu.
	if a.inlineRenameKind != "" && (a.modalOpen() || a.anyMenuOpen()) {
		a.commitInlineRename()
	}
	// The first-run card is decided here, once, because the sync target is
	// known only after the backend has loaded its settings. A tour offer that
	// a dialog deferred is made right after it.
	a.welcomeCheck()
	a.tourOfferCheck()
	// A move reports itself and offers its undo in a toast: the supported
	// message-with-an-action, which also handles its own time, focus and
	// dismissal.
	for _, toast := range a.pendingToasts {
		c.AddToast(toast)
	}
	a.pendingToasts = a.pendingToasts[:0]

	if c.Shortcut(ui.Cmd, ui.KeyN) {
		a.newNote()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyN) {
		a.openNewNotebook()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyT) {
		a.openNewTag()
	}
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		a.focusSearch = true
		a.focusBody = false
	}
	// Cmd/Ctrl+F finds within the open note, as a document app does; the vault
	// search keeps Cmd/Ctrl+K. With no note open there is nothing to find in,
	// so the key falls back to the search field.
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		a.startFind()
	}
	if c.Shortcut(ui.Cmd, ui.KeyP) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) {
		a.openPalette()
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackslash) {
		a.railOpen = !a.railOpen
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.openSettings()
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		a.flush()
	}
	if c.Shortcut(ui.Cmd, ui.KeyE) {
		a.toggleEdit()
	}
	if c.Shortcut(0, ui.KeyF2) || (runtime.GOOS == "darwin" && !c.FocusTakesText() && c.Shortcut(0, ui.KeyEnter)) {
		a.renameSelectedRail()
	}
	if c.Shortcut(0, ui.KeyF1) || c.Shortcut(ui.Cmd, ui.KeySlash) || c.Shortcut(ui.Shift, ui.KeySlash) {
		a.openShortcuts()
	}
	if c.Shortcut(ui.Cmd, ui.KeyR) {
		a.syncNow()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyD) {
		a.setTodo(a.note != nil && a.note.IsTodo == 0)
	}
	// Delete is guarded so a text field keeps its own editing commands while
	// the user is writing; the reference dialog says so.
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyBackspace) && !c.FocusTakesText() {
		a.requestDelete()
	}
	a.historyShortcuts(c)
	if !a.searchDue.IsZero() {
		if delay := a.searchDue.Sub(c.Now()); delay > 0 {
			c.After(delay)
		} else {
			a.reloadNotes()
		}
	}
	a.tick()
	a.tickSync()

	width, _ := c.Size()
	a.fitPanes(width)
	if a.narrow && a.railOpen {
		a.railOverlay(c, t)
	}
	a.notebookDialogs(c, t)
	a.tagDialogs(c, t)
	a.settingsDialog(c, t)
	a.modal(c, "sync-details", &a.syncDetailsOpen, func() {
		st := a.syncState()
		notice := syncNoticeFor(st)
		ui.Text(c, notice.Line).FontSize(sizeBody).Bold()
		detail := notice.Hint
		if st.Err != "" && st.Kind != syncFailureAuth {
			detail = st.Err
			if st.Kind == syncFailureOffline && notice.Hint != "" {
				detail = notice.Hint + "\n\n" + detail
			}
		}
		if detail != "" {
			w, h := c.Size()
			ui.Scroll(c).Width(min(360, w-80)).MaxHeight(h / 2).Children(func() {
				ui.Text(c, detail).FontSize(sizeUI).TextColor(inkSoft).Selectable()
			})
		}
		ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
			if st.Enabled && st.Err != "" {
				if actionButton(c, "Open settings").Clicked() {
					a.syncDetailsOpen = false
					a.openSettings()
				}
				if actionButton(c, "Try again").Clicked() {
					a.syncDetailsOpen = false
					a.syncNow()
				}
			}
			if actionButton(c, "Close").AutoFocus().Clicked() {
				a.syncDetailsOpen = false
			}
		})
	})
	a.savedSearchDialog(c, t)
	a.conflictDialog(c, t)
	a.historyDialog(c, t)
	a.backupDialogs(c, t)
	a.mdImportDialog(c, t)
	a.sampleDialog(c, t)
	a.restoreDraftDialog(c, t)
	a.tourDialog(c, t)
	a.commandPalette(c, t)
	a.shortcutsDialog(c, t)

	if a.confirmDialog(c, "delete-note", dangerTheme, &a.confirmDelete, "Delete note?",
		"The note is removed from this device and the deletion is queued for the next sync. Attachments used only by this note are deleted too. There is no trash, so this cannot be undone.",
		"Delete") == 1 {
		a.deleteCapturedNote()
	}
	if !a.confirmDelete {
		a.deleteNoteID = ""
	}

	if a.confirmBulkDelete {
		choice := a.confirmDialog(c, "delete-notes", dangerTheme, &a.confirmBulkDelete, "Delete notes?",
			fmt.Sprintf("The %d selected notes are removed from this device and the deletions are queued for the next sync. Attachments used only by them are deleted too. There is no trash, so this cannot be undone.", a.bulkDeleteCount),
			"Delete notes")
		switch {
		case choice == 1:
			a.deleteCapturedSelection()
		case !a.confirmBulkDelete:
			// Closed without a choice: the ids it named are no longer needed.
			a.bulkDeleteIDs = nil
		}
	}

	if windowsChrome {
		a.windowsTitleBar(c, t)
	} else if a.narrow {
		a.topBar(c, t)
	}
	// Every pane is a card on the flat window base, with the one gap around it
	// and between its neighbours. Status strips take their measured height below them.
	mainRow := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Clip().Padding(cardGap)
	mainRow.Children(func() {
		switch {
		case !a.narrow:
			p := a.panes
			spare := p.editor - minEditorWidth
			if a.railOpen {
				a.railPane(c, t)
				a.paneSplitter(c, "rail", &a.railW, p.rail, railWidth, railMinWidth, min(railMaxWidth, p.rail+spare))
			}
			ui.Column(c.Key("list-column")).Width(p.list).Shrink(0).Gap(cardGap).Children(func() {
				if !windowsChrome {
					a.topBar(c, t)
				}
				a.notesPane(c, t)
			})
			a.paneSplitter(c, "list", &a.listW, p.list, listWidth, listMinWidth, min(listMaxWidth, p.list+spare))
			ui.Column(c.Key("editor-column")).Grow(1).MinWidth(0).Children(func() {
				a.editorPane(c, t)
			})
		default:
			// Only switching between the list and the editor crossfades the
			// panes. The first-run welcome card is a workspace of its own, so
			// it stays on screen in the single-pane layout instead of living
			// inside a hidden editor pane.
			ui.Column(c.Key("single-pane-workspace")).Fill().Children(func() {
				switch {
				case a.welcomeOpen && a.note == nil:
					pane := ui.Column(c.Key("welcome-pane")).Grow(1).MinWidth(0)
					editorCard(pane)
					pane.Padding(a.contentPadding())
					pane.Children(func() { a.welcomeCard(c, t) })
				case a.narrowEditor:
					a.editorPane(c, t)
				default:
					a.notesPane(c, t)
				}
			})
		}
	})
	if a.saveErr != "" {
		errorBanner(ui.Text(c, a.statusText()).MinHeight(28).Shrink(0).Padding(space1, space3).
			TextColor(errorInk).SingleLine().Tooltip(a.statusText()))
	}
	if line, tone := a.backupStatus(); line != "" {
		glassBanner(ui.Text(c, line).MinHeight(28).Shrink(0).Padding(space1, space3).
			TextColor(tone).SingleLine().Tooltip(line))
	}
	a.toastViewport(c)
}

// paneSplitter is the gap between two cards, which a drag moves: on hover it
// shows a short grip, as Kero's dividers do. Double-clicking resets the column
// width to its default.
func (a *nativeApp) paneSplitter(c *ui.Context, key string, w *float32, actual, def, minW, maxW float32) {
	// The drawn gap stays cardGap wide, but the grab area is 20: the column is
	// 20 wide and pulls 6 back on each side, so neither pane moves by a pixel
	// and the pointer takes the divider across the whole 20. ZIndex keeps the
	// neighbours from covering the outer 6 on each side.
	split := ui.Column(c.Key("splitter:" + key)).Width(20).MarginLeft(-6).MarginRight(-6).
		Shrink(0).ZIndex(2).
		Cursor(ui.CursorResizeColumn).Focusable().Role(ui.RoleSplitter).
		Label(map[string]string{"rail": "Notebook pane width", "list": "Note list width"}[key]).
		Description("Left and Right resize; Home resets the width")
	step := float32(10)
	if dx, _, ok := split.Dragged(); ok {
		*w = min(max(actual+dx, minW), maxW)
	}
	if split.Shortcut(0, ui.KeyLeft) {
		*w = min(max(actual-step, minW), maxW)
	}
	if split.Shortcut(0, ui.KeyRight) {
		*w = min(max(actual+step, minW), maxW)
	}
	if split.DoubleClicked() || split.Shortcut(0, ui.KeyHome) {
		*w = min(max(def, minW), maxW)
	}
	split.Range(float64(minW), float64(maxW), float64(actual)).Step(float64(step)).Value(fmt.Sprintf("%.0f DIP", actual))
	if split.Hovered() || split.Pressed() || split.FocusVisible() {
		split.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + r.W/2 - 1.5, Y: r.Y + r.H/2 - 16, W: 3, H: 32}, routeBlue.Alpha(0.75), 1.5)
		})
	}
}

// --- Chrome -----------------------------------------------------------------

// topBar is the upper chrome bar: a Kero-style 44px titlebar row aligned with
// the window traffic lights (sidebar toggle, new note, settings) and a spacious
// search field directly below it.
func (a *nativeApp) topBar(c *ui.Context, t *ui.Theme) {
	bar := c.TitleBar()
	if !a.narrow {
		leftPad := float32(12)
		if !a.railOpen && bar.Left > 0 {
			leftPad = max(12, bar.Left+6)
		}
		headerH := float32(44)
		if bar.Height > headerH {
			headerH = bar.Height
		}
		// Use the compact action row on narrow lists and at enlarged text sizes.
		compact := designPreferences.TextScale > 1.2 || a.panes.list < listWidth
		ui.Column(c).Padding(0).Gap(space1).Children(func() {
			ui.Row(c.Key("topbar-header")).Height(headerH).Padding(0, space3, 0, leftPad).Gap(space1).
				AlignItems(ui.Center).DragWindow().Children(func() {
				if !a.railOpen && bar.Left == 0 {
					brandLockup(c)
				}
				ui.Spacer(c)
				if !a.railOpen {
					if iconButton(c, "top-open-notebooks", iconSidebar, "Open notebooks", "Toggle notebooks sidebar (Cmd/Ctrl+\\)").
						KeyShortcuts(ui.Cmd, ui.KeyBackslash).Clicked() {
						a.railOpen = true
					}
				}
				a.noteToolbarActions(c, compact)
				if iconButton(c, "top-settings", iconSettings, "Settings", "Sync target, master password and clipper token (Cmd/Ctrl+,)").
					KeyShortcuts(ui.Cmd, ui.KeyComma).Clicked() {
					a.openSettings()
				}
			})
			ui.Row(c).Padding(0).Height(36).Children(func() {
				a.searchField(c, t)
			})
		})
		return
	}
	leftPad := float32(12)
	barH := topBarHeight
	if bar.Left > 0 {
		leftPad = max(12, bar.Left+8)
	}
	if bar.Height > 0 {
		barH = bar.Height
	}
	ui.Column(c).Padding(0).Gap(space1).Children(func() {
		ui.Row(c.Key("narrow-topbar")).Height(barH).Shrink(0).AlignItems(ui.Center).Gap(space3).
			Padding(0, space3, 0, leftPad).DragWindow().
			Background(glassRaisedTone).
			Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)}).Children(func() {
			if a.narrow {
				if iconButton(c, "narrow-open-notebooks", iconSidebar, "Open notebooks", "Notebooks and tags").
					KeyShortcuts(ui.Cmd, ui.KeyBackslash).Clicked() {
					a.railOpen = !a.railOpen
				}
			}
			if bar.Left == 0 {
				brandLockup(c)
			}
			ui.Spacer(c)
			a.noteToolbarActions(c, false)
			if iconButton(c, "narrow-settings", iconSettings, "Settings", "Sync target, master password and clipper token").
				KeyShortcuts(ui.Cmd, ui.KeyComma).Clicked() {
				a.openSettings()
			}
		})
		// The search field sits on its own row and spans the note-list card,
		// so its edges match the card in the narrow layout too.
		ui.Row(c.Key("narrow-search")).Padding(0, cardGap).Height(36).Children(func() {
			a.searchField(c, t)
		})
	})
}

// noteToolbarActions keeps New note primary at both widths.
func (a *nativeApp) noteToolbarActions(c *ui.Context, compact bool) {
	create := primaryAction(c.Key("top-new-note"), "").Size(28, 28).Padding(0)
	create.Children(func() { iconOnCap(c, iconPlus, 15, 0, ui.Color{}) })
	if create.Label("New note").Tooltip("Create a new note (Cmd/Ctrl+N)").KeyShortcuts(ui.Cmd, ui.KeyN).Clicked() {
		a.newNote()
	}
}

// mark is the folded-ribbon J monogram beside the Humanist wordmark.
func mark(c *ui.Context) ui.Element {
	return markSized(c, 26)
}

// brandLockup is the mark and wordmark at one size and one gap, wherever the
// brand appears: the wide top bar, the rail header and the narrow header.
func brandLockup(c *ui.Context) ui.Element {
	return ui.Row(c).Gap(space2).AlignItems(ui.Center).MinWidth(0).Shrink(1).Children(func() {
		mark(c)
		ui.Text(c, "Joplin Lite").Font(fontHeading).FontSize(sizeBrand).TextColor(inkNavy).
			SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
	})
}

// markSized draws the same monogram at a chosen width for the empty vault.
func markSized(c *ui.Context, width float32) ui.Element {
	s := width / 26
	return ui.Box(c).Size(width, 32*s).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X, r.Y
		var cap, stem, base, tailIn, tailOut ui.Path
		cap.MoveTo(x+7*s, y+3*s).LineTo(x+24*s, y+3*s).LineTo(x+17*s, y+10*s).LineTo(x+7*s, y+10*s).Close()
		stem.MoveTo(x+17*s, y+10*s).LineTo(x+24*s, y+3*s).LineTo(x+24*s, y+23*s).LineTo(x+17*s, y+23*s).Close()
		base.MoveTo(x+2*s, y+23*s).LineTo(x+24*s, y+23*s).LineTo(x+17*s, y+30*s).LineTo(x+9*s, y+30*s).Close()
		tailIn.MoveTo(x+9*s, y+16*s).LineTo(x+9*s, y+23*s).LineTo(x+2*s, y+23*s).Close()
		tailOut.MoveTo(x+2*s, y+16*s).LineTo(x+9*s, y+16*s).LineTo(x+2*s, y+23*s).Close()
		p.FillPath(&cap, routeBlue.Alpha(0.36))
		p.FillPath(&stem, routeBlue.Alpha(0.74))
		p.FillPath(&base, routeBlue)
		p.FillPath(&tailIn, routeBlue.Alpha(0.56))
		p.FillPath(&tailOut, routeBlue.Alpha(0.68))
	})
}

// chromeButton is quiet at rest, with a tonal fill on hover that settles over
// the shared interaction duration.
func chromeButton(c *ui.Context, label string) ui.Element {
	chrome := designTheme()
	chrome.Surface = ui.Transparent
	chrome.SurfaceHover = tintHover
	chrome.SurfacePressed = tintPressed
	chrome.Border = ui.Transparent
	chrome.Text = inkNavy
	chrome.TextMuted = navyText
	chrome.InverseText = inkNavy
	return underTheme(c, func() *ui.Theme { return chrome }, func() ui.Element {
		return ui.Button(c, label).Transition(motionPress).Padding(space1, space3).Radius(radiusControl)
	})
}

// searchField is the compact Liquid Glass search input, themed so its
// placeholder, caret, selection, and Kero-style focus glow read on the window
// base, with the mono kbd hint at its end.
func (a *nativeApp) searchField(c *ui.Context, t *ui.Theme) {
	field := designTheme()
	field.Text = inkNavy
	field.TextMuted = navyText
	field.Surface = ui.Transparent
	field.Accent = ui.Transparent
	field.Focus = ui.Transparent
	field.Selection = routeBlueSoft.Alpha(0.35)
	field.Border = ui.Transparent

	fill := fieldFill
	var focused bool
	// The list card has no custom border, so the search field spans the
	// card's full width and shares its lit rim edge.
	box := ui.Box(c.Key("search-field")).Height(34).Grow(2).MinWidth(180).
		Background(fill).
		Material(glass.Glass{Style: glass.Regular, Tint: fill}).Radius(12).
		FocusRingWithin(true)
	// The search field takes the list card's full width in both layouts, so
	// its edges match the card at every pane width.
	box.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(space2).Padding(0, space3).Children(func() {
			iconOnCap(c, iconSearch, 14, sizeUI, navyText)
			// The placeholder names the scope, so a scoped search cannot look
			// like it covered the whole vault.
			placeholder := "Search all notes…"
			if name, scoped := a.searchScopeName(); scoped && !a.searchAllNotes {
				placeholder = "Search in " + name + "…"
			}
			underTheme(c, func() *ui.Theme { return field }, func() ui.Element {
				in := ui.TextInput(c.Key("search"), &a.query).
					Placeholder(placeholder).
					Label("Search notes").
					KeyShortcuts(ui.Cmd, ui.KeyK).
					TextColor(inkNavy).
					SelectionColor(routeBlueSoft.Alpha(0.35)).
					Background(ui.Transparent).
					Border(0, ui.Transparent).
					FocusRing(false).
					Padding(space1, space1).
					Grow(1).MinWidth(0)

				if a.focusSearch {
					in.Focus()
					a.focusSearch = false
				}
				focused = in.Focused()
				if in.Changed() {
					if a.query == "" {
						a.reloadNotes()
					} else {
						a.searchDue = c.Now().Add(nativeSearchDelay)
						c.After(nativeSearchDelay)
					}
					// A narrowed query can drop the open note from the rows,
					// and the reload then opens the first match. That note must
					// not take the keyboard: the user is typing here, and every
					// character after the first would land in its body.
					a.focusBody = false
				}
				if in.Submitted() {
					a.reloadNotes()
				}
				if in.Focused() && len(a.notes) > 0 {
					if c.Shortcut(0, ui.KeyDown) {
						next := min(max(a.selectedNote+1, 0), len(a.notes)-1)
						if next != a.selectedNote {
							a.selectedNote = next
							a.loadNote()
							a.list.ScrollIntoView(next)
							a.focusBody = false
						}
					} else if c.Shortcut(0, ui.KeyUp) {
						prev := min(max(a.selectedNote-1, 0), len(a.notes)-1)
						if prev != a.selectedNote {
							a.selectedNote = prev
							a.loadNote()
							a.list.ScrollIntoView(prev)
							a.focusBody = false
						}
					}
				}
				return in
			})
			if a.query != "" {
				if iconButton(c, "search-clear", iconClose, "Clear search", "Clear search").Clicked() {
					a.query = ""
					a.reloadNotes()
				}
			}
			// The bookmark only earns its place once there is a query to save or
			// a saved search to apply; otherwise it opens a dead-end popover.
			if a.query != "" || len(a.savedSearches) > 0 {
				saved := iconButton(c, "saved-searches", iconBookmark, "Saved searches", "Saved searches")
				if saved.Clicked() {
					a.savedMenuOpen = !a.savedMenuOpen
				}
				a.menu(c, saved, &a.savedMenuOpen, "saved", 250, func() { a.savedSearchMenu(c, t) })
			} else if a.savedMenuOpen {
				// Its anchor is gone: a menu that comes back later without a
				// click would be a surprise.
				a.savedMenuOpen = false
			}
			// The badge hints at the search shortcut and belongs to this input.
			// It fades out of the way while the field is focused, where the user
			// is already typing, but keeps its place so nothing shifts under the
			// pointer when focus moves.
			kbd := ui.Row(c.Key("search-kbd")).Shrink(0).Height(20).Radius(radiusSmall).Border(1, outlineControl).
				Padding(0, space2).AlignItems(ui.Center).
				Label("Focus search").
				Tooltip("Search notes (Cmd/Ctrl+K)")
			kbd.Opacity(kbd.Animate("hint", boolF(!focused), motionFade.Duration))
			if focused {
				kbd.Disabled(true).DimDisabled(false)
			}
			if kbd.Pressed() {
				kbd.Background(tintPressed)
			} else if kbd.Hovered() {
				kbd.Background(tintHover)
			}
			if kbd.Clicked() {
				a.focusSearch = true
				if a.invalidate != nil {
					a.invalidate()
				}
			}
			kbd.Children(func() {
				label := "⌘K"
				if runtime.GOOS != "darwin" {
					label = "Ctrl+K"
				}
				ui.Text(c, label).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(navyText)
			})
		})
	})
	// The resting field is plain regular glass with MyGO's lit rim only; focus
	// adds one accent edge so the caret is easy to find on the glass fill.
	if focused {
		box.Border(1, routeBlue)
	}
}

// sidebarFooter is the quiet status line tucked at the bottom of the left note
// column: sync state on the left and a compact sync trigger on the right.
func (a *nativeApp) sidebarFooter(c *ui.Context, t *ui.Theme) {
	st := a.syncState()
	notice := syncNoticeFor(st)

	// Round the measured width up before it decides the layout: a sub-pixel
	// difference in text measurement must not flip the footer between one row
	// and two, or two runs of the same screen disagree.
	setupLabel := "Set up sync"
	textW, _ := c.MeasureText(0, ui.Span{Text: notice.Line, Size: sizeSmall})
	textW = float32(math.Ceil(float64(textW)))
	reserve := float32(28)
	if !st.Enabled {
		w, _ := c.MeasureText(0, ui.Span{Text: setupLabel, Size: t.FontSize})
		reserve = w + 18
	} else if st.Err != "" && !(st.Running || st.Pending) {
		w, _ := c.MeasureText(0, ui.Span{Text: "Details…", Size: t.FontSize})
		reserve = w + 18
		if st.Kind != syncFailureAuth && st.Kind != syncFailureTarget {
			reserve += 8 + 28
		}
	}
	// The state takes its own line when it and its actions cannot share the
	// pane. Both rows are laid out explicitly: MyGO measures a wrapped row as
	// one line, so the second row used to fall off the bottom of the window.
	stacked := 16+15+textW+8+reserve > a.panes.list

	status := func(grow bool) {
		row := ui.Row(c).MinWidth(0).Gap(space2).AlignItems(ui.Center)
		if grow {
			row.Grow(1)
		}
		row.Children(func() {
			dot := ui.Box(c.Key("footer-status-dot")).Size(7, 7).Radius(3.5).Shrink(0)
			dot.Background(dot.AnimateColor("state", statusDotColor(st, notice), motionFade))
			lineColor := inkSoft
			if notice.Err || strings.HasPrefix(notice.Line, "Offline") || strings.HasPrefix(notice.Line, "Sync paused") || strings.HasPrefix(notice.Line, "Dropbox is busy") {
				lineColor = errorInk
			}
			line := ui.Text(c.Key("footer-status-text"), notice.Line).FontSize(sizeSmall).TextColor(lineColor).MinWidth(0)
			if grow {
				line.Grow(1).SingleLine()
			}
			tip := notice.Line
			if notice.Hint != "" {
				dot.Label(notice.Hint).Tooltip(notice.Hint)
				tip += "\n" + notice.Hint
			}
			line.Tooltip(tip)
		})
	}
	actions := func() {
		if !st.Enabled {
			if footerAction(c, setupLabel, "Choose a sync target").Clicked() {
				a.openSettings()
			}
			return
		}
		if st.Err != "" && !(st.Running || st.Pending) {
			if footerAction(c, "Details…", "Show sync error and recovery instructions").Clicked() {
				a.syncDetailsOpen = true
			}
			if st.Kind == syncFailureAuth || st.Kind == syncFailureTarget {
				return
			}
		}
		// While a pass runs the trigger shows a busy tint and turns its icon;
		// a second press is ignored until the pass settles.
		busy := st.Running || st.Pending
		syncBtn := syncNowButton(c, busy)
		if syncBtn.KeyShortcuts(ui.Cmd, ui.KeyR).Clicked() {
			a.syncNow()
		}
	}

	if stacked {
		ui.Column(c.Key("notes-footer")).MinHeight(32).Shrink(0).Gap(space2).Padding(space1, noteListInset).
			BorderWidth(1, 0, 0, 0).BorderColor(hairline.Alpha(0.65)).Children(func() {
			status(false)
			ui.Row(c).Justify(ui.End).Gap(space2).AlignItems(ui.Center).Children(actions)
		})
		return
	}
	ui.Row(c.Key("notes-footer")).MinHeight(32).Shrink(0).AlignItems(ui.Center).Gap(space2).Padding(space1, noteListInset).
		BorderWidth(1, 0, 0, 0).BorderColor(hairline.Alpha(0.65)).Children(func() {
		status(true)
		ui.Row(c).Shrink(0).Gap(space2).AlignItems(ui.Center).Children(actions)
	})
}

// statusDotColor is the one-word state of the strip, in the service
// vocabulary: moss synced, route blue moving, amber waiting, red disrupted.
func statusDotColor(st syncSnapshot, notice syncNotice) ui.Color {
	switch {
	case !st.Enabled:
		return inkSoft
	case st.Running || st.Pending:
		return routeBlueSoft
	case notice.Err:
		return signalRedSoft
	case strings.HasPrefix(notice.Line, "Sync paused"), strings.HasPrefix(notice.Line, "Offline"):
		return amberBright
	case st.Last.IsZero():
		return navyText
	default:
		return mossBright
	}
}

// --- Rail -------------------------------------------------------------------

// chosenRail is the rail's current choice: the tag filter when one is set,
// else the notebook (or the virtual all/conflicts entries).
func (a *nativeApp) chosenRail() string {
	if a.selectedTag != "" {
		return "tag:" + a.selectedTag
	}
	return a.selectedNotebook
}

// railPane is the notebook rail: every notebook as a tree, its tags below, and
// the counts in mono at the end of each row.
func (a *nativeApp) railPane(c *ui.Context, t *ui.Theme) {
	defer a.metrics.observe(spanUIRailPane, time.Now())
	w := a.panes.rail
	if w <= 0 || a.narrow {
		w = railWidth
	}
	pane := ui.Column(c.Key("rail-pane")).Width(w)
	if a.narrow {
		pane.Grow(1)
	} else {
		pane.FillHeight().Shrink(0)
	}
	if a.narrow {
		// The drawer sits on the window edge: it shares the glass, tone and
		// edge but paints no shadow that would be clipped by the window.
		cardShell(pane)
		glassPaneSurface(pane, glassRailTone, glassRailTint)
	} else {
		railCard(pane)
	}
	// The rail marks its own choice strongly only while it holds the keyboard;
	// otherwise the open note in the list is the stronger of the two.
	a.railFocus = pane.FocusWithin()
	bar := c.TitleBar()
	headerH := float32(44)
	if bar.Height > headerH {
		headerH = bar.Height
	}
	if windowsChrome {
		headerH = 36
	}
	// The header keeps the 4px grid and symmetric air when no traffic lights
	// reserve a left inset; with window chrome it clears them on the left.
	leftPad := float32(12)
	if !a.narrow && bar.Left > 0 {
		leftPad = float32(math.Ceil(float64(max(12, bar.Left+6))/4) * 4)
	}
	pane.Children(func() {
		// On Windows the titlebar above already toggles the rail and the
		// section header below already names it, so this row would duplicate
		// both. It stays on macOS, where it carries the window mark and drag
		// area instead.
		if !a.narrow && !windowsChrome {
			ui.Row(c.Key("rail-titlebar")).Height(headerH).Padding(0, space3, 0, leftPad).AlignItems(ui.Center).DragWindow().Children(func() {
				if bar.Left == 0 {
					brandLockup(c)
				}
				ui.Spacer(c)
				if iconButton(c, "close-notebooks", iconSidebar, "Close notebooks", "Hide notebooks sidebar (Cmd/Ctrl+\\)").Clicked() {
					a.railOpen = false
				}
			})
		}
		hdr := ui.Row(c.Key("rail-header")).Padding(space1, space3, space1, space3).Gap(space1).AlignItems(ui.Center)
		hdr.Children(func() {
			label(c, "Notebooks")
			ui.Text(c, fmt.Sprintf("%d", len(a.notebooks))).Font(fontMono).FontFeatures("tnum").
				FontSize(sizeMonoSm).TextColor(inkSoft)
			ui.Spacer(c)
			if iconButton(c, "new-notebook", iconPlus, "New notebook", "New notebook").
				KeyShortcuts(ui.Cmd|ui.Shift, ui.KeyN).Clicked() {
				a.openNewNotebook()
			}
			// Rename and delete stay on the row's context menu, double click
			// and F2; a header ⋯ that came and went duplicated those paths and
			// shifted the + button as the selection changed.
			if a.narrow {
				if iconButton(c, "close-notebooks", iconClose, "Close notebooks", "Close").Clicked() {
					a.railOpen = false
				}
			}
		})
		ui.Column(c.Key("rail-body")).Grow(1).MinHeight(0).Children(func() {
			ui.Scroll(c.Key("rail-scroll")).TrackScroll(&a.railScroll).Grow(1).Scrollbars(false).Children(func() {
				ui.Column(c).Gap(0).Padding(space1, space2, space1, space2).Children(func() {
					a.notebookSection(c, t)
					// Tags follow the notebook tree instead of being pinned to the
					// bottom of a growing pane, so a short tree does not open a
					// hollow middle between two sections that belong together.
					// The quiet Tags heading separates the two groups; no drawn
					// hairline is needed between them.
					ui.Box(c).Height(12)
					ui.Row(c).Padding(space2, space1, space2, space1).Gap(space1).AlignItems(ui.Center).Children(func() {
						label(c, "Tags")
						ui.Spacer(c)
						if iconButton(c, "new-tag", iconPlus, "New tag", "New tag").
							KeyShortcuts(ui.Cmd|ui.Shift, ui.KeyT).Clicked() {
							a.openNewTag()
						}
						// Rename, delete and clearing the filter live on the tag rows
						// themselves, where the pointer already is.
					})
					a.tagList(c, t)
				})
			})
			if !a.railMeasured || a.railScroll.MaxY > 0 {
				listEdgeFade(c, "rail-edge", railSurface())
			}
			a.railMeasured = true
		})
	})
}

// notebookRows is the notebook tree: one 32px row per notebook, indented by
// depth with a hairline spine, chosen in accent, dragging a note onto a row
// moving it there.
func (a *nativeApp) notebookSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(0).Role(ui.RoleTree).Label("Notebooks").Children(func() {
		a.railRow(c, t, "all", "", "All notes", "", -1, 0)
		// Zero conflicts are not news: the row appears when one does, so
		// its amber count reads as a signal rather than permanent noise.
		if a.conflictCount > 0 || a.selectedNotebook == conflictsRail {
			a.railRow(c, t, "conflicts", conflictsRail, "Conflicts", "", a.conflictCount, 0)
		}
		a.notebookOutline(c, t)
	})
}

// notebookOutline is the notebook tree on MyGO's Outline: opening, the
// choice, Up/Down to move and Left/Right to close and open come from mygo,
// with the tree's accessible nesting. The prefix draws the rail's indent and
// spine, and each row keeps the rail's look and actions.
func (a *nativeApp) notebookOutline(c *ui.Context, t *ui.Theme) {
	byID := make(map[string]*models.Folder, len(a.notebooks))
	for _, nb := range a.notebooks {
		byID[nb.ID] = nb
	}
	roots := make([]string, 0, len(a.notebookTree))
	for _, nb := range a.notebookTree {
		roots = append(roots, nb.ID)
	}
	children := func(id string) []string {
		nb := byID[id]
		if nb == nil || len(nb.Children) == 0 {
			return nil
		}
		ids := make([]string, len(nb.Children))
		for i, child := range nb.Children {
			ids[i] = child.ID
		}
		return ids
	}
	// Every notebook starts open, as the hand-built tree showed it; a notebook
	// that first loads joins the open set.
	if a.railOpenSeen == nil {
		a.railOpenSeen = make(map[string]bool, len(byID))
	}
	for id := range byID {
		if !a.railOpenSeen[id] {
			a.railOpenSeen[id] = true
			a.railOutline.Open.Add(id)
		}
	}
	// Open the branches above the notebook chosen, so its row shows instead
	// of falling back to the first row of a closed tree.
	if a.selectedNotebook != "" && a.selectedNotebook != conflictsRail {
		for id, steps := a.selectedNotebook, 0; id != "" && steps < 64; steps++ {
			nb := byID[id]
			if nb == nil || nb.ParentID == "" {
				break
			}
			a.railOutline.Open.Add(nb.ParentID)
			id = nb.ParentID
		}
	}
	// The outline's choice starts on the notebook chosen, so Enter reaches the
	// right row, and follows it when it changes elsewhere. Between changes the
	// arrows move the choice freely, so Enter can choose the row they reach.
	if a.railChoiceID != a.selectedNotebook {
		a.railChoiceID = a.selectedNotebook
		a.railRowSel = -1
		if a.selectedNotebook != "" && a.selectedNotebook != conflictsRail {
			a.railRowSel = a.railRowOf(roots, byID)
		}
	}
	// Enter needs a chosen row to report a submit, so the first notebook is
	// chosen when none is, as All notes leaves the tree.
	if rows := a.railOutline.Rows(); rows > 0 && (a.railRowSel < 0 || a.railRowSel >= rows) {
		a.railRowSel = 0
	}
	a.railOutline.List.Selected = &a.railRowSel
	// The rows draw their own chosen fill and hover tint; the outline's outer
	// row wrapper stays transparent under the list theme so no second band is
	// painted behind the row (the same contract as the note list).
	a.railOutline.List.KeepAccent = true
	// The outline walks the tree again only when it or the open branches
	// change, instead of every frame.
	a.railOutline.Generation = a.railGeneration
	a.railOutline.Prefix = func(r ui.OutlineRow) { a.railOutlinePrefix(c, r) }
	out := underTheme(c, listTheme, func() ui.Element {
		return ui.Outline(c, &a.railOutline, roots, children, func(id string) {
			a.notebookOutlineRow(c, t, byID[id])
		})
	})
	// Enter submits the row chosen; a row click chooses its notebook itself.
	// The arrow keys only browse the tree, so they never close a narrow
	// drawer or change which notebook is open.
	chosen := a.railRowSel
	if out.Submitted() {
		if chosen >= 0 && chosen < a.railOutline.Rows() {
			if nb := byID[a.railOutline.Item(chosen)]; nb != nil && nb.ID != a.selectedNotebook {
				a.chooseNotebookRail(nb.ID)
			}
		}
	}
}

func (a *nativeApp) noteVisible() bool {
	return a.note != nil && (!a.narrow || a.narrowEditor)
}

// startFind opens the note's find bar. With no note on screen it focuses the
// vault search instead.
func (a *nativeApp) startFind() {
	if !a.noteVisible() {
		a.focusSearch = true
		a.focusBody = false
		return
	}
	a.findOpen = true
}

// railRowOf returns the row the notebook chosen shows, after its branches were
// opened: the walk the outline makes, counted here because the rows of this
// frame are built after the choice is set.
func (a *nativeApp) railRowOf(roots []string, byID map[string]*models.Folder) int {
	for i, id := range a.railVisibleRows(roots, byID) {
		if id == a.selectedNotebook {
			return i
		}
	}
	return -1
}

// railVisibleRows lists the notebooks the outline shows, in its order.
func (a *nativeApp) railVisibleRows(roots []string, byID map[string]*models.Folder) []string {
	var rows []string
	var walk func(ids []string)
	walk = func(ids []string) {
		for _, id := range ids {
			rows = append(rows, id)
			nb := byID[id]
			if nb == nil || len(nb.Children) == 0 || !a.railOutline.Open.Has(id) {
				continue
			}
			kids := make([]string, len(nb.Children))
			for i, child := range nb.Children {
				kids[i] = child.ID
			}
			walk(kids)
		}
	}
	walk(roots)
	return rows
}

// railOutlinePrefix draws a row's indent, hairline spine and arrow, in the
// place of mygo's own indentation.
func (a *nativeApp) railOutlinePrefix(c *ui.Context, r ui.OutlineRow) {
	indent := float32(min(r.Depth, 6)) * 12
	box := ui.Row(c).Width(indent + 20).Height(navRowHeight).Shrink(0).AlignItems(ui.Center)
	if r.Depth > 0 {
		box.Draw(func(p *ui.Painter, rect ui.Rect) {
			x := rect.X + indent - 4
			p.Line(x, rect.Y, x, rect.Y+rect.H, 1, hairline)
		})
	}
	// The indent gutter is part of the row, as it was before the outline: a
	// click there chooses the notebook, and a double click renames it. It
	// takes the row's whole height, so a click near its edge still lands in
	// it. The row brings its own notebook: an outline builds the rows in
	// view, and a focused row out of order, so a count of the rows built
	// cannot say which notebook a row is.
	item, _ := r.Item.(string)
	box.Children(func() {
		gutter := ui.Box(c).Width(indent).Height(navRowHeight).Shrink(0)
		if item != "" {
			if gutter.DoubleClicked() {
				a.chooseNotebookRail(item)
				if nb := a.notebookByID(item); nb != nil {
					a.startInlineRename("notebook", item, nb.Title)
				}
			} else if gutter.Clicked() {
				a.chooseNotebookRail(item)
			}
		}
		arrow := r.Arrow().Size(16, 16).Center()
		if !r.Branch {
			return
		}
		arrow.Draw(func(p *ui.Painter, rect ui.Rect) {
			cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
			var path ui.Path
			if r.Open {
				path.MoveTo(cx-3.5, cy-1.5).LineTo(cx+3.5, cy-1.5).LineTo(cx, cy+3)
			} else {
				path.MoveTo(cx-1.5, cy-3.5).LineTo(cx+3, cy).LineTo(cx-1.5, cy+3.5)
			}
			path.Close()
			p.FillPath(&path, inkSoft)
		})
	})
}

// chooseNotebookRail selects a notebook from the outline row the user chose.
func (a *nativeApp) chooseNotebookRail(id string) {
	a.searchAllNotes = false
	a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
	a.reloadNotes()
	if a.narrow {
		a.railOpen = false
	}
}

// notebookOutlineRow builds one notebook's content inside its outline row.
func (a *nativeApp) notebookOutlineRow(c *ui.Context, t *ui.Theme, nb *models.Folder) {
	if nb == nil {
		return
	}
	id := nb.ID
	chosen := a.chosenRail() == id
	renaming := a.inlineRenameKind == "notebook" && a.inlineRenameID == id
	row := ui.Row(c.Key("rail-item:" + id)).Height(navRowHeight).Grow(1).MinWidth(0).
		Radius(radiusControl).AlignItems(ui.Center).Gap(space2).
		PaddingStart(railChoiceInset).PaddingEnd(railChoiceInset).TextColor(inkNavy)
	hover := row.Animate("hover", boolF(row.Hovered()), motionHover.Duration)
	dropping := false
	if !renaming {
		drag, over := ui.DragOver[noteDrag](row)
		dropping = over && drag.commonParent != id
		if drag, ok := ui.Drop[noteDrag](row); ok && drag.commonParent != id {
			a.moveNotes(drag.ids, id)
		}
	}
	if dropping {
		row.Background(routeBlue.Alpha(0.20)).
			Material(glass.Glass{Style: glass.Regular, Tint: glassTint(routeBlue)})
		// MyGO draws its row copy above all window layers, with the press as
		// its hotspot. Leave a note row's height clear for off-center presses.
		ui.Overlay(c, func() {
			ui.Text(c.Key("drop:"+id), "Move to “"+nb.Title+"”").
				AttachTo(row, ui.AnchorBottomStart, ui.AnchorTopStart).Margin(rowHeight+4, 0, 0, 0).
				MaxWidth(row.Bounds().W).Padding(space1, space2).Radius(radiusControl).
				Background(glassRaisedTone).Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)}).
				TextColor(routeBlueDeep).FontSize(sizeUI).
				IgnoreInput(true)
		})
	} else {
		chosenPill(row, chosen, a.railFocus, hover > 0.002, false)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("New note here").Chosen() {
			a.chosenNotebookForMenu(id)
			a.newNote()
		}
		if m.Item("New sub-notebook…").Chosen() {
			a.chosenNotebookForMenu(id)
			a.openNewNotebook()
		}
		if m.Item("Rename notebook…").Chosen() {
			a.chosenNotebookForMenu(id)
			a.openRenameNotebook()
		}
		m.Separator()
		if m.Item("Delete notebook…").Chosen() {
			a.chosenNotebookForMenu(id)
			a.confirmDeleteNotebook = true
		}
	})
	if !renaming {
		row.Label(nb.Title).Tooltip(nb.Title).Focusable()
		// The row takes the click itself, as the hand-built rail's did: the
		// outline's list still moves its choice with the keys and Enter.
		if row.Clicked() {
			a.chooseNotebookRail(id)
		}
		if row.DoubleClicked() {
			a.chooseNotebookRail(id)
			a.startInlineRename("notebook", id, nb.Title)
		}
	}
	row.Children(func() {
		if dropping {
			return
		}
		iconColor := inkSoft
		if chosen {
			iconColor = inkNavy
		}
		iconOnCap(c, iconFolder, 13, sizeUI, iconColor)
		if renaming {
			in := faceInput(c, "inline-rename:notebook:"+id, &a.inlineRenameTitle).
				Label("Inline rename").
				FontSize(sizeUI).
				Padding(2, 6).
				Grow(1).
				AutoFocus()
			if a.inlineRenameFocus {
				in.Focus()
				a.inlineRenameFocus = false
			}
			if in.Submitted() {
				a.commitInlineRename()
			} else if c.Shortcut(0, ui.KeyEscape) {
				a.cancelInlineRename()
			} else if in.FocusLeft() {
				// A click elsewhere keeps the name instead of dropping it.
				a.commitInlineRename()
			}
			return
		}
		name := ui.Text(c, nb.Title).FontSize(sizeUI).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if chosen && a.railFocus {
			name.Bold()
		}
		// A double click on the name renames in place, as the hand-built
		// row's did; the outline still chooses the row for the first click.

		if nb.NoteCount > 0 {
			ui.Text(c, fmt.Sprintf("%d", nb.NoteCount)).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(inkSoft)
		}
	})
}

// chosenNotebookForMenu makes a row's not-yet-chosen notebook the target of
// a context-menu action, as the hand-built row did.
func (a *nativeApp) chosenNotebookForMenu(id string) {
	a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
	a.reloadNotes()
}

// tagRows lists the tags, chosen the same way; the list is capped so many tags
// cannot take the rail over.
func (a *nativeApp) tagList(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(0).Role(ui.RoleTree).Label("Tags").Children(func() {
		if len(a.tags) == 0 {
			ui.Text(c, "No tags yet").FontSize(sizeLabel).TextColor(inkSoft).Padding(space1, space2)
			return
		}
		for _, tag := range a.tags {
			a.railRow(c, t, "tag:"+tag.ID, "tag:"+tag.ID, tag.Title, "#", -1, 0)
		}
	})
}

// railRow is one row of the rail. id is what choosing it selects ("" for All
// notes); count is drawn in mono at its end.
func (a *nativeApp) railRow(c *ui.Context, t *ui.Theme, key, id, text, flag string, count, depth int) {
	chosen := a.chosenRail() == id || (id == "" && key == "all" && a.chosenRail() == "")
	isTag := strings.HasPrefix(key, "tag:")
	tagID := strings.TrimPrefix(key, "tag:")
	isNotebook := id != "" && id != conflictsRail && !isTag
	renaming := (isNotebook && a.inlineRenameKind == "notebook" && a.inlineRenameID == id) ||
		(isTag && a.inlineRenameKind == "tag" && a.inlineRenameID == tagID)

	row := ui.Row(c.Key("rail:" + key)).Height(navRowHeight).MinHeight(navRowHeight).
		Radius(radiusControl).AlignItems(ui.Center).Gap(space2).Shrink(0).
		PaddingStart(railChoiceInset + float32(min(depth, 6))*12).PaddingEnd(railChoiceInset).
		Role(ui.RoleTreeItem).Level(depth + 1).Selected(chosen).TextColor(inkNavy)
	hover := row.Animate("hover", boolF(row.Hovered()), motionHover.Duration)
	dropping := false
	if isNotebook && !renaming {
		drag, over := ui.DragOver[noteDrag](row)
		dropping = over && drag.commonParent != id
		if drag, ok := ui.Drop[noteDrag](row); ok && drag.commonParent != id {
			a.moveNotes(drag.ids, id)
		}
	}

	if depth > 0 {
		// The tree's hairline spine.
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			x := r.X + float32(min(depth, 6))*12 - 4
			p.Line(x, r.Y, x, r.Y+r.H, 1, hairline)
		})
	}
	if dropping {
		row.Background(routeBlue.Alpha(0.20)).
			Material(glass.Glass{Style: glass.Regular, Tint: glassTint(routeBlue)})
		// MyGO draws its row copy above all window layers, with the press as
		// its hotspot. Leave a note row's height clear for off-center presses.
		ui.Overlay(c, func() {
			ui.Text(c.Key("drop:"+id), "Move to “"+text+"”").
				AttachTo(row, ui.AnchorBottomStart, ui.AnchorTopStart).Margin(rowHeight+4, 0, 0, 0).
				MaxWidth(row.Bounds().W).Padding(space1, space2).Radius(radiusControl).
				Background(glassRaisedTone).Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)}).
				TextColor(routeBlueDeep).FontSize(sizeUI).
				IgnoreInput(true)
		})
	} else {
		chosenPill(row, chosen, a.railFocus, hover > 0.002, false)
	}
	if isNotebook {
		row.ContextMenu(func(m *ui.Menu) {
			if m.Item("New note here").Chosen() {
				a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
				a.reloadNotes()
				a.newNote()
			}
			if m.Item("New sub-notebook…").Chosen() {
				a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
				a.reloadNotes()
				a.openNewNotebook()
			}
			if m.Item("Rename notebook…").Chosen() {
				a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
				a.reloadNotes()
				a.openRenameNotebook()
			}
			m.Separator()
			if m.Item("Delete notebook…").Chosen() {
				a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
				a.reloadNotes()
				a.confirmDeleteNotebook = true
			}
		})
	} else if isTag && tagID != "" {
		row.ContextMenu(func(m *ui.Menu) {
			if m.Item("Rename tag…").Chosen() {
				a.selectedNotebook, a.selectedTag, a.selectedID = "", tagID, ""
				a.reloadNotes()
				a.openRenameTag()
			}
			if a.selectedTag == tagID {
				if m.Item("Clear tag filter").Chosen() {
					a.selectedTag, a.selectedID = "", ""
					a.reloadNotes()
				}
			}
			m.Separator()
			if m.Item("Delete tag…").Chosen() {
				a.selectedNotebook, a.selectedTag, a.selectedID = "", tagID, ""
				a.reloadNotes()
				a.confirmDeleteTag = true
			}
		})
	}
	if !renaming {
		row.Label(text).Focusable()
	}
	doubleClicked := !renaming && row.DoubleClicked()
	clicked := !renaming && row.Clicked()
	row.Children(func() {
		if dropping {
			return // the outlined row holds the copy; its destination is named below
		}
		var rowIcon *ui.SVG
		switch {
		case key == "all":
			rowIcon = iconNotes
		case key == "conflicts":
			rowIcon = iconAlert
		case flag == "#":
			// The # below names the row; a tag icon as well would say it
			// twice.
			rowIcon = nil
		default:
			rowIcon = iconFolder
		}
		iconColor := inkSoft
		if key == "conflicts" && count > 0 {
			iconColor = signalRed
		} else if chosen {
			iconColor = inkNavy
		}
		if rowIcon != nil {
			iconOnCap(c, rowIcon, 13, sizeUI, iconColor)
		}
		if renaming {
			in := faceInput(c, "inline-rename:"+key, &a.inlineRenameTitle).
				Label("Inline rename").
				FontSize(sizeUI).
				Padding(2, 6).
				Grow(1).
				AutoFocus()
			if a.inlineRenameFocus {
				in.Focus()
				a.inlineRenameFocus = false
			}
			if in.Submitted() {
				a.commitInlineRename()
			} else if c.Shortcut(0, ui.KeyEscape) {
				a.cancelInlineRename()
			} else if in.FocusLeft() {
				// A click elsewhere keeps the name instead of dropping it.
				a.commitInlineRename()
			}
			return
		}
		if flag == "#" {
			// The # shares the icon column of All notes and Conflicts, so
			// every non-tree rail label starts on one left edge.
			slot := ui.Row(c.Key("rail-flag")).Width(13).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
			slot.Children(func() {
				ui.Text(c, "#").FontSize(sizeSmall).TextColor(inkSoft)
			})
		}
		name := ui.Text(c, text).FontSize(sizeUI).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if chosen && a.railFocus {
			name.Bold()
		}
		if count > 0 {
			countColor := inkSoft
			if key == "conflicts" {
				countColor = signalRed
			}
			ui.Text(c, fmt.Sprintf("%d", count)).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(countColor)
		}
	})
	if doubleClicked {
		// Double click renames a row, except on the chosen tag, where the
		// click that follows clears the filter: renaming the row under the
		// pointer is not what a second click on a filter means. Rename stays
		// on the context menu and F2.
		if isTag && tagID != "" && a.selectedTag == tagID {
			return
		}
		if isNotebook {
			a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
			a.reloadNotes()
			a.startInlineRename("notebook", id, text)
			return
		} else if isTag && tagID != "" {
			a.selectedNotebook, a.selectedTag, a.selectedID = "", tagID, ""
			a.reloadNotes()
			a.startInlineRename("tag", tagID, text)
			return
		}
	}
	if clicked {
		a.searchAllNotes = false
		switch {
		case key == "conflicts":
			a.selectedTag, a.selectedNotebook, a.selectedID = "", conflictsRail, ""
		case key == "all":
			a.selectedTag, a.selectedNotebook, a.selectedID = "", "", ""
		case strings.HasPrefix(key, "tag:"):
			// Clicking the chosen tag again clears the filter, as a second
			// click on a filter chip would.
			if a.selectedTag == id[len("tag:"):] {
				a.selectedTag, a.selectedID = "", ""
			} else {
				a.selectedNotebook, a.selectedTag, a.selectedID = "", id[len("tag:"):], ""
			}
		default:
			a.selectedTag, a.selectedNotebook, a.selectedID = "", id, ""
		}
		a.reloadNotes()
		if a.narrow {
			a.railOpen = false
		}
	}
}

// A drag keeps stable IDs even if a sync refresh reorders the list. A mixed
// selection has no common parent, so any notebook can receive part of it.
type noteDrag struct {
	ids          []string
	commonParent string
}

// railOverlay is the slide-over the rail becomes below the breakpoint.
func (a *nativeApp) railOverlay(c *ui.Context, t *ui.Theme) {
	ui.DialogBase(c.Key("notebook-drawer"), &a.railOpen, func(back, panel ui.Element) {
		back.Key("rail-drawer-scrim")
		v := panel.Keyframes("slide", []ui.Keyframe{
			{At: 0, Value: 0},
			{At: 220 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
		})
		// The panel covers only the workspace below the whole narrow top bar:
		// the window controls, title row and search field stay visible and
		// usable. The drawer then sits on the main-row card gap like the list
		// card behind it, so its top edge lines up with that card.
		barH := topBarHeight
		if h := c.TitleBar().Height; h > 0 {
			barH = h
		}
		top := barH + space1 + 36
		veil := scrim.Alpha(float32(scrim.A) / 255 * 0.8 * v)
		// The scrim sits below the narrow top bar, so the window controls,
		// search and drawer stay on one clean top edge.
		back.Absolute().Left(0).Top(top).Right(0).Bottom(0).
			Background(veil)
		panel.Absolute().Left(0).Top(top).Right(0).Bottom(0).
			Background(ui.Transparent).Radius(0)
		panel.Children(func() {
			ui.Row(c.Key("rail-drawer-panel")).Fill().AlignItems(ui.Stretch).Padding(cardGap).Children(func() {
				rail := ui.Column(c.Key("rail-drawer")).Width(railWidth).FillHeight().Shrink(0).
					Translate((v-1)*railWidth, 0)
				rail.Children(func() {
					a.railPane(c, t)
				})
				// The rest of the window is the way out, as a dialog's backdrop.
				outside := ui.Box(c.Key("rail-drawer-outside")).Grow(1).Label("Close the notebook drawer")
				if outside.Clicked() {
					a.railOpen = false
				}
			})
		})
	})
}

// --- Note list --------------------------------------------------------------

// notesPane is the middle pane: the list's toolbar, the bulk-action bar while
// rows are chosen, and the rows themselves.
func (a *nativeApp) notesPane(c *ui.Context, t *ui.Theme) {
	defer a.metrics.observe(spanUINotesPane, time.Now())
	width := a.panes.list
	if width <= 0 {
		width = listWidth
	}
	if a.narrow {
		width = 0
	}
	pane := ui.Column(c.Key("notes-pane")).Grow(1).MinHeight(0)
	listCard(pane)
	if a.narrow {
		pane.Transition(paneFade(c))
	}
	if width > 0 {
		pane.Width(width)
	} else {
		pane.Grow(1)
	}
	if files := pane.DroppedFiles(); len(files) > 0 {
		a.attachDroppedFiles(files)
	}
	dropOver := pane.FileDragOver()
	if dropOver {
		pane.Border(2, routeBlue)
	}
	pane.Children(func() {
		if dropOver {
			ui.Row(c).Padding(space1, space3).Children(func() {
				ui.Text(c, "Drop files to attach to the open note").FontSize(sizeSmall).TextColor(routeBlue)
			})
		}
		ui.Row(c.Key("notes-header")).Padding(space1, noteListInset, space1, noteListInset).Gap(space2).AlignItems(ui.Center).Children(func() {
			a.historyButtons(c)
			name, scoped := a.searchScopeName()
			if a.searchApplied != "" && scoped {
				text, hint := name+" only", "Search all notes instead"
				if a.searchAllNotes {
					text, hint = "All notes", "Search only "+name
				}
				chip := ui.ButtonBase(c.Key("search-scope")).Padding(space1, space2).MinWidth(0).Shrink(1).
					Tooltip(hint).Label("Search scope: " + text + ". " + hint)
				chip.Children(func() { ui.Text(c, text).FontSize(sizeSmall).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1) })
				if chip.Clicked() {
					a.searchAllNotes = !a.searchAllNotes
					a.reloadNotes()
				}
				ui.Text(c, fmtCount(len(a.notes), a.hasMore)).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).TextColor(inkSoft)
				ui.Spacer(c)
				return
			}
			// The count is a muted suffix of the title rather than a number
			// floating beside it: "Field Notes 44" reads as one label, and the
			// header keeps a single line whatever the scope is called.
			ui.RichText(c,
				ui.Span{Text: a.listTitle(), Weight: 600, Color: inkSoft},
				ui.Span{Text: "  " + fmtCount(len(a.notes), a.hasMore), Color: inkSoft},
			).FontSize(sizeSmall).SingleLine().MinWidth(0).Shrink(1).
				Label(a.listTitle() + ", " + fmtCount(len(a.notes), a.hasMore) + " notes").
				Tooltip(a.listTitle() + " · " + fmtCount(len(a.notes), a.hasMore) + " notes")
			ui.Spacer(c)
			// Sort is rare on the way to a note: it sits one click away in the
			// list's overflow menu instead of holding a permanent icon slot.
			options := iconButton(c, "list-options", iconMore, "List options", "Sort by and list options")
			if options.Clicked() {
				a.sortOpen = !a.sortOpen
			}
			choiceMenu(c, options, &a.sortOpen, "list-options", "List options", 220, func(opening bool) { a.sortMenu(c, opening) })
		})
		if n := a.selection.Len(); n > 1 {
			ui.Row(c).Key("bulk-bar").Padding(space1, noteListInset, space1, noteListInset).Gap(space1).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d selected", n)).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).
					TextColor(violet).Grow(1)
				move := iconButton(c, "bulk-move-button", iconMove, "Move selected notes", "Move selected notes…")
				if move.Clicked() {
					a.moveFilter = ""
					a.bulkMoveOpen = !a.bulkMoveOpen
				}
				a.menu(c, move, &a.bulkMoveOpen, "bulk-move", 240, func() { a.bulkMoveMenu(c, t) })
				deleteBtn := iconButton(c, "bulk-delete-button", iconTrash, "Delete selected notes", "Delete selected notes…")
				if deleteBtn.Clicked() {
					a.openBulkDelete()
				}
				clear := iconButton(c, "bulk-clear", iconClose, "Clear selection", "Clear selection")
				if clear.Clicked() {
					a.selection.Clear()
				}
			})
		}
		ui.Column(c.Key("list-scroll")).Grow(1).MinHeight(0).Children(func() {
			a.noteRows(c, t)
			// A list that fits shows no fade: the fade says there is more
			// below, so it waits for content that overflows. The container
			// knows how far its content reaches only after its first layout,
			// so the first frame keeps the fade for a list with rows.
			if len(a.notes) > 0 && (!a.listMeasured || a.listScroll.MaxY > 0) {
				listEdgeFade(c, "list-edge", listSurface())
			}
			a.listMeasured = true
		})
		a.sidebarFooter(c, t)
	})
}

// historyButtons walk the visited notes. They appear only once the history has
// somewhere to go, so ordinary browsing keeps the header to its title and sort.
func (a *nativeApp) historyButtons(c *ui.Context) {
	if len(a.history) <= 1 {
		return
	}
	// A spent arrow keeps its shape at a quiet ink instead of fading out: the
	// pair stays legible, and it is clear which way there is to go.
	canBack := a.histPos > 0
	backInk, backTip := inkNavy, historyHint(false)
	if !canBack {
		backInk, backTip = hairlineStrong, "Nothing older to go back to"
	}
	back := iconButtonInk(c, "history-back", iconChevronLeft, backInk, "Back", backTip)
	if canBack {
		if back.Clicked() {
			a.goHistory(-1)
		}
	} else {
		back.Disabled(true)
	}
	canForward := a.histPos < len(a.history)-1
	forwardInk, forwardTip := inkNavy, historyHint(true)
	if !canForward {
		forwardInk, forwardTip = hairlineStrong, "Nothing newer to go forward to"
	}
	forward := iconButtonInk(c, "history-forward", iconChevronRight, forwardInk, "Forward", forwardTip)
	if canForward {
		if forward.Clicked() {
			a.goHistory(1)
		}
	} else {
		forward.Disabled(true)
	}
}

// listTitle is the heading of the note list: the notebook, tag or virtual
// folder the rows come from.
func (a *nativeApp) listTitle() string {
	switch {
	case a.selectedNotebook == conflictsRail:
		return "Conflicts"
	case a.selectedTag != "":
		if tag := a.tagByID(a.selectedTag); tag != nil {
			return "# " + tag.Title
		}
	case a.selectedNotebook != "":
		if nb := a.notebookByID(a.selectedNotebook); nb != nil {
			return nb.Title
		}
	}
	if a.searchApplied != "" {
		// Name the query, not just the mode: the header says what the rows
		// below it are an answer to.
		return "Search “" + clip(a.searchApplied, 22) + "”"
	}
	return "All notes"
}

// noteRows is the list itself: a virtualized ListState whose row is the
// timetable row of DESIGN.md — hairline ruled, a flag column, a title and meta
// stack, and the updated time in mono at the end.
func (a *nativeApp) noteRows(c *ui.Context, t *ui.Theme) {
	if len(a.notes) == 0 {
		a.emptyList(c, t)
		return
	}
	// The toolkit's list keeps a choice by key when rows move under it, so a
	// note that lands at the index the open note just left would keep the
	// pill on a note that is not in the editor. Correct a wrong row; a list
	// with no choice is left to make one, as clicking a row to open it does.
	if a.selectedNote >= 0 && a.selectedNote < len(a.notes) && a.notes[a.selectedNote].ID != a.selectedID {
		a.selectedNote = a.rowOf(a.selectedID)
	}
	a.list.Selected = &a.selectedNote
	a.list.Selection = &a.selection
	a.list.Key = func(i int) any {
		if i < 0 || i >= len(a.notes) {
			return i
		}
		return a.notes[i].ID
	}
	a.list.Label = func(i int) string {
		if i < 0 || i >= len(a.notes) {
			return ""
		}
		return noteRowTitle(a.notes[i])
	}
	a.list.DragRows = nil
	if a.railOpen && !a.narrow {
		notes := a.notes
		a.list.DragRows = func(rows []int) any {
			drag := noteDrag{ids: make([]string, 0, len(rows)), commonParent: notes[rows[0]].ParentID}
			for _, i := range rows {
				note := notes[i]
				drag.ids = append(drag.ids, note.ID)
				if note.ParentID != drag.commonParent {
					drag.commonParent = ""
				}
			}
			return drag
		}
	}
	// Infinite scroll: load the next page two screens before the end, so the
	// new rows are in before the user reaches the bottom, and keep filling
	// when the loaded rows do not fill the viewport yet. The reload frame
	// only asks for the following frame: the list's overflow is known after
	// layout, not while the view is built.
	if a.hasMore && a.cursor != "" {
		a.list.NearEnd = loadMoreNearRows(a.listScroll.ViewH)
		a.list.EndReached = func(int) {
			a.loadMore(c.Now())
		}
		if a.listCheckPending {
			a.listCheckPending = false
			c.Invalidate()
		} else if a.listScroll.MaxY <= 0 {
			if a.loadMore(c.Now()) && a.hasMore && a.cursor != "" {
				c.Invalidate()
			}
		}
	} else {
		a.list.EndReached = nil
	}
	var postListAction func()
	// The list chooses rows with the theme's accent, so it is built under the
	// row theme: a violet tint, not a solid fill (DESIGN.md's chosen row).
	list := underTheme(c, listTheme, func() ui.Element {
		return ui.List(c.Key("note-list"), &a.list, len(a.notes), func(i int) {
			if i >= 0 && i < len(a.notes) {
				a.noteRow(c, t, i, &postListAction)
			}
		}).TrackScroll(&a.listScroll).Padding(space1, noteListInset)
	}).Grow(1)
	if postListAction != nil {
		postListAction()
	}
	if list.Changed() {
		if a.narrow && c.Modifiers()&(ui.Cmd|ui.Shift) == 0 {
			a.narrowEditor = true
		}
		chosen := a.selectedNote
		a.loadNote()
		if !a.searchDue.IsZero() && chosen >= 0 && chosen < len(a.notes) {
			// A search is still settling. Keep the row this click opened, even
			// if the result set that follows does not hold it.
			a.keepAfterReload = a.notes[chosen].ID
		}
		if a.narrow && !a.narrowEditor {
			a.focusBody = false
		}
	}
}

// loadMoreNearRows returns how many rows before the last trigger the next
// page: two screens of the note list, from the viewport height its last
// layout reported. A list not laid out yet uses a full-height pane.
func loadMoreNearRows(viewH float32) int {
	if viewH <= 0 {
		viewH = 700
	}
	rows := int((nativeLoadMoreScreens*viewH + rowHeight - 1) / rowHeight)
	return max(rows, nativeLoadMoreMinRows)
}

// updatedSort reports whether the list order groups the notes of one day: only
// then can a day head a run of rows.
func (a *nativeApp) updatedSort() bool {
	return a.sort == "" || a.sort == string(store.SortUpdatedAsc)
}

// Virtual rows can be built long after a page arrives. Use the load time for
// every row so scrolling back never replays its entrance.
func loadProgress(c *ui.Context, start time.Time, duration time.Duration) float32 {
	elapsed := c.Now().Sub(start)
	if elapsed >= duration || c.Preferences().ReduceMotion {
		return 1
	}
	c.AnimationFrame()
	return ui.EaseOut(float32(max(elapsed, 0)) / float32(duration))
}

// highlightSpans cuts a title into spans around every run that matches a word
// of the search query, so "report draft" highlights both words and a title
// found only by its body stays plain. ASCII matches ignore case; other bytes
// must match exactly, which keeps every span on a UTF-8 boundary for Chinese
// titles. It runs for each visible row on each frame, so it stays a plain scan
// of a short title against short words.
func highlightSpans(title, q string) []ui.Span {
	plain := []ui.Span{{Text: title}}
	if title == "" || strings.TrimSpace(q) == "" {
		return plain
	}

	type run struct{ start, end int }
	var runs []run
	for _, word := range strings.Fields(q) {
		for at := 0; at < len(title); {
			i := indexFold(title, word, at)
			if i < 0 {
				break
			}
			runs = append(runs, run{i, i + len(word)})
			at = i + len(word)
		}
	}
	if len(runs) == 0 {
		return plain
	}

	// Words may match out of order ("ana ba" in "Banana"), and two words may
	// cover the same run; sorting then merging keeps the spans monotonic and
	// never highlights a byte twice.
	sort.Slice(runs, func(i, j int) bool { return runs[i].start < runs[j].start })
	merged := runs[:1]
	for _, r := range runs[1:] {
		last := &merged[len(merged)-1]
		if r.start <= last.end {
			if r.end > last.end {
				last.end = r.end
			}
			continue
		}
		merged = append(merged, r)
	}

	spans := make([]ui.Span, 0, len(merged)*2+1)
	at := 0
	for _, r := range merged {
		if r.start > at {
			spans = append(spans, ui.Span{Text: title[at:r.start]})
		}
		// One quiet tint marks the match: no second underline on top of
		// it, so the title reads as a clean chip, not a double mark.
		spans = append(spans, ui.Span{
			Text:       title[r.start:r.end],
			Weight:     600,
			Color:      inkNavy,
			Background: violet.Alpha(0.24),
			Radius:     3,
		})
		at = r.end
	}
	if at < len(title) {
		spans = append(spans, ui.Span{Text: title[at:]})
	}
	return spans
}

// indexFold finds needle in haystack at or after from, folding ASCII case only
// so the returned offset can slice haystack safely. Bytes that are not ASCII
// must match exactly, so the callers pass UTF-8 (a note title and the typed
// query) and a match always starts on a rune boundary. Candidates are tried at
// every byte, which is O(len(haystack)·len(needle)) and fine for the short
// strings a row highlights.
func indexFold(haystack, needle string, from int) int {
	for i := from; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if foldASCII(haystack[i+j]) != foldASCII(needle[j]) {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func foldASCII(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

// noteRow draws one row of the list: hairline ruled, a flag column, a title
// and date header with the excerpt below, and, for the note the editor
// follows, the sage tint and left accent bar that mark a choice (MyGO's own
// List paints only its multi-selection, so the current row is drawn here).
func (a *nativeApp) noteRow(c *ui.Context, t *ui.Theme, i int, postListAction *func()) {
	n := a.notes[i]
	title := noteTitle(n)
	// The chosen note is strongest only while the list holds the focus; when
	// the editor or the rail is in use it stays a quieter current state.
	listFocused := a.list.FocusWithin(c)
	current := a.note != nil && i == a.selectedNote
	// The bulk accent rail belongs only to a real multi-row selection. A
	// plain click leaves one id in the selection, which must not turn the
	// chosen note into a striped row.
	bulk := a.selection.Len() > 1 && a.selection.Has(n.ID)
	row := ui.Row(c).Padding(0, space3).Gap(space2).AlignItems(ui.Center).MinHeight(rowHeight).Key(n.ID)
	row.ContextMenu(func(m *ui.Menu) {
		selectNote := func() {
			if a.selectedNote != i || a.note == nil || a.note.ID != n.ID {
				a.selectedNote = i
				a.selection.Clear()
				a.loadNote()
			}
		}
		editLabel := "Edit note"
		if current && a.editing {
			editLabel = "Preview note"
		}
		if m.Item(editLabel).Chosen() {
			*postListAction = func() {
				selectNote()
				a.toggleEdit()
			}
		}
		todoLabel := "Mark as Todo"
		if n.IsTodo != 0 {
			todoLabel = "Convert to regular note"
		}
		if m.Item(todoLabel).Chosen() {
			*postListAction = func() {
				selectNote()
				a.setTodo(n.IsTodo == 0)
			}
		}
		if len(a.notebooks) > 0 {
			m.Submenu("Move to notebook", func(sub *ui.Menu) {
				for _, nb := range a.notebooks {
					nb := nb
					if sub.Item(nb.Title).Checked(nb.ID == n.ParentID).Chosen() {
						*postListAction = func() {
							a.moveNotes([]string{n.ID}, nb.ID)
						}
					}
				}
			})
		}
		if len(a.tags) > 0 {
			m.Submenu("Tags", func(sub *ui.Menu) {
				for _, tag := range a.tags {
					tag := tag
					checked := current && a.hasNoteTag(tag.ID)
					if sub.Item("#" + tag.Title).Checked(checked).Chosen() {
						*postListAction = func() {
							selectNote()
							a.toggleTag(tag.ID)
						}
					}
				}
			})
		}
		m.Separator()
		if m.Item("Delete note…").Chosen() {
			*postListAction = func() {
				selectNote()
				a.openDeleteNote(n.ID)
			}
		}
	})
	hovered := row.Hovered()
	row.Radius(radiusControl)
	var loadFlash float32
	if a.lastLoadedCount > 0 && i >= a.loadedFrom {
		stagger := time.Duration(min(i-a.loadedFrom, 10)) * 20 * time.Millisecond
		start := a.loadedAt.Add(stagger)
		enter := loadProgress(c, start, 260*time.Millisecond)
		loadFlash = 1 - loadProgress(c, start, 650*time.Millisecond)
		row.Translate(0, (1-enter)*8).Opacity(0.25 + 0.75*enter)
	}
	if current {
		// The open note is the list's strong choice unless the rail holds the
		// keyboard, where the notebook is the row being moved.
		chosenPill(row, true, listFocused, hovered, false)
	} else if bulk {
		fill := tintChosen
		if hovered {
			fill = tintChosenHover
		}
		row.Background(row.AnimateColor("bg", fill, motionHover)).
			Material(glass.Glass{Style: glass.Regular, Tint: glassTint(fill)})
	} else if loadFlash > 0.01 {
		row.Background(violet.Alpha(0.18 * loadFlash))
	} else {
		chosenPill(row, false, false, hovered, false)
	}
	// Clicking the already-chosen row does not change the list's selection,
	// so List.Changed stays false. In the narrow list, a plain click on the
	// open note's row is still the way into the editor after a resize.
	rowClicked := row.RowClicked()
	// Selection is a state, not a completion: it is announced as selected and
	// drawn as a rail below, never by a heavier title.
	row.AccessSelected(bulk)

	row.Children(func() {
		// Rows are clean fills with no drawn separator line.
		// A 3 DIP selection rail, distinct from the square to-do checkbox and
		// from the open note's pill. It grows into place instead of snapping.
		rail := row.AnimateTo("bulk-rail", boolF(bulk), ui.Snappy)
		railBar := ui.Box(c.Key("bulk-rail:" + n.ID)).
			Absolute().Left(space1).Top((rowHeight - 16) / 2).Width(3).Height(16 * rail).Radius(1.5)
		if rail > 0.01 {
			railBar.Background(violet)
		}

		if n.IsConflict != 0 {
			markColor := signalRed
			if current {
				// The red marker falls below the small-text floor on the chosen
				// fill in dark mode; primary ink keeps it readable there.
				markColor = inkNavy
			}
			ui.Text(c, "!").FontSize(sizeSmall).Bold().TextColor(markColor).Label("Conflict").Shrink(0)
		}

		// A todo carries a real checkbox, so a task can be completed from the
		// list instead of only after opening the note.
		if n.IsTodo != 0 {
			done := n.TodoCompleted != 0
			toggled := done
			box := ui.CheckboxBase(c, &toggled)
			box.Size(18, 18).Shrink(0).Label("Mark " + title + " done").Tooltip("Mark done")
			box.Children(func() {
				square := ui.Row(c).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
				fill := paperRaised
				if done {
					fill = violet
				} else if box.Pressed() {
					fill = tintPressed
				}
				square.Background(square.AnimateColor("fill", fill, motionHover))
				if !done {
					edge := outlineControl
					if box.Hovered() {
						edge = violet
					}
					square.Border(1, edge)
				}
				square.Children(func() {
					if done {
						ui.Text(c, "✓").FontSize(sizeMonoSm).TextColor(paperRaised)
					}
				})
			})
			if box.Changed() {
				*postListAction = func() { a.setTodoCompleted(n.ID, !done) }
			}
		}

		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(space2).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(0).Children(func() {
				var name ui.Element
				if q := a.searchHighlight; q != "" {
					name = ui.RichText(c, highlightSpans(title, q)...).
						FontSize(sizeUI).FixedLineHeight(gridLineHeight(sizeUI)).SingleLine().Grow(1).MinWidth(0)
				} else {
					name = ui.Text(c, title).FontSize(sizeUI).FixedLineHeight(gridLineHeight(sizeUI)).SingleLine().Grow(1).MinWidth(0)
				}
				name.Ellipsis("…")
				if name.Truncated() {
					name.Tooltip(title)
				}
				if current {
					name.TextColor(inkNavy)
					if listFocused {
						name.FontWeight(600)
					}
				} else {
					name.TextColor(inkNavy.Alpha(0.86))
				}
				// When only the body matched, the row shows the passage, so two
				// similarly titled notes are distinguishable before opening.
				if snippet := n.MatchSnippet; a.searchApplied != "" && snippet != "" {
					snippetColor := inkSoft
					if current {
						snippetColor = inkNavy
					}
					snip := ui.RichText(c, highlightSpans(snippet, a.searchHighlight)...).
						FontSize(sizeSmall).TextColor(snippetColor).SingleLine().MinWidth(0).Ellipsis("…")
					if tip, ok := snippetTooltip(snippet, n.MatchContext, snip.Truncated()); ok {
						snip.Tooltip(tip)
					}
				}
			})
			timeColor := inkSoft
			if current {
				// The chosen pill is tinted; secondary ink can fall below the
				// small-text contrast floor on it, so the timestamp follows the
				// row's primary ink instead.
				timeColor = inkNavy
			}
			// Only the updated orders keep one day's notes together, so only
			// they can head a run of rows with its day: the first row of each
			// run carries the stamp, so a list of one day's notes does not
			// repeat the same date down the column. Under the title and created
			// orders a day's notes are scattered, and a heading would claim a
			// grouping the order does not have, so every row carries its own
			// plain date instead. The list's own section headers want a header
			// row in the item sequence, which every selection, drag and reorder
			// index would have to renumber around.
			stamp := ""
			if a.updatedSort() {
				if i == 0 || noteDayKey(a.notes[i-1].UpdatedTime) != noteDayKey(n.UpdatedTime) {
					stamp = noteDayLabel(n.UpdatedTime)
				}
			} else {
				stamp = noteDate(n.UpdatedTime)
			}
			if stamp != "" {
				ui.Text(c, stamp).Font(fontMono).FontFeatures("tnum").
					FontSize(sizeMonoSm).TextColor(timeColor).Shrink(0)
			}
		})
	})
	if rowClicked && a.narrow && !a.narrowEditor && current && *postListAction == nil {
		*postListAction = func() {
			a.narrowEditor = true
			a.focusBody = false
		}
	}
}

// emptyList is the list with nothing in it: the filter is named, and the way
// out of it is one action away.
func (a *nativeApp) emptyList(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(space2).Padding(space5).Children(func() {
		q := a.searchApplied
		switch {
		case q != "":
			ui.Text(c, "No notes match “"+clip(q, 40)+"”").FontSize(sizeUI).TextColor(inkSoft)
			ui.Text(c, "Use \"quotes\" for a phrase, -word to exclude, title: for titles.").
				MaxWidth(300).FontSize(sizeSmall).TextColor(inkSoft).TextAlign(ui.Center)
			if actionButton(c, "Clear search").Clicked() {
				a.query = ""
				a.reloadNotes()
			}
		case a.selectedNotebook == conflictsRail:
			ui.Text(c, "No conflicts").FontSize(sizeUI).TextColor(inkSoft)
			ui.Text(c, "Conflicts appear here when two devices change the same note.").
				MaxWidth(260).FontSize(sizeLabel).TextColor(inkSoft).TextAlign(ui.Center)
		default:
			ui.Text(c, "No notes here yet").FontSize(sizeUI).TextColor(inkSoft)
			if a.narrow {
				ui.Text(c, "Write the first one here; it saves on this device.").
					MaxWidth(240).FontSize(sizeSmall).TextColor(inkSoft).TextAlign(ui.Center)
				if primaryAction(c, "New note").Label("Create note").Clicked() {
					a.newNote()
				}
			} else {
				ui.Text(c, "New note: "+shortcutKey("N")+".").
					MaxWidth(220).FontSize(sizeSmall).TextColor(inkSoft).TextAlign(ui.Center)
			}
		}
	})
}

// --- Editor -----------------------------------------------------------------

// editorPane is the work surface: the note's title, its state, its tags, and
// the Markdown editor or the rendered preview of its body.
func (a *nativeApp) editorPane(c *ui.Context, t *ui.Theme) {
	defer a.metrics.observe(spanUIEditorPane, time.Now())
	// The editor is the strongest card of the three: the same shape and edge
	// as its neighbours, lifted further, because it holds the writing.
	pane := ui.Column(c.Key("editor-pane")).Grow(1).MinWidth(0)
	editorCard(pane)
	pane.Padding(a.contentPadding())
	if a.narrow {
		pane.Transition(paneFade(c))
	}
	if a.note != nil {
		if files := pane.DroppedFiles(); len(files) > 0 {
			a.attachFiles(files)
		}
		if pane.FileDragOver() {
			pane.Border(2, routeBlue)
		}
	}
	pane.Children(func() {
		a.editorHeader(c, t)
		a.noteFind(c)
		if a.note == nil {
			if a.welcomeOpen {
				a.welcomeCard(c, t)
				return
			}
			a.emptyEditor(c, t)
			return
		}
		if a.editing {
			centeredMeasure(c, "writing-tools-measure", func() { a.writingTools(c) })
			// The native text field belongs to the note. The fade belongs to
			// the mode, so stepping through notes never fades the editor.
			paneBody(c, "writing").AlignItems(ui.Center).Children(func() {
				a.writingBody(c)
				noteScrollEdge(c, "writing-edge-top", editorSurface(), &a.writingScroll, false)
				noteScrollEdge(c, "writing-edge-bottom", editorSurface(), &a.writingScroll, true)
			})
			return
		}
		paneBody(c, "preview-box").Children(func() {
			a.previewContent(c)
			scroll := &a.previewScroll
			if len(a.previewChunks) > 0 {
				scroll = &a.previewListScroll
			}
			noteScrollEdge(c, "preview-edge-top", editorSurface(), scroll, false)
			noteScrollEdge(c, "preview-edge-bottom", editorSurface(), scroll, true)
		})
	})
}

func paneBody(c *ui.Context, key string) ui.Element {
	return ui.Column(c.Key(key)).Grow(1).MinHeight(0).Transition(paneFade(c))
}

// centeredMeasure puts one reading column in the middle of its row. The
// column grows to the reading measure and no further, so a wider editor card
// leaves equal space on both sides instead of a wide blank gutter on one.
func centeredMeasure(c *ui.Context, key string, fn func()) {
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c.Key(key)).Grow(1).MaxWidth(contentMeasure).Children(fn)
	})
}

// writingTools is the quiet Markdown strip above the writing surface: the
// syntax a notes app uses most, inserted at the caret by the editor itself.
func (a *nativeApp) writingTools(c *ui.Context) {
	ui.Row(c.Key("writing-tools")).Shrink(0).Padding(0).Gap(space1).
		AlignItems(ui.Center).Children(func() {
		for _, tool := range []struct {
			icon          *ui.SVG
			label, insert string
		}{
			{iconHeading, "Insert heading", "## "},
			{iconBulletList, "Insert bullet", "- "},
			{iconCheckbox, "Insert to-do", "- [ ] "},
			{iconQuote, "Insert quote", "> "},
		} {
			btn := iconButton(c, tool.label, tool.icon, tool.label, tool.label)
			if btn.Clicked() {
				a.pendingInsert = tool.insert
			}
		}
	})
}

func (a *nativeApp) writingBody(c *ui.Context) {
	// Keep the writing surface quiet; code remains monospace in preview.
	svc := c.Services()
	editor := ui.TextArea(c.Key("body:"+a.note.ID), &a.body).
		Placeholder("Write in Markdown…").
		Label("Note body").
		Font(fontSans).
		FontSize(sizeBody).
		LineHeight(1.6).
		Padding(a.contentPadding(), 0, 0, 0).
		// Inherit the card so the writing column and the card are one surface.
		Background(ui.Transparent).
		Border(0, ui.Transparent).
		FocusRingOffset(-3).
		FillWidth().
		MaxWidth(contentMeasure).
		Grow(1).
		// A document should read as one unbroken sheet: the scroll thumb that
		// hovered the writing column drew a hairline seam inside the card.
		Scrollbars(false).TrackScroll(&a.writingScroll)
	editor.OnPaste(func(text string) bool {
		if text != "" {
			return false
		}
		data := svc.ReadClipboardData(transfer.FileList, transfer.PNG)
		if files, err := data.Files(); err == nil && len(files) > 0 {
			return a.queuePasteFiles(files)
		}
		if pngBytes, err := data.Read(transfer.PNG); err == nil && len(pngBytes) > 0 {
			return a.queuePasteBytes("pasted-image.png", "image/png", pngBytes)
		}
		return false
	})
	if a.focusBody {
		// Focus, not AutoFocus: the editor is not new when the find bar gives
		// it back its place.
		editor.SetTextSelection(0, 0).Focus()
		a.focusBody = false
	}
	// The find bar selects its match in the writing surface, in rune offsets
	// as the text input counts them.
	if a.findTarget != nil {
		hit := *a.findTarget
		a.findTarget = nil
		if hit.start >= 0 && hit.end <= len(a.body) && hit.start <= hit.end {
			start := utf8.RuneCountInString(a.body[:hit.start])
			end := start + utf8.RuneCountInString(a.body[hit.start:hit.end])
			// Select the match without the focus: the find field keeps the next
			// keystroke, so the rest of the query cannot replace the note.
			editor.SetTextSelection(start, end)
		}
	}
	if a.pendingInsert != "" {
		start, end := editor.TextSelection()
		editor.ReplaceText(start, end, a.pendingInsert).Focus()
		a.pendingInsert = ""
		a.markDirty()
		a.flush()
	} else if editor.Changed() {
		a.markDirty()
	}
}

// editorHeader is one quiet row of note context above the title: the notebook
// and tag pills hug their text, the timestamp keeps its distance, and only the
// actions used while reading or writing stay visible. Structural actions live
// behind the ⋯ menu so they cannot crowd Edit/Preview.
func (a *nativeApp) editorHeader(c *ui.Context, t *ui.Theme) {
	// One spine for the context row, the title, and the body; the narrow
	// layout still has the full window width for the editor.
	pad := a.contentPadding()
	if a.note == nil {
		// The empty sheet's centered prompt already names the state, so only
		// the narrow back path remains here.
		if a.narrow {
			ui.Row(c).Padding(0).AlignItems(ui.Center).Children(func() {
				if iconButton(c, "narrow-back-notes", iconChevronLeft, "Back to notes", "Back to the note list").Clicked() {
					a.flush()
					a.narrowEditor = false
					a.selectedNote = -1
				}
			})
		}
		return
	}

	var move, tags ui.Element
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c.Key("editor-header-column")).Grow(1).MaxWidth(contentMeasure).Children(func() {
			row := ui.Row(c.Key("editor-meta-bar")).FillWidth().Padding(0).Gap(space2).AlignItems(ui.Center).Justify(ui.SpaceBetween)
			if a.panes.editor < scaledText(c, 360) {
				row.Column().AlignItems(ui.Stretch)
			}
			row.Children(func() {
				metaGroup := metaPillGroup(c, "editor-meta-context").MinWidth(0).Shrink(1)
				metaGroup.Children(func() {
					if a.narrow {
						if iconButton(c, "narrow-back-notes", iconChevronLeft, "Back to notes", "Back to the note list").Clicked() {
							a.flush()
							a.narrowEditor = false
							a.selectedNote = -1
						}
					}
					nbName := "Unfiled"
					if nb := a.notebookByID(a.note.ParentID); nb != nil {
						nbName = clip(nb.Title, 22)
					}
					// No Grow: each pill hugs its text instead of splitting the row in
					// half and leaving a hollow bar.
					move = metaPillPane(c, "hdr-move", iconFolder, nbName, "Move note", "Move to another notebook").Shrink(1).MinWidth(0)
					if move.Clicked() {
						a.moveFilter = ""
						a.moveOpen = !a.moveOpen
						if a.moveOpen {
							// Pin the note the menu speaks for: the editor may move on.
							a.moveNoteID = a.note.ID
						}
					}

					if len(a.noteTags) == 0 {
						// The empty tag trigger is the same pill as the filled one:
						// it just carries the icon alone.
						tags = metaPillPane(c, "hdr-tags", iconTag, "", "Note tags", "Add tags to this note")
					} else {
						tagLabel := "# " + clip(a.noteTags[0].Title, 18)
						if len(a.noteTags) == 2 {
							tagLabel = "# " + clip(a.noteTags[0].Title, 12) + " · " + clip(a.noteTags[1].Title, 12)
						} else if len(a.noteTags) > 2 {
							tagLabel = fmt.Sprintf("# %s +%d", clip(a.noteTags[0].Title, 14), len(a.noteTags)-1)
						}
						tags = metaPillPane(c, "hdr-tags", iconTag, tagLabel, "Note tags", "Tags on this note").Shrink(1).MinWidth(0)
					}
					if tags.Clicked() {
						a.tagFilter = ""
						a.tagMenuOpen = !a.tagMenuOpen
					}

					// A todo shows its state here and can be checked off in place; the ⋯
					// menu converts a regular note into one.
					if a.note.IsTodo != 0 {
						done := a.note.TodoCompleted != 0
						todoText := "☐ To-do"
						if done {
							todoText = "☑ Done"
						}
						pill := metaPillPaneTone(c, "hdr-todo", nil, todoText, "Todo", "Toggle task done", done)
						if pill.Clicked() {
							a.setTodoCompleted(a.note.ID, !done)
						}
					}

				})
				ui.Row(c.Key("editor-meta-actions")).Shrink(0).AlignItems(ui.Center).Gap(space2).Justify(ui.End).Children(func() {
					if !a.narrow && a.panes.editor >= scaledText(c, 480) {
						words := a.bodyWordCount()
						wordUnit := "words"
						if words == 1 {
							wordUnit = "word"
						}
						meta := fmt.Sprintf("%s · %d %s", noteTime(a.note.UpdatedTime), words, wordUnit)
						if a.railOpen {
							meta = noteTime(a.note.UpdatedTime)
						}
						metaPillText(c, "hdr-meta", meta)
					}

					modeIcon := iconEdit
					if a.editing {
						modeIcon = iconEye
					}
					// A pencil alone does not say what the click does. Where the header
					// has room, the control carries its word; it keeps its slot as the
					// word swaps between Edit and Preview.
					modeText := a.modeLabel()
					if a.panes.editor < scaledText(c, 420) {
						modeText = ""
					}
					mode := metaPill(c, "hdr-mode", modeIcon, modeText, a.modeLabel(), a.modeLabel()+" (Cmd/Ctrl+E)")
					mode = mode.KeyShortcuts(ui.Cmd, ui.KeyE)
					if mode.Clicked() {
						a.toggleEdit()
					}

					more := metaPill(c, "note-actions", iconMore, "", "Note actions", "More note actions")
					if more.Clicked() {
						a.noteMenuOpen = !a.noteMenuOpen
					}
					a.menu(c, more, &a.noteMenuOpen, "note-actions", 200, func() { a.noteActionsMenu(c, t) })
				})
			})

			// The title sits on the same 48px spine as the row above and the body below.
			// It is clipped to that spine: a long title scrolls under the caret while
			// the note is being renamed, and never paints past the reading measure.
			ui.Row(c).Padding(pad, 0).AlignItems(ui.Center).FillWidth().MinWidth(0).Children(func() {
				// A fixed box holds the field, so a title longer than the pane is cut at
				// the reading margin instead of painting across the window.
				ui.Box(c.Key("title-field")).Grow(1).MinWidth(0).Clip().FocusRingWithin(true).Children(func() {
					title := ui.TextInput(c.Key("title:"+a.note.ID), &a.title).
						Placeholder("Untitled").
						Label("Note title").
						FontSize(sizeTitle).
						Font(fontSans).
						Padding(0).
						Background(ui.Transparent).
						Border(0, ui.Transparent).
						FocusRing(false).
						FillWidth().
						MaxWidth(max(120, a.panes.editor-2*pad)).
						MinWidth(0).
						Ellipsis("…").
						Tooltip(a.title)
					title.Bind(&a.titleFocus)
					if title.Changed() {
						a.markDirty()
					}
				})
			})

			if a.note.IsConflict != 0 {
				ui.Row(c).Padding(4, 0).Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
					// The status is a plain label on the title spine, not an outlined
					// control beside the two action buttons. It keeps their height so
					// the row stays level.
					status := ui.Row(c.Key("conflict-status")).Gap(metaPillGap).AlignItems(ui.Center).
						MinHeight(metaPillHeight).Shrink(0)
					status.Children(func() {
						iconOnCap(c, iconAlert, metaPillIcon, sizeSmall, signalRed)
						ui.Text(c, "Conflict").FontSize(sizeMonoSm).Bold().TextColor(signalRed)
					})
					resolve := actionButton(c, "Resolve conflict").
						Tooltip("Compare versions and resolve this conflict").
						Padding(space1, space2).MinHeight(28)
					if resolve.Clicked() {
						a.openResolveConflict()
					}
					if a.note.ConflictOriginalID != "" {
						view := actionButton(c, "View original").
							Tooltip("Inspect the original; return with "+historyHint(false)).
							Padding(space1, space2).MinHeight(28)
						if view.Clicked() {
							id := a.note.ConflictOriginalID
							if original, err := a.svc.GetNote(id); err != nil {
								a.saveErr = err.Error()
							} else if original == nil {
								a.saveErr = "The original note is no longer on this device."
							} else {
								a.remember(a.note.ID)
								a.selectedNotebook, a.selectedTag, a.query = "", "", ""
								a.restoring = true
								a.reloadNotes()
								a.restoring = false
								a.showNote(id)
								a.remember(id)
							}
						}
					}
				})
			}
		})
	})
	// These actions may clear a.note. Build them after the last dereference.
	a.menu(c, move, &a.moveOpen, "move", 240, func() { a.moveMenu(c, t) })
	choiceMenu(c, tags, &a.tagMenuOpen, "note-tags", "Tags on this note", 240, func(opening bool) { a.tagMenu(c, opening) })
}

// noteDayKey names a calendar day, so the list can tell when a run of rows
// moves on to the next one.
func noteDayKey(ms int64) string {
	return time.UnixMilli(ms).Local().Format("2006-01-02")
}

// noteDayLabel heads the rows of one day: Today and Yesterday first, then the
// date. Tomorrow names tomorrow's own day only; anything later is a date, so a
// note dated next month does not read as "Tomorrow".
func noteDayLabel(ms int64) string {
	t := time.UnixMilli(ms).Local()
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := today.AddDate(0, 0, 1)
	switch {
	case !t.Before(tomorrow.AddDate(0, 0, 1)):
		return noteDate(ms)
	case !t.Before(tomorrow):
		return "Tomorrow"
	case !t.Before(today):
		return "Today"
	case !t.Before(today.AddDate(0, 0, -1)):
		return "Yesterday"
	default:
		return noteDate(ms)
	}
}

// noteDate is the plain date of an instant, with the year only when it is not
// this one. It is the stamp of a row that carries its own date.
func noteDate(ms int64) string {
	t := time.UnixMilli(ms).Local()
	if t.Year() == time.Now().Year() {
		return t.Format("02 Jan")
	}
	return t.Format("02 Jan 2006")
}

// noteTime is the header and list row's compact stamp: the time for today's
// note, the date otherwise, and the year only when it is not this one.
func noteTime(ms int64) string {
	t := time.UnixMilli(ms).Local()
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return noteDate(ms)
}

// noteActionsMenu holds the structural actions that are rare while reading
// and writing, so the header can keep only Edit/Preview and the todo state.
func (a *nativeApp) noteActionsMenu(c *ui.Context, t *ui.Theme) {
	if a.note == nil {
		return
	}
	todoLabel := "Mark as To-do"
	if a.note.IsTodo != 0 {
		todoLabel = "Convert to regular note"
	}
	if menuItem(c, "note-action:todo", todoLabel, false) {
		a.noteMenuOpen = false
		a.setTodo(a.note.IsTodo == 0)
	}
	if menuItem(c, "note-action:attach", "Attach files…", false) {
		a.noteMenuOpen = false
		a.promptAttachFiles()
	}
	if menuItem(c, "note-action:history", "Note history…", false) {
		a.noteMenuOpen = false
		a.openHistory()
	}
	menuSeparator(c)
	if menuItem(c, "note-action:delete", "Delete note…", false) {
		a.noteMenuOpen = false
		if a.note != nil {
			a.openDeleteNote(a.note.ID)
		}
	}
}

// emptyEditor is the editor with no note open. The empty vault is the one
// place the folded-ribbon mark has room and a reason, so it carries the only
// invitation: one heading, one sentence, one New note action and its chord.
func (a *nativeApp) emptyEditor(c *ui.Context, t *ui.Theme) {
	paneBody(c, "empty-editor").AlignItems(ui.Center).Justify(ui.Center).Padding(space5).Children(func() {
		emptyVault := len(a.notes) == 0 && a.query == "" && a.selectedNotebook == "" && a.selectedTag == ""
		ui.Column(c).Gap(space3).AlignItems(ui.Center).Children(func() {
			if emptyVault {
				markSized(c, 52)
				ui.Text(c, "Your notes start here.").Font(fontHeading).FontSize(sizeTitle).
					TextColor(inkNavy).TextAlign(ui.Center)
				ui.Text(c, "One quiet place to write, read, and keep your Joplin notes. They save on this device; set up sync when you want another copy.").
					MaxWidth(360).FontSize(sizeUI).TextColor(inkSoft).TextAlign(ui.Center)
			} else {
				ui.Text(c, "Pick a note from the list, or start a new one.").
					MaxWidth(360).FontSize(sizeUI).TextColor(inkSoft).TextAlign(ui.Center)
			}
			ui.Row(c).Gap(space3).AlignItems(ui.Center).Children(func() {
				if primaryAction(c, "+ New note").Label("Create note").Clicked() {
					a.newNote()
				}
				kbdHint(c, shortcutN())
			})
		})
	})
}

// kbdHint prints a mono keyboard hint under an action.
func kbdHint(c *ui.Context, text string) {
	ui.Text(c, text).Font(fontMono).FontSize(sizeMonoSm).TextColor(inkSoft)
}

// shortcutN is the platform's New note chord.
func shortcutN() string {
	if runtime.GOOS == "darwin" {
		return "⌘N"
	}
	return "Ctrl+N"
}

// --- Menus ------------------------------------------------------------------

// menu is every transient surface that hangs off a control: a paper-raised
// panel with the popover shadow, fading and rising once as it opens, placed
// below its anchor.
func (a *nativeApp) menu(c *ui.Context, anchor ui.Element, open *bool, key string, width float32, fn func()) ui.Element {
	return menuPanel(c, anchor, open, key, width, func(ui.Element) { fn() })
}

func menuPanel(c *ui.Context, anchor ui.Element, open *bool, key string, width float32, build func(ui.Element)) ui.Element {
	if !*open {
		return ui.Element{}
	}
	return ui.PopoverBase(c.Key("menu:"+key), anchor, open, func(panel ui.Element) {
		panel.Padding(menuPanelInset).Gap(menuPanelGap).MinWidth(width).Role(ui.RoleMenu)
		panelStyle(panel, width)
		panelIn(panel)
		build(panel)
	})
}

// Choice menus own the arrow keys while open. A click outside leaves focus
// with the clicked control; a choice or Escape returns it to the opener.
func choiceMenu(c *ui.Context, anchor ui.Element, open *bool, key, name string, width float32, build func(bool)) {
	anchor.HasPopup(ui.PopupMenu).Expanded(*open)
	menuPanel(c, anchor, open, key, width, func(panel ui.Element) {
		panel.Role(ui.RoleMenu).Label(name).FocusGroup(ui.Vertical)
		opened := ui.Local(panel, "opened", func() bool { return false })
		build(!*opened && anchor.FocusVisible())
		*opened = true
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			*open = false
		}
		if !*open {
			anchor.Focus()
		} else if panel.FocusLeft() {
			*open = false
		}
	})
}

// sortMenu sets the note-list order. The default is updated_time descending,
// as before; the choice is per-window state, not a saved setting.
func (a *nativeApp) sortMenu(c *ui.Context, opening bool) {
	options := []struct {
		label string
		value string
	}{
		{"Updated (newest)", ""},
		{"Updated (oldest)", string(store.SortUpdatedAsc)},
		{"Created (newest)", string(store.SortCreatedDesc)},
		{"Created (oldest)", string(store.SortCreatedAsc)},
		{"Title A-Z", string(store.SortTitleAsc)},
		{"Title Z-A", string(store.SortTitleDesc)},
	}
	menuHeading(c, "Sort by")
	menuSeparator(c)
	for _, opt := range options {
		chosen := a.sort == opt.value
		row := labelledMenuRow(c, "sort:"+opt.value, opt.label, chosen).Role(ui.RoleMenuItemRadio).Checked(chosen)
		if opening && chosen {
			row.Focus()
		}
		if row.Clicked() {
			a.sortOpen = false
			if !chosen {
				a.sort = opt.value
				a.reloadNotes()
			}
		}
	}
}

// tagMenu toggles the tags of the open note. The menu stays open so several
// tags can be added in one go.
func (a *nativeApp) tagMenu(c *ui.Context, opening bool) {
	menuHeading(c, "Tags on this note")
	if len(a.tags) == 0 {
		menuNoteRow(c, "No tags yet")
	} else {
		focusFirst := false
		room := menuScrollWidth(240)
		if len(a.tags) > 1 {
			filter := faceInput(c, "tag-filter", &a.tagFilter).
				Placeholder("Filter tags…").
				Label("Filter tags").
				Width(room)
			focusFirst = filter.Shortcut(0, ui.KeyDown)
		}
		needle := strings.ToLower(strings.TrimSpace(a.tagFilter))
		filtered := make([]*models.Tag, 0, len(a.tags))
		for _, tag := range a.tags {
			if needle == "" || strings.Contains(strings.ToLower(tag.Title), needle) {
				filtered = append(filtered, tag)
			}
		}
		if len(filtered) == 0 {
			menuNoteRow(c, "No matching tags")
		} else {
			ui.Scroll(c).Width(room).Height(menuListHeight(len(filtered), 240)).Children(func() {
				ui.Column(c).Gap(menuPanelGap).Children(func() {
					initial := 0
					if opening {
						for i, tag := range filtered {
							if a.hasNoteTag(tag.ID) {
								initial = i
								break
							}
						}
					}
					for i, tag := range filtered {
						on := a.hasNoteTag(tag.ID)
						this := tag
						row := menuRow(c, "note-tag:"+tag.ID, on)
						row.Label("Tag: " + this.Title).Role(ui.RoleMenuItemCheckBox).Checked(on)
						if opening && i == initial || focusFirst && i == 0 {
							row.Focus()
						}
						clicked := row.Clicked()
						row.Children(func() {
							ui.Text(c, this.Title).Grow(1).SingleLine()
							if on {
								ui.Text(c, "✓").TextColor(violet)
							}
						})
						if clicked {
							a.toggleTag(this.ID)
						}
					}
				})
			})
		}
	}
	menuSeparator(c)
	newTag := labelledMenuRow(c, "note-tag:new", "New tag…", false).Role(ui.RoleMenuItem)
	if opening && len(a.tags) == 0 {
		newTag.Focus()
	}
	if newTag.Clicked() {
		a.openNewTagForNote()
	}
}

// notebookPicker is the scrollable "move to notebook" menu shared by the open
// note and the multi-row selection.
func (a *nativeApp) notebookPicker(c *ui.Context, t *ui.Theme, heading, current string, onPick func(string)) {
	menuHeading(c, heading)
	if len(a.notebooks) == 0 {
		menuNoteRow(c, "No notebooks")
		return
	}
	room := menuScrollWidth(240)
	if len(a.notebooks) > 1 {
		faceInput(c, "notebook-filter:"+heading, &a.moveFilter).
			Placeholder("Filter notebooks…").
			Label("Filter notebooks").
			Width(room)
	}
	needle := strings.ToLower(strings.TrimSpace(a.moveFilter))
	filtered := make([]*models.Folder, 0, len(a.notebooks))
	for _, nb := range a.notebooks {
		if needle == "" || strings.Contains(strings.ToLower(nb.Title), needle) {
			filtered = append(filtered, nb)
		}
	}
	if len(filtered) == 0 {
		menuNoteRow(c, "No matching notebooks")
		return
	}
	ui.Scroll(c).Width(room).Height(menuListHeight(len(filtered), 280)).Children(func() {
		ui.Column(c).Gap(menuPanelGap).Children(func() {
			for _, nb := range filtered {
				chosen := current != "" && current == nb.ID
				row := menuRow(c, "move:"+nb.ID, chosen)
				row.Label("Move to " + nb.Title)
				clicked := row.Clicked()
				indent := a.notebookDepth[nb.ID]
				if needle != "" {
					indent = 0
				}
				row.Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).Gap(menuRowGap).PaddingStart(float32(indent) * 12).Children(func() {
						ui.Text(c, nb.Title).Grow(1).SingleLine().MinWidth(0)
						if chosen {
							ui.Text(c, "✓")
						}
					})
				})
				if clicked {
					onPick(nb.ID)
				}
			}
		})
	})
}

// moveMenu lists the notebooks the open note can move to.
func (a *nativeApp) moveMenu(c *ui.Context, t *ui.Theme) {
	target := a.moveNoteID
	if target == "" && a.note != nil {
		target = a.note.ID
	}
	current := ""
	if a.note != nil && a.note.ID == target {
		current = a.note.ParentID
	}
	a.notebookPicker(c, t, "Move to notebook", current, func(id string) {
		a.moveOpen = false
		a.moveNoteID = ""
		if target == "" {
			return
		}
		// The note the menu was opened for, not whichever one is open now.
		a.moveNotes([]string{target}, id)
	})
}

// bulkMoveMenu moves every selected note to one notebook.
func (a *nativeApp) bulkMoveMenu(c *ui.Context, t *ui.Theme) {
	a.notebookPicker(c, t, "Move selected notes", "", func(id string) {
		a.moveSelected(id)
	})
}

// menuItem is one row of a menu. It returns whether the row was clicked.
func menuItem(c *ui.Context, key, text string, chosen bool) bool {
	return labelledMenuRow(c, key, text, chosen).Clicked()
}

func labelledMenuRow(c *ui.Context, key, text string, chosen bool) ui.Element {
	row := menuRow(c, key, chosen).Label(text)
	row.Children(func() {
		ui.Text(c, text).Grow(1).SingleLine()
		if chosen {
			ui.Text(c, "✓").TextColor(violet)
		}
	})
	return row
}

type paletteEntry struct {
	key      string
	title    string
	subtitle string
	shortcut string
	icon     *ui.SVG
	run      func()
}

// snippetTooltip decides when a body search row carries hover text and what it
// shows: the snippet's wider context when the row passage was capped or cut,
// and nothing when the visible passage already holds all of its text.
func snippetTooltip(snippet, detail string, truncated bool) (string, bool) {
	if detail == "" {
		detail = snippet
	}
	if truncated || (strings.HasSuffix(snippet, "…") && detail != snippet) {
		return detail, true
	}
	return "", false
}

// commandPalette renders the Spotlight/Kero-style quick switcher and command
// palette modal (Cmd/Ctrl+P or clicking the ⌘K badge).
func (a *nativeApp) commandPalette(c *ui.Context, t *ui.Theme) {
	buildEntries := func() []paletteEntry {
		start := time.Now()

		q := strings.TrimSpace(a.paletteQuery)
		entries := make([]paletteEntry, 0, 12)
		match := func(text string) bool {
			return q == "" || strings.Contains(strings.ToLower(text), strings.ToLower(q))
		}

		// Notes use the same full-text search as the main box, so a query means
		// the same thing on both surfaces: prefix, phrases, exclusions and
		// title: all work here. An empty query keeps the recent-note listing
		// for the first twelve entries.
		page, err := a.svc.ListNoteSummaries(service.NoteFilter{Page: service.Page{Limit: 12}, Sort: a.sort, Query: q})
		if err != nil {
			a.saveErr = err.Error()
		}
		for _, n := range page.Notes {
			title := noteRowTitle(n)
			nbTitle := "Notes"
			if nb := a.notebookByID(n.ParentID); nb != nil {
				nbTitle = nb.Title
			}
			entries = append(entries, paletteEntry{
				key:      "note:" + n.ID,
				title:    title,
				subtitle: nbTitle,
				icon:     iconNotes,
				run:      func() { a.openPaletteNote(n) },
			})
		}

		mod := "⌘"
		if runtime.GOOS != "darwin" {
			mod = "Ctrl+"
		}
		// A command's second line names the notebook it works in, so the row
		// says where the action lands instead of repeating that it is a command.
		where := "Notes"
		if nb := a.notebookByID(a.selectedNotebook); nb != nil {
			where = nb.Title
		}
		cmds := []paletteEntry{
			{
				key: "cmd:new-note", title: "New Note", subtitle: where, shortcut: mod + "N", icon: iconPlus,
				run: func() { a.paletteOpen = false; a.newNote() },
			},
			{
				key: "cmd:new-notebook", title: "New Notebook…", subtitle: where, shortcut: mod + "⇧N", icon: iconFolder,
				run: func() { a.paletteOpen = false; a.openNewNotebook() },
			},
			{
				key: "cmd:new-tag", title: "New Tag…", subtitle: where, shortcut: mod + "⇧T", icon: iconTag,
				run: func() { a.paletteOpen = false; a.openNewTag() },
			},
			{
				key: "cmd:toggle-edit", title: "Toggle Edit / Preview", subtitle: where, shortcut: mod + "E", icon: iconEdit,
				run: func() { a.paletteOpen = false; a.toggleEdit() },
			},
			{
				key: "cmd:toggle-sidebar", title: "Toggle Notebooks Sidebar", subtitle: where, shortcut: mod + "\\", icon: iconSidebar,
				run: func() { a.paletteOpen = false; a.railOpen = !a.railOpen },
			},
			{
				key: "cmd:sync-now", title: "Sync Now", subtitle: "Sync", shortcut: mod + "R", icon: iconSync,
				run: func() { a.paletteOpen = false; a.syncNow() },
			},
			{
				// The list's overflow menu is a pointer target; this is its
				// keyboard path, so sorting never needs a mouse.
				key: "cmd:sort-notes", title: "Sort Notes By…", subtitle: "Note list", icon: iconSort,
				run: func() {
					a.paletteOpen = false
					if a.narrow {
						a.narrowEditor = false
					}
					a.sortOpen = true
				},
			},
			{
				key: "cmd:shortcuts", title: "Keyboard Shortcuts", subtitle: "Help", shortcut: mod + "/", icon: iconHelp,
				run: func() { a.paletteOpen = false; a.openShortcuts() },
			},
			{
				key: "cmd:tour", title: "Quick Tour", subtitle: "Help", icon: iconChevronRight,
				run: func() { a.paletteOpen = false; a.openTour() },
			},
			{
				key: "cmd:settings", title: "Open Settings…", subtitle: "Preferences", shortcut: mod + ",", icon: iconSettings,
				run: func() { a.paletteOpen = false; a.openSettings() },
			},
		}
		// Find needs a note to search, and it is one action under one name: an
		// open note offers it, no note does not, and the vault search is the
		// search box's own job.
		if a.noteVisible() && match("Find in Note") {
			entries = append(entries, paletteEntry{
				key: "cmd:find", title: "Find in Note", subtitle: "This note", shortcut: mod + "F", icon: iconSearch,
				run: func() { a.paletteOpen = false; a.startFind() },
			})
		}
		for _, cmd := range cmds {
			if match(cmd.title + " " + cmd.subtitle) {
				entries = append(entries, cmd)
			}
		}
		// History belongs to one note, so it is offered only when one is open.
		if a.note != nil && match("Note History") {
			entries = append(entries, paletteEntry{
				key: "cmd:note-history", title: "Note History…", subtitle: "This note", icon: iconArchive,
				run: func() { a.paletteOpen = false; a.openHistory() },
			})
		}
		a.metrics.observeAttrs(spanUICommandPalette, start,
			slog.Int("query_len", len(q)),
			slog.Int("entries", len(entries)),
			slog.Int("pages", 1),
		)
		return entries
	}

	a.modal(c, "palette", &a.paletteOpen, func() {
		var entries []paletteEntry
		var input ui.Element
		var reveal bool
		ui.Column(c).Width(480).Gap(space2).Children(func() {
			searchBox := ui.Row(c).AlignItems(ui.Center).Gap(space2).Padding(space1, space2).
				Background(faceSurface()).Radius(radiusControl).FocusRingWithin(true)
			searchBox = faceShadow(searchBox)
			searchBox.Children(func() {
				iconOnCap(c, iconSearch, 15, sizeUI, inkSoft)
				input = ui.TextInput(c.Key("palette-input"), &a.paletteQuery).
					Placeholder("Type a note title or command…").
					PlaceholderColor(facePlaceholder).
					Label("Command palette search").
					Role(ui.RoleComboBox).HasPopup(ui.PopupListBox).Expanded(true).
					Background(ui.Transparent).
					Border(0, ui.Transparent).
					FocusRing(false).
					Padding(space1, space1).
					Grow(1).
					AutoFocus()
				if a.paletteFocus {
					input.Focus()
					a.paletteFocus = false
				}
				if input.Changed() {
					a.paletteIndex = 0
					reveal = true
				}
				// Entrance and hover frames reuse the results. A query change,
				// save, or library refresh invalidates them.
				if a.paletteEntries == nil || a.paletteResultsQuery != a.paletteQuery {
					a.paletteEntries = buildEntries()
					a.paletteResultsQuery = a.paletteQuery
				}
				entries = a.paletteEntries
				if a.paletteIndex >= len(entries) {
					a.paletteIndex = max(0, len(entries)-1)
					reveal = true
				}
				if c.Shortcut(0, ui.KeyDown) && len(entries) > 0 {
					a.paletteIndex = min(a.paletteIndex+1, len(entries)-1)
					reveal = true
				} else if c.Shortcut(0, ui.KeyUp) && len(entries) > 0 {
					a.paletteIndex = max(a.paletteIndex-1, 0)
					reveal = true
				}
				if input.Submitted() && a.paletteIndex >= 0 && a.paletteIndex < len(entries) {
					entries[a.paletteIndex].run()
				}
			})

			results := ui.Scroll(c.Key("palette-results")).MaxHeight(320).Role(ui.RoleListBox).Label("Palette results")
			input.Controls(results)
			// A parked pointer must not replace the keyboard choice when the list scrolls.
			x, y, inside := results.PointerPosition()
			position := [2]float32{x, y}
			previous := ui.Local(results, "pointer", func() [2]float32 { return position })
			pointerMoved := inside && position != *previous
			*previous = position
			results.Children(func() {
				ui.Column(c.Key("palette-list")).Gap(menuPanelGap).Children(func() {
					if len(entries) == 0 {
						ui.Text(c, "No matching notes or commands").Padding(menuRowPadY, menuRowPadX).FontSize(sizeSmall).TextColor(inkSoft)
						return
					}
					for idx, item := range entries {
						idx, item := idx, item
						row := menuRowFrame(ui.ButtonBase(c.Key("palette:"+item.key)).Justify(ui.Start)).
							Cursor(ui.CursorPointer).
							Role(ui.RoleOption).Label(item.title).PositionInSet(idx+1, len(entries)).TabStop(false)
						if pointerMoved && row.Hovered() && !reveal && a.paletteIndex != idx {
							a.paletteIndex = idx
							c.Invalidate()
						}
						chosen := idx == a.paletteIndex
						// The row's own pointer state: a held click darkens it, and
						// a chosen row still reads as chosen under it.
						chosenPill(row.Checked(chosen), chosen, true, row.Hovered(), row.Pressed())
						if chosen {
							input.ActiveDescendant(row)
							if reveal {
								row.ScrollIntoView()
							}
						}
						if row.Clicked() {
							item.run()
						}
						row.Children(func() {
							metaColor := inkSoft
							if chosen {
								// Secondary ink can fall below the small-text floor
								// on the chosen fill; use primary ink there.
								metaColor = inkNavy
							}
							iconOnCap(c, item.icon, 14, sizeUI, inkSoft)
							lbl := ui.Text(c, item.title).FontSize(sizeUI).TextColor(inkNavy).SingleLine().Grow(1).MinWidth(0)
							if chosen {
								lbl.Bold()
							}
							ui.Text(c, item.subtitle).FontSize(sizeSmall).TextColor(metaColor).Shrink(0)
							if item.shortcut != "" {
								ui.Text(c, item.shortcut).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).
									TextColor(metaColor).Shrink(0)
							}
						})
					}
				})
			})
		})
	})
}
