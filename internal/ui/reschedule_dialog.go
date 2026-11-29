package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

func (m *Model) rescheduleDialog(c *mygoui.Context) {
	mygoui.DialogBase(c.Key("reschedule-dialog"), &m.reschedule.open, func(backdrop, panel mygoui.Element) {
		t := c.Theme()
		p := paletteFor(t)
		r := &m.reschedule
		styleDialogSurface(c, backdrop, panel, 520)
		panel.Padding(20).Gap(14)

		// Re-evaluate fail-closed capability every pass so UI cannot drift from task state.
		capResult := domain.EvaluateSingleOccurrenceCapability(r.task)
		r.capability = capResult
		if !capResult.Supported && r.scope == domain.ScopeSingleOccurrence {
			r.scope = domain.ScopeWholeSeries
		}

		// Header.
		mygoui.Row(c).Shrink(0).Gap(10).AlignItems(mygoui.Center).Children(func() {
			mygoui.Icon(c, iconRepeat).FontSize(18).TextColor(p.repeatTint)
			mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				heading := "重复任务改期"
				if !r.task.IsRecurring() {
					heading = "快捷改期"
				}
				mygoui.Text(c, heading).FontSize(16).FontWeight(600).SingleLine()
				mygoui.Text(c, r.task.Title).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(r.task.Title)
			})
			iconButton(c.Key("reschedule-close"), iconClose, "关闭改期弹窗").OnClick(func() {
				r.open = false
			})
		})

		contentScroll(c.Key("reschedule-body")).Grow(1).MaxHeight(540).Gap(10).Children(func() {
			// Two explicit scope cards for recurring tasks.
			if r.task.IsRecurring() {
				mygoui.Column(c).Gap(8).Children(func() {
					sectionLabel(c, "选择改期范围")
					// Option 1: Single occurrence (recommended default when supported, fail-closed disabled otherwise).
					singleSelected := r.scope == domain.ScopeSingleOccurrence && capResult.Supported
					singleCard := mygoui.ButtonBase(c.Key("scope-single-occurrence")).FillWidth().
						Padding(11, 12).Radius(radiusMD).Role(mygoui.RoleRadio).
						Label("仅此周期").
						Disabled(!capResult.Supported || r.busy).
						OnClick(func() {
							if capResult.Supported {
								r.scope = domain.ScopeSingleOccurrence
								r.preview = nil
								r.errMsg = ""
							}
						})
					switch {
					case !capResult.Supported:
						singleCard.Background(t.Surface.Alpha(0.55)).Border(1, p.borderSubtle).Opacity(0.78)
					case singleSelected:
						singleCard.Background(t.Accent.Alpha(0.11)).Border(1.5, t.Accent)
					default:
						singleCard.Background(p.cardSurface).Border(1, p.borderSubtle)
					}
					singleCard.Children(func() {
						mygoui.Row(c).FillWidth().Gap(10).AlignItems(mygoui.Start).Children(func() {
							// Radio indicator circle.
							radioColor := t.TextMuted
							if singleSelected {
								radioColor = t.Accent
							}
							mygoui.Box(c).Size(16, 16).Radius(8).Margin(2, 0, 0, 0).Shrink(0).
								Border(1.6, radioColor).Center().Children(func() {
								if singleSelected {
									mygoui.Box(c).Size(8, 8).Radius(4).Background(t.Accent)
								}
							})
							mygoui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
									mygoui.Text(c, "仅此周期").FontSize(13).FontWeight(600).TextColor(t.Text)
									if capResult.Supported {
										statusPill(c, "推荐", t.Accent)
									} else {
										statusPill(c, "已安全禁用", t.Warning)
									}
								})
								mygoui.Text(c, "仅移动当前这一轮，不影响后续重复计划（安全拆分例外任务）").
									FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
							})
						})
					})

					// Fail-closed explicit explanation banner when single occurrence is unsupported.
					if !capResult.Supported {
						mygoui.Row(c).Padding(9, 11).Gap(8).Radius(radiusMD).
							Background(t.Warning.Alpha(0.10)).Border(1, t.Warning.Alpha(0.30)).
							AlignItems(mygoui.Start).Children(func() {
							mygoui.Icon(c, iconWarning).FontSize(15).TextColor(t.Warning)
							mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								mygoui.Text(c, "「仅此周期」当前不可用（Fail-Closed 保护）").
									FontSize(12).FontWeight(600).TextColor(t.Warning)
								mygoui.Text(c, capResult.Reason).
									FontSize(11.5).TextColor(t.Text).MaxLines(3)
							})
						})
					}

					// Option 2: Whole series.
					wholeSelected := r.scope == domain.ScopeWholeSeries
					wholeCard := mygoui.ButtonBase(c.Key("scope-whole-series")).FillWidth().
						Padding(11, 12).Radius(radiusMD).Role(mygoui.RoleRadio).
						Label("整组重复").
						Disabled(r.busy).
						OnClick(func() {
							r.scope = domain.ScopeWholeSeries
							r.preview = nil
							r.errMsg = ""
						})
					if wholeSelected {
						wholeCard.Background(t.Accent.Alpha(0.11)).Border(1.5, t.Accent)
					} else {
						wholeCard.Background(p.cardSurface).Border(1, p.borderSubtle)
					}
					wholeCard.Children(func() {
						mygoui.Row(c).FillWidth().Gap(10).AlignItems(mygoui.Start).Children(func() {
							radioColor := t.TextMuted
							if wholeSelected {
								radioColor = t.Accent
							}
							mygoui.Box(c).Size(16, 16).Radius(8).Margin(2, 0, 0, 0).Shrink(0).
								Border(1.6, radioColor).Center().Children(func() {
								if wholeSelected {
									mygoui.Box(c).Size(8, 8).Radius(4).Background(t.Accent)
								}
							})
							mygoui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								mygoui.Text(c, "整组重复").FontSize(13).FontWeight(600).TextColor(t.Text)
								mygoui.Text(c, "修改整个重复任务的基准时间，后续所有周期随之整体平移").
									FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
							})
						})
					})
				})
			}

			// Quick target date presets.
			now := m.now()
			tomorrowDay := now.AddDate(0, 0, 1)
			plusThreeDay := now.AddDate(0, 0, 3)
			monDay := nextMonday(now)
			tomorrow := tomorrowDay.Format("2006-01-02")
			plusThree := plusThreeDay.Format("2006-01-02")
			mon := monDay.Format("2006-01-02")

			mygoui.Column(c).Gap(6).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
					sectionLabel(c, "快捷目标日期")
					mygoui.Spacer(c)
					if mygoui.Checkbox(c.Key("reschedule-allday"), &r.allDay, "全天").
						Label("改期全天").Disabled(r.busy).Changed() {
						r.syncStringsFromTimes()
						r.preview = nil
						r.errMsg = ""
					}
				})
				mygoui.Row(c).Gap(8).Children(func() {
					for _, preset := range []struct {
						key   string
						label string
						day   time.Time
					}{
						{"preset-tomorrow", "明天 (" + tomorrow[5:] + ")", tomorrowDay},
						{"preset-plus3", "+3 天 (" + plusThree[5:] + ")", plusThreeDay},
						{"preset-monday", "下周一 (" + mon[5:] + ")", monDay},
					} {
						preset := preset
						mygoui.Button(c.Key(preset.key), preset.label).Height(28).Padding(0, 10).
							FontSize(11.5).FontFeatures("tnum").Disabled(r.busy).
							OnClick(func() {
								r.applyPresetDay(preset.day)
							})
					}
				})
			})

			// Native DateInput + TimeInput pickers synced with r.newStart / r.newDue.
			mygoui.Column(c).Padding(10, 12).Gap(8).Radius(radiusMD).
				Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					mygoui.Text(c, "新开始").Width(44).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
					if mygoui.DateInput(c.Key("reschedule-new-start-date"), &r.startTime).
						Grow(1).MinWidth(0).Label("新开始日期").Disabled(r.busy).Changed() {
						if r.dueTime.Before(r.startTime) {
							r.dueTime = time.Date(
								r.startTime.Year(), r.startTime.Month(), r.startTime.Day(),
								r.dueTime.Hour(), r.dueTime.Minute(), 0, 0, r.startTime.Location(),
							)
						}
						r.syncStringsFromTimes()
						r.preview = nil
						r.errMsg = ""
					}
					if !r.allDay {
						if mygoui.TimeInput(c.Key("reschedule-new-start-time"), &r.startTime).
							Label("新开始时间").Disabled(r.busy).Changed() {
							r.syncStringsFromTimes()
							r.preview = nil
							r.errMsg = ""
						}
					}
				})
				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					mygoui.Text(c, "新截止").Width(44).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
					if mygoui.DateInput(c.Key("reschedule-new-due-date"), &r.dueTime).
						Grow(1).MinWidth(0).Label("新截止日期").Disabled(r.busy).Changed() {
						r.syncStringsFromTimes()
						r.preview = nil
						r.errMsg = ""
					}
					if !r.allDay {
						if mygoui.TimeInput(c.Key("reschedule-new-due-time"), &r.dueTime).
							Label("新截止时间").Disabled(r.busy).Changed() {
							r.syncStringsFromTimes()
							r.preview = nil
							r.errMsg = ""
						}
					}
				})
			})

			if r.task.IsRecurring() {
				mygoui.Row(c).Padding(8, 10).Gap(8).Radius(radiusMD).
					Background(p.cardSurface).Border(1, p.borderSubtle).AlignItems(mygoui.Center).Children(func() {
					mygoui.Text(c, "周期基准 occurrence").FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
					occDisplay := strings.TrimSpace(r.occurrence)
					if occDisplay == "" {
						occDisplay = "缺失（无法定位周期）"
					}
					numericText(c, occDisplay).FontSize(12).FontWeight(600).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine()
					mygoui.Text(c, formatRepeatSummary(r.task)).FontSize(11).TextColor(p.repeatTint).SingleLine()
				})
			}

			// Inline validation / backend error.
			if r.errMsg != "" {
				mygoui.Row(c).Padding(8, 10).Gap(8).Radius(radiusMD).
					Background(t.Danger.Alpha(0.09)).Border(1, t.Danger.Alpha(0.24)).
					AlignItems(mygoui.Center).Children(func() {
					mygoui.Icon(c, iconWarning).FontSize(14).TextColor(t.Danger)
					mygoui.Text(c, r.errMsg).Grow(1).MinWidth(0).FontSize(12).TextColor(t.Danger).MaxLines(3)
				})
			}

			// Dry-Run structured preview card.
			if r.preview != nil {
				pv := r.preview
				mygoui.Column(c).Padding(11, 12).Gap(6).Radius(radiusMD).
					Background(t.Success.Alpha(0.08)).Border(1, t.Success.Alpha(0.28)).Children(func() {
					mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
						mygoui.Icon(c, iconShield).FontSize(15).TextColor(t.Success)
						mygoui.Text(c, "演练计划预览（Dry-Run · 尚未写入）").FontSize(12.5).FontWeight(600).TextColor(t.Success)
					})
					if pv.SeriesAction != "" {
						mygoui.Row(c).Gap(8).Children(func() {
							mygoui.Text(c, "系列动作").Width(72).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
							mygoui.Text(c, pv.SeriesAction).FontSize(12).FontWeight(600).TextColor(t.Text).SingleLine()
						})
					}
					if pv.NextSeriesStart != "" {
						mygoui.Row(c).Gap(8).Children(func() {
							mygoui.Text(c, "下一轮时间").Width(72).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
							numericText(c, formatEditableDate(pv.NextSeriesStart)).FontSize(12).FontWeight(500).TextColor(t.Text).SingleLine()
						})
					}
					if pv.ExceptionTaskID != "" {
						mygoui.Row(c).Gap(8).Children(func() {
							mygoui.Text(c, "例外任务").Width(72).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
							numericText(c, pv.ExceptionTaskID).FontSize(12).TextColor(t.Text).SingleLine()
						})
					}
					if pv.Summary != "" {
						mygoui.Text(c, pv.Summary).FontSize(11.5).TextColor(t.Text).MaxLines(3)
					}
				})
			}
		})

		// Fixed bottom action row: Dry-Run preview + Cancel + Confirm.
		missingSinglePrereq := r.scope == domain.ScopeSingleOccurrence && (!capResult.Supported || strings.TrimSpace(r.occurrence) == "")
		missingTargetDate := strings.TrimSpace(r.newStart) == "" && strings.TrimSpace(r.newDue) == ""
		submitDisabled := r.busy || missingSinglePrereq || missingTargetDate

		mygoui.Divider(c)
		mygoui.Row(c).Shrink(0).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Button(c.Key("reschedule-dry-run"), "预览计划 (Dry-Run)").Height(30).Padding(0, 12).
				Disabled(submitDisabled).
				OnClick(func() { m.runReschedule(true) })
			mygoui.Spacer(c)
			mygoui.Button(c.Key("reschedule-cancel"), "取消").Height(30).Padding(0, 12).
				Disabled(r.busy).
				OnClick(func() { r.open = false })
			confirmLabel := "确认改期"
			if r.scope == domain.ScopeSingleOccurrence && r.task.IsRecurring() {
				confirmLabel = "确认仅改此周期"
			} else if r.task.IsRecurring() {
				confirmLabel = "确认改期整组"
			}
			mygoui.PrimaryButton(c.Key("reschedule-confirm"), confirmLabel).Height(30).Padding(0, 14).
				Disabled(submitDisabled).
				OnClick(func() { m.runReschedule(false) })
		})
	})
}

var _ = fmt.Sprintf
