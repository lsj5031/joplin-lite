package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// The settings dialog's four pages. The sidebar chooses one; only that page
// is built, so Tab never walks fields of a page that is not shown.
const (
	settingsSectionGeneral = iota
	settingsSectionSync
	settingsSectionSecurity
	settingsSectionClipper
)

var settingsSectionNames = []string{"General", "Sync", "Security", "Clipper"}
var settingsSectionIDs = []string{"general", "sync", "security", "clipper"}
var settingsSectionIcons = []*ui.SVG{iconSettings, iconSync, iconLock, iconScissors}

func settingsSectionIndex(id string) int {
	for i, name := range settingsSectionIDs {
		if name == id {
			return i
		}
	}
	return settingsSectionGeneral
}

// settingsRow is one simple setting: a label and one-line description on the
// left and one compact control aligned to the right edge of the form spine.
// Long values, such as keys and URLs, use settingsField instead and take the
// full column width.
func settingsRow(c *ui.Context, key, label, desc string, control func()) ui.Element {
	return settingsRowKey(c, "settings-row-"+key, label, desc, control)
}

func settingsRowKey(c *ui.Context, rowKey, label, desc string, control func()) ui.Element {
	row := ui.Row(c.Key(rowKey)).Width(settingsCardWidth).Gap(space4).AlignItems(ui.Center)
	row.Children(func() {
		left := ui.Column(c).Grow(1).MinWidth(0).Gap(space1)
		left.Children(func() {
			ui.Text(c, label).FontSize(sizeUI).FontWeight(600).TextColor(inkNavy)
			if desc != "" {
				ui.Text(c, desc).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…").Tooltip(desc)
			}
		})
		right := ui.Row(c).Shrink(0).AlignItems(ui.Center)
		right.Children(control)
	})
	return row
}

// settingsDialog is the native settings form: a fixed title, a quiet section
// sidebar with one steady icon per section, one short page of setting rows
// and full-width fields, and a footer separated by a hairline instead of a
// box. The draft, validation and save path are the same as before.
func (a *nativeApp) settingsDialog(c *ui.Context, t *ui.Theme) {
	wasOpen := a.settingsOpen
	a.pollDropbox(c)
	a.modalFrame(c, "settings", &a.settingsOpen, space5, space4, func() {
		// Return saves from a field, as the footer's Save does. A button
		// keeps Return for its own press.
		if c.FocusTakesText() && c.KeyDown(ui.KeyEnter) {
			a.submitSettings()
			if !a.settingsOpen {
				return
			}
		}
		ui.Row(c.Key("settings-title")).Width(settingsDialogContentWidth).Gap(space2).
			AlignItems(ui.Center).Children(func() {
			iconOnCap(c, iconSettings, 16, sizeBrand, routeBlue)
			ui.Text(c, "Settings").FontSize(sizeBrand).Bold()
			ui.Text(c, "·").FontSize(sizeBrand).TextColor(inkSoft)
			ui.Text(c, settingsSectionNames[a.settingsSection]).FontSize(sizeMarkdownH4).
				FontWeight(600).TextColor(inkSoft)
		})

		_, windowH := c.Size()
		// One body height for every section keeps the title, rail, divider,
		// fields and footer on one fixed spine when the section changes. The
		// sidebar's four rows fit in this height at every supported window
		// size, so the rail never scrolls.
		bodyH := min(settingsSyncBodyHeight, max(float32(180), float32(windowH)-2*floatingMargin-176))
		ui.Row(c.Key("settings-body")).Width(settingsDialogContentWidth).Height(bodyH).
			Gap(space5).AlignItems(ui.Stretch).Children(func() {
			a.settingsSidebar(c)
			ui.Box(c).Width(1).Background(hairline).Shrink(0)
			ui.Scroll(c.Key("settings-fields")).TrackScroll(&a.settingsScroll).KeepScrollbars(true).
				ScrollbarStyle(settingsScrollStyle()).Width(settingsScrollWidth).Grow(1).MinHeight(0).
				Children(func() {
					ui.Column(c.Key("settingsCards")).Width(settingsCardWidth).Gap(space4).Shrink(0).
						Children(func() {
							switch a.settingsSection {
							case settingsSectionSync:
								a.settingsSyncPage(c, t)
							case settingsSectionSecurity:
								a.settingsSecurityPage(c, t)
							case settingsSectionClipper:
								a.settingsClipperPage(c, t)
							default:
								a.settingsGeneralPage(c, t)
							}
						})
				})
		})

		if a.settingsErr != "" {
			ui.Text(c, a.settingsErr).FontSize(sizeSmall).TextColor(t.Danger).
				Role(ui.RoleAlert).Width(settingsDialogContentWidth)
		}
		hairlineRule(c)
		ui.Row(c.Key("settings-actions")).Width(settingsDialogContentWidth).Gap(space3).
			Justify(ui.End).Shrink(0).Children(func() {
			if actionButton(c, "Cancel").Label("Cancel settings").MinWidth(80).Clicked() {
				a.cancelDropbox()
				a.dark = a.savedDark
				a.settings.Dark = a.savedDark
				a.settingsOpen = false
			}
			save := dialogPrimary(c, "Save", actionTheme).Label("Save settings").MinWidth(80)
			if a.syncBusy() {
				save = save.Disabled(true).Tooltip("Wait for the sync to finish")
			} else if save.Clicked() {
				a.submitSettings()
			}
		})
	})
	if wasOpen && !a.settingsOpen {
		a.cancelDropbox()
		a.dark = a.savedDark
		a.settings.Dark = a.savedDark
		a.settingsDropboxDraft = nil
	}
	if a.settingsOpen && a.settingsFocusPending {
		a.settingsFocus.Focus(c)
		a.settingsFocusPending = false
	}
}

// settingsSidebar is the section list with one steady icon per section. It
// is one Tab stop; the arrows choose a section, and the first control of the
// new page takes the focus.
func (a *nativeApp) settingsSidebar(c *ui.Context) {
	selected := settingsSectionIDs[a.settingsSection]
	var nav ui.Element
	ui.Column(c).Width(settingsNavWidth).Shrink(0).Children(func() {
		nav = underTheme(c, settingsNavTheme, func() ui.Element {
			return ui.Sidebar(c.Key("settings-nav"), &selected, func() {
				for i, name := range settingsSectionNames {
					item := ui.SidebarItem(c, settingsSectionIDs[i], settingsSectionIcons[i], name).
						Padding(space2, space3).MinHeight(36)
					// ArcMD gives the chosen settings row a tiny soft shadow in
					// light and none in dark; the row stays a plain fill.
					if settingsSectionIDs[i] == selected && !darkPalette {
						item = item.Shadow(0, 1, 3, 0, chosenDropShadow)
					}
				}
			}).Padding(space2).Gap(space1).Grow(1).Scrollbars(false)
		})
	})
	if nav.Changed() {
		a.settingsSection = settingsSectionIndex(selected)
		a.settingsScroll.Y = 0
		a.settingsFocusPending = true
	}
}

// settingsGeneralPage is one appearance row: label and description left,
// the Light/Dark choice right.
func (a *nativeApp) settingsGeneralPage(c *ui.Context, t *ui.Theme) {
	choice := 0
	if a.settings.Dark {
		choice = 1
	}
	changed := false
	ui.Column(c.Key("settings-general")).Padding(space1, 0).Gap(space4).Children(func() {
		settingsSectionLabel(c, "Appearance")
		settingsRow(c, "appearance", "Appearance", "Choose how Joplin Lite looks.", func() {
			group := ui.RadioGroup(c, func() {
				light := ui.Radio(c, &choice, 0, "Light").Justify(ui.Center).MinWidth(64).MinHeight(32).
					Padding(space1, space3).Radius(radiusControl).Border(1, outlineControl)
				if choice == 0 {
					light.Background(tintChosen).Border(1, routeBlue)
				}
				light.Bind(&a.settingsFocus)
				dark := ui.Radio(c, &choice, 1, "Dark").Justify(ui.Center).MinWidth(64).MinHeight(32).
					Padding(space1, space3).Radius(radiusControl).Border(1, outlineControl)
				if choice == 1 {
					dark.Background(tintChosen).Border(1, routeBlue)
				}
			}).Row().Gap(space2).Label("Appearance")
			changed = group.Changed() || (choice == 1) != a.settings.Dark
		})
	})
	if changed {
		a.settings.Dark = choice == 1
		a.dark = a.settings.Dark
	}
}

// settingsField is a full-width field for a long value such as a key or a
// URL: the label and its one-line description sit above the control, and the
// control spans the full form spine.
func (a *nativeApp) settingsField(c *ui.Context, label, desc string, field func()) ui.Element {
	col := ui.Column(c).Width(settingsCardContent).Gap(space2).Children(func() {
		head := ui.Column(c).Width(settingsCardContent).Gap(space1).Children(func() {
			settingsFieldLabel(c, label)
			if desc != "" {
				ui.Text(c, desc).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…").Tooltip(desc)
			}
		})
		_ = head
		field()
	})
	return col
}

// settingsSecretField is a full-width secret field whose label row carries
// its Show switch on the right, beside the label and description.
func (a *nativeApp) settingsSecretField(c *ui.Context, label, desc, showLabel string, field func()) ui.Element {
	col := ui.Column(c).Width(settingsCardContent).Gap(space2).Children(func() {
		ui.Row(c).Width(settingsCardContent).Gap(space3).AlignItems(ui.Center).Children(func() {
			left := ui.Column(c).Grow(1).MinWidth(0).Gap(space1)
			left.Children(func() {
				settingsFieldLabel(c, label)
				if desc != "" {
					ui.Text(c, desc).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…").Tooltip(desc)
				}
			})
			a.settingsRevealSwitch(c, showLabel)
		})
		field()
	})
	return col
}

// settingsSyncPage is the target row, its fields, the connection row and the
// one Connect or Disconnect action. Simple choices are rows; long values such
// as keys, URLs and passwords take the full column width.
func (a *nativeApp) settingsSyncPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-sync")).Padding(space1, 0).Gap(space4).Children(func() {
		settingsSectionLabel(c, "Synchronization")
		settingsRow(c, "target", "Sync target", "Where your notes sync.", func() {
			a.syncTargetPicker(c).Bind(&a.settingsFocus)
		})

		switch a.settings.Target {
		case targetFolder:
			a.settingsField(c, "Sync folder", "Folder the File system target uses.", func() {
				ui.TextInput(c.Key("settings-folder"), &a.settings.LocalDir).
					Placeholder("Folder Joplin's File system target uses").
					Label("Sync folder path").Width(settingsCardContent)
			})
		case targetServer:
			a.settingsField(c, "Server URL", "Base address of your Joplin Server.", func() {
				ui.TextInput(c.Key("settings-url"), &a.settings.ServerURL).
					Placeholder("https://sync.example.com").
					Label("Joplin Server URL").Width(settingsCardContent)
			})
			a.settingsField(c, "Email", "Email for your server account.", func() {
				ui.TextInput(c.Key("settings-user"), &a.settings.Username).
					Label("Server account email").Width(settingsCardContent)
			})
			a.settingsSecretField(c, "Password", "Leave empty to keep the saved password.", "Show server password", func() {
				password := ui.TextInput(c.Key("settings-pass"), &a.settings.Password).
					Placeholder("Leave empty to keep the saved password").
					Label("Server account password").Width(settingsCardContent)
				if !a.settingsReveal {
					password.Password()
				}
			})
		case targetWebDAV, targetNextcloud:
			name := targetLabel(a.settings.Target)
			a.settingsField(c, "Folder URL", "WebDAV folder address for your notes.", func() {
				davURL := ui.TextInput(c.Key("settings-webdav-url"), &a.settings.WebDAVURL).
					Label(name + " folder URL").Width(settingsCardContent)
				if a.settings.Target == targetNextcloud {
					davURL.Placeholder("https://cloud.example.com/remote.php/dav/files/you/Joplin")
				} else {
					davURL.Placeholder("https://dav.example.com/Joplin")
				}
			})
			a.settingsField(c, "Username", "Account name for this server.", func() {
				ui.TextInput(c.Key("settings-webdav-user"), &a.settings.WebDAVUsername).
					Label(name + " username").Width(settingsCardContent)
			})
			a.settingsSecretField(c, "Password", "Leave empty to keep the saved password.", "Show "+name+" password", func() {
				password := ui.TextInput(c.Key("settings-webdav-pass"), &a.settings.WebDAVPassword).
					Placeholder("Leave empty to keep the saved password").
					Label(name + " password").Width(settingsCardContent)
				if !a.settingsReveal {
					password.Password()
				}
				if a.settings.Target == targetNextcloud {
					ui.Text(c, "An app password from Nextcloud ▸ Settings ▸ Security is the one to use here.").
						FontSize(sizeSmall).TextColor(inkSoft).Width(settingsCardContent)
				}
			})
		case targetDropbox:
			a.settingsField(c, "App key", "App key from your Dropbox app console.", func() {
				ui.TextInput(c.Key("settings-dropbox-key"), &a.settings.DropboxAppKey).
					Label("Dropbox app key").Width(settingsCardContent)
			})
			a.settingsSecretField(c, "App secret", "Leave empty to keep the saved secret.", "Show Dropbox app secret", func() {
				secret := ui.TextInput(c.Key("settings-dropbox-secret"), &a.settings.DropboxAppSecret).
					Placeholder("Leave empty to keep the saved secret").
					Label("Dropbox app secret").Width(settingsCardContent)
				if !a.settingsReveal {
					secret.Password()
				}
			})
			a.dropboxSignIn(c, t)
		case targetS3:
			a.settingsField(c, "Endpoint", "Optional endpoint URL; AWS uses its own.", func() {
				ui.TextInput(c.Key("settings-s3-url"), &a.settings.S3URL).
					Placeholder("https://s3.example.com").
					Label("S3 endpoint").Width(settingsCardContent)
			})
			a.settingsField(c, "Region", "Region where your bucket lives.", func() {
				ui.TextInput(c.Key("settings-s3-region"), &a.settings.S3Region).
					Placeholder("us-east-1").
					Label("S3 region").Width(settingsCardContent)
			})
			a.settingsField(c, "Bucket", "Bucket that stores the notes.", func() {
				ui.TextInput(c.Key("settings-s3-bucket"), &a.settings.S3Bucket).
					Label("S3 bucket").Width(settingsCardContent)
			})
			a.settingsField(c, "Access key", "Access key ID for the bucket.", func() {
				ui.TextInput(c.Key("settings-s3-key"), &a.settings.S3AccessKey).
					Label("S3 access key").Width(settingsCardContent)
			})
			a.settingsSecretField(c, "Secret key", "Leave empty to keep the saved secret.", "Show S3 secret key", func() {
				secret := ui.TextInput(c.Key("settings-s3-secret"), &a.settings.S3SecretKey).
					Placeholder("Leave empty to keep the saved secret").
					Label("S3 secret key").Width(settingsCardContent)
				if !a.settingsReveal {
					secret.Password()
				}
			})
			settingsRow(c, "path-style", "Path-style addressing", "Use the bucket path instead of a subdomain.", func() {
				ui.Switch(c, &a.settings.S3ForcePathStyle).Label("Path-style addressing").Radius(9)
			})
		case targetOff:
			ui.Text(c, "Notes stay on this device; nothing is sent anywhere.").
				FontSize(sizeUI).TextColor(inkSoft).Width(settingsCardContent)
		}

		if a.settings.Target != targetDropbox {
			a.settingsConnectionRow(c)
		}
	})
}

// settingsConnectionRow is the state row for a non-Dropbox target: the label
// and one-line description left, the state icon and text on the right.
func (a *nativeApp) settingsConnectionRow(c *ui.Context) {
	status, detail := "Local only", "Nothing leaves this device."
	if a.settings.Target != targetOff {
		status = "Configured for " + targetLabel(a.settings.Target)
		detail = "Save to apply changes."
	}
	settingsRowKey(c, "settings-status-connection", "Connection", detail, func() {
		ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() {
			iconOnCap(c, iconCheck, 13, sizeSmall, routeBlue)
			ui.Text(c, status).FontSize(sizeSmall).TextColor(inkNavy)
		})
	})
}

// settingsSecurityPage is the master password field and the visible E2EE
// state row.
func (a *nativeApp) settingsSecurityPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-security")).Padding(space1, 0).Gap(space4).Children(func() {
		settingsSectionLabel(c, "Encryption")
		ui.Text(c, "Decrypts synced notes on this device. Stored locally in this vault and never sent anywhere.").
			FontSize(sizeUI).TextColor(inkSoft).Width(settingsCardContent)
		if a.settings.MasterPasswordFromKeychain {
			// The official profile keeps the master password in Joplin's
			// Keychain. Show that state without loading or revealing the
			// secret into the dialog draft.
			keychainValue := "Stored in Joplin's Keychain"
			a.settingsField(c, "Master password", "Managed by Joplin's Keychain on this Mac.", func() {
				master := ui.TextInput(c.Key("settings-e2ee"), &keychainValue).
					Label("E2EE master password").Width(settingsCardContent).ReadOnly(true)
				master.Bind(&a.settingsFocus)
			})
			ui.Text(c, "The master password comes from Joplin's Keychain. It is read-only here and is not saved in this profile.").
				FontSize(sizeSmall).TextColor(inkSoft).Width(settingsCardContent)
		} else {
			a.settingsSecretField(c, "Master password", "Password for end-to-end encryption in this vault.", "Show master password", func() {
				master := ui.TextInput(c.Key("settings-e2ee"), &a.settings.MasterPassword).
					Placeholder("Leave empty when E2EE is off").
					Label("E2EE master password").Width(settingsCardContent)
				if !a.settingsReveal {
					master.Password()
				}
				master.Bind(&a.settingsFocus)
			})
		}

		on := strings.TrimSpace(a.settings.MasterPassword) != "" || a.settings.MasterPasswordFromKeychain
		state, ink := "E2EE is off. Add a master password to encrypt synced notes.", amberInk
		icon := iconAlert
		switch {
		case a.settings.MasterPasswordFromKeychain:
			state, ink, icon = "E2EE is on. Using the master password from Joplin's Keychain.", routeBlue, iconCheck
		case a.settings.Target == targetOff && on:
			state, ink, icon = "E2EE is on. Sync is off, so nothing leaves this device.", routeBlue, iconCheck
		case a.settings.Target == targetOff:
			state = "E2EE is off. Sync is off, so nothing leaves this device."
		case on:
			state, ink, icon = "E2EE is on for this vault.", routeBlue, iconCheck
		}
		ui.Row(c.Key("settings-e2ee-state")).Width(settingsCardContent).Gap(space1).AlignItems(ui.Center).Children(func() {
			iconOnCap(c, icon, 13, sizeSmall, ink)
			ui.Text(c, state).FontSize(sizeSmall).TextColor(ink)
		})
	})
}

// settingsClipperPage is the token as one full-width field, with Copy and
// Regenerate on one row under it and the status hint below.
func (a *nativeApp) settingsClipperPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-clipper")).Padding(space1, 0).Gap(space4).Children(func() {
		settingsSectionLabel(c, "Clipper token")
		ui.Text(c, "Copy this token into the Joplin Web Clipper.").
			FontSize(sizeUI).TextColor(inkSoft).Width(settingsCardContent)

		token := strings.TrimSpace(a.settings.APIToken)
		a.settingsField(c, "Token", "The token the Web Clipper sends with each request.", func() {
			field := ui.Row(c.Key("settings-token")).Width(settingsCardContent).Height(32).
				Padding(space2, space3).Border(1, outlineControl).Radius(radiusControl).
				Background(paperRaised).AlignItems(ui.Center).Label("Clipper API token")
			field.Children(func() {
				text := token
				if text == "" {
					text = "No token yet"
				}
				label := ui.Text(c, text).Font(fontMono).FontSize(sizeMono).SingleLine().
					Ellipsis("…").Grow(1).MinWidth(0).Selectable()
				if token == "" {
					label.TextColor(inkSoft)
				} else {
					label.Tooltip(token)
				}
			})
		})

		ui.Row(c.Key("settings-token-actions")).Gap(space2).Children(func() {
			copyToken := actionButton(c, "Copy").Key("settings-token-copy").
				Label("Copy clipper token").Tooltip("Copy the token to the clipboard")
			copyToken.Disabled(token == "")
			if copyToken.Clicked() && token != "" {
				c.Services().WriteClipboard(token)
				a.settingsCopied = true
			}
			regen := actionButton(c, "Regenerate").Key("settings-token-regenerate").
				Tooltip("Replace the token with a fresh one; saving stops the old token")
			if regen.Clicked() {
				if fresh, err := randomToken(); err == nil {
					a.settings.APIToken = fresh
					a.settingsCopied = false
				} else {
					a.settingsErr = err.Error()
				}
			}
			if token == "" {
				regen.Bind(&a.settingsFocus)
			} else {
				copyToken.Bind(&a.settingsFocus)
			}
		})

		note := "Generated on first run. Copy it into the Joplin Web Clipper."
		if token == "" {
			note = "No token yet. Choose Regenerate to make one."
		}
		if a.settingsCopied {
			note = "Copied to the clipboard."
		}
		ui.Text(c, note).FontSize(sizeSmall).TextColor(inkSoft).Width(settingsCardContent)
	})
}

// settingsRevealSwitch is the Show switch on a secret field's label row.
func (a *nativeApp) settingsRevealSwitch(c *ui.Context, label string) ui.Element {
	row := ui.Row(c).Gap(space2).AlignItems(ui.Center).Shrink(0)
	row.Children(func() {
		ui.Text(c, "Show").FontSize(sizeSmall).TextColor(inkSoft)
		ui.Switch(c, &a.settingsReveal).Label(label).Radius(9)
	})
	return row
}
