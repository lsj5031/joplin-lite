package main

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// settingSavedSearches holds the saved searches as JSON in the vault's local
// key_values table: they belong to this device (like the other desktop
// settings) and are not part of the synced note data.
const settingSavedSearches = "desktop.saved_searches"

type savedSearch struct {
	Name  string `json:"name"`
	Query string `json:"query"`
}

// loadSavedSearches reads the list. A malformed value is ignored rather than
// blocking startup; the next save overwrites it.
func (a *nativeApp) loadSavedSearches() {
	raw, err := a.svc.Setting(settingSavedSearches)
	if err != nil || raw == "" {
		return
	}
	var list []savedSearch
	if json.Unmarshal([]byte(raw), &list) != nil {
		return
	}
	a.savedSearches = list
}

func (a *nativeApp) persistSavedSearches(list []savedSearch) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := a.svc.SetSetting(settingSavedSearches, string(raw)); err != nil {
		return err
	}
	a.savedSearches = list
	return nil
}

// openSaveSearch starts the name dialog for the current query.
func (a *nativeApp) openSaveSearch() {
	if strings.TrimSpace(a.query) == "" {
		return
	}
	a.savedMenuOpen = false
	a.savedName = ""
	a.savedErr = ""
	a.savedOpen = true
}

// submitSavedSearch stores the query under the given name, replacing an
// existing entry with the same name (case-insensitively).
func (a *nativeApp) submitSavedSearch() {
	name := strings.TrimSpace(a.savedName)
	query := strings.TrimSpace(a.query)
	switch {
	case name == "":
		a.savedErr = "Give the search a name."
		return
	case query == "":
		a.savedErr = "Search for something first."
		return
	}

	next := make([]savedSearch, 0, len(a.savedSearches)+1)
	replaced := false
	for _, s := range a.savedSearches {
		if strings.EqualFold(s.Name, name) {
			s.Query = query
			replaced = true
		}
		next = append(next, s)
	}
	if !replaced {
		next = append(next, savedSearch{Name: name, Query: query})
	}
	if err := a.persistSavedSearches(next); err != nil {
		a.savedErr = err.Error()
		return
	}
	a.savedOpen = false
	a.savedErr = ""
}

// applySavedSearch runs a saved query in the current filter context.
func (a *nativeApp) applySavedSearch(s savedSearch) {
	a.savedMenuOpen = false
	a.query = s.Query
	a.reloadNotes()
}

// deleteSavedSearch removes an entry and persists the rest. A failed write
// leaves the list untouched.
func (a *nativeApp) deleteSavedSearch(name string) {
	next := make([]savedSearch, 0, len(a.savedSearches))
	for _, s := range a.savedSearches {
		if !strings.EqualFold(s.Name, name) {
			next = append(next, s)
		}
	}
	if err := a.persistSavedSearches(next); err != nil {
		// Not the note-save strip: this is a saved search, not a note.
		a.queueToast(ui.Toast{
			ID:      "saved-search-delete",
			Title:   "Could not delete “" + name + "”: " + err.Error(),
			Type:    "info",
			Timeout: 6 * time.Second,
		})
	}
}

// savedSearchDialog asks for the name to save the active query under.
func (a *nativeApp) savedSearchDialog(c *ui.Context, t *ui.Theme) {
	if a.savedDelete != "" {
		open := true
		if a.confirmDialog(c, "delete-saved-search", dangerTheme, &open, "Delete saved search?",
			"Remove “"+a.savedDelete+"” from this device? Your notes are not deleted.", "Delete saved search") == 1 {
			a.deleteSavedSearch(a.savedDelete)
		}
		if !open {
			a.savedDelete = ""
		}
	}
	a.modal(c, "saved-search", &a.savedOpen, func() {
		ui.Text(c, "Save this search").FontSize(scaledText(c, 17)).Bold()
		ui.Text(c, "Saving \""+clip(a.query, 60)+"\"").FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
		input := ui.TextInput(c.Key("saved-search-name"), &a.savedName).
			Placeholder("Name, e.g. Work TODOs").
			Label("Saved search name").
			Width(280).
			AutoFocus()
		replacing := false
		for _, s := range a.savedSearches {
			if strings.EqualFold(s.Name, strings.TrimSpace(a.savedName)) {
				replacing = true
				ui.Text(c, "This replaces “"+s.Name+"” ("+clip(s.Query, 60)+").").MaxWidth(280).FontSize(scaledText(c, 12)).TextColor(amberInk)
				break
			}
		}
		if input.Submitted() && !replacing {
			a.submitSavedSearch()
		}
		if a.savedErr != "" {
			ui.Text(c, a.savedErr).FontSize(scaledText(c, 12)).TextColor(t.Danger)
		}
		ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
			if actionButton(c, "Cancel").Clicked() {
				a.savedOpen = false
			}
			action := "Save"
			if replacing {
				action = "Replace saved search"
			}
			if dialogPrimary(c, action, actionTheme).Clicked() {
				a.submitSavedSearch()
			}
		})
	})
}

// savedSearchMenu lists the saved searches; each row applies the query and
// has its own delete action, so a row is never both.
func (a *nativeApp) savedSearchMenu(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Width(238).Gap(0).Children(func() {
		ui.Row(c).Padding(space1, space1+space3).Children(func() {
			ui.Text(c, "Saved searches").FontSize(sizeLabel).TextColor(t.TextMuted)
		})
		if len(a.savedSearches) == 0 {
			ui.Row(c).Padding(space2, space1+space3).Children(func() {
				ui.Text(c, "No saved searches yet").FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
			})
		} else {
			height := min(float32(len(a.savedSearches))*40, float32(240))
			ui.Scroll(c).Height(height).Shrink(0).Children(func() {
				ui.Column(c).Children(func() {
					for _, s := range a.savedSearches {
						ui.Row(c.Key("saved:" + s.Name)).Padding(space1).Gap(space1).AlignItems(ui.Center).Children(func() {
							apply := menuRow(c, "saved-apply:"+s.Name, false).Label("Apply saved search " + s.Name).Shrink(1).MinWidth(0).Grow(1)
							if apply.Clicked() {
								a.applySavedSearch(s)
							}
							apply.Children(func() {
								ui.Text(c, s.Name).Grow(1).MinWidth(0).SingleLine().Tooltip(s.Query)
							})
							if iconButton(c, "delete-saved-search:"+s.Name, iconClose, "Delete saved search "+s.Name, "Delete saved search").Clicked() {
								a.savedMenuOpen = false
								a.savedDelete = s.Name
							}
						})
					}
				})
			})
		}
		ui.Divider(c)
		if strings.TrimSpace(a.query) == "" {
			ui.Row(c).Padding(space2, space1+space3).Children(func() {
				ui.Text(c, "Search first to save it").FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
			})
			return
		}
		entry := menuRow(c, "save-current-search", false).Label("Save current search")
		if entry.Clicked() {
			a.openSaveSearch()
		}
		entry.Children(func() { ui.Text(c, "Save current search…") })
	})
}
