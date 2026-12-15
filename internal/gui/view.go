package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	rootStyle     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal))
	sidebarStyle  = s.Of(s.Width(176), s.Height(s.Fill), s.Padding(10), s.Gap(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	mainStyle     = s.Of(s.Grow(1), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(s.Palette.Background))
	topBarStyle   = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(12, 18), s.Gap(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	scrollStyle   = s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(18))
	contentStyle  = s.Of(s.Width(s.Fill), s.Gap(16))
	cardStyle     = s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	rowStyle      = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	titleStyle    = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	headingStyle  = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	mutedStyle    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	smallStyle    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	sectionStyle  = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
	statusPill    = s.Of(s.Direction(s.Horizontal), s.Gap(7), s.Align(s.Center), s.Padding(7, 12), s.Radius(999), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	gridCellStyle = s.Of(s.Grow(1), s.Padding(10), s.Gap(6), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	dragCardStyle = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(4), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))
	monoStyle     = s.Of(s.Font("monospace"), s.FontSize(12))
)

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

func (a *App) pageTitle(p string) string {
	switch p {
	case "overview":
		return tr("Overview")
	case "computers":
		return tr("Computers")
	case "layout":
		return tr("Screen layout")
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
			a.page.Set("layout")
		} else if a.isClient() {
			a.page.Set("security")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key4, func() {
		if a.isServer() {
			a.page.Set("hotkeys")
		} else if a.isClient() {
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
			ui.ScrollView().Style(scrollStyle).Children(func() {
				ui.Column().Style(contentStyle).Children(func() {
					ui.Show(func() bool { return a.page.Get() == "overview" }, a.overviewView)
					if role == "server" {
						ui.Show(func() bool { return a.page.Get() == "computers" }, a.computersView)
						ui.Show(func() bool { return a.page.Get() == "layout" }, a.layoutView)
						ui.Show(func() bool { return a.page.Get() == "hotkeys" }, a.hotkeysView)
					}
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
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(2, 2))).Children(func() {
			ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent))).Children(func() {
				ui.Text("D").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
			})
			ui.Column().Style(s.Of(s.Gap(0))).Children(func() {
				ui.Text("Lan Mouse").Style(s.Of(s.FontSize(13), s.FontWeight(s.Bold)))
			})
		})
		a.roleTabs()
		ui.Sidebar(a.page, func() {
			if role == "server" {
				ui.SidebarSection(tr("Core"), nil, func() {
					ui.SidebarItem("overview", nil, tr("Overview"))
					ui.SidebarItem("computers", nil, tr("Computers"))
					ui.SidebarItem("layout", nil, tr("Screen layout"))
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
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(4), s.Padding(3), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
		a.roleTab("server", tr("Server"))
		a.roleTab("client", tr("Client"))
	})
}

func (a *App) roleTab(role, label string) {
	ui.Button(label).Style(
		s.Grow(1),
		s.Radius(6),
		s.Background(func() s.Color {
			if a.role.Get() == role {
				return s.Palette.Accent
			}
			return s.Palette.Background
		}),
		s.TextColor(func() s.Color {
			if a.role.Get() == role {
				return s.Palette.AccentText
			}
			return s.Palette.Text
		}),
	).OnClick(func() { a.setRole(role) })
}

func (a *App) topBar() {
	ui.Row().Style(topBarStyle).Children(func() {
		ui.Column().Style(s.Of(s.Gap(2), s.Grow(1))).Children(func() {
			ui.Text(func() string { return a.pageTitle(a.page.Get()) }).Style(titleStyle)
			ui.Text(a.statusDetail).Style(mutedStyle).Style(s.SingleLine(true))
		})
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
			ui.PrimaryButton(tr("Start server")).Disabled(func() bool { return a.running.Get() || a.busy.Load() }).OnClick(func() { a.startFromUI("server") })
		}, func() {
			ui.PrimaryButton(tr("Start client")).Disabled(func() bool { return a.running.Get() || a.busy.Load() }).OnClick(func() { a.startFromUI("client") })
		})
		ui.Button(tr("Stop")).Disabled(func() bool { return !a.running.Get() }).OnClick(a.stopFromUI)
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

func (a *App) toggleRow(label, desc string, sig *ui.Signal[bool]) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(2), s.Grow(1))).Children(func() {
			ui.Text(label)
			if desc != "" {
				ui.Text(desc).Style(mutedStyle)
			}
		})
		ui.Switch(sig, "").Label(label)
	})
}

func (a *App) protocolCard() {
	card(tr("wire protocol"), func() {
		ui.Text(tr("Implements wire protocol protocol v1.0–1.8: TLS pinned identities, clipboard chunking, multi-monitor edge links, scroll scaling, option negotiation, keep-alives and native OS input injection.")).Style(mutedStyle)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
			ui.Badge(tr("1.8 protocol"))
			ui.Badge(tr("TLS + fingerprints"))
			ui.Badge(tr("Clipboard"))
			ui.Badge(tr("MyGo native UI"))
		})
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
			ui.PrimaryButton(tr("Start server")).Disabled(func() bool { return a.running.Get() || a.busy.Load() }).OnClick(func() { a.startFromUI("server") })
			ui.Button(tr("Stop core")).Disabled(func() bool { return !a.running.Get() }).OnClick(a.stopFromUI)
		})
		ui.Text(a.statusDetail).Style(s.TextColor(s.Palette.TextMuted))
		ui.Divider()
		ui.Form(func() {
			ui.Field(tr("Connected clients"), func() { ui.Text(a.clientsText) })
			ui.Field(tr("Active computer"), func() { ui.Text(a.activeText) })
			ui.Field(tr("Settings file"), func() { ui.Text(a.SettingsFile()).Selectable().Style(smallStyle) })
			ui.Field(tr("Server config"), func() { ui.Text(a.serverConfigPath).Selectable().Style(smallStyle) })
		})
	})
	card(tr("Quick setup"), func() {
		ui.Text(tr("Configure this server and the clients it shares with. Changes are saved to the YAML settings file.")).Style(mutedStyle)
		ui.Form(func() {
			ui.Field(tr("Computer name"), func() { ui.TextInput(a.computerName).Placeholder("my-computer").Label(tr("Computer name")) })
			ui.Field(tr("Listen interface"), func() {
				ui.TextInput(a.interfaceAddr).Placeholder(tr("0.0.0.0 (all interfaces)")).Label(tr("Listen interface"))
			})
			ui.Field(tr("Port"), func() { ui.TextInput(a.port).Placeholder("24800").Label(tr("Port")).Style(s.Width(140)) })
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Save settings")).OnClick(a.saveSettings)
			ui.Button(tr("Save & start")).OnClick(func() { a.startFromUI("server") })
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
	a.protocolCard()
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
			ui.PrimaryButton(tr("Start client")).Disabled(func() bool { return a.running.Get() || a.busy.Load() }).OnClick(func() { a.startFromUI("client") })
			ui.Button(tr("Stop core")).Disabled(func() bool { return !a.running.Get() }).OnClick(a.stopFromUI)
		})
		ui.Text(a.statusDetail).Style(s.TextColor(s.Palette.TextMuted))
		ui.Divider()
		ui.Form(func() {
			ui.Field(tr("Connection"), func() { ui.Text(a.clientsText) })
			ui.Field(tr("Settings file"), func() { ui.Text(a.SettingsFile()).Selectable().Style(smallStyle) })
		})
	})
	card(tr("Quick setup"), func() {
		ui.Text(tr("Choose the server this computer connects to. Changes are saved to the YAML settings file.")).Style(mutedStyle)
		ui.Form(func() {
			ui.Field(tr("Computer name"), func() { ui.TextInput(a.computerName).Placeholder("my-computer").Label(tr("Computer name")) })
			ui.Field(tr("Remote server"), func() { ui.TextInput(a.remoteHost).Placeholder("192.168.1.10").Label(tr("Remote server")) })
			ui.Field(tr("Port"), func() { ui.TextInput(a.port).Placeholder("24800").Label(tr("Port")).Style(s.Width(140)) })
			ui.Field(tr("Reconnect interval"), func() {
				ui.TextInput(a.retryInterval).Placeholder("1000").Label(tr("Reconnect interval (ms)")).Style(s.Width(160))
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Save settings")).OnClick(a.saveSettings)
			ui.Button(tr("Save & start")).OnClick(func() { a.startFromUI("client") })
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
	a.protocolCard()
}

func (a *App) computersView() {
	card(tr("Add a computer"), func() {
		ui.Text(tr("Each remote desktop that participates in the share needs a computer entry. Names may contain letters, digits, dots, underscores and interior hyphens.")).Style(mutedStyle)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.TextInput(a.newComputer).Placeholder(tr("e.g. laptop or workstation.local")).OnSubmit(a.addComputer).Label(tr("New computer")).Style(s.Grow(1))
			ui.PrimaryButton(tr("Add computer")).OnClick(a.addComputer)
		})
	})
	card(tr("Configured computers"), func() {
		ui.Text(tr("The server computer is this computer's configured name. Client computers connect using their own configured name.")).Style(mutedStyle)
		ui.Show(func() bool { return len(a.computers.Get()) == 0 }, func() {
			ui.Text(tr("No computers configured yet. Add one above.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.computers, func(name string) string { return name }, func(name string) {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
						ui.Column().Style(s.Of(s.Gap(2), s.Grow(1))).Children(func() {
							ui.Text(name).Style(s.FontWeight(s.Bold))
							ui.Show(func() bool { return strings.EqualFold(a.computerName.Get(), name) }, func() {
								ui.Text(tr("This is the local server computer")).Style(smallStyle)
							}, func() {
								ui.Text(tr("Remote client computer")).Style(smallStyle)
							})
						})
						ui.Show(func() bool { return strings.EqualFold(a.computerName.Get(), name) }, func() {
							ui.Badge(tr("SERVER")).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
						})
						ui.Button(tr("Set as server")).Disabled(func() bool { return strings.EqualFold(a.computerName.Get(), name) }).OnClick(func() { a.setServerComputer(name) })
						ui.Button(tr("Remove")).OnClick(func() { a.removeComputer(name) })
					})
				})
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.Button(tr("Save settings")).OnClick(a.saveSettings)
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}

func (a *App) layoutView() {
	card(tr("Screen grid"), func() {
		ui.Text(tr("Drag a computer card into a grid cell to place it. Drag between cells to move or swap, or drop it on Unplaced computers to remove it. Adjacent occupied cells become left/right/up/down links.")).Style(mutedStyle)
		ui.Form(func() {
			ui.Field(tr("Columns"), func() { ui.TextInput(a.gridWidth).Label(tr("Grid columns")).Style(s.Width(110)) })
			ui.Field(tr("Rows"), func() { ui.TextInput(a.gridHeight).Label(tr("Grid rows")).Style(s.Width(110)) })
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.Button(tr("Apply grid size")).OnClick(a.rebuildGridSignals)
			ui.Button(tr("Place local computer")).OnClick(func() {
				for i := 0; i < a.gridCellCount.Peek() && i < len(a.gridCells); i++ {
					if a.gridCells[i].Computer.Peek() == a.computerName.Peek() {
						a.notice.Set(tr("Local computer is already placed."))
						return
					}
				}
				for i := 0; i < a.gridCellCount.Peek() && i < len(a.gridCells); i++ {
					if a.gridCells[i].Computer.Peek() == "" {
						a.gridCells[i].Computer.Set(a.computerName.Peek())
						a.notice.Set(fmt.Sprintf(tr("Placed %s in cell %d."), a.computerName.Peek(), i+1))
						return
					}
				}
				a.notice.Set(tr("No empty cell left; remove a computer from a cell first."))
			})
			ui.PrimaryButton(tr("Apply layout to server config")).OnClick(a.applyGridToConfig)
		})
		ui.Divider()
		ui.Dynamic(func() {
			cols, rows, n := a.gridCols.Get(), a.gridRows.Get(), a.gridCellCount.Get()
			if cols < 1 {
				cols = 1
			}
			if rows < 1 {
				rows = 1
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				for r := 0; r < rows; r++ {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
						for c := 0; c < cols; c++ {
							i := r*cols + c
							if i >= n || i >= len(a.gridCells) {
								break
							}
							cell := a.gridCells[i]
							ui.Column().
								Style(gridCellStyle).
								Style(s.MinHeight(96), s.Background(func() s.Color {
									if cell.Over.Get() {
										return s.Palette.Surface
									}
									return s.Palette.Background
								})).
								Style(s.BorderColor(func() s.Color {
									if cell.Over.Get() {
										return s.Palette.Accent
									}
									return s.Palette.Border
								})).
								OnDragOver(func(_ string, over bool) { cell.Over.Set(over) }).
								OnDrop(func(name string, _ ui.Point) {
									cell.Over.Set(false)
									a.placeComputerInCell(i, name)
								}).
								Children(func() {
									ui.Textf(tr("Cell %d"), i+1).Style(smallStyle)
									ui.Show(func() bool { return cell.Computer.Get() == "" }, func() {
										ui.Box().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
											ui.Text(tr("Drop computer here")).Style(smallStyle)
										})
									}, func() {
										name := cell.Computer.Get()
										ui.Column().Style(dragCardStyle).Drag(name).Children(func() {
											ui.Text(name).Style(s.Of(s.FontWeight(s.Bold), s.SingleLine(true)))
											ui.Text(func() string {
												if strings.EqualFold(name, a.computerName.Get()) {
													return tr("Server")
												}
												return tr("Client")
											}).Style(smallStyle)
										})
									})
								})
						}
					})
				}
			})
		})
		ui.Dynamic(func() {
			placed := make(map[string]bool)
			limit := a.gridCellCount.Get()
			for i := 0; i < limit && i < len(a.gridCells); i++ {
				name := strings.TrimSpace(a.gridCells[i].Computer.Get())
				if name != "" {
					placed[strings.ToLower(name)] = true
				}
			}
			var unplaced []string
			for _, name := range a.computers.Get() {
				if !placed[strings.ToLower(name)] {
					unplaced = append(unplaced, name)
				}
			}
			over := a.unplacedOver.Get()
			borderColor := s.Palette.Border
			background := s.Palette.Background
			if over {
				borderColor = s.Palette.Accent
				background = s.Palette.Surface
			}
			ui.Column().
				Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Radius(8), s.Background(background), s.BorderWidth(1), s.BorderColor(borderColor))).
				OnDragOver(func(_ string, isOver bool) { a.unplacedOver.Set(isOver) }).
				OnDrop(func(name string, _ ui.Point) {
					a.unplacedOver.Set(false)
					a.unplaceComputer(name)
				}).
				Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
						ui.Text(tr("Unplaced computers")).Style(sectionStyle)
						ui.Text(tr("Drop a computer here to remove it from the grid.")).Style(smallStyle)
					})
					if len(unplaced) == 0 {
						ui.Text(tr("All computers are placed on the grid.")).Style(mutedStyle)
						return
					}
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Wrap(true))).Children(func() {
						for _, name := range unplaced {
							name := name
							ui.Row().
								Style(s.Of(s.Padding(8, 12), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))).
								Drag(name).
								Children(func() {
									ui.Text(name).Style(s.FontWeight(s.Bold))
								})
						}
					})
				})
		})
	})
	card(tr("Server configuration (server.yaml)"), func() {
		ui.Text(tr("Advanced link/option/hotkey editor. The file is validated as YAML before saving.")).Style(mutedStyle)
		ui.Text(a.serverConfigPath).Style(smallStyle).Selectable()
		ui.TextArea(a.serverConfig).Lines(10, 24).Label(tr("Server configuration")).Style(s.Of(s.Width(s.Fill), s.MinHeight(190), monoStyle))
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Validate & save")).OnClick(func() {
				if err := a.saveServerConfig(); err != nil {
					a.notice.Set(err.Error())
					return
				}
				a.notice.Set(tr("Server configuration saved."))
			})
			ui.Button(tr("Reload from disk")).OnClick(func() { a.reloadServerConfig(); a.notice.Set(tr("Reloaded server configuration from disk.")) })
			ui.Button(tr("Open layout file")).OnClick(func() {
				if a.serverConfigPath.Peek() != "" {
					_ = mygo.Shell.OpenPath(a.serverConfigPath.Peek())
				}
			})
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}

func (a *App) hotkeysView() {
	card(tr("Add input-filter rule"), func() {
		ui.Text(tr("Hotkey rules are stored in server.yaml, such as keystroke(Control+Alt+F9)=toggleCursor(). The optional release part runs when the keys are released.")).Style(mutedStyle)
		ui.Form(func() {
			ui.Field(tr("Condition"), func() {
				ui.TextInput(a.hotkeyCondition).Placeholder("keystroke(Control+Alt+F9)").Label(tr("Hotkey condition"))
			})
			ui.Field(tr("Action"), func() { ui.TextInput(a.hotkeyAction).Placeholder("switchToScreen(laptop)").Label(tr("Hotkey action")) })
			ui.Field(tr("On release"), func() {
				ui.TextInput(a.hotkeyRelease).Placeholder(tr("optional release actions")).Label(tr("Release actions"))
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Add hotkey")).OnClick(a.addHotkey)
			ui.Button(tr("Reload from server config")).OnClick(a.reloadHotkeysFromConfig)
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
	card(tr("Configured hotkeys"), func() {
		ui.Show(func() bool { return len(a.hotkeyLines.Get()) == 0 }, func() {
			ui.Text(tr("No hotkey rules yet. Add one above, or edit hotkeys in the server configuration.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.hotkeyLines, func(line string) string { return line }, func(line string) {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
						ui.Text(line).Style(s.Grow(1), monoStyle).Selectable()
						ui.Button(tr("Remove")).OnClick(func() { a.removeHotkey(line) })
					})
				})
			})
		})
	})
	card(tr("Supported conditions and actions"), func() {
		ui.Text(tr("Conditions: keystroke(...), mousepress(...), and boolean combinations (and, or, not) with active, screen(name), connected, modifiers, etc. Actions include switchToScreen(name), switchInDirection(left|right|up|down), toggleCursor(), lockCursorToScreen(toggle), mousebutton(...), keystroke(...), and screenSaver().")).Style(mutedStyle)
	})
}

func (a *App) settingsView() {
	card(tr("Language"), func() {
		ui.Form(func() {
			ui.Field(tr("Interface language"), func() {
				ui.SelectNamed(a.lang, []string{"zh-Hans", "en"}, languageName).Label(tr("Interface language"))
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Apply language")).OnClick(a.applyLanguage)
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
	if a.isServer() {
		card(tr("Server & network"), func() {
			ui.Form(func() {
				ui.Field(tr("Computer name"), func() { ui.TextInput(a.computerName).Placeholder("my-computer").Label(tr("Computer name")) })
				ui.Field(tr("Listen interface"), func() {
					ui.TextInput(a.interfaceAddr).Placeholder(tr("0.0.0.0 (all interfaces)")).Label(tr("Listen interface"))
				})
				ui.Field(tr("Port"), func() { ui.TextInput(a.port).Placeholder("24800").Label(tr("Port")).Style(s.Width(140)) })
				ui.Field(tr("Log level"), func() { ui.Select(a.logLevel, []string{"debug", "info", "warn", "error"}).Label(tr("Log level")) })
				ui.Field(tr("Keep-alive interval (ms)"), func() {
					ui.TextInput(a.heartbeat).Placeholder("5000").Label(tr("Keep-alive interval ms")).Style(s.Width(160))
				})
			})
			ui.Divider()
			a.toggleRow(tr("Prevent sleep while sharing"), tr("Keep the computer awake while Lan Mouse is running."), a.preventSleep)
			a.toggleRow(tr("Server keep-alive"), tr("Send periodic CALV keep-alives and disconnect dead clients."), a.heartbeatOn)
			a.toggleRow(tr("Win32 keep foreground"), tr("Ask Windows to keep the server process responsive for global hooks."), a.win32Foreground)
		})
		card(tr("Server options"), func() {
			ui.Form(func() {
				ui.Field(tr("Protocol"), func() {
					ui.SelectNamed(a.protocolName, []string{"barrier", "synergy"}, func(v string) string {
						if v == "synergy" {
							return "Synergy"
						}
						return "Barrier"
					}).Label(tr("Protocol"))
				})
				ui.Field(tr("Clipboard limit (MB)"), func() {
					ui.TextInput(a.clipboardSize).Placeholder("3").Label(tr("Clipboard limit MB")).Style(s.Width(160))
				})
				ui.Field(tr("Switch delay (ms)"), func() {
					ui.TextInput(a.switchDelay).Placeholder("250").Label(tr("Switch delay ms")).Style(s.Width(160))
				})
				ui.Field(tr("Double-tap delay (ms)"), func() {
					ui.TextInput(a.doubleTap).Placeholder("250").Label(tr("Double-tap delay ms")).Style(s.Width(160))
				})
				ui.Field(tr("Enter command"), func() {
					ui.TextInput(a.enterCommand).Placeholder(tr("command run when cursor enters this computer")).Label(tr("Enter command"))
				})
				ui.Field(tr("Exit command"), func() {
					ui.TextInput(a.exitCommand).Placeholder(tr("command run when cursor leaves this computer")).Label(tr("Exit command"))
				})
			})
			ui.Divider()
			a.toggleRow(tr("Share clipboard"), tr("Synchronize text, HTML and bitmap clipboard data with clients."), a.clipboardOn)
			a.toggleRow(tr("Relative mouse moves"), tr("Send relative pointer motion instead of absolute coordinates."), a.relativeMoves)
			a.toggleRow(tr("Enable switch delay"), tr("Wait before switching to an adjacent computer."), a.enableDelay)
			a.toggleRow(tr("Enable double-tap switch"), tr("Require a double tap at a screen edge to switch."), a.enableDoubleTap)
			a.toggleRow(tr("Default lock to computer"), tr("Start with the cursor locked to the active screen."), a.defaultLock)
			a.toggleRow(tr("Disable lock to computer"), tr("Prevent locking the cursor to a single computer."), a.disableLock)
			a.toggleRow(tr("Run enter command"), tr("Run the configured enter command on screen entry."), a.enableEnter)
			a.toggleRow(tr("Run exit command"), tr("Run the configured exit command on screen exit."), a.enableExit)
		})
	} else {
		card(tr("Client & network"), func() {
			ui.Form(func() {
				ui.Field(tr("Computer name"), func() { ui.TextInput(a.computerName).Placeholder("my-computer").Label(tr("Computer name")) })
				ui.Field(tr("Port"), func() { ui.TextInput(a.port).Placeholder("24800").Label(tr("Port")).Style(s.Width(140)) })
				ui.Field(tr("Remote server"), func() { ui.TextInput(a.remoteHost).Placeholder("192.168.1.10").Label(tr("Remote server")) })
				ui.Field(tr("Reconnect interval"), func() {
					ui.TextInput(a.retryInterval).Placeholder("1000").Label(tr("Reconnect interval (ms)")).Style(s.Width(160))
				})
				ui.Field(tr("Log level"), func() { ui.Select(a.logLevel, []string{"debug", "info", "warn", "error"}).Label(tr("Log level")) })
			})
			ui.Divider()
			a.toggleRow(tr("Prevent sleep while sharing"), tr("Keep the computer awake while Lan Mouse is running."), a.preventSleep)
		})
		card(tr("Client options"), func() {
			ui.Form(func() {
				ui.Field(tr("Horizontal scroll scale"), func() {
					ui.TextInput(a.xScale).Placeholder("1").Label(tr("Horizontal scroll scale")).Style(s.Width(160))
				})
				ui.Field(tr("Vertical scroll scale"), func() { ui.TextInput(a.yScale).Placeholder("1").Label(tr("Vertical scroll scale")).Style(s.Width(160)) })
			})
			ui.Divider()
			a.toggleRow(tr("Language synchronization"), tr("Apply language layout changes sent by the server (LSYN)."), a.languageSync)
			a.toggleRow(tr("Invert horizontal scroll"), tr("Reverse horizontal wheel direction."), a.invertX)
			a.toggleRow(tr("Invert vertical scroll"), tr("Reverse vertical wheel direction."), a.invertY)
		})
	}
	card(tr("Save"), func() {
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Save settings")).OnClick(a.saveSettings)
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}

func (a *App) securityView() {
	card(tr("TLS identity"), func() {
		ui.Text(tr("Peers are authenticated with self-signed TLS certificates pinned by SHA-256 fingerprint. Trusted peer fingerprints are stored in v2:sha256: format.")).Style(mutedStyle)
		ui.Form(func() {
			ui.Field(tr("Certificate path"), func() { ui.TextInput(a.certPath).Placeholder("lan-mouse.pem").Label(tr("Certificate path")) })
			ui.Field(tr("Key size"), func() { ui.TextInput(a.keySize).Placeholder("2048").Label(tr("Key size")).Style(s.Width(140)) })
		})
		a.toggleRow(tr("Enable TLS"), tr("Encrypt all protocol traffic and require peer certificates."), a.tlsEnabled)
		a.toggleRow(tr("Check peer fingerprints"), tr("Pin peer certificates and trust new fingerprints on first use."), a.checkPeers)
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(tr("Generate / load identity")).OnClick(func() {
				if err := a.generateIdentity(); err != nil {
					a.showError(tr("TLS identity error"), err)
					a.notice.Set(err.Error())
				}
			})
			ui.Button(tr("Copy fingerprint")).Disabled(func() bool { return a.fingerprint.Get() == "" }).OnClick(func() {
				mygo.Clipboard.WriteText(a.fingerprint.Peek())
				a.notice.Set(tr("Fingerprint copied to the system clipboard."))
			})
			ui.Button(tr("Save settings")).OnClick(a.saveSettings)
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
			ui.Button(tr("Refresh")).OnClick(a.refreshSecurity)
			ui.Button(tr("Clear trusted peers")).OnClick(func() {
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
			ui.Button(tr("Copy log")).OnClick(func() {
				mygo.Clipboard.WriteText(a.logText.Peek())
				a.notice.Set(tr("Log copied to the system clipboard."))
			})
			ui.Button(tr("Clear log")).OnClick(func() {
				a.logBuf.Clear()
				a.logText.Set("")
				a.notice.Set(tr("Log buffer cleared."))
			})
			ui.Button(tr("Refresh")).OnClick(func() { a.logText.Set(a.logBuf.String()) })
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}
