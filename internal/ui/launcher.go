package ui

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/core"
	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	quickCaptureWidth  = 640
	quickCaptureHeight = 210
)

// QuickCaptureView drives the standalone Liquid Glass quick-capture floating launcher panel.
// It shares core.AppService with the main window, stays completely free of I/O inside View(),
// and reports successful task creations back to the main Model when attached.
type QuickCaptureView struct {
	svc        core.AppService
	panel      *mygo.Window
	nowFn      func() time.Time
	onCreated  func(domain.Task)
	onDismiss  func()
	appearance string
	hotkey     string

	title         string
	priority      int
	todayMode     bool // true = 今日, false = 收件箱 / 指定清单
	projectLabel  string
	projectLabels []string
	inboxID       string
	projects      []domain.Project

	inputHandle mygoui.Handle
	needFocus   bool

	busy      bool
	feedback  string
	isError   bool
	hideMu    sync.Mutex
	hideTimer *time.Timer
}

// NewQuickCaptureView creates a floating quick-capture view backed by AppService.
func NewQuickCaptureView(svc core.AppService) *QuickCaptureView {
	q := &QuickCaptureView{
		svc:        svc,
		todayMode:  true,
		appearance: svc.Settings().Appearance,
		hotkey:     svc.Settings().QuickCaptureKeys,
	}
	if !domain.ValidAppearance(q.appearance) {
		q.appearance = "system"
	}
	if strings.TrimSpace(q.hotkey) == "" {
		q.hotkey = domain.DefaultSettings().QuickCaptureKeys
	}
	q.syncMetadataFromService()
	return q
}

// AttachPanel binds the floating native panel window.
func (q *QuickCaptureView) AttachPanel(panel *mygo.Window) {
	q.panel = panel
}

// SetAppearance updates the appearance mode ("system"|"light"|"dark") of the launcher.
func (q *QuickCaptureView) SetAppearance(mode string) {
	if !domain.ValidAppearance(mode) {
		return
	}
	q.appearance = mode
	if q.panel != nil {
		q.panel.Invalidate()
	}
}

// SetHotkey updates the displayed shortcut hint on the launcher footer.
func (q *QuickCaptureView) SetHotkey(keys string) {
	if strings.TrimSpace(keys) != "" {
		q.hotkey = strings.TrimSpace(keys)
	}
}

// Close cancels any pending auto-hide timer.
func (q *QuickCaptureView) Close() {
	q.hideMu.Lock()
	defer q.hideMu.Unlock()
	if q.hideTimer != nil {
		q.hideTimer.Stop()
		q.hideTimer = nil
	}
}

// PrepareShow resets transient feedback, refreshes project list from snapshot, and focuses input.
func (q *QuickCaptureView) PrepareShow() {
	q.Close()
	q.syncMetadataFromService()
	q.title = ""
	q.feedback = ""
	q.isError = false
	q.needFocus = true
	if q.panel != nil {
		q.inputHandle.Focus()
	}
}

func (q *QuickCaptureView) now() time.Time {
	if q.nowFn != nil {
		return q.nowFn()
	}
	return time.Now()
}

func (q *QuickCaptureView) syncMetadataFromService() {
	snap := q.svc.Snapshot()
	q.inboxID = snap.InboxID
	q.projects = append([]domain.Project(nil), snap.Projects...)
	var labels []string
	seen := make(map[string]bool)
	if snap.InboxID != "" {
		labels = append(labels, "收件箱")
		seen["收件箱"] = true
	}
	for _, p := range snap.Projects {
		if p.Closed || p.Inbox || p.ID == snap.InboxID {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		labels = append(labels, name)
	}
	if len(labels) == 0 {
		labels = []string{"暂无可用清单"}
		seen["暂无可用清单"] = true
	}
	q.projectLabels = labels
	if q.projectLabel == "" || !seen[q.projectLabel] {
		q.projectLabel = labels[0]
	}
}

func (q *QuickCaptureView) projectIDForLabel(label string) string {
	if q.inboxID != "" && (label == "" || label == "收件箱") {
		return q.inboxID
	}
	for _, p := range q.projects {
		if !p.Closed && p.Name == label {
			return p.ID
		}
	}
	if q.inboxID != "" {
		return q.inboxID
	}
	return ""
}

func (q *QuickCaptureView) dismiss() {
	q.Close()
	q.feedback = ""
	q.isError = false
	if q.onDismiss != nil {
		q.onDismiss()
	}
	if q.panel != nil {
		q.panel.Hide()
	}
}

func (q *QuickCaptureView) dispatch(fn func()) {
	if q.panel != nil {
		q.panel.Update(fn)
		return
	}
	fn()
}

func (q *QuickCaptureView) submit() {
	if q.busy {
		return
	}
	title := strings.TrimSpace(q.title)
	if title == "" {
		return
	}
	projID := q.projectIDForLabel(q.projectLabel)
	if strings.TrimSpace(projID) == "" {
		q.isError = true
		q.feedback = "未识别到收件箱标识，请先选择具体清单或同步后重试"
		return
	}
	req := domain.CreateTaskRequest{
		ProjectID: projID,
		Title:     title,
		Priority:  q.priority,
	}
	if q.todayMode {
		today := q.now().Format("2006-01-02")
		allDay := true
		req.StartDate = today
		req.DueDate = today
		req.AllDay = &allDay
	}

	q.busy = true
	q.isError = false
	q.feedback = "正在创建…"

	execute := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		created, err := q.svc.CreateTask(ctx, req)
		q.dispatch(func() {
			q.busy = false
			if err != nil {
				q.isError = true
				q.feedback = domain.RedactSecrets(err.Error())
				return
			}
			q.title = ""
			q.isError = false
			q.feedback = "已速记「" + truncateRunes(created.Title, 18) + "」"
			if q.onCreated != nil {
				q.onCreated(created)
			}
			if q.panel != nil {
				q.hideMu.Lock()
				if q.hideTimer != nil {
					q.hideTimer.Stop()
				}
				q.hideTimer = time.AfterFunc(480*time.Millisecond, func() {
					mygo.RunOnMain(func() {
						q.dismiss()
					})
				})
				q.hideMu.Unlock()
			} else if q.onDismiss != nil {
				q.onDismiss()
			}
		})
	}
	if q.panel == nil {
		execute()
		return
	}
	go execute()
}

// View renders one frame of the floating Liquid Glass quick-capture launcher.
func (q *QuickCaptureView) View(c *mygoui.Context) {
	if runtime.GOOS != "darwin" {
		c.SetMenuPresentation(mygoui.PopoverMenus)
	}
	if c.Shortcut(0, mygoui.KeyEscape) {
		q.dismiss()
		return
	}

	dark := q.appearance == "dark" || (q.appearance == "system" && c.Theme().Dark)
	t := modernTheme(dark, c.Preferences())
	p := paletteFor(t)

	rootBg := p.elevated
	if c.Vibrancy() && !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
		if t.Dark {
			rootBg = mygoui.Hex("#1e1e23").Alpha(0.76)
		} else {
			rootBg = mygoui.Hex("#ffffff").Alpha(0.82)
		}
		c.Root().Background(mygoui.Transparent)
	} else {
		c.Root().Background(rootBg)
	}

	mygoui.Themed(c, t).Fill().Background(rootBg).Radius(radiusXL).
		Border(1, t.Border).InsetShadow(0, 1, 0, 0, p.insetTop).Clip().Children(func() {
		mygoui.Column(c).Fill().Children(func() {
			// Top large single-line quick capture input.
			mygoui.Row(c).Padding(16, 18, 12, 18).Gap(12).AlignItems(mygoui.Center).Children(func() {
				mygoui.Box(c).Size(28, 28).Radius(8).Shrink(0).Center().
					Background(t.Accent.Alpha(0.14)).Children(func() {
					mygoui.Icon(c, iconBolt).FontSize(16).TextColor(t.Accent)
				})
				input := mygoui.TextInputBase(c.Key("launcher-quick-input"), &q.title).
					Bind(&q.inputHandle).
					Grow(1).MinWidth(0).FontSize(18).FontWeight(500).
					Placeholder("速记一条任务，按 Enter 立即入库…").
					Label("全局速记输入框").
					Disabled(q.busy)
				if q.needFocus {
					q.needFocus = false
					q.inputHandle.RequestFocus(c)
				}
				if input.Submitted() {
					q.submit()
				}
				iconButton(c.Key("launcher-close"), iconClose, "关闭速记浮窗").
					OnClick(func() { q.dismiss() })
			})

			mygoui.Divider(c)

			// Controls row: Today/Inbox switch + priority chips + target list picker + Create CTA.
			mygoui.Row(c).Padding(12, 18).Gap(10).AlignItems(mygoui.Center).Children(func() {
				// Today vs Inbox/Unscheduled mode toggle.
				modeIdx := 0
				if !q.todayMode {
					modeIdx = 1
				}
				secondModeLabel := "收件箱"
				if q.inboxID == "" {
					secondModeLabel = "无日期"
				}
				if mygoui.Segmented(c.Key("launcher-target-mode"), &modeIdx, "今日", secondModeLabel).
					Height(28).Label("速记时间模式").Disabled(q.busy).Changed() {
					q.todayMode = modeIdx == 0
					if !q.todayMode && q.inboxID != "" {
						q.projectLabel = "收件箱"
					}
				}

				// Priority quick selector (无 / 低 / 中 / 高).
				mygoui.Row(c).Gap(4).AlignItems(mygoui.Center).Children(func() {
					for _, opt := range []struct {
						key   string
						prio  int
						label string
					}{
						{"launcher-prio-none", domain.PriorityNone, "无"},
						{"launcher-prio-low", domain.PriorityLow, "低"},
						{"launcher-prio-med", domain.PriorityMedium, "中"},
						{"launcher-prio-high", domain.PriorityHigh, "高"},
					} {
						opt := opt
						active := q.priority == opt.prio
						col := priorityColor(opt.prio, p)
						btn := mygoui.ButtonBase(c.Key(opt.key)).Height(28).Padding(0, 8).Gap(4).
							Radius(radiusSM).Role(mygoui.RoleButton).Label("优先级 "+opt.label).
							Disabled(q.busy).Border(1, p.borderSubtle).
							OnClick(func() { q.priority = opt.prio })
						if active {
							btn.Background(col.Alpha(0.16)).Border(1, col.Alpha(0.5))
						} else if btn.Hovered() {
							btn.Background(t.SurfaceHover)
						}
						btn.Children(func() {
							mygoui.Box(c).Size(6, 6).Radius(3).Background(col)
							mygoui.Text(c, opt.label).FontSize(11.5).TextColor(t.Text).SingleLine()
						})
					}
				})

				// Target project list quick selector.
				options := q.projectLabels
				if len(options) == 0 {
					options = []string{"暂无可用清单"}
				}
				hasValidTarget := strings.TrimSpace(q.projectIDForLabel(q.projectLabel)) != ""
				mygoui.Select(c.Key("launcher-project"), &q.projectLabel, options).
					Width(124).Height(28).Label("目标清单").Disabled(q.busy || !hasValidTarget)

				mygoui.Spacer(c)

				mygoui.PrimaryButton(c.Key("launcher-submit"), "创建").Height(28).Padding(0, 14).
					Disabled(q.busy || !hasValidTarget || strings.TrimSpace(q.title) == "").
					OnClick(func() { q.submit() })
			})

			// Live target preview strip so the 210 DIP launcher card feels balanced and transparent.
			targetList := q.projectLabel
			if targetList == "" {
				targetList = "暂无可用清单"
			}
			scheduleSummary := "今日截止（全天）"
			if !q.todayMode {
				scheduleSummary = "无截止日期"
			}
			mygoui.Row(c).Padding(2, 18, 10, 18).Gap(8).AlignItems(mygoui.Center).Children(func() {
				mygoui.Row(c).Grow(1).MinWidth(0).Padding(7, 11).Gap(8).Radius(radiusMD).
					Background(p.cardSurface).Border(1, p.borderSubtle).AlignItems(mygoui.Center).Children(func() {
					mygoui.Icon(c, iconFolder).FontSize(13).TextColor(t.TextMuted)
					mygoui.Text(c, "目标清单："+targetList).FontSize(11.5).TextColor(t.Text).SingleLine()
					mygoui.Text(c, "·").FontSize(11).TextColor(t.TextMuted.Alpha(0.6))
					mygoui.Icon(c, iconCalendar).FontSize(12).TextColor(t.Accent)
					mygoui.Text(c, scheduleSummary).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
					mygoui.Spacer(c)
					prioCol := priorityColor(q.priority, p)
					statusPill(c, "优先级 "+priorityLabel(q.priority), prioCol)
				})
			})

			mygoui.Spacer(c)
			mygoui.Divider(c)

			// Footer status & keyboard hint strip.
			mygoui.Row(c).Padding(8, 18).Gap(10).AlignItems(mygoui.Center).Children(func() {
				if q.feedback != "" {
					fbCol := t.Success
					fbIcon := iconCheck
					if q.isError {
						fbCol = t.Danger
						fbIcon = iconWarning
					} else if q.busy {
						fbCol = t.Accent
					}
					mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Grow(1).MinWidth(0).Children(func() {
						if q.busy {
							mygoui.Spinner(c).Size(12, 12)
						} else {
							mygoui.Icon(c, fbIcon).FontSize(13).TextColor(fbCol)
						}
						mygoui.Text(c, q.feedback).FontSize(11.5).TextColor(fbCol).SingleLine()
					})
				} else {
					mygoui.Text(c, formatHotkeyDisplay(q.hotkey)+" 呼出或隐藏").
						FontSize(11).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine()
				}
				mygoui.Text(c, "↵ 创建 · Esc 隐藏").FontSize(11).TextColor(t.TextMuted).Shrink(0).SingleLine()
			})
		})
	})
}

func formatHotkeyDisplay(acc string) string {
	acc = strings.TrimSpace(acc)
	if acc == "" {
		acc = domain.DefaultSettings().QuickCaptureKeys
	}
	if runtime.GOOS != "darwin" {
		return acc
	}
	return strings.NewReplacer(
		"CmdOrCtrl+", "⌘",
		"Cmd+", "⌘",
		"Ctrl+", "⌃",
		"Alt+", "⌥",
		"Shift+", "⇧",
	).Replace(acc)
}
