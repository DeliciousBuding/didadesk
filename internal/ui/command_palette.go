package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

type paletteItem struct {
	key      string
	label    string
	subtitle string
	category string
	icon     *mygoui.SVG
	run      func()
}

func (m *Model) commandPaletteItems() []paletteItem {
	raw := strings.TrimSpace(m.commandQuery)
	var items []paletteItem

	// Quick capture syntax: "+ <title>" creates a task directly.
	if strings.HasPrefix(raw, "+") {
		title := strings.TrimSpace(strings.TrimPrefix(raw, "+"))
		if title != "" {
			items = append(items, paletteItem{
				key:      "quick-add-cmd",
				label:    "快速创建任务：" + title,
				subtitle: "回车添加到当前视图 / 收件箱",
				category: "速记",
				icon:     iconPlus,
				run:      func() { m.submitQuickCapture(title) },
			})
			return items
		}
		items = append(items, paletteItem{
			key:      "quick-add-hint",
			label:    "输入 + <任务标题> 立即创建任务",
			subtitle: "例如：+ 准备周五迭代评审材料",
			category: "速记",
			icon:     iconPlus,
			run:      func() { m.focusQuick = true },
		})
		return items
	}

	query := strings.ToLower(raw)

	// Built-in commands.
	var builtIns []paletteItem
	builtIns = append(builtIns,
		paletteItem{
			key:      "cmd-new-task",
			label:    "新建任务（聚焦速记框）",
			subtitle: "Ctrl+N",
			category: "命令",
			icon:     iconPlus,
			run:      func() { m.focusQuick = true },
		},
		paletteItem{
			key:      "cmd-open-launcher",
			label:    "打开速记浮窗",
			subtitle: formatHotkeyDisplay(m.settings.QuickCaptureKeys),
			category: "命令",
			icon:     iconBolt,
			run:      func() { m.openQuickLauncher() },
		},
		paletteItem{
			key:      "cmd-refresh",
			label:    "同步刷新数据",
			subtitle: "Ctrl+R",
			category: "命令",
			icon:     iconRefresh,
			run:      func() { m.refreshNow() },
		},
	)

	if selected, ok := m.findTaskByID(m.selectedTaskID); ok {
		if selected.IsRecurring() {
			capResult := domain.EvaluateSingleOccurrenceCapability(selected)
			sub := "整组改期"
			if capResult.Supported {
				sub = "仅此周期 / 整组"
			}
			builtIns = append(builtIns, paletteItem{
				key:      "cmd-reschedule-current",
				label:    "改期当前任务：" + truncateRunes(selected.Title, 20),
				subtitle: sub + " · Shift+R",
				category: "重复改期",
				icon:     iconRepeat,
				run:      func() { m.OpenRescheduleDialog(selected) },
			})
		} else {
			builtIns = append(builtIns, paletteItem{
				key:      "cmd-reschedule-current",
				label:    "快捷改期当前任务：" + truncateRunes(selected.Title, 20),
				subtitle: "Shift+R",
				category: "命令",
				icon:     iconCalendar,
				run:      func() { m.OpenRescheduleDialog(selected) },
			})
		}
	}

	// Smart views.
	builtIns = append(builtIns,
		paletteItem{
			key:      "view-today",
			label:    "切换到：今日",
			subtitle: "智能视图 · today",
			category: "视图",
			icon:     iconToday,
			run:      func() { m.selectView(domain.ViewToday, "") },
		},
		paletteItem{
			key:      "view-inbox",
			label:    "切换到：收件箱",
			subtitle: "智能视图 · inbox",
			category: "视图",
			icon:     iconInbox,
			run:      func() { m.selectView(domain.ViewInbox, "") },
		},
		paletteItem{
			key:      "view-upcoming",
			label:    fmt.Sprintf("切换到：近期 %d 天", max(1, m.settings.UpcomingDays)),
			subtitle: "智能视图 · upcoming",
			category: "视图",
			icon:     iconUpcoming,
			run:      func() { m.selectView(domain.ViewUpcoming, "") },
		},
		paletteItem{
			key:      "view-all",
			label:    "切换到：全部任务",
			subtitle: "智能视图 · all",
			category: "视图",
			icon:     iconAllTasks,
			run:      func() { m.selectView(domain.ViewAll, "") },
		},
	)

	// Project lists.
	for _, proj := range m.snapshot.Projects {
		if proj.Closed || proj.Inbox || proj.ID == m.snapshot.InboxID {
			continue
		}
		proj := proj
		builtIns = append(builtIns, paletteItem{
			key:      "view-proj-" + proj.ID,
			label:    "清单：" + proj.Name,
			subtitle: "切换到项目清单",
			category: "清单",
			icon:     iconFolder,
			run:      func() { m.selectView(domain.ViewProject, proj.ID) },
		})
	}

	// Appearance & settings.
	builtIns = append(builtIns,
		paletteItem{
			key:      "theme-system",
			label:    "切换主题：跟随系统",
			subtitle: "外观 · system",
			category: "主题",
			icon:     iconPalette,
			run:      func() { m.setAppearance("system") },
		},
		paletteItem{
			key:      "theme-light",
			label:    "切换主题：浅色",
			subtitle: "外观 · light",
			category: "主题",
			icon:     iconPalette,
			run:      func() { m.setAppearance("light") },
		},
		paletteItem{
			key:      "theme-dark",
			label:    "切换主题：深色",
			subtitle: "外观 · dark",
			category: "主题",
			icon:     iconPalette,
			run:      func() { m.setAppearance("dark") },
		},
		paletteItem{
			key:      "cmd-settings",
			label:    "打开设置与诊断",
			subtitle: "Ctrl+,",
			category: "设置",
			icon:     iconSettings,
			run:      func() { m.settingsOpen = true },
		},
	)

	// Task fuzzy search results.
	var taskItems []paletteItem
	for _, task := range m.snapshot.Tasks {
		if query == "" && len(taskItems) == 5 {
			break
		}
		if !task.IsActive() {
			continue
		}
		if query != "" && !paletteTaskMatches(task, query) {
			continue
		}
		task := task
		sub := m.projectNameByID(task.ProjectID)
		if due, _ := formatDueMeta(task, m.now()); due != "" {
			sub += " · " + due
		}
		if len(task.Tags) > 0 {
			sub += " · #" + strings.Join(task.Tags, " #")
		}
		icon := iconList
		if task.IsRecurring() {
			icon = iconRepeat
		}
		taskItems = append(taskItems, paletteItem{
			key:      "task-" + task.ID,
			label:    task.Title,
			subtitle: sub,
			category: "任务",
			icon:     icon,
			run:      func() { m.jumpToTask(task) },
		})
	}

	// Filter built-in commands.
	var matchedCommands []paletteItem
	for _, cmd := range builtIns {
		if query == "" ||
			strings.Contains(strings.ToLower(cmd.label), query) ||
			strings.Contains(strings.ToLower(cmd.subtitle), query) ||
			strings.Contains(strings.ToLower(cmd.category), query) {
			matchedCommands = append(matchedCommands, cmd)
		}
	}

	// When user types a query, show matching tasks first so jump-to-task is effortless.
	if query != "" {
		items = append(items, taskItems...)
		items = append(items, matchedCommands...)
	} else {
		items = append(items, matchedCommands...)
		items = append(items, taskItems...)
	}
	return items
}

// Prefer the current view when only its local filter hides the target.
func (m *Model) jumpToTask(task domain.Task) {
	findRow := func() int {
		return slices.IndexFunc(m.filteredTasks(), func(t domain.Task) bool { return t.ID == task.ID })
	}
	row := findRow()
	if row < 0 && m.searchQuery != "" {
		m.searchQuery = ""
		row = findRow()
	}
	if row < 0 {
		m.selectView(domain.ViewAll, "")
		row = findRow()
	}
	m.selectTask(task, true)
	if row >= 0 {
		m.taskListState.ScrollIntoView(row)
	}
}

func paletteTaskMatches(t domain.Task, query string) bool {
	if strings.Contains(strings.ToLower(t.Title), query) ||
		strings.Contains(strings.ToLower(t.Content), query) ||
		strings.Contains(strings.ToLower(t.ProjectName), query) {
		return true
	}
	for _, tag := range t.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}

func (m *Model) commandPalette(c *mygoui.Context) {
	mygoui.DialogBase(c.Key("command-palette"), &m.commandOpen, func(backdrop, panel mygoui.Element) {
		t := c.Theme()
		p := paletteFor(t)
		styleDialogSurface(c, backdrop, panel, 520)
		panel.MaxHeightPercent(80).Padding(16).Gap(10)

		search := mygoui.SearchField(c.Key("command-search"), &m.commandQuery).
			AutoFocus().
			Placeholder("搜索任务、切换视图，或输入 + <标题> 快速新建…").
			Label("命令面板搜索框")

		items := m.commandPaletteItems()
		if len(items) == 0 {
			mygoui.Column(c).Padding(16, 8).Gap(4).AlignItems(mygoui.Center).Children(func() {
				mygoui.Text(c, "没有匹配的命令或任务").FontSize(12.5).TextColor(t.TextMuted)
				mygoui.Text(c, "提示：输入 + "+strings.TrimSpace(m.commandQuery)+" 可直接新建任务").
					FontSize(11).TextColor(t.TextMuted.Alpha(0.8))
			})
			return
		}

		// Reveal only on keyboard navigation or edits; leave manual scrolling alone.
		reveal := search.Changed()
		if reveal {
			m.commandIndex = 0
		}
		if c.Shortcut(0, mygoui.KeyDown) {
			reveal = true
			m.commandIndex = (m.commandIndex + 1) % len(items)
		}
		if c.Shortcut(0, mygoui.KeyUp) {
			reveal = true
			m.commandIndex = (m.commandIndex + len(items) - 1) % len(items)
		}
		m.commandIndex = min(max(m.commandIndex, 0), len(items)-1)

		activate := func(item paletteItem) {
			m.commandOpen = false
			m.commandQuery = ""
			m.commandIndex = 0
			if item.run != nil {
				item.run()
			}
		}
		if search.Submitted() || c.Shortcut(0, mygoui.KeyEnter) {
			activate(items[m.commandIndex])
			return
		}

		contentScroll(c.Key("command-list")).MaxHeight(360).Gap(2).Children(func() {
			for i, item := range items {
				item := item
				selected := i == m.commandIndex
				btn := mygoui.ButtonBase(c.Key(item.key)).FillWidth().Height(38).
					Padding(0, 10).Gap(10).Radius(radiusMD).
					Role(mygoui.RoleButton).Label(item.label).
					OnClick(func() { activate(item) })
				if selected {
					btn.Background(p.navSelected)
					if reveal {
						btn.ScrollIntoView()
					}
				} else if btn.Hovered() {
					btn.Background(t.SurfaceHover)
				}
				btn.Children(func() {
					iconColor := t.TextMuted
					if selected {
						iconColor = t.Accent
					}
					mygoui.Icon(c, item.icon).FontSize(15).TextColor(iconColor)
					mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						mygoui.Text(c, item.label).FontSize(13).FontWeight(500).
							TextColor(t.Text).SingleLine().Tooltip(item.label)
						if item.subtitle != "" {
							mygoui.Text(c, item.subtitle).FontSize(11).TextColor(t.TextMuted).SingleLine()
						}
					})
					mygoui.Text(c, item.category).FontSize(10.5).TextColor(t.TextMuted.Alpha(0.85)).
						Padding(2, 6).Radius(radiusSM).Background(t.Surface).Shrink(0)
					if selected {
						mygoui.Text(c, "↵").FontSize(11).TextColor(t.Accent).Shrink(0)
					}
				})
			}
		})

		mygoui.Row(c).Shrink(0).Padding(4, 2, 0, 2).Gap(12).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, "↑↓ 选择 · Enter 执行 · Esc 关闭").FontSize(11).TextColor(t.TextMuted.Alpha(0.8))
			mygoui.Spacer(c)
			mygoui.Text(c, "+ 标题 速记").FontSize(11).TextColor(t.TextMuted.Alpha(0.8))
		})
	})
}
