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
	return settingsRowKeyLines(c, rowKey, label, desc, 0, 0, control)
}

// settingsRowKeyLines is settingsRowKey with optional fixed text heights for
// compact settings rows; zero keeps the theme's own text metrics.
func settingsRowKeyLines(c *ui.Context, rowKey, label, desc string, labelHeight, helperHeight float32, control func()) ui.Element {
	row := ui.Row(c.Key(rowKey)).Width(settingsCardWidth).Gap(space4).AlignItems(ui.Center)
	row.Children(func() {
		left := ui.Column(c).Grow(1).MinWidth(0).Gap(space1)
		left.Children(func() {
			lbl := ui.Text(c, label).FontSize(sizeUI).FontWeight(600).TextColor(inkNavy)
			if labelHeight > 0 {
				lbl = lbl.Height(labelHeight)
			}
			if desc != "" {
				d := ui.Text(c, desc).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…")
				if helperHeight > 0 {
					d = d.Height(helperHeight)
				}
				if d.Truncated() {
					d.Tooltip(desc)
				}
			}
		})
		right := ui.Row(c).Shrink(0).AlignItems(ui.Center)
		right.Children(control)
	})
	return row
}

// settingsFormRow is settingsRow with fixed text heights that keep compact
// settings rows the same height in every text stack.
func settingsFormRow(c *ui.Context, rowKey, label, desc string, control func()) ui.Element {
	return settingsRowKeyLines(c, rowKey, label, desc, settingsFormLabelHeight, settingsFormHelperHeight, control)
}

// settingsInlineRow is a compact settings row: the label and its one-line
// description share one line, and the control keeps the form's right edge.
// It is for a switch row inside a dense form, where saving a whole text line
// keeps every field above the fold.
func settingsInlineRow(c *ui.Context, rowKey, label, desc string, control func()) ui.Element {
	row := ui.Row(c.Key(rowKey)).Width(settingsCardWidth).Gap(space4).AlignItems(ui.Center)
	row.Children(func() {
		left := ui.Row(c).Grow(1).MinWidth(0).Gap(space2).AlignItems(ui.Center)
		left.Children(func() {
			ui.Text(c, label).FontSize(sizeUI).FontWeight(600).TextColor(inkNavy).Shrink(0)
			if desc != "" {
				d := ui.Text(c, desc).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…").MinWidth(0)
				if d.Truncated() {
					d.Tooltip(desc)
				}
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
	a.modalFrameTop(c, "settings", &a.settingsOpen, space5, space4, func() {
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
		// Each page takes the height its own content needs, so General,
		// Security and Clipper do not keep the sync form's tall hollow frame.
		// Every row still shares the same fixed rail width, divider x and form
		// left edge, so changing section changes only the dialog height and
		// the footer stays on its bottom edge.
		sectionBodyH := settingsGeneralBodyHeight
		switch a.settingsSection {
		case settingsSectionSync:
			sectionBodyH = settingsSyncBodyHeightFor(a.settings.Target)
		case settingsSectionSecurity:
			sectionBodyH = settingsStandardBodyHeight
		case settingsSectionClipper:
			sectionBodyH = settingsClipperBodyHeight
		}
		bodyH := min(sectionBodyH, max(float32(180), float32(windowH)-2*floatingMargin-176))
		ui.Row(c.Key("settings-body")).Width(settingsBodyWidth).Height(bodyH).
			Gap(space5).AlignItems(ui.Stretch).Children(func() {
			a.settingsSidebar(c)
			ui.Box(c).Width(1).Background(hairline).Shrink(0)
			ui.Column(c.Key("settings-fields-wrap")).Width(settingsScrollWidth).Grow(1).MinHeight(0).Children(func() {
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
				noteScrollEdge(c, "settings-edge", glassRaisedTone, &a.settingsScroll, true)
			})
		})

		if a.settingsErr != "" {
			ui.Text(c, a.settingsErr).FontSize(sizeSmall).TextColor(errorInk).
				Role(ui.RoleAlert).Width(settingsDialogContentWidth)
		}
		hairlineRule(c)
		ui.Row(c.Key("settings-actions")).Width(settingsDialogContentWidth).Gap(space3).
			AlignItems(ui.Center).Shrink(0).Children(func() {
			if a.settingsSection == settingsSectionSync {
				ui.Row(c.Key("sync-footer-status")).Grow(1).MinWidth(0).
					Gap(space2).AlignItems(ui.Center).Children(func() {
					if a.settings.Target == targetDropbox {
						a.dropboxConnectionStatus(c)
					} else {
						a.settingsConnectionStatus(c)
					}
				})
			} else {
				ui.Spacer(c)
			}
			ui.Row(c.Key("settings-action-buttons")).Gap(space3).AlignItems(ui.Center).Shrink(0).Children(func() {
				if actionButton(c, "Cancel").Label("Cancel settings").MinWidth(80).Clicked() {
					a.cancelDropbox()
					a.dark = a.savedDark
					a.settings.Dark = a.savedDark
					a.settingsOpen = false
				}
				saveLabel := "Save"
				if a.syncBusy() {
					saveLabel = "Saving…"
				}
				save := dialogPrimary(c, saveLabel, actionTheme).Label("Save settings").MinWidth(80)
				if a.syncBusy() {
					save = save.Disabled(true).Tooltip("Wait for the sync to finish")
				} else if save.Clicked() {
					a.submitSettings()
				}
			})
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

// settingsSyncBodyHeightFor fits the sync page to the fields of each target.
// The short Off and File system pages keep the rail height, while the longer
// forms get exactly the room their fields need, up to the tallest S3 form.
func settingsSyncBodyHeightFor(target int) float32 {
	switch target {
	case targetServer, targetWebDAV:
		return 332
	case targetNextcloud:
		return 352
	case targetDropbox:
		return 244
	case targetS3:
		return 360
	default:
		return settingsGeneralBodyHeight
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

// settingsGeneralPage is one appearance row: the label left and the
// Light/Dark choice right. The row label carries the meaning, so no section
// heading or helper sentence repeats it.
func (a *nativeApp) settingsGeneralPage(c *ui.Context, t *ui.Theme) {
	choice := 0
	if a.settings.Dark {
		choice = 1
	}
	changed := false
	ui.Column(c.Key("settings-general")).Height(settingsGeneralBodyHeight).Padding(space1, 0).Gap(space4).
		Justify(ui.SpaceBetween).Children(func() {
		settingsRow(c, "appearance", "Appearance", "", func() {
			group := ui.RadioGroup(c, func() {
				light := ui.Radio(c, &choice, 0, "Light").Justify(ui.Center).MinWidth(64).MinHeight(32).
					Padding(space1, space3).Radius(radiusControl).Border(1, ui.Transparent)
				if choice == 0 {
					light.Background(selectionFill)
				} else {
					light.Background(faceSurface())
				}
				light = faceShadow(light)
				light.Bind(&a.settingsFocus)
				dark := ui.Radio(c, &choice, 1, "Dark").Justify(ui.Center).MinWidth(64).MinHeight(32).
					Padding(space1, space3).Radius(radiusControl).Border(1, ui.Transparent)
				if choice == 1 {
					dark.Background(selectionFill)
				} else {
					dark.Background(faceSurface())
				}
				dark = faceShadow(dark)
				_ = dark
			}).Row().Gap(space2).Label("Appearance")
			changed = group.Changed() || (choice == 1) != a.settings.Dark
		})
		a.settingsIdentity(c)
	})
	if changed {
		a.settings.Dark = choice == 1
		a.dark = a.settings.Dark
	}
}

// settingsIdentityState is the one quiet line in General that names the
// app's current sync and encryption state.
func settingsIdentityState(s desktopSettings) string {
	syncState := "Sync off"
	if s.Target != targetOff {
		syncState = "Sync " + targetLabel(s.Target)
	}
	e2ee := "E2EE off"
	if s.MasterPasswordFromKeychain || strings.TrimSpace(s.MasterPassword) != "" {
		e2ee = "E2EE on"
	}
	return syncState + " · " + e2ee
}

// settingsIdentity is the General page's bottom anchor: the app mark, name,
// version and one quiet state line. In a tall window it fills the space the
// four-row navigation opens instead of leaving a hollow body under Appearance.
func (a *nativeApp) settingsIdentity(c *ui.Context) ui.Element {
	block := ui.Column(c.Key("settings-identity")).Width(settingsCardWidth).Gap(space2)
	block.Children(func() {
		ui.Divider(c)
		ui.Row(c).Width(settingsCardWidth).Gap(space3).AlignItems(ui.Center).Children(func() {
			markSized(c, 24)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Joplin Lite").Font(fontHeading).FontSize(sizeUI).FontWeight(600).TextColor(inkNavy)
					ui.Text(c.Key("settings-identity-version"), appVersion).Font(fontMono).FontSize(sizeMonoSm).TextColor(inkSoft)
				})
				ui.Text(c.Key("settings-identity-state"), settingsIdentityState(a.settings)).
					FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…")
			})
		})
	})
	return block
}

// settingsField is a full-width field for a long value such as a key or a
// URL: the label and its one-line description sit above the control, and the
// control spans the full form spine.
func (a *nativeApp) settingsField(c *ui.Context, label, desc string, field func()) ui.Element {
	return a.settingsFieldWidthLine(c, settingsCardContent, label, desc, 0, field)
}

// settingsFormField is settingsField with the compact form helper height, so
// each settings form keeps its fixed height budget on every platform.
func (a *nativeApp) settingsFormField(c *ui.Context, label, desc string, field func()) ui.Element {
	return a.settingsFieldWidthLine(c, settingsCardContent, label, desc, settingsFormHelperHeight, field)
}

// settingsFieldWidth is settingsField at a caller's width: a full form row or
// one half of a paired row.
func (a *nativeApp) settingsFieldWidth(c *ui.Context, width float32, label, desc string, field func()) ui.Element {
	return a.settingsFieldWidthLine(c, width, label, desc, 0, field)
}

func (a *nativeApp) settingsFormFieldWidth(c *ui.Context, width float32, label, desc string, field func()) ui.Element {
	return a.settingsFieldWidthLine(c, width, label, desc, settingsFormHelperHeight, field)
}

func (a *nativeApp) settingsFieldWidthLine(c *ui.Context, width float32, label, desc string, helperHeight float32, field func()) ui.Element {
	col := ui.Column(c).Width(width).Gap(space2).Children(func() {
		head := ui.Column(c).Width(width).Gap(space1).Children(func() {
			ui.Row(c).Width(width).MinHeight(settingsLabelRowHeight).AlignItems(ui.Center).Children(func() {
				settingsFieldLabel(c, label)
			})
			settingsFieldDescLine(c, desc, width, helperHeight)
		})
		_ = head
		field()
	})
	return col
}

// settingsFieldDescLine is the quiet helper line under a field label. A line
// that has to cut short carries the full sentence on hover.
func settingsFieldDescLine(c *ui.Context, desc string, width, helperHeight float32) {
	if desc == "" {
		return
	}
	d := ui.Text(c, desc).FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…")
	if helperHeight > 0 {
		d = d.Height(helperHeight)
	}
	if width > 0 {
		d.Width(width)
	}
	if d.Truncated() {
		d.Tooltip(desc)
	}
}

// settingsSecretField is a full-width secret field whose label row carries
// its Show switch on the right, beside the label and description.
func (a *nativeApp) settingsSecretField(c *ui.Context, label, desc, showLabel string, field func()) ui.Element {
	return a.settingsSecretFieldWidthLine(c, settingsCardContent, label, desc, showLabel, 0, field)
}

func (a *nativeApp) settingsFormSecretField(c *ui.Context, label, desc, showLabel string, field func()) ui.Element {
	return a.settingsSecretFieldWidthLine(c, settingsCardContent, label, desc, showLabel, settingsFormHelperHeight, field)
}

// settingsSecretFieldWidth keeps the Show switch on a secret field at either
// width. In a paired row the label and switch share the top line and the
// helper sentence gets the full half-row below them, so it is not squeezed
// into what is left beside the switch.
func (a *nativeApp) settingsSecretFieldWidth(c *ui.Context, width float32, label, desc, showLabel string, field func()) ui.Element {
	return a.settingsSecretFieldWidthLine(c, width, label, desc, showLabel, 0, field)
}

func (a *nativeApp) settingsFormSecretFieldWidth(c *ui.Context, width float32, label, desc, showLabel string, field func()) ui.Element {
	return a.settingsSecretFieldWidthLine(c, width, label, desc, showLabel, settingsFormHelperHeight, field)
}

func (a *nativeApp) settingsSecretFieldWidthLine(c *ui.Context, width float32, label, desc, showLabel string, helperHeight float32, field func()) ui.Element {
	col := ui.Column(c).Width(width).Gap(space2).Children(func() {
		if width < settingsCardWidth {
			head := ui.Column(c).Width(width).Gap(space1).Children(func() {
				ui.Row(c).Width(width).MinHeight(settingsLabelRowHeight).Gap(space2).AlignItems(ui.Center).Children(func() {
					settingsFieldLabel(c, label)
					ui.Spacer(c)
					a.settingsRevealSwitch(c, showLabel)
				})
				settingsFieldDescLine(c, desc, width, helperHeight)
			})
			_ = head
		} else {
			ui.Row(c).Width(width).Gap(space3).AlignItems(ui.Center).Children(func() {
				left := ui.Column(c).Grow(1).MinWidth(0).Gap(space1)
				left.Children(func() {
					ui.Row(c).Width(width).MinHeight(settingsLabelRowHeight).AlignItems(ui.Center).Children(func() {
						settingsFieldLabel(c, label)
					})
					settingsFieldDescLine(c, desc, 0, helperHeight)
				})
				a.settingsRevealSwitch(c, showLabel)
			})
		}
		field()
	})
	return col
}

// settingsFieldPair is one row of two short sync fields. Both columns share
// the same width and baseline so labels, inputs and the Show switch line up
// across the pair.
func settingsFieldPair(c *ui.Context, key string) ui.Element {
	return ui.Row(c.Key(key)).Width(settingsCardWidth).Gap(space4).AlignItems(ui.Start)
}

// settingsSyncPage is the target row, its fields, the connection row and the
// one Connect or Disconnect action. Simple choices are rows; long values such
// as keys, URLs and passwords take the full column width.
func (a *nativeApp) settingsSyncPage(c *ui.Context, t *ui.Theme) {
	// The sync page uses a tighter vertical rhythm than the short pages:
	// one section heading, the target row, then compact fields. Related short
	// fields share a two-column row so every field stays above the fold at
	// 900x634; the connection row lives in the fixed footer and never scrolls
	// away. The scroll edge fade and the scrollbar gutter stay for long pages
	// and larger text.
	ui.Column(c.Key("settings-sync")).Padding(space1, 0).Gap(space2).Children(func() {
		settingsSectionLabel(c, "Synchronization")
		settingsFormRow(c, "target", "Sync target", "Where your notes sync.", func() {
			a.syncTargetPicker(c).Bind(&a.settingsFocus)
		})

		switch a.settings.Target {
		case targetFolder:
			a.settingsFormField(c, "Sync folder", "Folder the File system target uses.", func() {
				faceFormInput(c, "settings-folder", &a.settings.LocalDir).
					Placeholder("Folder Joplin's File system target uses").
					Label("Sync folder path").Width(settingsCardContent)
			})
		case targetServer:
			a.settingsFormField(c, "Server URL", "Base address of your Joplin Server.", func() {
				faceFormInput(c, "settings-url", &a.settings.ServerURL).
					Placeholder("https://sync.example.com").
					Label("Joplin Server URL").Width(settingsCardContent)
			})
			a.settingsFormField(c, "Email", "Email for your server account.", func() {
				faceFormInput(c, "settings-user", &a.settings.Username).
					Label("Server account email").Width(settingsCardContent)
			})
			a.settingsFormSecretField(c, "Password", "Leave empty to keep the saved password.", "Show server password", func() {
				password := faceFormInput(c, "settings-pass", &a.settings.Password).
					Placeholder("Leave empty to keep the saved password").
					Label("Server account password").Width(settingsCardContent)
				if !a.settingsReveal {
					password.Password()
				}
			})
		case targetWebDAV:
			name := targetLabel(a.settings.Target)
			a.settingsFormField(c, "Folder URL", "WebDAV folder address for your notes.", func() {
				davURL := faceFormInput(c, "settings-webdav-url", &a.settings.WebDAVURL).
					Label(name + " folder URL").Width(settingsCardContent)
				davURL.Placeholder("https://dav.example.com/Joplin")
			})
			a.settingsFormField(c, "Username", "Account name for this server.", func() {
				faceFormInput(c, "settings-webdav-user", &a.settings.WebDAVUsername).
					Label(name + " username").Width(settingsCardContent)
			})
			a.settingsFormSecretField(c, "Password", "Leave empty to keep the saved password.", "Show "+name+" password", func() {
				password := faceFormInput(c, "settings-webdav-pass", &a.settings.WebDAVPassword).
					Placeholder("Leave empty to keep the saved password").
					Label(name + " password").Width(settingsCardContent)
				if !a.settingsReveal {
					password.Password()
				}
			})
		case targetNextcloud:
			// Nextcloud keeps its password hint on the full-width field: the
			// wrapped app-password sentence needs the whole spine to read.
			name := targetLabel(a.settings.Target)
			a.settingsFormField(c, "Folder URL", "WebDAV folder address for your notes.", func() {
				davURL := faceFormInput(c, "settings-webdav-url", &a.settings.WebDAVURL).
					Label(name + " folder URL").Width(settingsCardContent)
				davURL.Placeholder("https://cloud.example.com/remote.php/dav/files/you/Joplin")
			})
			a.settingsFormField(c, "Username", "Account name for this server.", func() {
				faceFormInput(c, "settings-webdav-user", &a.settings.WebDAVUsername).
					Label(name + " username").Width(settingsCardContent)
			})
			a.settingsFormSecretField(c, "Password", "Leave empty to keep the saved password.", "Show "+name+" password", func() {
				password := faceFormInput(c, "settings-webdav-pass", &a.settings.WebDAVPassword).
					Placeholder("Leave empty to keep the saved password").
					Label(name + " password").Width(settingsCardContent)
				if !a.settingsReveal {
					password.Password()
				}
				ui.Text(c, "An app password from Nextcloud ▸ Settings ▸ Security is the one to use here.").
					FontSize(sizeSmall).TextColor(inkSoft).Height(settingsFormHelperHeight).Width(settingsCardContent)
			})
		case targetDropbox:
			a.settingsFormField(c, "App key", "App key from your Dropbox app console.", func() {
				faceFormInput(c, "settings-dropbox-key", &a.settings.DropboxAppKey).
					Label("Dropbox app key").Width(settingsCardContent)
			})
			a.settingsFormSecretField(c, "App secret", "Leave empty to keep the saved secret.", "Show Dropbox app secret", func() {
				secret := faceFormInput(c, "settings-dropbox-secret", &a.settings.DropboxAppSecret).
					Placeholder("Leave empty to keep the saved secret").
					Label("Dropbox app secret").Width(settingsCardContent)
				if !a.settingsReveal {
					secret.Password()
				}
			})
			if a.settingsDropboxErr != "" {
				ui.Text(c, a.settingsDropboxErr).FontSize(sizeSmall).TextColor(errorInk).Width(settingsCardContent)
			}
		case targetS3:
			a.settingsFormField(c, "Endpoint", "Optional endpoint URL; AWS uses its own.", func() {
				faceFormInput(c, "settings-s3-url", &a.settings.S3URL).
					Placeholder("https://s3.example.com").
					Label("S3 endpoint").Width(settingsCardContent)
			})
			settingsFieldPair(c, "settings-pair-s3-location").Children(func() {
				a.settingsFormFieldWidth(c, settingsFieldPairWidth, "Region", "Region where your bucket lives.", func() {
					faceFormInput(c, "settings-s3-region", &a.settings.S3Region).
						Placeholder("us-east-1").
						Label("S3 region").Width(settingsFieldPairWidth)
				})
				a.settingsFormFieldWidth(c, settingsFieldPairWidth, "Bucket", "Bucket that stores the notes.", func() {
					faceFormInput(c, "settings-s3-bucket", &a.settings.S3Bucket).
						Label("S3 bucket").Width(settingsFieldPairWidth)
				})
			})
			settingsFieldPair(c, "settings-pair-s3-keys").Children(func() {
				a.settingsFormFieldWidth(c, settingsFieldPairWidth, "Access key", "Access key ID for the bucket.", func() {
					faceFormInput(c, "settings-s3-key", &a.settings.S3AccessKey).
						Label("S3 access key").Width(settingsFieldPairWidth)
				})
				a.settingsFormSecretFieldWidth(c, settingsFieldPairWidth, "Secret key", "Leave empty to keep the saved secret.", "Show S3 secret key", func() {
					secret := faceFormInput(c, "settings-s3-secret", &a.settings.S3SecretKey).
						Placeholder("Leave empty to keep the saved secret").
						Label("S3 secret key").Width(settingsFieldPairWidth)
					if !a.settingsReveal {
						secret.Password()
					}
				})
			})
			settingsInlineRow(c, "settings-row-path-style", "Path-style addressing", "Use the bucket path instead of a subdomain.", func() {
				ui.Switch(c, &a.settings.S3ForcePathStyle).Label("Path-style addressing").Radius(9)
			})
		case targetOff:
			// The fixed footer already says local only with its reason; no
			// second sentence repeats it.
		}
	})
}

// settingsConnectionStatus is the non-Dropbox connection state in the fixed
// footer. It stays visible while long pages scroll, beside Cancel and Save.
func (a *nativeApp) settingsConnectionStatus(c *ui.Context) {
	status := "Local only"
	if a.settings.Target != targetOff {
		status = "Configured for " + targetLabel(a.settings.Target)
	}
	iconOnCap(c, iconCheck, 13, sizeSmall, routeBlue)
	ui.Text(c, status).FontSize(sizeSmall).TextColor(inkNavy).SingleLine().Ellipsis("…")
}

// dropboxConnectionStatus is the Dropbox connection state and its Connect or
// Disconnect action in the fixed footer, so the primary account action never
// scrolls below the fold.
func (a *nativeApp) dropboxConnectionStatus(c *ui.Context) {
	switch {
	case a.settingsDropboxBusy:
		ui.Text(c, "Waiting for Dropbox sign-in…").FontSize(sizeSmall).TextColor(inkSoft).SingleLine().Ellipsis("…")
	case a.settingsDropboxConnected:
		name := a.settingsDropboxAccount
		if name == "" {
			name = "your account"
		}
		status := "Connected as " + name
		iconOnCap(c, iconCheck, 13, sizeSmall, routeBlue)
		line := ui.Text(c, status).FontSize(sizeSmall).TextColor(inkNavy).SingleLine().Ellipsis("…")
		if line.Truncated() {
			line.Tooltip(status)
		}
		if actionButton(c, "Disconnect").Label("Disconnect Dropbox").Clicked() {
			a.disconnectDropbox()
		}
	default:
		ui.Text(c, "Not connected").FontSize(sizeSmall).TextColor(inkSoft)
		if actionButton(c, "Connect").Label("Connect Dropbox").Clicked() {
			a.connectDropbox()
		}
	}
}

// settingsSecurityPage is the master password field and the visible E2EE
// state row.
func (a *nativeApp) settingsSecurityPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-security")).Padding(space1, 0).Gap(space4).Children(func() {
		settingsSectionLabel(c, "Encryption")
		// The fixed card width wraps this sentence to two 15.3 DIP lines on
		// macOS; pin the two-line box so Overpass does not make it taller.
		ui.Text(c, "Decrypts synced notes on this device. Stored locally in this vault and never sent anywhere.").
			FontSize(sizeUI).TextColor(inkSoft).Height(2 * settingsFormLabelHeight).Width(settingsCardContent)
		if a.settings.MasterPasswordFromKeychain {
			// The official profile keeps the master password in Joplin's
			// Keychain. Show that state without loading or revealing the
			// secret into the dialog draft.
			keychainValue := "Stored in Joplin's Keychain"
			a.settingsField(c, "Master password", "", func() {
				master := faceFormInput(c, "settings-e2ee", &keychainValue).
					Label("E2EE master password").Width(settingsCardContent).ReadOnly(true)
				master.Bind(&a.settingsFocus)
			})
			ui.Text(c, "The master password comes from Joplin's Keychain. It is read-only here and is not saved in this profile.").
				FontSize(sizeSmall).TextColor(inkSoft).Width(settingsCardContent)
		} else {
			a.settingsSecretField(c, "Master password", "", "Show master password", func() {
				master := faceFormInput(c, "settings-e2ee", &a.settings.MasterPassword).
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
			ui.Text(c, state).FontSize(sizeSmall).TextColor(ink).Height(settingsFormHelperHeight)
		})
	})
}

// settingsClipperPage is the token as one full-width field, with Copy and
// Regenerate on one row under it and the status hint below.
func (a *nativeApp) settingsClipperPage(c *ui.Context, t *ui.Theme) {
	ui.Column(c.Key("settings-clipper")).Padding(space1, 0).Gap(space4).Children(func() {
		settingsSectionLabel(c, "Web Clipper")

		token := strings.TrimSpace(a.settings.APIToken)
		a.settingsFormField(c, "Token", "The token the Web Clipper sends with each request.", func() {
			field := ui.Row(c.Key("settings-token")).Width(settingsCardContent).Height(32).
				Padding(space2, space3).Border(1, ui.Transparent).Radius(radiusControl).
				Background(faceSurface()).AlignItems(ui.Center).Label("Clipper API token")
			field = faceShadow(field)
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
				Label("Copy clipper token").Tooltip("Copy the token to the clipboard").
				Height(settingsFormInputHeight)
			copyToken.Disabled(token == "")
			if copyToken.Clicked() && token != "" {
				c.Services().WriteClipboard(token)
				a.settingsCopied = true
			}
			regen := actionButton(c, "Regenerate").Key("settings-token-regenerate").
				Tooltip("Replace the token with a fresh one; saving stops the old token").
				Height(settingsFormInputHeight)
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

		note := "Generated on first run."
		if token == "" {
			note = "No token yet. Choose Regenerate to make one."
		}
		if a.settingsCopied {
			note = "Copied to the clipboard."
		}
		ui.Text(c, note).FontSize(sizeSmall).TextColor(inkSoft).Height(settingsFormHelperHeight).Width(settingsCardContent)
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
