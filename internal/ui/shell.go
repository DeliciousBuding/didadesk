package ui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/egoist/mygo/plugins/glass"
	mygoui "github.com/egoist/mygo/ui"
)

// View builds one frame of the DidaDesk native desktop UI.
// Exported so tests and visual renderers can drive the exact production view.
func (m *Model) View(c *mygoui.Context) {
	if runtime.GOOS != "darwin" {
		c.SetMenuPresentation(mygoui.PopoverMenus)
	}
	if !m.hasOpenModal() {
		if c.Shortcut(mygoui.Cmd, mygoui.KeyK) {
			m.commandOpen, m.commandQuery, m.commandIndex = true, "", 0
		}
		if c.Shortcut(mygoui.Cmd, mygoui.KeyComma) {
			m.settingsOpen = true
		}
		if c.Shortcut(mygoui.Cmd, mygoui.KeyN) {
			m.focusQuick = true
		}
		if c.Shortcut(mygoui.Cmd, mygoui.KeyR) {
			m.refreshNow()
		}
	}

	dark := m.appearance == "dark" || (m.appearance == "system" && c.Theme().Dark)
	t := modernTheme(dark, c.Preferences())
	p := paletteFor(t)
	c.Root().Background(mygoui.Transparent)

	mygoui.Themed(c, t).Fill().Background(mygoui.Transparent).Children(func() {
		vibrant := runtime.GOOS != "windows" && c.Vibrancy() &&
			!c.Preferences().ReduceTransparency && !c.Preferences().HighContrast
		chrome, tint := windowChrome(t.Dark), mygoui.Hex("#f6f7f9").Alpha(0.42)
		if t.Dark {
			tint = mygoui.Hex("#161618").Alpha(0.46)
		}
		if vibrant && c.WindowActive() {
			chrome = tint
		}

		shell := mygoui.Column(c).Fill().Background(chrome)
		shell.Children(func() {
			if c.TitleBar().Height > 0 {
				m.titleBar(c)
			}
			mygoui.Row(c).Grow(1).MinHeight(0).AlignItems(mygoui.Stretch).Children(func() {
				m.sidebar(c, p)
				m.workspaceCanvas(c, p)
			})
		})

		m.deleteConfirmDialog(c)
		m.rescheduleDialog(c)
		m.settingsDialog(c)
		m.commandPalette(c)
		m.toastOverlay(c, p)
	})
}

func (m *Model) titleBar(c *mygoui.Context) {
	bar := c.TitleBar()
	mygoui.Row(c).Height(max(float32(50), bar.Height)).Shrink(0).
		Padding(0, bar.Right+16, 0, max(float32(20), bar.Left+12)).Gap(8).
		DragWindow().Children(func() {
		mygoui.Icon(c, iconAppMark).FontSize(17).TextColor(c.Theme().Accent)
		mygoui.Text(c, "DidaDesk").FontSize(14).FontWeight(600)
		mygoui.Spacer(c)
		m.sidebarTopCommands(c, true)
	})
}

func (m *Model) sidebarTopCommands(c *mygoui.Context, inTitleBar bool) {
	t := c.Theme()
	p := paletteFor(t)
	shortcutHint := "Ctrl+K"
	if runtime.GOOS == "darwin" {
		shortcutHint = "⌘K"
	}
	cmdBtn := mygoui.ButtonBase(c.Key("open-command-palette")).Height(30).Padding(0, 8).Gap(6).
		Radius(radiusMD).Role(mygoui.RoleButton).Label("搜索 / 命令").
		Tooltip("搜索任务或执行命令 ("+shortcutHint+")").
		KeyShortcuts(mygoui.Cmd, mygoui.KeyK).
		Background(t.Surface.Alpha(0.85)).Border(1, p.borderSubtle).
		OnClick(func() { m.commandOpen, m.commandQuery, m.commandIndex = true, "", 0 })
	if !inTitleBar {
		cmdBtn.Grow(1).MinWidth(0)
	}
	if cmdBtn.Hovered() {
		cmdBtn.Background(t.SurfaceHover)
	}
	if cmdBtn.Pressed() {
		cmdBtn.Background(t.SurfacePressed)
	}
	cmdBtn.Children(func() {
		mygoui.Icon(c, iconSearch).FontSize(14).TextColor(t.TextMuted)
		mygoui.Text(c, "搜索 / 命令").Grow(1).MinWidth(0).FontSize(12).TextColor(t.TextMuted).SingleLine()
		mygoui.Text(c, shortcutHint).FontSize(10).TextColor(t.TextMuted.Alpha(0.8)).FontFeatures("tnum").SingleLine()
	})
	iconButton(c.Key("sync-refresh"), iconRefresh, "同步刷新").
		Disabled(m.busy).
		OnClick(func() { m.refreshNow() })
}

func (m *Model) sidebar(c *mygoui.Context, p surfacePalette) {
	t := c.Theme()
	todayCount, inboxCount, upcomingCount, allCount, perProject := domain.ViewCounts(
		m.snapshot.Tasks,
		m.snapshot.InboxID,
		m.settings.UpcomingDays,
		m.now(),
	)

	unselectedTheme := *t
	unselectedTheme.Accent = t.TextMuted
	unselectedTheme.AccentText = t.Text

	selectedTheme := *t
	selectedTheme.AccentText = t.Text

	side := mygoui.Column(c).Width(sidebarWidth).Shrink(0).FillHeight().Background(mygoui.Transparent)
	side.Children(func() {
		if c.TitleBar().Height == 0 {
			mygoui.Row(c).Height(48).Shrink(0).Padding(0, 12).Gap(6).AlignItems(mygoui.Center).Children(func() {
				m.sidebarTopCommands(c, false)
			})
		}

		// Smart views + user projects share one scrollable sidebar column.
		contentScroll(c.Key("sidebar-scroll")).Grow(1).Padding(4, 12, 8, 12).Gap(10).Children(func() {
			mygoui.Sidebar(c.Key("smart-views"), &m.activeNav, func() {
				upcomingLabel := fmt.Sprintf("近期 %d 天", max(1, m.settings.UpcomingDays))
				smartItems := []struct {
					id    string
					label string
					icon  *mygoui.SVG
					count int
				}{
					{string(domain.ViewToday), "今日", iconToday, todayCount},
					{string(domain.ViewInbox), "收件箱", iconInbox, inboxCount},
					{string(domain.ViewUpcoming), upcomingLabel, iconUpcoming, upcomingCount},
					{string(domain.ViewAll), "全部", iconAllTasks, allCount},
				}
				for _, item := range smartItems {
					active := m.activeNav == item.id
					itemTheme := &unselectedTheme
					if active {
						itemTheme = &selectedTheme
					}
					mygoui.Themed(c, itemTheme).Background(mygoui.Transparent).Children(func() {
						weight := 500
						if active {
							weight = 600
						}
						entry := mygoui.SidebarItem(c, item.id, item.icon, item.label).
							Height(34).Padding(0, 10).Radius(radiusMD).FontWeight(weight)
						if active {
							entry.Background(p.navSelected)
						}
						if item.count > 0 || active {
							entry.Children(func() {
								badgeColor := t.TextMuted
								if active {
									badgeColor = t.Accent
								}
								numericText(c, fmt.Sprint(item.count)).
									FontSize(11).FontWeight(600).TextColor(badgeColor).SingleLine()
							})
						}
					})
				}
			}).Padding(0).Gap(3).Background(mygoui.Transparent).Label("智能视图")

			// User project lists.
			var openProjects []domain.Project
			for _, proj := range m.snapshot.Projects {
				if proj.Closed || proj.Inbox || proj.ID == m.snapshot.InboxID {
					continue
				}
				openProjects = append(openProjects, proj)
			}
			if len(openProjects) > 0 {
				mygoui.Row(c).Padding(6, 10, 2, 10).AlignItems(mygoui.Center).Children(func() {
					sectionLabel(c, "清单")
					mygoui.Spacer(c)
					numericText(c, fmt.Sprint(len(openProjects))).FontSize(10).TextColor(t.TextMuted.Alpha(0.75))
				})
				mygoui.Column(c).Gap(2).Children(func() {
					for _, proj := range openProjects {
						proj := proj
						navID := "project:" + proj.ID
						active := m.activeNav == navID
						cnt := perProject[proj.ID]
						rowBtn := mygoui.ButtonBase(c.Key("proj-"+proj.ID)).FillWidth().Height(32).
							Padding(0, 10).Gap(8).Radius(radiusMD).
							Role(mygoui.RoleButton).Label(proj.Name).Tooltip(proj.Name).
							OnClick(func() {
								m.selectView(domain.ViewProject, proj.ID)
							})
						switch {
						case active:
							rowBtn.Background(p.navSelected)
						case rowBtn.Pressed():
							rowBtn.Background(t.SurfacePressed)
						case rowBtn.Hovered():
							rowBtn.Background(t.SurfaceHover)
						}
						rowBtn.Children(func() {
							dotCol := projectDotColor(proj.Color, t.Accent)
							mygoui.Box(c).Size(7, 7).Radius(4).Shrink(0).Background(dotCol)
							nameWeight := 400
							if active {
								nameWeight = 600
							}
							mygoui.Text(c, proj.Name).Grow(1).MinWidth(0).FontSize(12.5).
								FontWeight(nameWeight).TextColor(t.Text).SingleLine()
							if cnt > 0 || active {
								cColor := t.TextMuted
								if active {
									cColor = t.Accent
								}
								numericText(c, fmt.Sprint(cnt)).FontSize(11).TextColor(cColor).SingleLine()
							}
						})
					}
				})
			}
		})

		// Sync sidebar selection changes triggered by ui.Sidebar.
		m.syncNavSelection()

		// Bottom settings & backend status pill.
		mygoui.Column(c).Shrink(0).Padding(8, 12, 12, 12).Gap(6).Children(func() {
			mygoui.Divider(c)
			settingsBtn := mygoui.ButtonBase(c.Key("open-settings")).FillWidth().Height(32).
				Padding(0, 10).Gap(8).Radius(radiusMD).
				Role(mygoui.RoleButton).Label("设置").Tooltip("外观与诊断设置").
				OnClick(func() { m.settingsOpen = true })
			if settingsBtn.Pressed() {
				settingsBtn.Background(t.SurfacePressed)
			} else if settingsBtn.Hovered() {
				settingsBtn.Background(t.SurfaceHover)
			}
			settingsBtn.Children(func() {
				mygoui.Icon(c, iconSettings).FontSize(15).TextColor(t.TextMuted)
				mygoui.Text(c, "设置").Grow(1).MinWidth(0).FontSize(12.5).TextColor(t.Text).SingleLine()
			})

			pillLabel, pillColor := backendPillInfo(m.snapshot, t)
			pillBtn := mygoui.ButtonBase(c.Key("backend-status-pill")).FillWidth().Height(28).
				Padding(0, 10).Gap(6).Radius(radiusMD).
				Role(mygoui.RoleButton).Label(pillLabel).Tooltip("点击查看后端状态与诊断").
				Background(pillColor.Alpha(0.10)).
				OnClick(func() { m.settingsOpen = true })
			if pillBtn.Hovered() {
				pillBtn.Background(pillColor.Alpha(0.17))
			}
			pillBtn.Children(func() {
				mygoui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(pillColor)
				mygoui.Text(c, pillLabel).Grow(1).MinWidth(0).FontSize(11).FontWeight(500).
					TextColor(pillColor).SingleLine()
				if m.snapshot.Syncing || m.busy {
					mygoui.Spinner(c).Size(11, 11)
				}
			})
		})
	})
}

func (m *Model) workspaceCanvas(c *mygoui.Context, p surfacePalette) {
	t := c.Theme()
	topMargin := float32(0)
	if c.TitleBar().Height == 0 {
		topMargin = 10
	}
	winW, _ := c.Size()
	narrow := winW < narrowBreak

	pane := mygoui.Column(c).Grow(1).MinWidth(0).FillHeight()
	pane.Children(func() {
		canvas := mygoui.Column(c).Grow(1).MinHeight(0).MinWidth(0).
			Margin(topMargin, 10, 10, 0).Radius(radiusLG).
			Background(t.Background).Border(1, p.borderSubtle).
			InsetShadow(0, 1, 0, 0, p.insetTop).Clip()

		canvas.Children(func() {
			// Top error banner (non-modal).
			if m.notice != "" && m.isError && !m.hasOpenModal() {
				mygoui.Row(c).Shrink(0).Margin(14, 18, 0, 18).Padding(9, 12).Gap(10).Radius(radiusMD).
					Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.24)).
					AlignItems(mygoui.Center).Children(func() {
					mygoui.Icon(c, iconWarning).FontSize(15).TextColor(t.Danger)
					mygoui.Text(c, m.notice).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Danger).
						MaxLines(2).Tooltip(m.notice).Selectable()
					iconButton(c.Key("dismiss-error"), iconClose, "关闭错误提示").OnClick(func() {
						m.clearError()
					})
				})
			}

			// Offline or last sync error subtle bar.
			if m.snapshot.Offline && !m.isError {
				mygoui.Row(c).Shrink(0).Margin(12, 18, 0, 18).Padding(7, 12).Gap(8).Radius(radiusMD).
					Background(t.Warning.Alpha(0.09)).Border(1, t.Warning.Alpha(0.22)).
					AlignItems(mygoui.Center).Children(func() {
					mygoui.Icon(c, iconWarning).FontSize(14).TextColor(t.Warning)
					mygoui.Text(c, "当前处于离线缓存模式，数据为上次同步快照").Grow(1).MinWidth(0).
						FontSize(11.5).TextColor(t.Warning).SingleLine()
				})
			}

			selectedTask, hasSelected := m.findTaskByID(m.selectedTaskID)
			showDetailOnly := narrow && m.detailOpen && hasSelected

			if !narrow {
				if m.splitListWidth < 280 {
					m.splitListWidth = defaultSplitListWidth
				}
				split := mygoui.Split(c.Key("workspace-split"), &m.splitListWidth,
					func() { m.taskListPane(c, p, false) },
					func() { m.detailPane(c, p, selectedTask, hasSelected, false) },
				).SplitReset(defaultSplitListWidth).Grow(1).MinHeight(0).MinWidth(0)
				if split.Changed() {
					m.persistSplitWidth()
				}
			} else {
				mygoui.Row(c).Grow(1).MinHeight(0).MinWidth(0).AlignItems(mygoui.Stretch).Children(func() {
					if !showDetailOnly {
						m.taskListPane(c, p, true)
					} else {
						m.detailPane(c, p, selectedTask, hasSelected, true)
					}
				})
			}
		})
	})
}

func (m *Model) toastOverlay(c *mygoui.Context, p surfacePalette) {
	t := c.Theme()
	if m.busy && m.notice != "" && !m.isError {
		mygoui.Overlay(c, func() {
			toast := mygoui.Row(c).Absolute().Bottom(22).Right(22).Padding(8, 14).Gap(8).
				Radius(10).Background(p.elevated).Border(1, t.Border).
				Shadow(0, 6, 20, 0, p.shadowOuter).Role(mygoui.RoleStatus).
				AlignItems(mygoui.Center)
			if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
				toast.Material(glass.Glass{})
			}
			toast.Children(func() {
				mygoui.Spinner(c).Size(14, 14)
				mygoui.Text(c, m.notice).FontSize(12)
			})
		})
	} else if m.notice != "" && !m.isError && m.now().Before(m.noticeUntil) {
		mygoui.Overlay(c, func() {
			toast := mygoui.Row(c).Absolute().Bottom(22).Right(22).Padding(8, 14).Gap(8).
				Radius(10).Background(p.elevated).Border(1, t.Border).
				Shadow(0, 6, 20, 0, p.shadowOuter).Role(mygoui.RoleStatus).
				AlignItems(mygoui.Center)
			if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
				toast.Material(glass.Glass{})
			}
			toast.Children(func() {
				mygoui.Icon(c, iconCheck).FontSize(14).TextColor(t.Success)
				mygoui.Text(c, m.notice).FontSize(12)
			})
		})
	}
}

func (m *Model) deleteConfirmDialog(c *mygoui.Context) {
	mygoui.DialogBase(c.Key("delete-confirm-dialog"), &m.deleteOpen, func(backdrop, panel mygoui.Element) {
		t := c.Theme()
		styleDialogSurface(c, backdrop, panel, 400)
		panel.Padding(20).Gap(14)

		mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
			mygoui.Icon(c, iconTrash).FontSize(18).TextColor(t.Danger)
			mygoui.Text(c, "确认删除任务").FontSize(16).FontWeight(600)
		})
		mygoui.Text(c, fmt.Sprintf("确定要删除「%s」吗？删除后将从清单移除。", m.deleteTitle)).
			FontSize(12.5).TextColor(t.TextMuted).MaxLines(3)

		mygoui.Row(c).Gap(8).Children(func() {
			mygoui.Spacer(c)
			mygoui.Button(c.Key("cancel-delete"), "取消").Height(30).OnClick(func() {
				m.deleteOpen = false
			})
			danger := dangerButtonTheme(t)
			mygoui.Themed(c, &danger).Background(mygoui.Transparent).Children(func() {
				mygoui.PrimaryButton(c.Key("confirm-delete"), "确认删除").Height(30).OnClick(func() {
					m.confirmDeleteTask()
				})
			})
		})
	})
}

func (m *Model) formatSyncFooter() string {
	if m.snapshot.SyncedAt.IsZero() {
		return "尚未同步"
	}
	return "同步于 " + m.snapshot.SyncedAt.In(m.now().Location()).Format("15:04")
}

// Keep unused imports avoided; time is referenced via now()/SyncedAt.
var _ = time.Second
var _ = strings.TrimSpace
