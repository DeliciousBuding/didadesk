package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (m *Model) detailPane(c *mygoui.Context, p surfacePalette, task domain.Task, hasTask bool, fullWidth bool) {
	t := c.Theme()
	pane := mygoui.Column(c).FillHeight().MinHeight(0).MinWidth(0)
	if fullWidth {
		pane.Grow(1)
	} else {
		// Inside ui.Split, the detail pane fills the second pane naturally.
		pane.Fill()
	}

	pane.Children(func() {
		if !hasTask {
			mygoui.Column(c).Fill().Center().Padding(24).Gap(8).Children(func() {
				mygoui.Icon(c, iconList).FontSize(26).TextColor(t.TextMuted.Alpha(0.5))
				mygoui.Text(c, "选择一个任务").FontSize(13.5).FontWeight(500).TextColor(t.TextMuted)
				mygoui.Text(c, "点击任务行或按 Enter 查看详情、调整日期与重复改期").
					FontSize(11.5).TextColor(t.TextMuted.Alpha(0.85)).MaxLines(2)
			})
			return
		}

		m.ensureDraftSynced(task)

		// Top bar: back button on narrow widths + completion toggle + recurring badge.
		mygoui.Row(c).Shrink(0).Padding(14, 18, 10, 18).Gap(8).AlignItems(mygoui.Center).Children(func() {
			if fullWidth {
				actionButton(c.Key("detail-back"), iconBack, "返回列表", false).OnClick(func() {
					m.detailOpen = false
				})
			}
			mygoui.Text(c, "任务详情").FontSize(13).FontWeight(600).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine()
			if m.draftDirty {
				statusPill(c, "未保存", t.Warning)
			}
			if !fullWidth {
				iconButton(c.Key("detail-complete-top"), iconCheck, "标记完成").
					Disabled(m.busy).
					OnClick(func() { m.completeTask(task) })
			}
		})
		mygoui.Divider(c)

		// Scrollable editor body with 16px right overlay-scrollbar gutter.
		contentScroll(c.Key("detail-scroll")).Grow(1).Padding(12, 18, 14, 18).Gap(10).Children(func() {
			// Recurring banner + prominent "改期…" trigger (killer feature).
			if task.IsRecurring() {
				capResult := domain.EvaluateSingleOccurrenceCapability(task)
				repeatText := formatRepeatSummary(task)
				mygoui.Column(c).Padding(10, 12).Gap(8).Radius(radiusMD).
					Background(p.repeatTint.Alpha(0.09)).Border(1, p.repeatTint.Alpha(0.26)).Children(func() {
					mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
						mygoui.Icon(c, iconRepeat).FontSize(15).TextColor(p.repeatTint)
						mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							mygoui.Text(c, "重复 · "+repeatText).FontSize(12.5).FontWeight(600).
								TextColor(t.Text).SingleLine().Tooltip(task.RepeatFlag)
							if capResult.Supported {
								mygoui.Text(c, "支持「仅此周期」安全改期").FontSize(11).TextColor(t.TextMuted).SingleLine()
							} else {
								mygoui.Text(c, "仅支持整组改期（单周期已保护禁用）").FontSize(11).TextColor(t.Warning).SingleLine()
							}
						})
						actionButton(c.Key("open-reschedule-btn"), iconCalendar, "改期…", true).
							Tooltip("调整此重复任务的当前周期或整组计划 (Shift+R)").
							OnClick(func() { m.OpenRescheduleDialog(task) })
					})
				})
			}

			// Title input.
			mygoui.Column(c).Gap(5).Children(func() {
				sectionLabel(c, "标题")
				if mygoui.TextInput(c.Key("detail-title"), &m.draftTitle).
					FillWidth().Label("任务标题").Placeholder("输入任务标题…").Changed() {
					m.draftDirty = true
				}
			})

			// Priority 4-segment control.
			mygoui.Column(c).Gap(5).Children(func() {
				sectionLabel(c, "优先级")
				if mygoui.Segmented(c.Key("detail-priority"), &m.draftPriorityIdx, "无", "低", "中", "高").
					FillEqually().Label("任务优先级").Changed() {
					m.draftDirty = true
				}
			})

			// Dates: native DateInput + TimeInput with unset/clear & all-day toggle.
			mygoui.Column(c).Gap(8).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
					sectionLabel(c, "日程时间")
					mygoui.Spacer(c)
					if m.draftHasStart || m.draftHasDue {
						if mygoui.Checkbox(c.Key("detail-allday"), &m.draftAllDay, "全天").
							Label("全天任务").Changed() {
							m.syncDraftDateStrings()
							m.draftDirty = true
						}
					}
					if !task.IsRecurring() {
						mygoui.Button(c.Key("detail-quick-reschedule"), "快捷改期…").Height(24).Padding(0, 8).
							FontSize(11).OnClick(func() { m.OpenRescheduleDialog(task) })
					}
				})

				if !m.draftHasStart && !m.draftHasDue {
					mygoui.Row(c).Padding(8, 10).Gap(8).Radius(radiusMD).
						Background(p.cardSurface).Border(1, p.borderSubtle).AlignItems(mygoui.Center).Children(func() {
						mygoui.Icon(c, iconCalendar).FontSize(14).TextColor(t.TextMuted)
						mygoui.Text(c, "未设日期").FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0)
						mygoui.Button(c.Key("detail-enable-date"), "设置日期").Height(26).Padding(0, 10).
							FontSize(11.5).OnClick(func() {
							now := m.now()
							base := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
							m.draftHasStart = true
							m.draftHasDue = true
							m.draftStartTime = base
							m.draftDueTime = base.Add(time.Hour)
							m.draftAllDay = true
							m.syncDraftDateStrings()
							m.draftDirty = true
						})
					})
				} else {
					mygoui.Column(c).Padding(8, 10).Gap(6).Radius(radiusMD).
						Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
						// Start date & time row.
						mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
							mygoui.Text(c, "开始").Width(30).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
							if m.draftHasStart {
								if mygoui.DateInput(c.Key("detail-start-date"), &m.draftStartTime).
									Grow(1).MinWidth(0).Label("开始日期").Changed() {
									if m.draftHasDue && m.draftDueTime.Before(m.draftStartTime) {
										m.draftDueTime = m.draftStartTime
									}
									m.syncDraftDateStrings()
									m.draftDirty = true
								}
								if !m.draftAllDay {
									if mygoui.TimeInput(c.Key("detail-start-time"), &m.draftStartTime).
										Label("开始时间").Changed() {
										m.syncDraftDateStrings()
										m.draftDirty = true
									}
								}
								iconButton(c.Key("detail-clear-start"), iconClose, "清除开始日期").
									Size(24, 24).OnClick(func() {
									m.draftHasStart = false
									m.syncDraftDateStrings()
									m.draftDirty = true
								})
							} else {
								mygoui.Button(c.Key("detail-set-start"), "设置开始日期").Height(26).Padding(0, 10).
									FontSize(11.5).OnClick(func() {
									base := m.draftDueTime
									if base.IsZero() {
										now := m.now()
										base = time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
									}
									m.draftHasStart = true
									m.draftStartTime = base
									m.syncDraftDateStrings()
									m.draftDirty = true
								})
							}
						})

						// Due date & time row.
						mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
							mygoui.Text(c, "截止").Width(30).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
							if m.draftHasDue {
								if mygoui.DateInput(c.Key("detail-due-date"), &m.draftDueTime).
									Grow(1).MinWidth(0).Label("截止日期").Changed() {
									m.syncDraftDateStrings()
									m.draftDirty = true
								}
								if !m.draftAllDay {
									if mygoui.TimeInput(c.Key("detail-due-time"), &m.draftDueTime).
										Label("截止时间").Changed() {
										m.syncDraftDateStrings()
										m.draftDirty = true
									}
								}
								iconButton(c.Key("detail-clear-due"), iconClose, "清除截止日期").
									Size(24, 24).OnClick(func() {
									m.draftHasDue = false
									m.syncDraftDateStrings()
									m.draftDirty = true
								})
							} else {
								mygoui.Button(c.Key("detail-set-due"), "设置截止日期").Height(26).Padding(0, 10).
									FontSize(11.5).OnClick(func() {
									base := m.draftStartTime
									if base.IsZero() {
										now := m.now()
										base = time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, now.Location())
									}
									m.draftHasDue = true
									m.draftDueTime = base
									m.syncDraftDateStrings()
									m.draftDirty = true
								})
							}
						})

						// Clear all schedule dates convenience action.
						mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
							mygoui.Spacer(c)
							mygoui.Button(c.Key("detail-clear-all-dates"), "清除").Height(22).Padding(0, 8).
								FontSize(11).Label("清除日期").OnClick(func() {
								m.draftHasStart = false
								m.draftHasDue = false
								m.syncDraftDateStrings()
								m.draftDirty = true
							})
						})
					})
				}
			})

			// Move list selector.
			mygoui.Column(c).Gap(5).Children(func() {
				sectionLabel(c, "所属清单")
				options := m.projectOptionLabels()
				if mygoui.Select(c.Key("detail-project"), &m.draftProjectLabel, options).
					FillWidth().Label("所属清单").Changed() {
					m.draftDirty = true
				}
			})

			// Content / Notes multi-line textarea with Edit / Markdown Preview toggle.
			mygoui.Column(c).Gap(6).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
					sectionLabel(c, "备注")
					mygoui.Spacer(c)
					mygoui.Segmented(c.Key("detail-note-mode"), &m.draftNoteMode, "编辑", "预览").
						Height(24).Label("备注模式")
				})
				if m.draftNoteMode == 1 {
					mygoui.Column(c).FillWidth().MinHeight(76).Padding(9, 11).Radius(radiusMD).
						Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
						if strings.TrimSpace(m.draftContent) == "" {
							mygoui.Text(c, "暂无备注内容").FontSize(12).TextColor(t.TextMuted)
						} else {
							m.mdOptions.Theme = &markdown.Theme{
								FontSize:     12.5,
								BlockSpacing: 0.75,
							}
							markdown.View(c.Key("detail-content-md"), m.draftContent, &m.mdOptions).FillWidth()
						}
					})
				} else {
					if mygoui.TextArea(c.Key("detail-content"), &m.draftContent).
						FillWidth().Height(76).Label("任务备注").Placeholder("补充说明、Markdown 列表或执行要点…").Changed() {
						m.draftDirty = true
					}
				}
			})

			// Native TokenField tag editor with auto-complete from known tags.
			mygoui.Column(c).Gap(6).Children(func() {
				sectionLabel(c, "标签")
				if mygoui.TokenField(c.Key("detail-tags"), &m.draftTags, m.allKnownTags()).
					FillWidth().Placeholder("输入标签回车添加…").Label("任务标签").Changed() {
					m.draftDirty = true
				}
			})

			// Checklist read-only preview.
			if len(task.Items) > 0 {
				mygoui.Column(c).Gap(6).Children(func() {
					mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
						sectionLabel(c, "子任务清单")
						mygoui.Spacer(c)
						numericText(c, checklistSummary(task.Items)).FontSize(11).TextColor(t.TextMuted)
					})
					mygoui.Column(c).Padding(8, 10).Gap(6).Radius(radiusMD).
						Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
						for _, item := range task.Items {
							done := item.Status == domain.StatusCompleted || item.Status == 1
							mygoui.Row(c).Gap(7).AlignItems(mygoui.Center).MinWidth(0).Children(func() {
								if done {
									mygoui.Icon(c, iconCheck).FontSize(12).TextColor(t.Success)
									mygoui.Text(c, item.Title).Grow(1).MinWidth(0).FontSize(12).
										TextColor(t.TextMuted).SingleLine().Tooltip(item.Title)
								} else {
									mygoui.Box(c).Size(10, 10).Radius(5).Shrink(0).Border(1.2, t.TextMuted)
									mygoui.Text(c, item.Title).Grow(1).MinWidth(0).FontSize(12).
										TextColor(t.Text).SingleLine().Tooltip(item.Title)
								}
							})
						}
					})
				})
			}

			// Subtle metadata footer (task ID / timezone / modified).
			if task.TimeZone != "" || len(task.ExDate) > 0 {
				var metaParts []string
				if task.TimeZone != "" {
					metaParts = append(metaParts, "时区 "+task.TimeZone)
				}
				if len(task.ExDate) > 0 {
					metaParts = append(metaParts, fmt.Sprintf("例外周期 %d 处", len(task.ExDate)))
				}
				mygoui.Text(c, strings.Join(metaParts, " · ")).FontSize(11).
					TextColor(t.TextMuted.Alpha(0.8)).FontFeatures("tnum")
			}
		})

		// Fixed bottom action bar (Save / Complete / Delete).
		mygoui.Divider(c)
		mygoui.Row(c).Shrink(0).Padding(10, 16).Gap(8).AlignItems(mygoui.Center).Children(func() {
			actionButton(c.Key("detail-save"), iconCheck, "保存修改", true).
				Disabled(m.busy || strings.TrimSpace(m.draftTitle) == "").
				OnClick(func() { m.saveCurrentDraft() })
			mygoui.Button(c.Key("detail-complete"), "标记完成").Height(30).Padding(0, 10).
				Disabled(m.busy).
				OnClick(func() { m.completeTask(task) })
			mygoui.Spacer(c)
			iconButton(c.Key("detail-delete"), iconTrash, "删除任务").
				Disabled(m.busy).
				OnClick(func() { m.requestDeleteTask(task) })
		})
	})
}
