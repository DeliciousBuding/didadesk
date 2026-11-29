package ui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

func (m *Model) taskListPane(c *mygoui.Context, p surfacePalette, narrow bool) {
	t := c.Theme()
	tasks := m.filteredTasks()
	title, subtitle := m.viewTitle()

	// Synchronize selectedRow with selectedTaskID so keyed list highlights stay aligned.
	matchedRow := -1
	for i, task := range tasks {
		if task.ID == m.selectedTaskID {
			matchedRow = i
			break
		}
	}
	m.selectedRow = matchedRow

	mygoui.Column(c).Fill().MinWidth(0).MinHeight(0).Padding(18, 18, 12, 20).Gap(12).Children(func() {
		// Header row: view title + tnum count + local search filter.
		mygoui.Row(c).Shrink(0).Gap(12).AlignItems(mygoui.Center).Children(func() {
			mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					mygoui.Text(c, title).FontSize(20).FontWeight(600).SingleLine().Tooltip(title)
					mygoui.Row(c).Padding(2, 7).Radius(99).Background(t.Surface).Border(1, p.borderSubtle).Shrink(0).Children(func() {
						numericText(c, fmt.Sprintf("%d 项", len(tasks))).FontSize(11).TextColor(t.TextMuted).SingleLine()
					})
				})
				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					mygoui.Text(c, subtitle).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
					mygoui.Text(c, "·").FontSize(11).TextColor(t.TextMuted.Alpha(0.6))
					numericText(c, m.formatSyncFooter()).FontSize(11).TextColor(t.TextMuted.Alpha(0.85)).SingleLine()
				})
			})
			mygoui.SearchField(c.Key("local-task-filter"), &m.searchQuery).
				Width(190).MinWidth(120).Placeholder("筛选当前视图…").Label("筛选当前视图")
		})

		// Top quick capture bar (Ctrl/Cmd+N focuses).
		m.quickCaptureBar(c, p)

		// Virtualized keyed task list.
		if len(tasks) == 0 {
			m.renderEmptyTasks(c)
		} else {
			m.renderTaskList(c, p, tasks, narrow)
		}
	})
}

func (m *Model) quickCaptureBar(c *mygoui.Context, p surfacePalette) {
	t := c.Theme()
	placeholder := "快速记录任务，按 Enter 添加到当前清单…"
	if m.activeView == domain.ViewToday {
		placeholder = "快速记录今日任务（默认今日截止），按 Enter 创建…"
	} else if m.activeView == domain.ViewInbox {
		placeholder = "速记到收件箱，按 Enter 立即创建…"
	}
	shortcutHint := "Ctrl+N"
	if runtime.GOOS == "darwin" {
		shortcutHint = "⌘N"
	}

	mygoui.Row(c).Shrink(0).Padding(6, 10).Gap(8).Radius(radiusMD).
		Background(p.cardSurface).Border(1, p.borderSubtle).AlignItems(mygoui.Center).Children(func() {
		mygoui.Icon(c, iconPlus).FontSize(15).TextColor(t.Accent)
		input := mygoui.TextInput(c.Key("quick-capture-input"), &m.quickTitle).
			Bind(&m.quickHandle).
			Grow(1).MinWidth(0).
			Placeholder(placeholder).
			Label("速记任务输入框").
			Tooltip("输入任务标题并按回车创建 (" + shortcutHint + ")")
		if m.focusQuick {
			m.focusQuick = false
			m.quickHandle.RequestFocus(c)
		}
		if input.Submitted() {
			m.submitQuickCapture(m.quickTitle)
		}

		// Quick priority cycle button.
		prioCol := priorityColor(m.quickPriority, p)
		prioTip := "快速优先级：" + priorityLabel(m.quickPriority) + "（点击切换）"
		prioBtn := mygoui.ButtonBase(c.Key("quick-priority-btn")).Height(26).Padding(0, 7).Gap(4).
			Radius(radiusSM).Role(mygoui.RoleButton).Label("切换快速优先级").Tooltip(prioTip).
			Border(1, p.borderSubtle).OnClick(func() {
			switch m.quickPriority {
			case domain.PriorityNone:
				m.quickPriority = domain.PriorityLow
			case domain.PriorityLow:
				m.quickPriority = domain.PriorityMedium
			case domain.PriorityMedium:
				m.quickPriority = domain.PriorityHigh
			default:
				m.quickPriority = domain.PriorityNone
			}
		})
		if m.quickPriority != domain.PriorityNone {
			prioBtn.Background(prioCol.Alpha(0.12))
		} else if prioBtn.Hovered() {
			prioBtn.Background(t.SurfaceHover)
		}
		prioBtn.Children(func() {
			mygoui.Icon(c, iconFlag).FontSize(12).TextColor(prioCol)
			mygoui.Text(c, priorityLabel(m.quickPriority)).FontSize(11).TextColor(prioCol).SingleLine()
		})

		// "仅今日" toggle (locked on when already inside Today view).
		isTodayEffective := m.activeView == domain.ViewToday || m.quickToday
		todayBtn := mygoui.ButtonBase(c.Key("quick-today-btn")).Height(26).Padding(0, 8).Gap(4).
			Radius(radiusSM).Role(mygoui.RoleButton).Label("仅今日标记").
			Tooltip("新建任务默认设为今天").
			Disabled(m.activeView == domain.ViewToday).
			Border(1, p.borderSubtle).
			OnClick(func() { m.quickToday = !m.quickToday })
		if isTodayEffective {
			todayBtn.Background(t.Accent.Alpha(0.12)).Border(1, t.Accent.Alpha(0.32))
		} else if todayBtn.Hovered() {
			todayBtn.Background(t.SurfaceHover)
		}
		todayBtn.Children(func() {
			todayTextCol := t.TextMuted
			if isTodayEffective {
				todayTextCol = t.Accent
			}
			mygoui.Icon(c, iconToday).FontSize(12).TextColor(todayTextCol)
			mygoui.Text(c, "仅今日").FontSize(11).TextColor(todayTextCol).SingleLine()
		})

		mygoui.PrimaryButton(c.Key("quick-add-submit"), "添加").Height(26).Padding(0, 10).
			Disabled(m.busy || strings.TrimSpace(m.quickTitle) == "").
			OnClick(func() { m.submitQuickCapture(m.quickTitle) })
	})
}

func (m *Model) renderEmptyTasks(c *mygoui.Context) {
	if strings.TrimSpace(m.searchQuery) != "" {
		emptyState(c, iconSearch, "没有匹配的任务", "换个关键词，或清空筛选条件重新查看", func() {
			mygoui.Button(c.Key("clear-filter-btn"), "清空筛选").Height(28).OnClick(func() {
				m.searchQuery = ""
			})
		})
		return
	}
	switch m.activeView {
	case domain.ViewToday:
		emptyState(c, iconSparkle, "今日清空，保持专注", "在上方速记框输入任务回车，即可直接加入今日计划")
	case domain.ViewInbox:
		if m.snapshot.InboxID == "" {
			emptyState(c, iconInbox, "未识别到收件箱", "当前同步结果缺少收件箱标识，可刷新同步或切换到左侧具体清单")
		} else {
			emptyState(c, iconInbox, "收件箱已清空", "随时记录灵感与临时事项，稍后再归类到清单")
		}
	case domain.ViewUpcoming:
		emptyState(c, iconUpcoming, "近期暂无待办", "接下来几天都很从容，可以提前规划重要事项")
	default:
		emptyState(c, iconAllTasks, "暂无进行中的任务", "按 Ctrl+N 或在上方速记框添加一条新任务")
	}
}

func (m *Model) renderTaskList(c *mygoui.Context, p surfacePalette, tasks []domain.Task, narrow bool) {
	t := c.Theme()

	m.taskListState.Selected = &m.selectedRow
	m.taskListState.RoundRows = true
	m.taskListState.KeepOffset = true
	m.taskListState.Key = func(i int) any { return tasks[i].ID }
	m.taskListState.Label = func(i int) string { return tasks[i].Title }

	// Override selection background gently so custom task row typography stays sharp.
	listTheme := *t
	listTheme.Accent = p.rowSelected
	listTheme.AccentText = t.Text

	mygoui.Themed(c, &listTheme).Grow(1).MinHeight(0).MinWidth(0).Background(mygoui.Transparent).Children(func() {
		list := mygoui.List(c.Key("tasks-virtual-list"), &m.taskListState, len(tasks), func(i int) {
			task := tasks[i]
			selected := i == m.selectedRow
			m.taskRow(c, t, p, task, selected)
		}).Grow(1).MinHeight(60).MinWidth(0).Padding(0, 16, 0, 0).Label("任务列表")

		if list.Changed() && m.selectedRow >= 0 && m.selectedRow < len(tasks) {
			m.selectTask(tasks[m.selectedRow], false)
		}
		if list.Submitted() && m.selectedRow >= 0 && m.selectedRow < len(tasks) {
			m.selectTask(tasks[m.selectedRow], true)
		}
		if m.selectedRow >= 0 && m.selectedRow < len(tasks) {
			current := tasks[m.selectedRow]
			if list.Shortcut(mygoui.Shift, mygoui.KeyR) || c.Shortcut(mygoui.Shift, mygoui.KeyR) {
				m.OpenRescheduleDialog(current)
			}
			if list.Shortcut(0, mygoui.KeyEnter) && narrow {
				m.selectTask(current, true)
			}
		}
	})
}

func (m *Model) taskRow(c *mygoui.Context, t *mygoui.Theme, p surfacePalette, task domain.Task, selected bool) {
	prioCol := priorityColor(task.Priority, p)
	dueLabel, overdue := formatDueMeta(task, m.now())
	repeatText := formatRepeatSummary(task)
	checklistText := checklistSummary(task.Items)
	projLabel := task.ProjectName
	if projLabel == "" && task.ProjectID != "" && task.ProjectID != m.snapshot.InboxID {
		projLabel = m.projectNameByID(task.ProjectID)
	}

	row := mygoui.Row(c).MinWidth(0).Height(46).Padding(4, 10).Gap(10).AlignItems(mygoui.Center)
	row.Children(func() {
		// Left circular completion button colored by priority.
		completeBtn := mygoui.ButtonBase(c.Key("complete-"+task.ID)).Size(18, 18).Radius(9).Shrink(0).
			Role(mygoui.RoleButton).Label("完成任务 "+task.Title).Tooltip("标记「"+task.Title+"」为已完成").
			Border(1.6, prioCol).
			Disabled(m.busy).
			OnClick(func() { m.completeTask(task) })
		if completeBtn.Hovered() {
			completeBtn.Background(prioCol.Alpha(0.16))
		}
		completeBtn.Children(func() {
			if completeBtn.Hovered() {
				mygoui.Icon(c, iconCheck).FontSize(11).TextColor(prioCol)
			}
		})

		// Title + lightweight metadata line.
		mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			titleWeight := 450
			if selected {
				titleWeight = 600
			}
			mygoui.Text(c, task.Title).MinWidth(0).FontSize(13).FontWeight(titleWeight).
				TextColor(t.Text).SingleLine().Tooltip(task.Title)

			hasMeta := dueLabel != "" || repeatText != "" || projLabel != "" || checklistText != "" || len(task.Tags) > 0
			if hasMeta {
				mygoui.Row(c).MinWidth(0).Gap(8).AlignItems(mygoui.Center).Children(func() {
					if dueLabel != "" {
						dateCol := t.TextMuted
						if overdue {
							dateCol = t.Danger
						}
						mygoui.Row(c).Gap(3).AlignItems(mygoui.Center).Shrink(0).Children(func() {
							mygoui.Icon(c, iconCalendar).FontSize(11).TextColor(dateCol)
							numericText(c, dueLabel).FontSize(11).TextColor(dateCol).SingleLine()
							if overdue {
								mygoui.Text(c, "逾期").FontSize(10).FontWeight(600).TextColor(t.Danger).SingleLine()
							}
						})
					}
					if repeatText != "" {
						mygoui.Row(c).Gap(3).AlignItems(mygoui.Center).Shrink(0).Children(func() {
							mygoui.Icon(c, iconRepeat).FontSize(11).TextColor(p.repeatTint)
							mygoui.Text(c, repeatText).FontSize(11).TextColor(p.repeatTint).SingleLine()
						})
					}
					if checklistText != "" {
						mygoui.Row(c).Gap(3).AlignItems(mygoui.Center).Shrink(0).Children(func() {
							mygoui.Icon(c, iconList).FontSize(11).TextColor(t.TextMuted)
							numericText(c, checklistText).FontSize(11).TextColor(t.TextMuted).SingleLine()
						})
					}
					if projLabel != "" && m.activeView != domain.ViewProject {
						mygoui.Text(c, projLabel).FontSize(11).TextColor(t.TextMuted.Alpha(0.85)).
							SingleLine().MinWidth(0)
					}
					if len(task.Tags) > 0 {
						mygoui.Text(c, "#"+task.Tags[0]).FontSize(10.5).TextColor(t.TextMuted.Alpha(0.8)).
							SingleLine().Shrink(0)
					}
				})
			}
		})

		// Trailing subtle priority pill for High priority or quick reschedule button for recurring tasks.
		if task.IsRecurring() {
			iconButton(c.Key("row-reschedule-"+task.ID), iconRepeat, "改期（"+task.Title+"）").
				OnClick(func() {
					m.selectTask(task, false)
					m.OpenRescheduleDialog(task)
				})
		} else if task.Priority == domain.PriorityHigh {
			mygoui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(p.prioHigh).Tooltip("高优先级")
		}
	})
}
