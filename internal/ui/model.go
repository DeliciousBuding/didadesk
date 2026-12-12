package ui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/core"
	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Model owns all DidaDesk UI state and coordinates asynchronous calls to core.AppService.
// View rendering strictly reads in-memory fields and never performs synchronous I/O.
type Model struct {
	svc core.AppService
	win *mygo.Window

	// Injectable clock for deterministic tests and visual snapshots.
	nowFn func() time.Time

	snapshot domain.Snapshot
	settings domain.Settings

	// Navigation & task list state.
	activeNav       string // "today" | "inbox" | "upcoming" | "all" | "project:<id>"
	activeView      domain.NavView
	activeProjectID string
	searchQuery     string
	selectedTaskID  string
	selectedRow     int
	taskListState   mygoui.ListState
	detailOpen      bool    // Used at narrow widths (<980 DIP) to replace list with detail pane
	splitListWidth  float32 // Draggable split pane width for task list on wide screens

	// Quick capture state.
	quickTitle    string
	quickPriority int
	quickToday    bool
	quickHandle   mygoui.Handle
	focusQuick    bool

	// Task detail editor draft bound to selectedTaskID.
	draftTaskID       string
	draftTitle        string
	draftContent      string
	draftStartDate    string
	draftDueDate      string
	draftHasStart     bool
	draftHasDue       bool
	draftStartTime    time.Time
	draftDueTime      time.Time
	draftAllDay       bool
	draftTags         []string
	draftPriorityIdx  int
	draftProjectLabel string
	draftNoteMode     int // 0 = 编辑, 1 = 预览
	draftDirty        bool
	mdOptions         markdown.Options

	// Delete confirmation dialog.
	deleteOpen   bool
	deleteTaskID string
	deleteProjID string
	deleteTitle  string

	// Reschedule recurring task dialog.
	reschedule rescheduleState

	// Command Palette (Ctrl/Cmd+K).
	commandOpen  bool
	commandQuery string
	commandIndex int

	// Settings & Diagnostics dialog (Ctrl/Cmd+,).
	settingsOpen     bool
	appearanceChoice string
	healthBusy       bool

	// Tray, global quick-capture launcher & login startup state.
	trayAvailable       bool
	openAtLogin         bool
	hotkeyStatus        string
	hotkeyRegistered    bool
	openLauncherFn      func()
	onAppearanceChanged func(string)

	// Async feedback & bounded transient toast state.
	busy             bool
	notice           string
	isError          bool
	noticeUntil      time.Time
	toastMu          sync.Mutex
	toastTimer       *time.Timer
	splitSaveTimer   *time.Timer
	pendingSplitSave float32

	// Appearance override (mirrors settings.Appearance: "system"|"light"|"dark").
	appearance string
}

type rescheduleState struct {
	open       bool
	task       domain.Task
	capability domain.SingleOccurrenceCapability
	scope      domain.RescheduleScope
	occurrence string
	newStart   string
	newDue     string
	startTime  time.Time
	dueTime    time.Time
	allDay     bool
	busy       bool
	errMsg     string
	preview    *domain.RescheduleResult
}

// NewModel creates a DidaDesk UI model initialized from the service's current snapshot and settings.
func NewModel(svc core.AppService) *Model {
	snap := svc.Snapshot()
	settings := svc.Settings()
	if !domain.ValidAppearance(settings.Appearance) {
		settings.Appearance = "system"
	}
	if settings.UpcomingDays <= 0 {
		settings.UpcomingDays = 7
	}
	view := domain.NavView(settings.DefaultView)
	if view != domain.ViewToday && view != domain.ViewInbox && view != domain.ViewUpcoming && view != domain.ViewAll {
		view = domain.ViewToday
	}
	splitW := settings.SplitListWidth
	if splitW < 280 {
		splitW = defaultSplitListWidth
	}
	hotkeyKeys := strings.TrimSpace(settings.QuickCaptureKeys)
	if hotkeyKeys == "" {
		hotkeyKeys = domain.DefaultSettings().QuickCaptureKeys
	}
	m := &Model{
		svc:              svc,
		snapshot:         snap,
		settings:         settings,
		activeNav:        string(view),
		activeView:       view,
		selectedRow:      -1,
		splitListWidth:   splitW,
		appearance:       settings.Appearance,
		appearanceChoice: appearanceLabel(settings.Appearance),
		hotkeyStatus:     hotkeyKeys + " · 未注册",
	}
	if visible := m.filteredTasks(); len(visible) > 0 {
		m.selectTask(visible[0], false)
		m.selectedRow = 0
	}
	return m
}

// Attach binds a native window so background operations marshal updates onto the UI thread.
func (m *Model) Attach(win *mygo.Window) {
	m.win = win
}

// Close releases bounded transient timers when the window closes.
func (m *Model) Close() {
	m.toastMu.Lock()
	defer m.toastMu.Unlock()
	if m.toastTimer != nil {
		m.toastTimer.Stop()
		m.toastTimer = nil
	}
	if m.splitSaveTimer != nil {
		m.splitSaveTimer.Stop()
		m.splitSaveTimer = nil
	}
}

func (m *Model) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m *Model) invalidate() {
	if m.win != nil {
		m.win.Invalidate()
	}
}

// dispatch runs fn on the UI thread when attached to a live window, or directly in headless tests.
func (m *Model) dispatch(fn func()) {
	if m.win != nil {
		m.win.Update(fn)
		return
	}
	fn()
}

func (m *Model) showToast(msg string) {
	m.isError = false
	m.notice = msg
	m.noticeUntil = m.now().Add(3500 * time.Millisecond)
	m.toastMu.Lock()
	if m.toastTimer != nil {
		m.toastTimer.Stop()
	}
	if m.win != nil {
		m.toastTimer = time.AfterFunc(3600*time.Millisecond, m.invalidate)
	}
	m.toastMu.Unlock()
	m.invalidate()
}

func (m *Model) setError(err error) {
	if err == nil {
		return
	}
	m.isError = true
	m.notice = domain.RedactSecrets(err.Error())
	m.noticeUntil = time.Time{}
	m.invalidate()
}

func (m *Model) clearError() {
	if m.isError {
		m.isError = false
		m.notice = ""
	}
}

func (m *Model) hasOpenModal() bool {
	return m.commandOpen || m.reschedule.open || m.settingsOpen || m.deleteOpen
}

func (m *Model) selectView(view domain.NavView, projectID string) {
	m.activeView = view
	m.activeProjectID = projectID
	if view == domain.ViewProject {
		m.activeNav = "project:" + projectID
	} else {
		m.activeNav = string(view)
	}
	m.selectedRow = -1
	m.detailOpen = false
	m.taskListState = mygoui.ListState{}
	// Clear selection if current task is no longer in the filtered view.
	visible := m.filteredTasks()
	found := false
	for i, t := range visible {
		if t.ID == m.selectedTaskID {
			m.selectedRow = i
			found = true
			break
		}
	}
	if !found {
		if len(visible) > 0 {
			m.selectTask(visible[0], false)
			m.selectedRow = 0
		} else {
			m.selectedTaskID = ""
			m.draftTaskID = ""
		}
	}
}

func (m *Model) syncNavSelection() {
	switch {
	case m.activeNav == string(domain.ViewToday):
		if m.activeView != domain.ViewToday {
			m.selectView(domain.ViewToday, "")
		}
	case m.activeNav == string(domain.ViewInbox):
		if m.activeView != domain.ViewInbox {
			m.selectView(domain.ViewInbox, "")
		}
	case m.activeNav == string(domain.ViewUpcoming):
		if m.activeView != domain.ViewUpcoming {
			m.selectView(domain.ViewUpcoming, "")
		}
	case m.activeNav == string(domain.ViewAll):
		if m.activeView != domain.ViewAll {
			m.selectView(domain.ViewAll, "")
		}
	case strings.HasPrefix(m.activeNav, "project:"):
		pid := strings.TrimPrefix(m.activeNav, "project:")
		if m.activeView != domain.ViewProject || m.activeProjectID != pid {
			m.selectView(domain.ViewProject, pid)
		}
	}
}

func (m *Model) filteredTasks() []domain.Task {
	return domain.FilterTasks(m.snapshot.Tasks, domain.FilterQuery{
		View:         m.activeView,
		ProjectID:    m.activeProjectID,
		InboxID:      m.snapshot.InboxID,
		Search:       m.searchQuery,
		UpcomingDays: m.settings.UpcomingDays,
		Now:          m.now(),
	})
}

func (m *Model) findTaskByID(id string) (domain.Task, bool) {
	if id == "" {
		return domain.Task{}, false
	}
	for _, t := range m.snapshot.Tasks {
		if t.ID == id && t.IsActive() {
			return t, true
		}
	}
	return domain.Task{}, false
}

func (m *Model) projectNameByID(id string) string {
	if id == "" || (m.snapshot.InboxID != "" && id == m.snapshot.InboxID) {
		return "收件箱"
	}
	for _, p := range m.snapshot.Projects {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

func (m *Model) projectIDByLabel(label string) string {
	if m.snapshot.InboxID != "" && label == "收件箱" {
		return m.snapshot.InboxID
	}
	for _, p := range m.snapshot.Projects {
		if !p.Closed && p.Name == label {
			return p.ID
		}
	}
	if m.snapshot.InboxID != "" {
		return m.snapshot.InboxID
	}
	return ""
}

func (m *Model) projectOptionLabels() []string {
	var labels []string
	seen := make(map[string]bool)
	if m.snapshot.InboxID != "" {
		labels = append(labels, "收件箱")
		seen["收件箱"] = true
	}
	for _, p := range m.snapshot.Projects {
		if p.Closed || p.Inbox || p.ID == m.snapshot.InboxID {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		labels = append(labels, name)
	}
	return labels
}

func (m *Model) selectTask(t domain.Task, openDetail bool) {
	m.selectedTaskID = t.ID
	if openDetail {
		m.detailOpen = true
	}
	m.loadDraft(t)
}

func (m *Model) allKnownTags() []string {
	seen := make(map[string]struct{})
	var tags []string
	for _, task := range m.snapshot.Tasks {
		for _, tag := range task.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if _, ok := seen[tag]; !ok {
				seen[tag] = struct{}{}
				tags = append(tags, tag)
			}
		}
	}
	sort.Strings(tags)
	return tags
}

func (m *Model) loadDraft(t domain.Task) {
	loc := m.now().Location()
	defaultDay := time.Date(m.now().Year(), m.now().Month(), m.now().Day(), 9, 0, 0, 0, loc)

	m.draftTaskID = t.ID
	m.draftTitle = t.Title
	m.draftContent = t.Content
	m.draftStartDate = formatEditableDate(t.StartDate)
	m.draftDueDate = formatEditableDate(t.DueDate)
	m.draftAllDay = t.AllDay

	if ts, ok := parseDisplayTime(t.StartDate, loc); ok {
		m.draftHasStart = true
		m.draftStartTime = ts
	} else {
		m.draftHasStart = false
		m.draftStartTime = defaultDay
	}

	if ts, ok := parseDisplayTime(t.DueDate, loc); ok {
		m.draftHasDue = true
		m.draftDueTime = ts
	} else {
		m.draftHasDue = false
		m.draftDueTime = defaultDay.Add(time.Hour)
	}

	// Preserve task's explicit AllDay flag; only infer all-day for pure date strings (YYYY-MM-DD).
	if !t.AllDay && (m.draftHasStart || m.draftHasDue) {
		startPureDate := !m.draftHasStart || len(strings.TrimSpace(t.StartDate)) == len("2006-01-02")
		duePureDate := !m.draftHasDue || len(strings.TrimSpace(t.DueDate)) == len("2006-01-02")
		if startPureDate && duePureDate {
			m.draftAllDay = true
		}
	}

	m.draftTags = append([]string(nil), t.Tags...)
	m.draftPriorityIdx = priorityToIndex(t.Priority)
	m.draftProjectLabel = m.projectNameByID(t.ProjectID)
	m.draftNoteMode = 0
	m.draftDirty = false
}

func (m *Model) syncDraftDateStrings() {
	if m.draftHasStart {
		m.draftStartDate = formatPickerDateTime(m.draftStartTime, m.draftAllDay)
	} else {
		m.draftStartDate = ""
	}
	if m.draftHasDue {
		m.draftDueDate = formatPickerDateTime(m.draftDueTime, m.draftAllDay)
	} else {
		m.draftDueDate = ""
	}
}

func formatPickerDateTime(ts time.Time, allDay bool) string {
	if ts.IsZero() {
		return ""
	}
	if allDay {
		return ts.Format("2006-01-02")
	}
	return ts.Format("2006-01-02 15:04")
}

func (m *Model) ensureDraftSynced(t domain.Task) {
	if m.draftTaskID != t.ID {
		m.loadDraft(t)
	}
}

func (m *Model) viewTitle() (string, string) {
	switch m.activeView {
	case domain.ViewToday:
		return "今日", "聚焦今天要完成的事"
	case domain.ViewInbox:
		return "收件箱", "快速收集，稍后整理"
	case domain.ViewUpcoming:
		days := m.settings.UpcomingDays
		if days <= 0 {
			days = 7
		}
		return fmt.Sprintf("近期 %d 天", days), "即将到期的计划一览"
	case domain.ViewAll:
		return "全部任务", "所有进行中的任务"
	case domain.ViewProject:
		return m.projectNameByID(m.activeProjectID), "清单任务"
	default:
		return "今日", "聚焦今天要完成的事"
	}
}

// runAsync executes an AppService operation off the UI thread when a live window
// is attached, or synchronously in headless tests (m.win == nil) so ui.NewTester
// assertions observe state transitions deterministically without races.
func (m *Model) runAsync(busyLabel string, work func(ctx context.Context) (string, error), after func()) {
	if m.busy {
		return
	}
	m.busy = true
	m.clearError()
	if busyLabel != "" {
		m.notice = busyLabel
	}
	execute := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		toast, err := work(ctx)
		snap := m.svc.Snapshot()
		settings := m.svc.Settings()
		m.dispatch(func() {
			m.busy = false
			m.snapshot = snap
			m.settings = settings
			if err != nil {
				m.setError(err)
			} else if toast != "" {
				m.showToast(toast)
			} else {
				m.notice = ""
			}
			if after != nil {
				after()
			}
			// Keep draft refreshed if selected task still exists and wasn't being edited.
			if task, ok := m.findTaskByID(m.selectedTaskID); ok {
				if !m.draftDirty {
					m.loadDraft(task)
				}
			} else {
				m.selectedTaskID = ""
				m.draftTaskID = ""
				m.selectedRow = -1
				m.detailOpen = false
			}
		})
	}
	if m.win == nil {
		execute()
		return
	}
	go execute()
}

func (m *Model) refreshNow() {
	m.runAsync("正在同步…", func(ctx context.Context) (string, error) {
		_, err := m.svc.Refresh(ctx)
		if err != nil {
			return "", err
		}
		return "同步完成", nil
	}, nil)
}

func (m *Model) checkHealthNow() {
	if m.healthBusy {
		return
	}
	m.healthBusy = true
	execute := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		health, err := m.svc.CheckHealth(ctx)
		snap := m.svc.Snapshot()
		m.dispatch(func() {
			m.healthBusy = false
			m.snapshot = snap
			m.snapshot.Health = health
			if err != nil {
				m.setError(err)
			} else {
				m.showToast("后端健康检查完成")
			}
		})
	}
	if m.win == nil {
		execute()
		return
	}
	go execute()
}

func (m *Model) submitQuickCapture(rawTitle string) {
	title := strings.TrimSpace(rawTitle)
	if title == "" {
		return
	}
	projectID := m.snapshot.InboxID
	if m.activeView == domain.ViewProject && m.activeProjectID != "" {
		projectID = m.activeProjectID
	}
	if strings.TrimSpace(projectID) == "" {
		m.setError(fmt.Errorf("未识别到收件箱标识，请先刷新同步或切换到具体清单后再创建"))
		return
	}
	req := domain.CreateTaskRequest{
		ProjectID: projectID,
		Title:     title,
		Priority:  m.quickPriority,
	}
	if m.activeView == domain.ViewToday || m.quickToday {
		today := m.now().Format("2006-01-02")
		allDay := true
		req.StartDate = today
		req.DueDate = today
		req.AllDay = &allDay
	}
	var created domain.Task
	m.quickTitle = ""
	m.runAsync("正在创建任务…", func(ctx context.Context) (string, error) {
		var err error
		created, err = m.svc.CreateTask(ctx, req)
		if err != nil {
			return "", err
		}
		return "已添加「" + truncateRunes(created.Title, 18) + "」", nil
	}, func() {
		if created.ID != "" {
			if t, ok := m.findTaskByID(created.ID); ok {
				m.selectTask(t, false)
			}
		}
	})
}

func (m *Model) completeTask(t domain.Task) {
	m.runAsync("正在标记完成…", func(ctx context.Context) (string, error) {
		if err := m.svc.CompleteTask(ctx, t.ID, t.ProjectID); err != nil {
			return "", err
		}
		return "已完成「" + truncateRunes(t.Title, 18) + "」", nil
	}, nil)
}

func (m *Model) saveCurrentDraft() {
	task, ok := m.findTaskByID(m.selectedTaskID)
	if !ok {
		return
	}
	title := strings.TrimSpace(m.draftTitle)
	if title == "" {
		m.setError(fmt.Errorf("任务标题不能为空"))
		return
	}
	m.syncDraftDateStrings()
	content := m.draftContent
	prio := indexToPriority(m.draftPriorityIdx)
	start := strings.TrimSpace(m.draftStartDate)
	due := strings.TrimSpace(m.draftDueDate)
	allDay := m.draftAllDay
	targetProjID := m.projectIDByLabel(m.draftProjectLabel)
	if m.draftProjectLabel != m.projectNameByID(task.ProjectID) && strings.TrimSpace(targetProjID) == "" {
		m.setError(fmt.Errorf("目标清单不可用，请重新选择清单或刷新同步"))
		return
	}

	cleanedTags := make([]string, 0, len(m.draftTags))
	for _, tag := range m.draftTags {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(cleanedTags, tag) {
			cleanedTags = append(cleanedTags, tag)
		}
	}

	req := domain.UpdateTaskRequest{
		TaskID:    task.ID,
		ProjectID: task.ProjectID,
		Title:     &title,
		Content:   &content,
		Priority:  &prio,
		AllDay:    &allDay,
		Tags:      cleanedTags,
		SetTags:   true,
	}
	if start != formatEditableDate(task.StartDate) {
		req.StartDate = &start
	}
	if due != formatEditableDate(task.DueDate) {
		req.DueDate = &due
	}

	m.runAsync("正在保存修改…", func(ctx context.Context) (string, error) {
		if err := m.svc.UpdateTask(ctx, req); err != nil {
			return "", err
		}
		if targetProjID != "" && targetProjID != task.ProjectID {
			if err := m.svc.MoveTask(ctx, task.ID, task.ProjectID, targetProjID); err != nil {
				return "", err
			}
		}
		return "已保存修改", nil
	}, func() {
		m.draftDirty = false
	})
}

func (m *Model) requestDeleteTask(t domain.Task) {
	m.deleteOpen = true
	m.deleteTaskID = t.ID
	m.deleteProjID = t.ProjectID
	m.deleteTitle = t.Title
}

func (m *Model) confirmDeleteTask() {
	id, projID, title := m.deleteTaskID, m.deleteProjID, m.deleteTitle
	m.deleteOpen = false
	m.runAsync("正在删除任务…", func(ctx context.Context) (string, error) {
		if err := m.svc.DeleteTask(ctx, id, projID); err != nil {
			return "", err
		}
		return "已删除「" + truncateRunes(title, 18) + "」", nil
	}, nil)
}

func (m *Model) setAppearance(mode string) {
	if !domain.ValidAppearance(mode) {
		return
	}
	m.appearance = mode
	m.appearanceChoice = appearanceLabel(mode)
	next := m.settings
	next.Appearance = mode
	m.settings = next
	if m.win != nil {
		mygo.Theme.SetSource(mygo.ThemeSource(mode))
		updateNativeFrame(m.win)
	}
	if m.onAppearanceChanged != nil {
		m.onAppearanceChanged(mode)
	}
	m.runAsync("", func(ctx context.Context) (string, error) {
		if err := m.svc.SaveSettings(ctx, next); err != nil {
			return "", err
		}
		return "外观已切换为" + appearanceLabel(mode), nil
	}, nil)
}

func (m *Model) setOfflineCache(enabled bool) {
	next := m.settings
	next.OfflineCache = enabled
	m.settings = next
	m.runAsync("", func(ctx context.Context) (string, error) {
		if err := m.svc.SaveSettings(ctx, next); err != nil {
			return "", err
		}
		if !enabled {
			if err := m.svc.ClearCache(ctx); err != nil {
				return "", err
			}
			return "已关闭离线缓存并清除本地快照（纯内存无痕态）", nil
		}
		return "已启用本地离线缓存", nil
	}, nil)
}

func (m *Model) clearCacheNow() {
	m.runAsync("正在清除本地缓存…", func(ctx context.Context) (string, error) {
		if err := m.svc.ClearCache(ctx); err != nil {
			return "", err
		}
		return "本地缓存已清除", nil
	}, nil)
}

func (m *Model) persistSplitWidth() {
	if m.splitListWidth < 280 {
		return
	}
	width := m.splitListWidth
	m.settings.SplitListWidth = width
	if m.win == nil {
		_ = m.svc.SaveSplitWidth(context.Background(), width)
		return
	}
	// Debounce drag updates and persist only SplitListWidth under Core's gate so
	// concurrent privacy settings (e.g. OfflineCache) can never be clobbered.
	m.toastMu.Lock()
	m.pendingSplitSave = width
	if m.splitSaveTimer != nil {
		m.splitSaveTimer.Stop()
	}
	m.splitSaveTimer = time.AfterFunc(250*time.Millisecond, func() {
		m.toastMu.Lock()
		finalWidth := m.pendingSplitSave
		m.splitSaveTimer = nil
		m.toastMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m.svc.SaveSplitWidth(ctx, finalWidth)
	})
	m.toastMu.Unlock()
}

func (m *Model) openQuickLauncher() {
	if m.openLauncherFn != nil {
		m.openLauncherFn()
		return
	}
	// Fallback when running without a live native launcher window (e.g. headless tests).
	m.focusQuick = true
}

// OpenRescheduleDialog opens the recurring-task reschedule modal for the given task.
// Exposed for tests and visual snapshot fixtures as well as internal actions.
func (m *Model) OpenRescheduleDialog(t domain.Task) {
	capResult := domain.EvaluateSingleOccurrenceCapability(t)
	scope := domain.ScopeSingleOccurrence
	if !capResult.Supported {
		scope = domain.ScopeWholeSeries
	}
	occ := formatOccurrenceDate(t)
	loc := m.now().Location()
	baseStart := time.Date(m.now().Year(), m.now().Month(), m.now().Day(), 9, 0, 0, 0, loc)
	hasStart, hasDue := false, false
	if parsed, ok := parseDisplayTime(t.StartDate, loc); ok {
		baseStart = parsed
		hasStart = true
	} else if parsed, ok := parseDisplayTime(t.DueDate, loc); ok {
		baseStart = parsed
		hasStart = true
	}
	baseDue := baseStart
	if parsed, ok := parseDisplayTime(t.DueDate, loc); ok {
		baseDue = parsed
		hasDue = true
	}
	allDay := t.AllDay
	if !allDay {
		startPureDate := !hasStart || len(strings.TrimSpace(t.StartDate)) == len("2006-01-02")
		duePureDate := !hasDue || len(strings.TrimSpace(t.DueDate)) == len("2006-01-02")
		if (!hasStart && !hasDue) || (startPureDate && duePureDate) {
			allDay = true
		}
	}
	targetStart := baseStart.AddDate(0, 0, 1)
	targetDue := baseDue.AddDate(0, 0, 1)
	m.reschedule = rescheduleState{
		open:       true,
		task:       t,
		capability: capResult,
		scope:      scope,
		occurrence: occ,
		startTime:  targetStart,
		dueTime:    targetDue,
		allDay:     allDay,
		newStart:   formatPickerDateTime(targetStart, allDay),
		newDue:     formatPickerDateTime(targetDue, allDay),
	}
}

func (r *rescheduleState) syncStringsFromTimes() {
	r.newStart = formatPickerDateTime(r.startTime, r.allDay)
	r.newDue = formatPickerDateTime(r.dueTime, r.allDay)
}

func (r *rescheduleState) applyPresetDay(day time.Time) {
	loc := day.Location()
	daySpan := 0
	if !r.startTime.IsZero() && !r.dueTime.IsZero() {
		sDay := time.Date(r.startTime.Year(), r.startTime.Month(), r.startTime.Day(), 0, 0, 0, 0, time.UTC)
		dDay := time.Date(r.dueTime.Year(), r.dueTime.Month(), r.dueTime.Day(), 0, 0, 0, 0, time.UTC)
		if span := int(dDay.Sub(sDay) / (24 * time.Hour)); span > 0 {
			daySpan = span
		}
	}
	if !r.startTime.IsZero() {
		r.startTime = time.Date(day.Year(), day.Month(), day.Day(), r.startTime.Hour(), r.startTime.Minute(), 0, 0, loc)
	} else {
		r.startTime = time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, loc)
	}
	if !r.dueTime.IsZero() {
		dueDay := day.AddDate(0, 0, daySpan)
		r.dueTime = time.Date(dueDay.Year(), dueDay.Month(), dueDay.Day(), r.dueTime.Hour(), r.dueTime.Minute(), 0, 0, loc)
	} else {
		r.dueTime = r.startTime
	}
	r.syncStringsFromTimes()
	r.preview = nil
	r.errMsg = ""
}

func (m *Model) runReschedule(dryRun bool) {
	r := &m.reschedule
	if r.busy {
		return
	}
	// Fail-closed UI guard (mirrors core & backend guards).
	if r.scope == domain.ScopeSingleOccurrence {
		capResult := domain.EvaluateSingleOccurrenceCapability(r.task)
		r.capability = capResult
		if !capResult.Supported {
			r.errMsg = capResult.Reason
			return
		}
		if strings.TrimSpace(r.occurrence) == "" {
			r.errMsg = "缺少当前周期基准日期（occurrence），无法执行仅此周期改期"
			return
		}
	}
	newStart := strings.TrimSpace(r.newStart)
	newDue := strings.TrimSpace(r.newDue)
	if newStart == "" && newDue == "" {
		r.errMsg = "请先填写新的开始或截止日期"
		return
	}
	if newStart == "" {
		newStart = newDue
	}
	if newDue == "" {
		newDue = newStart
	}

	allDay := r.allDay
	req := domain.RescheduleRequest{
		TaskID:     r.task.ID,
		ProjectID:  r.task.ProjectID,
		Scope:      r.scope,
		Occurrence: strings.TrimSpace(r.occurrence),
		NewStart:   newStart,
		NewDue:     newDue,
		TimeZone:   r.task.TimeZone,
		AllDay:     &allDay,
		DryRun:     dryRun,
	}
	r.busy = true
	r.errMsg = ""
	execute := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := m.svc.RescheduleTask(ctx, req)
		snap := m.svc.Snapshot()
		m.dispatch(func() {
			r.busy = false
			if err != nil {
				r.errMsg = domain.RedactSecrets(err.Error())
				return
			}
			if dryRun {
				cp := res
				r.preview = &cp
				return
			}
			m.snapshot = snap
			r.open = false
			r.preview = nil
			if res.Summary != "" {
				m.showToast(res.Summary)
			} else if req.Scope == domain.ScopeSingleOccurrence {
				m.showToast("已仅改期当前周期")
			} else {
				m.showToast("已修改整组重复计划")
			}
			if updated, ok := m.findTaskByID(m.selectedTaskID); ok {
				m.loadDraft(updated)
			}
		})
	}
	if m.win == nil {
		execute()
		return
	}
	go execute()
}

func appearanceLabel(mode string) string {
	switch mode {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	default:
		return "跟随系统"
	}
}

func appearanceModeFromLabel(label string) string {
	switch label {
	case "浅色":
		return "light"
	case "深色":
		return "dark"
	default:
		return "system"
	}
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

func formatEditableDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if ts, ok := domain.ParseTime(raw); ok {
		if ts.Hour() == 0 && ts.Minute() == 0 {
			return ts.Format("2006-01-02")
		}
		return ts.Format("2006-01-02 15:04")
	}
	return raw
}

func formatOccurrenceDate(t domain.Task) string {
	if strings.TrimSpace(t.StartDate) != "" {
		if ts, ok := domain.ParseTime(t.StartDate); ok {
			return ts.Format("2006-01-02")
		}
		return strings.TrimSpace(t.StartDate)
	}
	if strings.TrimSpace(t.DueDate) != "" {
		if ts, ok := domain.ParseTime(t.DueDate); ok {
			return ts.Format("2006-01-02")
		}
		return strings.TrimSpace(t.DueDate)
	}
	return ""
}

func parseDisplayTime(raw string, loc *time.Location) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	// Bare local date/datetime strings have no timezone suffix; interpret in loc
	// instead of UTC so "15:00" never shifts by the host UTC offset.
	for _, localLayout := range []string{"2006-01-02 15:04", "2006-01-02"} {
		if ts, err := time.ParseInLocation(localLayout, raw, loc); err == nil {
			return ts, true
		}
	}
	if ts, ok := domain.ParseTime(raw); ok {
		return ts.In(loc), true
	}
	return time.Time{}, false
}

func formatDueMeta(t domain.Task, now time.Time) (label string, overdue bool) {
	loc := now.Location()
	var ts time.Time
	var ok bool
	if t.DueUnix != 0 {
		ts, ok = time.Unix(t.DueUnix, 0).In(loc), true
	} else if parsed, parsedOK := parseDisplayTime(t.DueDate, loc); parsedOK {
		ts, ok = parsed, true
	} else if t.StartUnix != 0 {
		ts, ok = time.Unix(t.StartUnix, 0).In(loc), true
	} else if parsed, parsedOK := parseDisplayTime(t.StartDate, loc); parsedOK {
		ts, ok = parsed, true
	}
	if !ok {
		return "", false
	}

	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	dayStart := time.Date(ts.Year(), ts.Month(), ts.Day(), 0, 0, 0, 0, loc)
	diffDays := int(dayStart.Sub(todayStart).Hours() / 24)

	isOverdue := t.Overdue || dayStart.Before(todayStart) || (!t.AllDay && ts.Before(now) && dayStart.Equal(todayStart))
	timePart := ""
	if !t.AllDay && (ts.Hour() != 0 || ts.Minute() != 0) {
		timePart = " " + ts.Format("15:04")
	}
	switch diffDays {
	case 0:
		return "今天" + timePart, isOverdue
	case 1:
		return "明天" + timePart, false
	case -1:
		return "昨天" + timePart, true
	default:
		if ts.Year() == now.Year() {
			return ts.Format("01-02") + timePart, isOverdue
		}
		return ts.Format("2006-01-02"), isOverdue
	}
}

func formatRepeatSummary(t domain.Task) string {
	flag := strings.TrimSpace(t.RepeatFlag)
	if flag == "" {
		return ""
	}
	upper := strings.ToUpper(flag)
	if strings.HasPrefix(upper, "ERULE:") {
		return "遗忘曲线"
	}
	if !strings.HasPrefix(upper, "RRULE:") {
		return "自定义重复"
	}
	body := upper[len("RRULE:"):]
	var freq, interval, byDay string
	for _, tok := range strings.Split(body, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(tok), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "FREQ":
			freq = strings.TrimSpace(v)
		case "INTERVAL":
			interval = strings.TrimSpace(v)
		case "BYDAY":
			byDay = strings.TrimSpace(v)
		}
	}
	prefix := "每"
	if interval != "" && interval != "1" {
		prefix = "每 " + interval + " "
	}
	switch freq {
	case "DAILY":
		if interval != "" && interval != "1" {
			return prefix + "天"
		}
		return "每天"
	case "WEEKLY":
		if byDay != "" {
			if (interval == "" || interval == "1") && !strings.Contains(byDay, ",") {
				return "每" + formatByDayCN(byDay)
			}
			return prefix + "周 " + formatByDayCN(byDay)
		}
		return prefix + "周"
	case "MONTHLY":
		return prefix + "月"
	case "YEARLY":
		return prefix + "年"
	default:
		return "重复"
	}
}

func formatByDayCN(byDay string) string {
	names := map[string]string{
		"MO": "周一", "TU": "周二", "WE": "周三",
		"TH": "周四", "FR": "周五", "SA": "周六", "SU": "周日",
	}
	parts := strings.Split(byDay, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if cn, ok := names[p]; ok {
			out = append(out, cn)
		} else if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "、")
}

func nextMonday(now time.Time) time.Time {
	offset := (8 - int(now.Weekday())) % 7
	if offset == 0 {
		offset = 7
	}
	return now.AddDate(0, 0, offset)
}

func checklistSummary(items []domain.ChecklistItem) string {
	if len(items) == 0 {
		return ""
	}
	done := 0
	for _, it := range items {
		if it.Status == domain.StatusCompleted || it.Status == 1 {
			done++
		}
	}
	return fmt.Sprintf("%d/%d", done, len(items))
}

func backendPillInfo(snap domain.Snapshot, t *mygoui.Theme) (string, mygoui.Color) {
	if snap.Offline {
		return "离线缓存", t.Warning
	}
	switch snap.BackendMode {
	case "mock":
		return "模拟模式", t.Accent
	case "dida-cli":
		if snap.Health.Ready {
			return "DidaCLI 就绪", t.Success
		}
		return "DidaCLI 需诊断", t.Warning
	default:
		if snap.BackendLabel != "" {
			return snap.BackendLabel, t.TextMuted
		}
		return "待连接", t.TextMuted
	}
}
