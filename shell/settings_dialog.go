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

func settingsSectionIndex(id string) int {
	for i, name := range settingsSectionIDs {
		if name == id {
			return i
		}
	}
	return settingsSectionGeneral
}

// settingsDialog is the native settings form: a fixed title, a flat section
// sidebar, one short scrolling page, and a fixed footer. The draft, validation
// and save path are the same as before; only the surface changed.
func (a *nativeApp) settingsDialog(c *ui.Context, t *ui.Theme) {
	wasOpen := a.settingsOpen
	a.pollDropbox(c)
	a.modalFrame(c, "settings", &a.settingsOpen, space4, space3, func() {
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
			iconOnCap(c, iconSettings, 16, sizeBody, routeBlue)
			ui.Text(c, "Settings").FontSize(scaledText(c, 17)).Bold()
			ui.Text(c, "·").FontSize(scaledText(c, 17)).TextColor(inkSoft)
			ui.Text(c, settingsSectionNames[a.settingsSection]).FontSize(scaledText(c, 17)).
				TextColor(inkSoft)
		})

		_, windowH := c.Size()
		bodyH := min(float32(360), max(float32(180), float32(windowH)-2*floatingMargin-130))
		ui.Row(c.Key("settings-body")).Width(settingsDialogContentWidth).Height(bodyH).
			Gap(space4).AlignItems(ui.Stretch).Children(func() {
			a.settingsSidebar(c)
			ui.Box(c).Width(1).Background(hairline).Shrink(0)
			ui.Scroll(c.Key("settings-fields")).TrackScroll(&a.settingsScroll).KeepScrollbars(true).
				ScrollbarStyle(settingsScrollStyle()).Width(settingsScrollWidth).Grow(1).MinHeight(0).
				Children(func() {
					ui.Column(c.Key("settingsCards")).Width(settingsCardWidth).Gap(space3).Shrink(0).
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
			if actionButton(c, "Cancel").Label("Cancel settings").MinWidth(72).Clicked() {
				a.cancelDropbox()
				a.dark = a.savedDark
				a.settings.Dark = a.savedDark
				a.settingsOpen = false
			}
			save := dialogPrimary(c, "Save", actionTheme).Label("Save settings").MinWidth(72)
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

// settingsSidebar is the flat section list. It is one Tab stop; the arrows
// choose a section, and the first control of the new page takes the focus.
func (a *nativeApp) settingsSidebar(c *ui.Context) {
	selected := settingsSectionIDs[a.settingsSection]
	var nav ui.Element
	ui.Column(c).Width(settingsNavWidth).Shrink(0).Children(func() {
		nav = underTheme(c, settingsNavTheme, func() ui.Element {
			return ui.Sidebar(c.Key("settings-nav"), &selected, func() {
				for i, name := range settingsSectionNames {
					ui.SidebarItem(c, settingsSectionIDs[i], nil, name).Padding(8, 12)
				}
			}).Padding(space3).Gap(space1).Grow(1)
		})
	})
	if nav.Changed() {
		a.settingsSection = settingsSectionIndex(selected)
		a.settingsScroll.Y = 0
		a.settingsFocusPending = true
	}
}

// settingsGeneralPage is the appearance choice: two clear choices, not a wide
// pill bar.
func (a *nativeApp) settingsGeneralPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-general")).Padding(8, 0).Gap(space3).Children(func() {
		settingsSectionLabel(c, "Appearance")
		ui.Text(c, "Choose how Joplin Lite looks.").FontSize(sizeUI).TextColor(inkSoft)
		choice := 0
		if a.settings.Dark {
			choice = 1
		}
		group := ui.RadioGroup(c, func() {
			light := ui.Radio(c, &choice, 0, "Light").Grow(1).Padding(space3).
				Radius(radiusControl).Border(1, outlineControl)
			if choice == 0 {
				light.Background(tintChosen)
			}
			light.Bind(&a.settingsFocus)
			dark := ui.Radio(c, &choice, 1, "Dark").Grow(1).Padding(space3).
				Radius(radiusControl).Border(1, outlineControl)
			if choice == 1 {
				dark.Background(tintChosen)
			}
		}).Row().Gap(space2).Label("Appearance")
		if group.Changed() || (choice == 1) != a.settings.Dark {
			a.settings.Dark = choice == 1
			a.dark = a.settings.Dark
		}
	})
}

// settingsSyncPage is the target, its fields, the connection state and the
// one Connect or Disconnect action. A secret's Show switch sits on its label
// row, beside the field it reveals.
func (a *nativeApp) settingsSyncPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-sync")).Padding(8, 0).Gap(space3).Children(func() {
		settingsSectionLabel(c, "Synchronization")
		settingsFieldLabel(c, "Sync target")
		a.syncTargetPicker(c).Bind(&a.settingsFocus)

		switch a.settings.Target {
		case targetFolder:
			settingsFieldLabel(c, "Sync folder")
			ui.TextInput(c.Key("settings-folder"), &a.settings.LocalDir).
				Placeholder("Folder Joplin's File system target uses").
				Label("Sync folder path").Width(settingsCardContent)
		case targetServer:
			settingsFieldLabel(c, "Server URL")
			ui.TextInput(c.Key("settings-url"), &a.settings.ServerURL).
				Placeholder("https://sync.example.com").
				Label("Joplin Server URL").Width(settingsCardContent)
			settingsFieldLabel(c, "Email")
			ui.TextInput(c.Key("settings-user"), &a.settings.Username).
				Label("Server account email").Width(settingsCardContent)
			ui.Row(c).Width(settingsCardContent).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				Children(func() {
					settingsFieldLabel(c, "Password")
					a.settingsRevealSwitch(c, "Show server password")
				})
			password := ui.TextInput(c.Key("settings-pass"), &a.settings.Password).
				Placeholder("Leave empty to keep the saved password").
				Label("Server account password").Width(settingsCardContent)
			if !a.settingsReveal {
				password.Password()
			}
		case targetWebDAV, targetNextcloud:
			name := targetLabel(a.settings.Target)
			settingsFieldLabel(c, "Folder URL")
			davURL := ui.TextInput(c.Key("settings-webdav-url"), &a.settings.WebDAVURL).
				Label(name + " folder URL").Width(settingsCardContent)
			if a.settings.Target == targetNextcloud {
				davURL.Placeholder("https://cloud.example.com/remote.php/dav/files/you/Joplin")
			} else {
				davURL.Placeholder("https://dav.example.com/Joplin")
			}
			settingsFieldLabel(c, "Username")
			ui.TextInput(c.Key("settings-webdav-user"), &a.settings.WebDAVUsername).
				Label(name + " username").Width(settingsCardContent)
			ui.Row(c).Width(settingsCardContent).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				Children(func() {
					settingsFieldLabel(c, "Password")
					a.settingsRevealSwitch(c, "Show "+name+" password")
				})
			password := ui.TextInput(c.Key("settings-webdav-pass"), &a.settings.WebDAVPassword).
				Placeholder("Leave empty to keep the saved password").
				Label(name + " password").Width(settingsCardContent)
			if !a.settingsReveal {
				password.Password()
			}
			if a.settings.Target == targetNextcloud {
				ui.Text(c, "An app password from Nextcloud ▸ Settings ▸ Security is the one to use here.").
					FontSize(sizeSmall).TextColor(inkSoft)
			}
		case targetDropbox:
			settingsFieldLabel(c, "App key")
			ui.TextInput(c.Key("settings-dropbox-key"), &a.settings.DropboxAppKey).
				Label("Dropbox app key").Width(settingsCardContent)
			ui.Row(c).Width(settingsCardContent).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				Children(func() {
					settingsFieldLabel(c, "App secret")
					a.settingsRevealSwitch(c, "Show Dropbox app secret")
				})
			secret := ui.TextInput(c.Key("settings-dropbox-secret"), &a.settings.DropboxAppSecret).
				Placeholder("Leave empty to keep the saved secret").
				Label("Dropbox app secret").Width(settingsCardContent)
			if !a.settingsReveal {
				secret.Password()
			}
			a.dropboxSignIn(c, t)
		case targetS3:
			settingsFieldLabel(c, "Endpoint")
			ui.TextInput(c.Key("settings-s3-url"), &a.settings.S3URL).
				Placeholder("https://s3.example.com").
				Label("S3 endpoint").Width(settingsCardContent)
			settingsFieldLabel(c, "Region")
			ui.TextInput(c.Key("settings-s3-region"), &a.settings.S3Region).
				Placeholder("us-east-1").
				Label("S3 region").Width(settingsCardContent)
			settingsFieldLabel(c, "Bucket")
			ui.TextInput(c.Key("settings-s3-bucket"), &a.settings.S3Bucket).
				Label("S3 bucket").Width(settingsCardContent)
			settingsFieldLabel(c, "Access key")
			ui.TextInput(c.Key("settings-s3-key"), &a.settings.S3AccessKey).
				Label("S3 access key").Width(settingsCardContent)
			ui.Row(c).Width(settingsCardContent).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				Children(func() {
					settingsFieldLabel(c, "Secret key")
					a.settingsRevealSwitch(c, "Show S3 secret key")
				})
			secret := ui.TextInput(c.Key("settings-s3-secret"), &a.settings.S3SecretKey).
				Placeholder("Leave empty to keep the saved secret").
				Label("S3 secret key").Width(settingsCardContent)
			if !a.settingsReveal {
				secret.Password()
			}
			settingsCheckbox(c, &a.settings.S3ForcePathStyle, "Path-style addressing")
		case targetOff:
			ui.Text(c, "Notes stay on this device; nothing is sent anywhere.").
				FontSize(sizeUI).TextColor(inkSoft)
		}

		if a.settings.Target != targetDropbox {
			a.settingsConnectionRow(c)
		}
	})
}

// settingsConnectionRow names the state of a non-Dropbox target. Dropbox has
// its own row with Connect or Disconnect.
func (a *nativeApp) settingsConnectionRow(c *ui.Context) {
	status, detail := "Local only", "Nothing leaves this device."
	if a.settings.Target != targetOff {
		status = "Configured for " + targetLabel(a.settings.Target)
		detail = "Save to apply changes."
	}
	ui.Row(c.Key("settings-connection")).Width(settingsCardContent).Justify(ui.SpaceBetween).
		AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() {
			iconOnCap(c, iconCheck, 13, sizeSmall, routeBlue)
			ui.Text(c, status).FontSize(sizeSmall).TextColor(inkNavy)
		})
		ui.Text(c, detail).FontSize(sizeSmall).TextColor(inkSoft)
	})
}

// settingsSecurityPage is the master password and the visible E2EE state.
func (a *nativeApp) settingsSecurityPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-security")).Padding(8, 0).Gap(space3).Children(func() {
		settingsSectionLabel(c, "Encryption")
		ui.Row(c).Width(settingsCardContent).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			Children(func() {
				settingsFieldLabel(c, "Master password")
				a.settingsRevealSwitch(c, "Show master password")
			})
		master := ui.TextInput(c.Key("settings-e2ee"), &a.settings.MasterPassword).
			Placeholder("Leave empty when E2EE is off").
			Label("E2EE master password").Width(settingsCardContent)
		if !a.settingsReveal {
			master.Password()
		}
		master.Bind(&a.settingsFocus)
		ui.Text(c, "Decrypts synced notes on this device. Stored locally in this vault and never sent anywhere.").
			FontSize(sizeSmall).TextColor(inkSoft)

		on := strings.TrimSpace(a.settings.MasterPassword) != ""
		state, ink := "E2EE is off. Add a master password to encrypt synced notes.", amberInk
		icon := iconAlert
		switch {
		case a.settings.Target == targetOff && on:
			state, ink, icon = "E2EE is on. Sync is off, so nothing leaves this device.", routeBlue, iconCheck
		case a.settings.Target == targetOff:
			state = "E2EE is off. Sync is off, so nothing leaves this device."
		case on:
			state, ink, icon = "E2EE is on for this vault.", routeBlue, iconCheck
		}
		ui.Row(c.Key("settings-e2ee-state")).Gap(space1).AlignItems(ui.Center).Children(func() {
			iconOnCap(c, icon, 13, sizeSmall, ink)
			ui.Text(c, state).FontSize(sizeSmall).TextColor(ink)
		})
	})
}

// settingsClipperPage is the token as a short read-only field, with Copy and
// Regenerate on one row and the hint below.
func (a *nativeApp) settingsClipperPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-clipper")).Padding(8, 0).Gap(space3).Children(func() {
		settingsSectionLabel(c, "Clipper token")
		ui.Text(c, "Copy this token into the Joplin Web Clipper.").
			FontSize(sizeUI).TextColor(inkSoft)

		token := strings.TrimSpace(a.settings.APIToken)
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
		ui.Text(c, note).FontSize(sizeSmall).TextColor(inkSoft)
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
