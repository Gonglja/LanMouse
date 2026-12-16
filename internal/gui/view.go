package gui

import (
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/hotkey"
	"github.com/Gonglja/LanMouse/internal/version"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

var (
	rootStyle        = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal))
	sidebarStyle     = s.Of(s.Width(168), s.Height(s.Fill), s.Padding(10), s.Gap(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	mainStyle        = s.Of(s.Grow(1), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(s.Palette.Background))
	topBarStyle      = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(10, 16), s.Gap(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	scrollStyle      = s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(16))
	contentStyle     = s.Of(s.Width(s.Fill), s.Gap(14))
	cardStyle        = s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	rowStyle         = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	rowWrapStyle     = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Wrap(true))
	stepBtnStyle     = s.Of(s.Width(32), s.Padding(0), s.Justify(s.Center))
	titleStyle       = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	headingStyle     = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	mutedStyle       = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	smallStyle       = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	sectionStyle     = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
	statusPill       = s.Of(s.Direction(s.Horizontal), s.Gap(7), s.Align(s.Center), s.Padding(7, 12), s.Radius(999), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	gridCellStyle    = s.Of(s.Grow(1), s.Padding(10), s.Gap(6), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	dragCardStyle    = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(4), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))
	monoStyle        = s.Of(s.Font("monospace"), s.FontSize(12))
	transferBarStyle = s.Of(s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	transferRowStyle = s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4))

	settingListStyle    = s.Of(s.Width(s.Fill), s.Gap(0))
	settingRowStyle     = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(16), s.Align(s.Center), s.PaddingY(7))
	settingControlStyle = s.Of(s.Width(200), s.NoShrink(true), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8))
	settingWideControl  = s.Of(settingControlStyle, s.Width(260))

	// The role switch is a segmented control: a recessed track holding two
	// equal segments that share its width, so neither can spill past the
	// frame.
	roleSwitchStyle = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.Radius(9), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	roleTabStyle    = s.Of(s.Width(0), s.Grow(1), s.NoShrink(false), s.MaxLines(1), s.Padding(5, 6), s.Radius(7), s.BorderWidth(0), s.Justify(s.Center), s.FontSize(12))
	roleTabActive   = s.Of(roleTabStyle, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
	roleTabIdle     = s.Of(roleTabStyle, s.Background(s.Palette.Background), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))

	// The default themes fade the accent to gray when the window is inactive
	// (the mouse leaves or another window takes the keyboard). Keep the accent
	// color there so primary buttons and accent controls stay recognizable.
	appLightTheme = sync.OnceValue(func() *ui.Theme {
		th := *ui.LightTheme()
		th.InactiveAccent = th.Accent
		return &th
	})
	appDarkTheme = sync.OnceValue(func() *ui.Theme {
		th := *ui.DarkTheme()
		th.InactiveAccent = th.Accent
		return &th
	})
)

// primaryAction, secondaryAction and dangerAction keep buttons consistent:
// at most one primary action per card, plain buttons for everything else and
// a red label for destructive actions.
func primaryAction(label string, disabled func() bool, onClick func()) {
	btn := ui.PrimaryButton(label)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	btn.OnClick(onClick)
}

func secondaryAction(label string, disabled func() bool, onClick func()) {
	btn := ui.Button(label)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	btn.OnClick(onClick)
}

func dangerAction(label string, onClick func()) {
	ui.Button(label).Style(s.TextColor(s.Palette.Danger)).OnClick(onClick)
}

func stepButton(label string, onClick func()) {
	ui.Button(label).Style(stepBtnStyle).OnClick(onClick)
}

// saveBar renders the shared bottom-of-page save row: one primary "Save
// settings" button followed by the page notice.
func (a *App) saveBar(onClick func()) {
	ui.Row().Style(rowStyle).Children(func() {
		primaryAction(tr("Save settings"), nil, onClick)
		ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
	})
}

func modeName(v string) string {
	if v == "client" {
		return tr("Client")
	}
	return tr("Server")
}

func optionName(v string) string {
	if v == "" {
		return tr("(empty)")
	}
	return v
}

func receiveModeName(v string) string {
	switch filetransfer.NormalizeReceiveMode(v) {
	case filetransfer.ReceiveModeConfirm:
		return tr("Ask before keeping received files")
	case filetransfer.ReceiveModeForce:
		return tr("Force receive into a folder")
	default:
		return tr("Receive into inbox automatically")
	}
}

func (a *App) pageTitle(p string) string {
	switch p {
	case "overview":
		return tr("Overview")
	case "computers":
		return tr("Computers")
	case "files":
		return tr("File transfer")
	case "hotkeys":
		return tr("Hotkeys")
	case "settings":
		if a.isClient() {
			return tr("Client settings")
		}
		return tr("Server settings")
	case "security":
		return tr("Security")
	case "logs":
		return tr("Logs")
	}
	return "Lan Mouse"
}

func (a *App) view() {
	ui.Current().SetThemes(appLightTheme(), appDarkTheme())
	_ = a.langRev.Get()
	// The window body runs once; reactive Show rebuilds the workspace when
	// the top-left role tab changes.
	ui.Show(func() bool { return a.role == nil || a.role.Get() != "client" }, func() { a.workspace("server") }, func() { a.workspace("client") })
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.page.Set("overview") })
	ui.Shortcut(ui.Cmd, ui.Key2, func() {
		if a.isServer() {
			a.page.Set("computers")
		} else if a.isClient() {
			a.page.Set("settings")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key3, func() {
		if a.isServer() {
			a.page.Set("hotkeys")
		} else if a.isClient() {
			a.page.Set("security")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key4, func() {
		if a.isClient() {
			a.page.Set("logs")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key5, func() { a.page.Set("settings") })
	ui.Shortcut(ui.Cmd, ui.Key6, func() { a.page.Set("security") })
	ui.Shortcut(ui.Cmd, ui.Key7, func() { a.page.Set("logs") })
}

func (a *App) workspace(role string) {
	ui.Row().Style(rootStyle).Children(func() {
		a.sidebar(role)
		ui.Column().Style(mainStyle).Children(func() {
			a.topBar()
			a.transferBar()
			ui.ScrollView().Style(scrollStyle).Children(func() {
				ui.Column().Style(contentStyle).Children(func() {
					ui.Show(func() bool { return a.page.Get() == "overview" }, a.overviewView)
					if role == "server" {
						ui.Show(func() bool { return a.page.Get() == "computers" }, a.computersView)
						ui.Show(func() bool { return a.page.Get() == "hotkeys" }, a.hotkeysView)
					}
					ui.Show(func() bool { return a.page.Get() == "files" }, a.fileTransferView)
					ui.Show(func() bool { return a.page.Get() == "settings" }, a.settingsView)
					ui.Show(func() bool { return a.page.Get() == "security" }, a.securityView)
					ui.Show(func() bool { return a.page.Get() == "logs" }, a.logsView)
				})
			})
		})
	})
}

func (a *App) sidebar(role string) {
	ui.Column().Style(sidebarStyle).Children(func() {
		a.roleTabs()
		ui.Sidebar(a.page, func() {
			if role == "server" {
				ui.SidebarSection(tr("Core"), nil, func() {
					ui.SidebarItem("overview", nil, tr("Overview"))
					ui.SidebarItem("computers", nil, tr("Computers"))
					ui.SidebarItem("files", nil, tr("File transfer"))
					ui.SidebarItem("hotkeys", nil, tr("Hotkeys"))
				})
				ui.SidebarSection(tr("Configuration"), nil, func() {
					ui.SidebarItem("settings", nil, tr("Server settings"))
					ui.SidebarItem("security", nil, tr("Security"))
					ui.SidebarItem("logs", nil, tr("Logs"))
				})
			} else {
				ui.SidebarSection(tr("Core"), nil, func() {
					ui.SidebarItem("overview", nil, tr("Overview"))
					ui.SidebarItem("files", nil, tr("File transfer"))
				})
				ui.SidebarSection(tr("Configuration"), nil, func() {
					ui.SidebarItem("settings", nil, tr("Client settings"))
					ui.SidebarItem("security", nil, tr("Security"))
					ui.SidebarItem("logs", nil, tr("Logs"))
				})
			}
		}).Label(tr("Pages")).Style(s.Grow(1), s.Width(s.Fill))
	})
}

// roleTabs renders the server/client switch at the top-left of the window.
func (a *App) roleTabs() {
	ui.Row().Style(roleSwitchStyle).Role(ui.RoleRadioGroup).Label(tr("Role")).Children(func() {
		a.roleTab("server", tr("Server"))
		a.roleTab("client", tr("Client"))
	})
}

func (a *App) roleTab(role, label string) {
	ui.Button(label).
		Role(ui.RoleRadio).
		Checked(func() bool { return a.role.Get() == role }).
		Style(s.Dynamic(func() s.Attr {
			if a.role.Get() == role {
				return roleTabActive
			}
			return roleTabIdle
		})).
		OnClick(func() { a.setRole(role) })
}

func (a *App) topBar() {
	ui.Row().Style(topBarStyle).Children(func() {
		ui.Text(func() string { return a.pageTitle(a.page.Get()) }).Style(titleStyle).Style(s.Grow(1))
		ui.Row().Style(statusPill).Children(func() {
			ui.Box().Style(s.Of(s.Width(9), s.Height(9), s.Radius(5), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium)))
		})
		ui.Show(func() bool { return a.isServer() }, func() {
			primaryAction(tr("Start"), func() bool { return a.running.Get() || a.busy.Load() }, func() { a.startFromUI("server") })
		}, func() {
			primaryAction(tr("Start"), func() bool { return a.running.Get() || a.busy.Load() }, func() { a.startFromUI("client") })
		})
		secondaryAction(tr("Stop"), func() bool { return !a.coreActive.Get() }, a.stopFromUI)
	})
}

func card(title string, body func()) {
	ui.Column().Style(cardStyle).Children(func() {
		if title != "" {
			ui.Text(title).Style(headingStyle)
		}
		body()
	})
}

// fileDropRow renders a drag-and-drop send target. Files or folders dragged
// from the OS file manager are handed to send.
func (a *App) fileDropRow(name, hint string, send func([]string) error) ui.Element {
	dropOver := ui.NewSignal(false)
	result := ui.NewSignal("")
	return ui.Row().Style(s.Dynamic(func() s.Attr {
		if dropOver.Get() {
			return s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Padding(12, 14), s.Radius(10), s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Background(s.Palette.SurfaceHover))
		}
		return s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Padding(12, 14), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background))
	})).OnFileDragOver(func(over bool) { dropOver.Set(over) }).OnFileDrop(func(files []string) {
		result.Set("")
		if err := send(files); err != nil {
			a.log.Warn("file drop rejected", "error", err)
			result.Set(err.Error())
			return
		}
		a.notice.Set("")
		result.Set(fmt.Sprintf(tr("Sent %d item(s) to %s"), len(files), name))
	}).Children(func() {
		ui.Text("⇩").Style(s.Of(s.FontSize(18), s.TextColor(s.Palette.Accent)))
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
			ui.Text(name).Style(s.Of(s.FontWeight(s.Medium)))
			ui.Text(func() string {
				if msg := result.Get(); msg != "" {
					return msg
				}
				return hint
			}).Style(smallStyle)
		})
		ui.Text(tr("Drop files here")).Style(smallStyle)
	})
}

func (a *App) fileTransferView() {
	card(tr("Send files"), func() {
		ui.Text(tr("Drag files or folders from your computer and drop them onto a target below.")).Style(mutedStyle)
		if a.isClient() {
			a.fileDropRow(tr("Server"), tr("Drop files here to send them to the server."), func(files []string) error { return a.sendFiles(files) })
			return
		}
		ui.Show(func() bool { return len(a.connectedClients.Get()) == 0 }, func() {
			ui.Text(tr("No computers connected. Start the server and connect a client to send files.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.connectedClients, func(name string) string { return name }, func(name string) {
					n := name
					a.fileDropRow(n, fmt.Sprintf(tr("Drop files here to send to %s."), n), func(files []string) error { return a.sendFilesTo(files, n) })
				})
			})
		})
	})
	card(tr("Received files"), func() {
		ui.Text(tr("Files received from other computers stay in this inbox for this session. Drag an item out to save a copy.")).Style(mutedStyle)
		ui.Show(func() bool { return len(a.receivedFiles.Get()) == 0 }, func() {
			ui.Text(tr("No files received yet.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.receivedFiles, func(rf filetransfer.ReceivedFile) string {
					return fmt.Sprintf("%d", rf.ID)
				}, func(rf filetransfer.ReceivedFile) {
					if rf.Pending {
						id := rf.ID
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
							ui.Text("?").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent)))
							ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
								ui.Text(fmt.Sprintf(tr("From %s"), rf.Peer)).Style(s.Of(s.FontWeight(s.Medium)))
								ui.Text(receivedFileNames(rf.Files)).Style(smallStyle).Style(s.SingleLine(true))
								ui.Text(tr("Pending confirmation")).Style(smallStyle)
							})
							primaryAction(tr("Accept"), nil, func() { a.acceptReceivedFile(id) })
							secondaryAction(tr("Reject"), nil, func() { a.rejectReceivedFile(id) })
						})
						return
					}
					data, err := transfer.FileData(rf.Files...)
					if err != nil {
						return
					}
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))).DragData(data).Children(func() {
						ui.Text("⇧").Style(s.Of(s.FontSize(16), s.TextColor(s.Palette.Accent)))
						ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
							ui.Text(fmt.Sprintf(tr("From %s"), rf.Peer)).Style(s.Of(s.FontWeight(s.Medium)))
							ui.Text(receivedFileNames(rf.Files)).Style(smallStyle).Style(s.SingleLine(true))
						})
						ui.Text(tr("Drag to save")).Style(smallStyle)
					})
				})
			})
		})
	})
}

func (a *App) transferBar() {
	ui.Show(func() bool { return len(a.transfers.Get()) > 0 }, func() {
		ui.Column().Style(transferBarStyle).Children(func() {
			ui.Text(tr("File transfers")).Style(sectionStyle)
			ui.For(a.transfers, func(p filetransfer.Progress) string {
				return fmt.Sprintf("%s:%d", p.Direction, p.ID)
			}, func(p filetransfer.Progress) {
				a.transferRow(p)
			})
		})
	})
}

func (a *App) transferRow(p filetransfer.Progress) {
	ui.Column().Style(transferRowStyle).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(transferDirectionLabel(p)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium)))
			ui.Text(transferDetailLabel(p)).Style(smallStyle)
			ui.Spacer()
			if p.Current != "" && p.State == filetransfer.TransferActive {
				ui.Text(p.Current).Style(smallStyle).Style(s.SingleLine(true))
			}
			if p.State == filetransfer.TransferActive {
				secondaryAction(tr("Cancel"), nil, func() { a.cancelTransfer(p.ID) })
			}
		})
		ui.ProgressBar(func() float64 { return transferPercent(p) }).Style(s.Of(s.Width(s.Fill), s.Height(8))).Label(tr("File transfers"))
	})
}

func (a *App) toggleRow(label, desc string, sig *ui.Signal[bool]) {
	a.toggleRowChange(label, desc, sig, nil)
}

func (a *App) toggleRowChange(label, desc string, sig *ui.Signal[bool], onChange func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(2), s.Grow(1))).Children(func() {
			ui.Text(label)
			if desc != "" {
				ui.Text(desc).Style(mutedStyle)
			}
		})
		sw := ui.Switch(sig, "").Label(label)
		if onChange != nil {
			sw.OnChange(onChange)
		}
	})
}

func (a *App) overviewView() {
	if a.isClient() {
		a.clientOverviewView()
		return
	}
	a.serverOverviewView()
}

func (a *App) serverOverviewView() {
	card(tr("Core status"), func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
			ui.Box().Style(s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(19), s.FontWeight(s.Bold)))
			ui.Spacer()
			secondaryAction(tr("Copy address"), func() bool { return a.connectAddr.Get() == "" }, func() {
				mygo.Clipboard.WriteText(a.connectAddr.Peek())
				a.notice.Set(tr("Copied address to the clipboard."))
			})
			secondaryAction(tr("Server settings"), nil, func() { a.page.Set("settings") })
		})
		ui.Text(a.statusDetail).Style(s.TextColor(s.Palette.TextMuted))
		ui.Divider()
		ui.Form(func() {
			ui.Field(tr("Computer name"), func() {
				ui.Text(func() string {
					if n := strings.TrimSpace(a.computerName.Get()); n != "" {
						return n
					}
					return "—"
				}).Selectable()
			})
			ui.Field(tr("Connected clients"), func() { ui.Text(a.clientsText) })
			ui.Field(tr("Active computer"), func() { ui.Text(a.activeText) })
		})
		ui.Show(func() bool { return a.notice.Get() != "" }, func() {
			ui.Text(a.notice).Style(smallStyle)
		})
	})
	card(tr("Network"), func() {
		ui.Form(func() {
			ui.Field(tr("Local IP addresses"), func() {
				ui.Text(func() string {
					if ips := a.localIPsText.Get(); ips != "" {
						return ips
					}
					return tr("No LAN IPv4 address found.")
				}).Selectable().Style(smallStyle)
			})
			ui.Field(tr("Listen address"), func() {
				ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
					ui.Text(a.listenAddrText).Selectable().Style(smallStyle)
					ui.Show(func() bool { return a.listenModeText.Get() != "" }, func() {
						ui.Text(func() string { return tr(a.listenModeText.Get()) }).Style(smallStyle)
					})
				})
			})
		})
		ui.Divider()
		ui.Collapsible(tr("More info"), a.overviewMoreOpen, func() {
			ui.Form(func() {
				ui.Field(tr("Hostname"), func() {
					ui.Text(func() string {
						if h := a.hostnameText.Get(); h != "" {
							return h
						}
						return "—"
					}).Selectable()
				})
				ui.Field(tr("Settings file"), func() { ui.Text(a.SettingsFile()).Selectable().Style(smallStyle) })
				ui.Field(tr("Server config"), func() { ui.Text(a.serverConfigPath).Selectable().Style(smallStyle) })
			})
		})
	})
}

func (a *App) clientOverviewView() {
	card(tr("Connection status"), func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
			ui.Box().Style(s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(19), s.FontWeight(s.Bold)))
			ui.Spacer()
			secondaryAction(tr("Client settings"), nil, func() { a.page.Set("settings") })
		})
		ui.Text(a.statusDetail).Style(s.TextColor(s.Palette.TextMuted))
		ui.Divider()
		ui.Form(func() {
			ui.Field(tr("Connection"), func() { ui.Text(a.clientsText) })
			ui.Field(tr("Settings file"), func() { ui.Text(a.SettingsFile()).Selectable().Style(smallStyle) })
		})
	})
}

func (a *App) computersView() {
	card(tr("Add a computer"), func() {
		ui.Text(tr("Each remote desktop that participates in the share needs a computer entry. Names may contain letters, digits, dots, underscores and interior hyphens.")).Style(mutedStyle)
		ui.Row().Style(rowStyle).Children(func() {
			ui.TextInput(a.newComputer).Placeholder(tr("e.g. laptop or workstation.local")).OnSubmit(a.addComputer).Label(tr("New computer")).Style(s.Grow(1))
			primaryAction(tr("Add computer"), nil, a.addComputer)
		})
	})
	card(tr("Monitor arrangement"), func() {
		ui.Text(tr("Drag monitors freely to match their physical arrangement. Screens snap to nearby edges; touching edges with overlap create switch links. Resolutions scale proportionally and update automatically.")).Style(mutedStyle)
		ui.Row().Style(rowWrapStyle).Children(func() {
			secondaryAction(tr("Auto arrange"), nil, a.autoArrangeLayout)
			secondaryAction(tr("Refresh resolutions"), nil, a.refreshMonitorResolutions)
			secondaryAction(tr("Open layout file"), nil, func() {
				if a.serverConfigPath.Peek() != "" {
					_ = mygo.Shell.OpenPath(a.serverConfigPath.Peek())
				}
			})
		})
		ui.Dynamic(a.monitorCanvas)
		ui.Row().Style(rowStyle).Children(func() {
			stepButton("−", func() { a.adjustLayoutZoom(1 / 1.25) })
			ui.Text(func() string { return layoutZoomPercent(a.layoutZoom.Get()) }).Style(s.Of(s.Width(46), mutedStyle))
			stepButton("+", func() { a.adjustLayoutZoom(1.25) })
			secondaryAction(tr("Reset zoom"), nil, a.resetLayoutZoom)
			ui.Text(tr("Scroll to zoom · right-click a monitor to remove it.")).Style(s.Grow(1), smallStyle)
		})
	})
	card(tr("Configured computers"), func() {
		ui.Text(tr("Drag an unplaced computer onto the arrangement above, or click Place. Right-click a monitor to remove it from the layout.")).Style(mutedStyle)
		ui.Dynamic(a.computersList)
	})
	a.saveBar(a.saveComputersAndLayout)
}

func (a *App) hotkeysView() {
	card(tr("Hotkey editor"), func() {
		ui.Text(tr("Record a shortcut or edit the condition expression, such as keystroke(Control+Alt+F9) or and(active, screen(laptop)). Rules are stored in server.yaml.")).Style(mutedStyle)
		ui.Form(func() {
			ui.Field(tr("Hotkey condition"), func() {
				ui.TextInput(a.hotkeyCondition).Placeholder("keystroke(Control+Alt+F9)").Label(tr("Hotkey condition"))
			})
			ui.Field(tr("Trigger method"), func() {
				ui.SelectNamed(a.hotkeyTriggerKind, []string{"keyboard", "mouse"}, hotkeyTriggerKindName).Label(tr("Trigger method")).OnChange(func() {
					if a.hotkeyTriggerKind.Peek() == "mouse" {
						a.hotkeyCondition.Set("mousebutton(" + a.hotkeyMouseButton.Peek() + ")")
						return
					}
					if ks := a.hotkeyRecorder.Peek(); !ks.IsZero() {
						a.hotkeyCondition.Set("keystroke(" + comboFromShortcut(ks) + ")")
					} else {
						a.hotkeyCondition.Set("keystroke(Control+Alt+F9)")
					}
				})
			})
			ui.Show(func() bool { return a.hotkeyTriggerKind.Get() == "keyboard" }, func() {
				ui.Field(tr("Record shortcut"), func() {
					ui.ShortcutRecorder(a.hotkeyRecorder).Label(tr("Record shortcut")).Validate(func(k ui.KeyShortcut) error {
						if k.IsZero() {
							return nil
						}
						combo := comboFromShortcut(k)
						if _, _, err := hotkey.CompileLine("keystroke(" + combo + ")=notify(x)"); err != nil {
							return err
						}
						a.hotkeyTriggerKind.Set("keyboard")
						a.hotkeyCondition.Set("keystroke(" + combo + ")")
						return nil
					})
				})
			}, func() {
				ui.Field(tr("Mouse button"), func() {
					ui.SelectNamed(a.hotkeyMouseButton, []string{"left", "middle", "right"}, hotkeyMouseButtonName).Label(tr("Mouse button")).OnChange(func() {
						if a.hotkeyTriggerKind.Peek() == "mouse" {
							a.hotkeyCondition.Set("mousebutton(" + a.hotkeyMouseButton.Peek() + ")")
						}
					})
				})
			})
			ui.Field(tr("Action type"), func() {
				ui.SelectNamed(a.hotkeyActionKind, hotkeyActionKindList(), hotkeyActionKindName).Label(tr("Action type"))
			})
			ui.Field(tr("Action parameter"), func() {
				ui.TextInput(a.hotkeyActionParam).Placeholder(tr("computer, direction, key, command or text")).Label(tr("Action parameter"))
				ui.Text(func() string { return hotkeyActionParamHint(a.hotkeyActionKind.Get()) }).Style(smallStyle)
			})
			ui.Field(tr("Actions"), func() {
				ui.Row().Style(rowStyle).Children(func() {
					ui.TextInput(a.hotkeyActions).Placeholder("switchToScreen(laptop)").Label(tr("Hotkey action")).Style(s.Grow(1))
					secondaryAction(tr("Add action"), nil, a.addHotkeyAction)
				})
			})
			ui.Field(tr("On release"), func() {
				ui.TextInput(a.hotkeyRelease).Placeholder(tr("optional release actions")).Label(tr("Release actions"))
			})
			a.toggleRow(tr("Enabled"), "", a.hotkeyRuleEnabled)
		})
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("New"), nil, a.resetHotkeyForm)
			secondaryAction(tr("Reload from server config"), nil, a.reloadHotkeysFromConfig)
		})
		ui.Text(a.hotkeyApplied).Style(mutedStyle)
	})
	card(tr("Supported conditions and actions"), func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			for _, line := range hotkeyReferenceLines() {
				ui.Text(line).Style(smallStyle).Selectable()
			}
		})
	})
	card(tr("Configured hotkeys"), func() {
		ui.Show(func() bool { return len(a.hotkeyRows.Get()) == 0 }, func() {
			ui.Text(tr("No hotkey rules yet. Add one above, or edit hotkeys in the server configuration.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.hotkeyRows, func(r hotkeyRow) string { return r.Line }, func(r hotkeyRow) {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).Children(func() {
							status := tr("Enabled")
							if !r.Enabled {
								status = tr("Disabled")
							}
							ui.Text(r.Summary).Style(s.Grow(1), monoStyle).Selectable()
							ui.Text(status).Style(mutedStyle)
							line := r.Line
							idx := a.hotkeyIndexByLine(line)
							secondaryAction(tr("Enable/Disable"), nil, func() { a.toggleHotkeyByLine(line) })
							secondaryAction(tr("Edit"), nil, func() { a.editHotkey(idx) })
							secondaryAction("↑", nil, func() { a.moveHotkey(idx, -1) })
							secondaryAction("↓", nil, func() { a.moveHotkey(idx, 1) })
							dangerAction(tr("Remove"), func() { a.removeHotkey(line) })
						})
						if r.Error != "" {
							ui.Text(r.Error).Style(s.TextColor(s.Palette.Danger))
						}
						if r.Conflict {
							ui.Text(tr("Conflicts with another rule using the same trigger.")).Style(s.TextColor(s.Palette.Danger))
						}
					})
				})
			})
		})
	})
	a.saveBar(a.submitHotkey)
}

func hotkeyTriggerKindName(kind string) string {
	switch kind {
	case "keyboard":
		return tr("Keyboard shortcut trigger")
	case "mouse":
		return tr("Mouse button trigger")
	}
	return kind
}

func hotkeyMouseButtonName(button string) string {
	switch button {
	case "left":
		return tr("Left button")
	case "middle":
		return tr("Middle button")
	case "right":
		return tr("Right button")
	}
	return button
}

func hotkeyActionKindName(kind string) string {
	var label string
	switch kind {
	case "switchToScreen":
		label = tr("Action: switch to a computer")
	case "switchInDirection":
		label = tr("Action: switch in a direction")
	case "switchToNextScreen":
		label = tr("Action: switch to next computer")
	case "switchToPreviousScreen":
		label = tr("Action: switch to previous computer")
	case "lockCursorToScreen":
		label = tr("Action: lock cursor to this computer")
	case "toggleCursor":
		label = tr("Action: toggle cursor lock")
	case "toggleEnabled":
		label = tr("Action: pause/resume all hotkeys")
	case "keystroke":
		label = tr("Action: send full keystroke")
	case "keydown":
		label = tr("Action: hold key down")
	case "keyup":
		label = tr("Action: release key")
	case "mousebutton":
		label = tr("Action: click mouse button")
	case "mousedown":
		label = tr("Action: press mouse button")
	case "mouseup":
		label = tr("Action: release mouse button")
	case "launch":
		label = tr("Action: run a command")
	case "notify":
		label = tr("Action: show a notification")
	case "clipboardClear":
		label = tr("Action: clear local clipboard")
	case "restartServer":
		label = tr("Action: restart the server")
	default:
		label = kind
	}
	return label + " · " + kind
}

func hotkeyActionParamHint(kind string) string {
	switch kind {
	case "switchToScreen":
		return tr("Parameter: target computer name, e.g. laptop")
	case "switchInDirection":
		return tr("Parameter: left, right, up or down")
	case "lockCursorToScreen":
		return tr("Parameter: toggle, on or off (default toggle)")
	case "keystroke", "keydown", "keyup":
		return tr("Parameter: key combo, e.g. Control+c or F9")
	case "mousebutton", "mousedown", "mouseup":
		return tr("Parameter: left, middle or right")
	case "launch":
		return tr("Parameter: command or program, e.g. notepad.exe")
	case "notify":
		return tr("Parameter: notification text")
	}
	return tr("No parameter needed for this action")
}

func hotkeyReferenceLines() []string {
	return []string{
		tr("Conditions: keystroke(combo), mousebutton(left|middle|right) (alias mousepress), active, screen(name), connected(name), connect(name), modifiers(Control+Alt); combine with and(...), or(...), not(...)."),
		tr("switchToScreen(name) — switch to a computer"),
		tr("switchInDirection(left|right|up|down) — switch to a linked neighbor"),
		tr("switchToNextScreen() / switchToPreviousScreen() — cycle between computers"),
		tr("lockCursorToScreen(toggle|on|off) / toggleCursor() — lock or unlock cursor to this computer"),
		tr("toggleEnabled() — pause or resume all hotkeys"),
		tr("keystroke(combo) / keydown(combo) / keyup(combo) — inject keys"),
		tr("mousebutton(button) / mousedown(button) / mouseup(button) — inject mouse buttons"),
		tr("launch(command) — run a command locally"),
		tr("notify(text) — show a notification"),
		tr("clipboardClear() — clear local clipboard"),
		tr("restartServer() — restart the server and reload server.yaml"),
	}
}

func hotkeyActionKindList() []string {
	return []string{
		"switchToScreen", "switchInDirection", "switchToNextScreen", "switchToPreviousScreen",
		"lockCursorToScreen", "toggleCursor", "toggleEnabled",
		"keystroke", "keydown", "keyup", "mousebutton", "mousedown", "mouseup",
		"launch", "notify", "clipboardClear", "restartServer",
	}
}

// settingRow is one setting line — label on the left, control on the right —
// so fields, selects and switches line up instead of drifting across the
// page.
func (a *App) settingRow(label, desc string, controlStyle s.Attr, control func()) {
	ui.Row().Style(settingRowStyle).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label)
			if desc != "" {
				ui.Text(desc).Style(mutedStyle)
			}
		})
		ui.Row().Style(controlStyle).Children(control)
	})
}

func (a *App) settingToggleRow(label, desc string, sig *ui.Signal[bool]) {
	a.settingToggleRowChange(label, desc, sig, nil)
}

func (a *App) settingToggleRowChange(label, desc string, sig *ui.Signal[bool], onChange func()) {
	a.settingRow(label, desc, settingControlStyle, func() {
		sw := ui.Switch(sig, "").Label(label)
		if onChange != nil {
			sw.OnChange(onChange)
		}
	})
}

func (a *App) settingInputRow(label, desc, placeholder string, sig *ui.Signal[string], width float32) {
	a.settingRow(label, desc, settingControlStyle, func() {
		ui.TextInput(sig).Placeholder(placeholder).Label(label).Style(s.Width(width))
	})
}

func (a *App) settingsView() {
	card(tr("General"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingRow(tr("Interface language"), "", settingControlStyle, func() {
				ui.SelectNamed(a.lang, []string{"zh-Hans", "en"}, languageName).Label(tr("Interface language")).Style(s.Width(s.Fill))
			})
			ui.Divider()
			a.settingToggleRowChange(tr("Launch at login"), tr("Start automatically when you sign in, using the last role."), a.autoStart, a.onAutoStartToggled)
		})
	})
	if runtime.GOOS == "windows" {
		card(tr("Windows lock screen input"), func() {
			ui.Text(tr("Install the LanMouseInput service to control the Windows lock screen password prompt and UAC prompts. Requires administrator permission.")).Style(mutedStyle)
			ui.Row().Style(rowStyle).Children(func() {
				ui.Text(tr("Service status:")).Style(s.FontSize(12))
				ui.Text(a.winHelperStatus).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium)))
				secondaryAction(tr("Refresh"), func() bool { return a.winHelperBusy.Get() }, a.refreshWinHelperAsync)
			})
			ui.Row().Style(rowStyle).Children(func() {
				primaryAction(tr("Install & start service"), func() bool { return a.winHelperBusy.Get() || a.winHelperInstalled.Get() }, a.installWinHelper)
				secondaryAction(tr("Start service"), func() bool {
					return a.winHelperBusy.Get() || !a.winHelperInstalled.Get() || a.winHelperRunning.Get()
				}, a.startWinHelper)
				secondaryAction(tr("Uninstall service"), func() bool { return a.winHelperBusy.Get() || !a.winHelperInstalled.Get() }, a.uninstallWinHelper)
				ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
			})
		})
	}
	if a.isServer() {
		card(tr("Server & network"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingInputRow(tr("Computer name"), "", "my-computer", a.computerName, 200)
				ui.Divider()
				a.settingInputRow(tr("Listen interface"), "", tr("0.0.0.0 (all interfaces)"), a.interfaceAddr, 200)
				ui.Divider()
				a.settingInputRow(tr("Port"), "", "24800", a.port, 140)
				ui.Divider()
				a.settingRow(tr("Log level"), "", settingControlStyle, func() {
					ui.Select(a.logLevel, []string{"debug", "info", "warn", "error"}).Label(tr("Log level")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Share clipboard"), tr("Sync text, HTML and image clipboard data with clients."), a.clipboardOn)
				ui.Divider()
				a.settingToggleRow(tr("Prevent sleep while sharing"), tr("Keep the computer awake while running."), a.preventSleep)
				ui.Divider()
				a.settingInputRow(tr("Keep-alive interval (ms)"), "", "5000", a.heartbeat, 140)
				ui.Divider()
				a.settingToggleRow(tr("Server keep-alive"), "", a.heartbeatOn)
				ui.Divider()
				a.settingToggleRow(tr("Enable QUIC transport"), "", a.quicEnabled)
				ui.Divider()
				a.settingToggleRow(tr("Win32 keep foreground"), "", a.win32Foreground)
				ui.Divider()
				a.settingRow(tr("Protocol"), "", settingControlStyle, func() {
					ui.SelectNamed(a.protocolName, []string{"barrier", "synergy"}, func(v string) string {
						if v == "synergy" {
							return "Synergy"
						}
						return "Barrier"
					}).Label(tr("Protocol")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingInputRow(tr("Clipboard limit (MB)"), "", "100", a.clipboardSize, 140)
				ui.Divider()
				a.settingInputRow(tr("Switch delay (ms)"), "", "250", a.switchDelay, 140)
				ui.Divider()
				a.settingInputRow(tr("Double-tap delay (ms)"), "", "250", a.doubleTap, 140)
				ui.Divider()
				a.settingToggleRow(tr("Relative mouse moves"), "", a.relativeMoves)
				ui.Divider()
				a.settingToggleRow(tr("Enable switch delay"), "", a.enableDelay)
				ui.Divider()
				a.settingToggleRow(tr("Enable double-tap switch"), "", a.enableDoubleTap)
				ui.Divider()
				a.settingToggleRow(tr("Default lock to computer"), "", a.defaultLock)
				ui.Divider()
				a.settingToggleRow(tr("Disable lock to computer"), "", a.disableLock)
				ui.Divider()
				a.settingRow(tr("Enter command"), "", settingWideControl, func() {
					ui.TextInput(a.enterCommand).Placeholder(tr("command run when cursor enters this computer")).Label(tr("Enter command")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingRow(tr("Exit command"), "", settingWideControl, func() {
					ui.TextInput(a.exitCommand).Placeholder(tr("command run when cursor leaves this computer")).Label(tr("Exit command")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Run enter command"), "", a.enableEnter)
				ui.Divider()
				a.settingToggleRow(tr("Run exit command"), "", a.enableExit)
			})
		})
	} else {
		card(tr("Client & network"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingInputRow(tr("Computer name"), "", "my-computer", a.computerName, 200)
				ui.Divider()
				a.settingInputRow(tr("Port"), "", "24800", a.port, 140)
				ui.Divider()
				a.settingInputRow(tr("Remote server"), "", "192.168.1.10", a.remoteHost, 200)
				ui.Divider()
				a.settingToggleRow(tr("Prevent sleep while sharing"), tr("Keep the computer awake while running."), a.preventSleep)
				ui.Divider()
				a.settingInputRow(tr("Reconnect interval"), "", "1000", a.retryInterval, 140)
				ui.Divider()
				a.settingRow(tr("Log level"), "", settingControlStyle, func() {
					ui.Select(a.logLevel, []string{"debug", "info", "warn", "error"}).Label(tr("Log level")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Enable QUIC transport"), "", a.quicEnabled)
				ui.Divider()
				a.settingInputRow(tr("Horizontal scroll scale"), "", "1", a.xScale, 140)
				ui.Divider()
				a.settingInputRow(tr("Vertical scroll scale"), "", "1", a.yScale, 140)
				ui.Divider()
				a.settingToggleRow(tr("Language synchronization"), "", a.languageSync)
				ui.Divider()
				a.settingToggleRow(tr("Invert horizontal scroll"), "", a.invertX)
				ui.Divider()
				a.settingToggleRow(tr("Invert vertical scroll"), "", a.invertY)
			})
		})
	}
	card(tr("File transfer"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingToggleRow(tr("Desktop device widget"), tr("Show connected devices on the desktop. Drag files onto a device to send them."), a.floatingBall)
			ui.Divider()
			a.settingInputRow(tr("File transfer limit (MB)"), tr("Maximum size of a single transferred file."), "16384", a.fileTransferLimit, 140)
			ui.Divider()
			a.settingRow(tr("Receive mode"), "", settingControlStyle, func() {
				ui.SelectNamed(a.receiveMode, []string{filetransfer.ReceiveModeInbox, filetransfer.ReceiveModeConfirm, filetransfer.ReceiveModeForce}, receiveModeName).Label(tr("Receive mode")).Style(s.Width(s.Fill))
			})
			ui.Divider()
			a.settingRow(tr("Receive folder"), tr("Folder for forced receives. Leave empty to use the inbox."), settingWideControl, func() {
				ui.TextInput(a.receiveDir).Placeholder(tr("Leave empty to use the inbox")).Label(tr("Receive folder")).Style(s.Grow(1))
				secondaryAction(tr("Choose folder"), nil, a.chooseReceiveDir)
			})
		})
		ui.Text(tr("File transfer settings take effect after restarting the core.")).Style(smallStyle)
	})
	card(tr("Updates"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingRow(tr("Current version"), "", settingControlStyle, func() {
				ui.Text("v" + version.Version).Style(mutedStyle)
			})
			ui.Divider()
			a.settingRow(tr("Update mode"), "", settingControlStyle, func() {
				ui.SelectNamed(a.updateMode, []string{updateModeAuto, updateModeManual, updateModeOff}, updateModeName).Label(tr("Update mode")).Style(s.Width(s.Fill))
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("Check now"), func() bool {
				return a.updateMode.Get() == updateModeOff || a.updateBusySignal.Get()
			}, a.manualUpdateCheck)
			primaryAction(tr("Install update"), func() bool {
				return !a.updateCanInstall.Get() || a.updateBusySignal.Get()
			}, a.installAvailableUpdate)
		})
		ui.Text(a.updateStatus).Style(mutedStyle)
	})
	a.saveBar(a.saveSettingsAndLanguage)
}

func (a *App) securityView() {
	card(tr("TLS identity"), func() {
		ui.Text(tr("Peers are authenticated with self-signed TLS certificates pinned by SHA-256 fingerprint. Trusted peer fingerprints are stored in v2:sha256: format.")).Style(mutedStyle)
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingInputRow(tr("Certificate path"), "", "lan-mouse.pem", a.certPath, 200)
			ui.Divider()
			a.settingInputRow(tr("Key size"), "", "2048", a.keySize, 140)
			ui.Divider()
			a.settingToggleRow(tr("Enable TLS"), tr("Encrypt all protocol traffic and require peer certificates."), a.tlsEnabled)
			ui.Divider()
			a.settingToggleRow(tr("Check peer fingerprints"), tr("Pin peer certificates and trust new fingerprints on first use."), a.checkPeers)
		})
		ui.Row().Style(rowStyle).Children(func() {
			primaryAction(tr("Generate / load identity"), nil, func() {
				if err := a.generateIdentity(); err != nil {
					a.showError(tr("TLS identity error"), err)
					a.notice.Set(err.Error())
				}
			})
			secondaryAction(tr("Copy fingerprint"), func() bool { return a.fingerprint.Get() == "" }, func() {
				mygo.Clipboard.WriteText(a.fingerprint.Peek())
				a.notice.Set(tr("Fingerprint copied to the system clipboard."))
			})
		})
	})
	card(tr("Local certificate fingerprint"), func() {
		ui.Text("SHA-256").Style(sectionStyle)
		ui.Text(func() string {
			fp := a.fingerprint.Get()
			if fp == "" {
				return tr("No certificate has been generated yet.")
			}
			var b strings.Builder
			for len(fp) > 0 {
				n := 24
				if len(fp) < n {
					n = len(fp)
				}
				b.WriteString(fp[:n] + "\n")
				fp = fp[n:]
			}
			return strings.TrimSuffix(b.String(), "\n")
		}).Style(monoStyle).Selectable()
		ui.Show(func() bool { return a.certArt.Get() != "" }, func() {
			ui.Text(tr("Random art")).Style(sectionStyle)
			ui.Text(a.certArt).Style(s.Of(s.Font("monospace"), s.FontSize(11))).Selectable()
		})
	})
	card(tr("Trusted peers"), func() {
		ui.Text(tr("Review peers recorded by trust-on-first-use. Remove this file when you want to re-verify a peer.")).Style(mutedStyle)
		ui.TextArea(a.trustedText).ReadOnly(true).Lines(6, 16).Label(tr("Trusted peer fingerprints")).Style(s.Of(s.Width(s.Fill), s.MinHeight(120), monoStyle))
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("Refresh"), nil, a.refreshSecurity)
			dangerAction(tr("Clear trusted peers"), func() {
				go func() {
					res, err := mygo.Dialog.Message(mygo.MessageOptions{
						Type: mygo.MessageWarning, Title: tr("Clear trusted peers?"),
						Message: tr("Forget all trusted peer fingerprints?"),
						Detail:  tr("Peers will be trusted again on first use when fingerprint checking is enabled."),
						Buttons: []string{tr("Cancel"), tr("Clear")}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
					})
					if err != nil || res.Button != 1 {
						return
					}
					a.runOnUI(func() {
						if err := a.clearTrusted(); err != nil {
							a.notice.Set(tr("Could not clear trusted peers: ") + err.Error())
							return
						}
						a.notice.Set(tr("Trusted peer databases cleared."))
					})
				}()
			})
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}

func (a *App) logsView() {
	card(tr("Core log"), func() {
		path := tr("in-memory buffer")
		if a.logPath != "" {
			path = a.logPath
		}
		ui.Text(tr("Live log output from the in-process core. File: ") + path).Style(mutedStyle)
		ui.TextArea(a.logText).ReadOnly(true).Lines(18, 30).Label(tr("Core log")).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(320), monoStyle))
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("Copy log"), nil, func() {
				mygo.Clipboard.WriteText(a.logText.Peek())
				a.notice.Set(tr("Log copied to the system clipboard."))
			})
			dangerAction(tr("Clear log"), func() {
				a.logBuf.Clear()
				a.logText.Set("")
				a.notice.Set(tr("Log buffer cleared."))
			})
			secondaryAction(tr("Refresh"), nil, func() { a.logText.Set(a.logBuf.String()) })
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}
