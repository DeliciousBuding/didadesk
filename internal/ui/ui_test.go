package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

// fakeAppService is a local lightweight in-memory AppService used only by internal/ui tests.
type fakeAppService struct {
	mu            sync.Mutex
	snapshot      domain.Snapshot
	settings      domain.Settings
	dataDir       string
	nextID        int
	rescheduleLog []domain.RescheduleRequest
	refreshCount  int
	healthCount   int
}

func fixedTestNow() time.Time {
	return time.Date(2026, 11, 29, 10, 30, 0, 0, time.Local)
}

func newFakeAppService(t *testing.T) *fakeAppService {
	t.Helper()
	now := fixedTestNow()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	inTwoDays := now.AddDate(0, 0, 2).Format("2006-01-02")
	inTenDays := now.AddDate(0, 0, 10).Format("2006-01-02")

	return &fakeAppService{
		dataDir:  t.TempDir(),
		settings: domain.DefaultSettings(),
		nextID:   100,
		snapshot: domain.Snapshot{
			BackendMode:  "mock",
			BackendLabel: "模拟模式 (Synthetic Mock)",
			InboxID:      "inbox-01",
			SyncedAt:     now.Add(-2 * time.Minute),
			Health: domain.BackendHealth{
				Ready:          true,
				Mode:           "mock",
				Version:        "dida-cli v0.4.2-mock",
				CookiePresent:  true,
				OpenAPIPresent: true,
				MCPPresent:     true,
				IdentityMatch:  true,
				Message:        "所有本地诊断检查通过（合成演示环境）",
			},
			Projects: []domain.Project{
				{ID: "inbox-01", Name: "收件箱", Inbox: true},
				{ID: "proj-work", Name: "研发冲刺", Color: "#2563eb"},
				{ID: "proj-life", Name: "个人习惯", Color: "#16a34a"},
				{ID: "proj-closed", Name: "已归档旧项目", Color: "#6b7280", Closed: true},
			},
			Tasks: []domain.Task{
				{
					ID:          "task-overdue",
					ProjectID:   "proj-work",
					ProjectName: "研发冲刺",
					Title:       "补齐接口幂等回归用例",
					Content:     "确认重试不会重复创建子任务，补充超时场景断言。",
					StartDate:   yesterday,
					DueDate:     yesterday,
					AllDay:      true,
					Priority:    domain.PriorityHigh,
					Overdue:     true,
					Tags:        []string{"质量", "后端"},
					Items: []domain.ChecklistItem{
						{ID: "c1", Title: "整理幂等 key 边界", Status: domain.StatusCompleted},
						{ID: "c2", Title: "补充并发单测", Status: domain.StatusActive},
					},
					TimeZone: "Asia/Shanghai",
				},
				{
					ID:          "task-rrule",
					ProjectID:   "proj-work",
					ProjectName: "研发冲刺",
					Title:       "每周产品与架构周会",
					Content:     "同步关键里程碑、审视技术债并确认下周交付目标。",
					StartDate:   today + " 14:00",
					DueDate:     today + " 15:00",
					Priority:    domain.PriorityMedium,
					RepeatFlag:  "RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=MO",
					RepeatFrom:  "0",
					Tags:        []string{"例会"},
					TimeZone:    "Asia/Shanghai",
				},
				{
					ID:          "task-erule",
					ProjectID:   "proj-life",
					ProjectName: "个人习惯",
					Title:       "复习系统设计高频卡片",
					Content:     "按艾宾浩斯遗忘曲线回顾分布式一致性笔记。",
					StartDate:   today,
					DueDate:     today,
					AllDay:      true,
					Priority:    domain.PriorityLow,
					RepeatFlag:  "ERULE:NAME=EBBINGHAUS;INTERVAL=1,2,4,7,15",
					RepeatFrom:  "0",
					Tags:        []string{"学习"},
					TimeZone:    "Asia/Shanghai",
				},
				{
					ID:          "task-repeatfrom2",
					ProjectID:   "proj-life",
					ProjectName: "个人习惯",
					Title:       "更换净水器滤芯",
					Content:     "按上次完成日期起算每 90 天提醒一次。",
					StartDate:   today,
					DueDate:     today,
					AllDay:      true,
					Priority:    domain.PriorityNone,
					RepeatFlag:  "RRULE:FREQ=DAILY;INTERVAL=90",
					RepeatFrom:  "2",
					TimeZone:    "Asia/Shanghai",
				},
				{
					ID:          "task-inbox",
					ProjectID:   "inbox-01",
					ProjectName: "收件箱",
					Title:       "整理桌面速记键盘交互草图",
					Content:     "梳理 Cmd+K 命令面板与 Shift+R 改期快捷键。",
					Priority:    domain.PriorityMedium,
					Tags:        []string{"设计"},
				},
				{
					ID:          "task-upcoming",
					ProjectID:   "proj-work",
					ProjectName: "研发冲刺",
					Title:       "准备 v0.1 原生打包与签名验收",
					Content:     "验证 Windows DWM 标题栏与暗色高对比模式。",
					StartDate:   inTwoDays,
					DueDate:     inTwoDays,
					AllDay:      true,
					Priority:    domain.PriorityHigh,
					Tags:        []string{"发布"},
				},
				{
					ID:          "task-later",
					ProjectID:   "proj-life",
					ProjectName: "个人习惯",
					Title:       "预约年度体检",
					StartDate:   inTenDays,
					DueDate:     inTenDays,
					AllDay:      true,
					Priority:    domain.PriorityLow,
				},
			},
		},
	}
}

func (f *fakeAppService) Snapshot() domain.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := f.snapshot
	cp.Projects = append([]domain.Project(nil), f.snapshot.Projects...)
	cp.Tasks = append([]domain.Task(nil), f.snapshot.Tasks...)
	return cp
}

func (f *fakeAppService) Settings() domain.Settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settings
}

func (f *fakeAppService) DataDir() string {
	return f.dataDir
}

func (f *fakeAppService) SaveSettings(_ context.Context, next domain.Settings) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settings = next
	return nil
}

func (f *fakeAppService) Refresh(_ context.Context) (domain.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshCount++
	f.snapshot.SyncedAt = fixedTestNow()
	return f.snapshot, nil
}

func (f *fakeAppService) CheckHealth(_ context.Context) (domain.BackendHealth, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.healthCount++
	return f.snapshot.Health, nil
}

func (f *fakeAppService) CreateTask(_ context.Context, req domain.CreateTaskRequest) (domain.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	projID := req.ProjectID
	if projID == "" {
		projID = f.snapshot.InboxID
	}
	projName := "收件箱"
	for _, p := range f.snapshot.Projects {
		if p.ID == projID {
			projName = p.Name
			break
		}
	}
	allDay := false
	if req.AllDay != nil {
		allDay = *req.AllDay
	}
	task := domain.Task{
		ID:          fmt.Sprintf("task-%d", f.nextID),
		ProjectID:   projID,
		ProjectName: projName,
		Title:       req.Title,
		Content:     req.Content,
		StartDate:   req.StartDate,
		DueDate:     req.DueDate,
		AllDay:      allDay,
		Priority:    req.Priority,
		Tags:        append([]string(nil), req.Tags...),
		RepeatFlag:  req.RepeatFlag,
	}
	f.snapshot.Tasks = append(f.snapshot.Tasks, task)
	return task, nil
}

func (f *fakeAppService) UpdateTask(_ context.Context, req domain.UpdateTaskRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.snapshot.Tasks {
		if f.snapshot.Tasks[i].ID == req.TaskID {
			if req.Title != nil {
				f.snapshot.Tasks[i].Title = *req.Title
			}
			if req.Content != nil {
				f.snapshot.Tasks[i].Content = *req.Content
			}
			if req.StartDate != nil {
				f.snapshot.Tasks[i].StartDate = *req.StartDate
			}
			if req.DueDate != nil {
				f.snapshot.Tasks[i].DueDate = *req.DueDate
			}
			if req.Priority != nil {
				f.snapshot.Tasks[i].Priority = *req.Priority
			}
			return nil
		}
	}
	return fmt.Errorf("task %s not found", req.TaskID)
}

func (f *fakeAppService) RescheduleTask(_ context.Context, req domain.RescheduleRequest) (domain.RescheduleResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rescheduleLog = append(f.rescheduleLog, req)
	var targetIdx = -1
	for i := range f.snapshot.Tasks {
		if f.snapshot.Tasks[i].ID == req.TaskID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return domain.RescheduleResult{}, fmt.Errorf("task %s not found", req.TaskID)
	}
	task := f.snapshot.Tasks[targetIdx]
	if req.Scope == domain.ScopeSingleOccurrence {
		capResult := domain.EvaluateSingleOccurrenceCapability(task)
		if !capResult.Supported {
			return domain.RescheduleResult{}, fmt.Errorf("%s", capResult.Reason)
		}
		res := domain.RescheduleResult{
			DryRun:          req.DryRun,
			Scope:           req.Scope,
			SeriesTaskID:    task.ID,
			ExceptionTaskID: "exc-" + task.ID,
			SeriesAction:    "advance_series_head",
			NextSeriesStart: "2026-12-07 14:00",
			Summary:         fmt.Sprintf("已将当前周期 (%s) 拆分至 %s，下一轮仍为 2026-12-07", req.Occurrence, req.NewStart),
		}
		if !req.DryRun {
			f.snapshot.Tasks[targetIdx].StartDate = "2026-12-07 14:00"
			f.snapshot.Tasks[targetIdx].DueDate = "2026-12-07 15:00"
			f.snapshot.Tasks = append(f.snapshot.Tasks, domain.Task{
				ID:           res.ExceptionTaskID,
				ProjectID:    task.ProjectID,
				ProjectName:  task.ProjectName,
				Title:        task.Title + "（改期周期）",
				StartDate:    req.NewStart,
				DueDate:      req.NewDue,
				Priority:     task.Priority,
				RepeatTaskID: task.ID,
			})
		}
		return res, nil
	}
	res := domain.RescheduleResult{
		DryRun:          req.DryRun,
		Scope:           domain.ScopeWholeSeries,
		SeriesTaskID:    task.ID,
		SeriesAction:    "update_series_anchor",
		NextSeriesStart: req.NewStart,
		Summary:         fmt.Sprintf("整组基准日期调整为 %s", req.NewStart),
	}
	if !req.DryRun {
		f.snapshot.Tasks[targetIdx].StartDate = req.NewStart
		f.snapshot.Tasks[targetIdx].DueDate = req.NewDue
	}
	return res, nil
}

func (f *fakeAppService) CompleteTask(_ context.Context, taskID, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.snapshot.Tasks {
		if f.snapshot.Tasks[i].ID == taskID {
			f.snapshot.Tasks[i].Status = domain.StatusCompleted
			return nil
		}
	}
	return fmt.Errorf("task %s not found", taskID)
}

func (f *fakeAppService) DeleteTask(_ context.Context, taskID, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.snapshot.Tasks {
		if f.snapshot.Tasks[i].ID == taskID {
			f.snapshot.Tasks[i].Deleted = 1
			return nil
		}
	}
	return fmt.Errorf("task %s not found", taskID)
}

func (f *fakeAppService) MoveTask(_ context.Context, taskID, _, toProjectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.snapshot.Tasks {
		if f.snapshot.Tasks[i].ID == taskID {
			f.snapshot.Tasks[i].ProjectID = toProjectID
			for _, p := range f.snapshot.Projects {
				if p.ID == toProjectID {
					f.snapshot.Tasks[i].ProjectName = p.Name
					break
				}
			}
			return nil
		}
	}
	return fmt.Errorf("task %s not found", taskID)
}

func newTestModel(t *testing.T) (*Model, *fakeAppService) {
	t.Helper()
	svc := newFakeAppService(t)
	m := NewModel(svc)
	m.nowFn = fixedTestNow
	return m, svc
}

func TestViewSwitchingAndCounts(t *testing.T) {
	model, _ := newTestModel(t)
	tester := mygoui.NewTester(model.View, 1160, 740)
	tester.SetLocale("zh-Hans")

	// Default view is Today: overdue + rrule + erule + repeatfrom2 = 4 tasks.
	if model.activeView != domain.ViewToday {
		t.Fatalf("expected default view today, got %s", model.activeView)
	}
	if !tester.HasText("今日") || !tester.HasText("4 项") {
		t.Fatalf("today header/count missing; texts=%q", tester.Texts())
	}
	if tester.HasText("已归档旧项目") {
		t.Fatal("closed project should not be listed in sidebar")
	}

	// Switch to Inbox (1 task).
	if err := tester.Click("收件箱"); err != nil {
		t.Fatal(err)
	}
	if model.activeView != domain.ViewInbox || !tester.HasText("1 项") || !tester.HasText("整理桌面速记键盘交互草图") {
		t.Fatalf("inbox switch failed: view=%s texts=%q", model.activeView, tester.Texts())
	}

	// Switch to Upcoming 7 days (4 today + 1 inTwoDays = 5 tasks).
	if err := tester.Click("近期 7 天"); err != nil {
		t.Fatal(err)
	}
	if model.activeView != domain.ViewUpcoming || !tester.HasText("5 项") {
		t.Fatalf("upcoming switch failed: view=%s texts=%q", model.activeView, tester.Texts())
	}

	// Switch to All (7 tasks).
	if err := tester.Click("全部"); err != nil {
		t.Fatal(err)
	}
	if model.activeView != domain.ViewAll || !tester.HasText("7 项") {
		t.Fatalf("all switch failed: view=%s texts=%q", model.activeView, tester.Texts())
	}

	// Switch to specific project "研发冲刺" (3 tasks).
	if err := tester.Click("研发冲刺"); err != nil {
		t.Fatal(err)
	}
	if model.activeView != domain.ViewProject || model.activeProjectID != "proj-work" || !tester.HasText("3 项") {
		t.Fatalf("project switch failed: view=%s proj=%s texts=%q", model.activeView, model.activeProjectID, tester.Texts())
	}
}

func TestQuickCaptureCreatesTaskOnEnter(t *testing.T) {
	model, _ := newTestModel(t)
	tester := mygoui.NewTester(model.View, 1160, 740)
	tester.SetLocale("zh-Hans")

	if err := tester.Click("速记任务输入框"); err != nil {
		t.Fatal(err)
	}
	tester.Type("审阅 MyGo 渲染性能基准")
	tester.Key(0, mygoui.KeyEnter)

	// In Today view, new task gets today's date and appears immediately in Today (4 -> 5).
	if !tester.HasText("5 项") || !tester.HasText("审阅 MyGo 渲染性能基准") {
		t.Fatalf("quick capture did not create task in today view: texts=%q", tester.Texts())
	}
	created, ok := model.findTaskByID(model.selectedTaskID)
	if !ok || created.DueDate != fixedTestNow().Format("2006-01-02") {
		t.Fatalf("expected newly captured task in Today view to default to today's date, got %+v", created)
	}
}

func TestCommandPaletteSearchQuickAddViewAndJump(t *testing.T) {
	model, _ := newTestModel(t)
	tester := mygoui.NewTester(model.View, 1160, 740)
	tester.SetLocale("zh-Hans")

	// Open with Ctrl/Cmd+K.
	tester.Key(mygoui.Cmd, mygoui.KeyK)
	if !model.commandOpen {
		t.Fatal("Cmd+K did not open command palette")
	}

	// Quick add with "+ <title>".
	model.commandQuery = "+ 购买人体工学脚踏"
	tester.Frame()
	if !tester.HasText("快速创建任务：购买人体工学脚踏") {
		t.Fatalf("quick add entry missing in palette: %q", tester.Texts())
	}
	tester.Key(0, mygoui.KeyEnter)
	if model.commandOpen {
		t.Fatal("palette did not close after quick add")
	}
	if !tester.HasText("购买人体工学脚踏") {
		t.Fatal("palette quick add did not persist task")
	}

	// Switch view via command palette.
	tester.Key(mygoui.Cmd, mygoui.KeyK)
	model.commandQuery = "收件箱"
	tester.Frame()
	// First match could be a task or view; ensure we pick the view command.
	items := model.commandPaletteItems()
	viewIdx := -1
	for i, it := range items {
		if it.key == "view-inbox" {
			viewIdx = i
			break
		}
	}
	if viewIdx < 0 {
		t.Fatal("view-inbox command not found in palette results")
	}
	model.commandIndex = viewIdx
	tester.Frame()
	tester.Key(0, mygoui.KeyEnter)
	if model.activeView != domain.ViewInbox {
		t.Fatalf("expected inbox view after palette command, got %s", model.activeView)
	}

	// Fuzzy jump to task outside current view ("预约年度体检" is 10 days away, not in Inbox).
	tester.Key(mygoui.Cmd, mygoui.KeyK)
	model.commandQuery = "年度体检"
	tester.Frame()
	tester.Key(0, mygoui.KeyEnter)
	if model.selectedTaskID != "task-later" {
		t.Fatalf("expected jump to task-later, got %q", model.selectedTaskID)
	}
	if model.activeView != domain.ViewAll {
		t.Fatalf("expected view to switch to All when jumping to out-of-view task, got %s", model.activeView)
	}

	// Escape closes palette cleanly.
	tester.Key(mygoui.Cmd, mygoui.KeyK)
	tester.Key(0, mygoui.KeyEscape)
	if model.commandOpen {
		t.Fatal("Escape did not close command palette")
	}
}

func TestRescheduleDialogSupportedRRULEDryRunAndConfirm(t *testing.T) {
	model, svc := newTestModel(t)
	tester := mygoui.NewTester(model.View, 1160, 740)
	tester.SetLocale("zh-Hans")

	task, ok := model.findTaskByID("task-rrule")
	if !ok {
		t.Fatal("task-rrule fixture missing")
	}
	model.selectTask(task, false)
	tester.Frame()

	// Click prominent "改期…" button inside detail pane.
	if err := tester.Click("改期…"); err != nil {
		t.Fatal(err)
	}
	if !model.reschedule.open {
		t.Fatal("reschedule dialog did not open")
	}
	if model.reschedule.scope != domain.ScopeSingleOccurrence {
		t.Fatalf("expected RRULE task to default to single_occurrence, got %s", model.reschedule.scope)
	}

	// Trigger Dry-Run preview.
	if err := tester.Click("预览计划 (Dry-Run)"); err != nil {
		t.Fatal(err)
	}
	if model.reschedule.preview == nil || !model.reschedule.preview.DryRun {
		t.Fatal("expected dry-run preview result to populate")
	}
	if !tester.HasText("advance_series_head") || !tester.HasText("演练计划预览（Dry-Run · 尚未写入）") {
		t.Fatalf("dry-run preview details not rendered: %q", tester.Texts())
	}

	// Confirm actual single-occurrence reschedule.
	if err := tester.Click("确认仅改此周期"); err != nil {
		t.Fatal(err)
	}
	if model.reschedule.open {
		t.Fatal("reschedule dialog did not close after confirmation")
	}
	if len(svc.rescheduleLog) != 2 || !svc.rescheduleLog[0].DryRun || svc.rescheduleLog[1].DryRun {
		t.Fatalf("unexpected reschedule call log: %+v", svc.rescheduleLog)
	}
	if svc.rescheduleLog[1].Scope != domain.ScopeSingleOccurrence {
		t.Fatalf("expected single_occurrence execution, got %s", svc.rescheduleLog[1].Scope)
	}
}

func TestRescheduleDialogFailClosedForUnsupportedRules(t *testing.T) {
	cases := []struct {
		name           string
		taskID         string
		expectedReason string
	}{
		{
			name:           "ERULE forgetting curve",
			taskID:         "task-erule",
			expectedReason: "艾宾浩斯遗忘曲线规则（ERULE）不支持仅改此周期",
		},
		{
			name:           "repeatFrom=2 completion based",
			taskID:         "task-repeatfrom2",
			expectedReason: "按完成时间重复（repeatFrom=2）不支持仅改此周期",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, svc := newTestModel(t)
			tester := mygoui.NewTester(model.View, 1160, 740)
			tester.SetLocale("zh-Hans")

			task, ok := model.findTaskByID(tc.taskID)
			if !ok {
				t.Fatalf("fixture %s missing", tc.taskID)
			}
			model.selectTask(task, false)
			model.OpenRescheduleDialog(task)
			tester.Frame()

			if model.reschedule.capability.Supported {
				t.Fatalf("expected %s to fail-closed unsupported", tc.taskID)
			}
			if model.reschedule.scope != domain.ScopeWholeSeries {
				t.Fatalf("expected fallback selection to explicit whole_series, got %s", model.reschedule.scope)
			}
			if !tester.HasText(tc.expectedReason) {
				t.Fatalf("expected fail-closed reason %q in dialog; texts=%q", tc.expectedReason, tester.Texts())
			}
			if !tester.HasText("已安全禁用") {
				t.Fatal("expected disabled badge on single occurrence card")
			}

			// Clicking the disabled "仅此周期" card must NOT switch scope to single_occurrence.
			_ = tester.Click("仅此周期")
			if model.reschedule.scope == domain.ScopeSingleOccurrence {
				t.Fatal("disabled single_occurrence radio must remain fail-closed")
			}

			// Even if state were forced, runReschedule refuses single_occurrence without calling backend.
			model.reschedule.scope = domain.ScopeSingleOccurrence
			model.runReschedule(false)
			if len(svc.rescheduleLog) != 0 {
				t.Fatalf("backend should never be called for unsupported single_occurrence: %+v", svc.rescheduleLog)
			}
			if !strings.Contains(model.reschedule.errMsg, "不支持") {
				t.Fatalf("expected explicit error message, got %q", model.reschedule.errMsg)
			}
		})
	}
}

func TestLayoutBoundariesNarrowAndWideLightAndDark(t *testing.T) {
	sizes := []struct {
		name      string
		w, h      int
		wantWide  bool
	}{
		{"narrow-min", 820, 540, false},
		{"wide-default", 1160, 740, true},
	}

	for _, sz := range sizes {
		for _, mode := range []string{"light", "dark"} {
			t.Run(fmt.Sprintf("%s-%s", sz.name, mode), func(t *testing.T) {
				model, _ := newTestModel(t)
				model.appearance = mode
				task, _ := model.findTaskByID("task-rrule")
				model.selectTask(task, false)
				tester := mygoui.NewTester(model.View, sz.w, sz.h)
				tester.SetLocale("zh-Hans")
				tester.SetDark(mode == "dark")

				// Sidebar search/command trigger stays within sidebar bounds.
				cmdRect, ok := tester.Find("搜索 / 命令")
				if !ok {
					t.Fatal("command trigger missing")
				}
				if cmdRect.X < 0 || cmdRect.X+cmdRect.W > sidebarWidth+1 {
					t.Fatalf("command trigger exceeds sidebar: %+v", cmdRect)
				}

				// Quick capture input stays inside canvas and does not overflow right boundary.
				quickRect, ok := tester.Find("速记任务输入框")
				if !ok {
					t.Fatal("quick capture input missing")
				}
				if quickRect.X < sidebarWidth || quickRect.X+quickRect.W > float32(sz.w)-10 {
					t.Fatalf("quick capture input out of bounds: %+v (w=%d)", quickRect, sz.w)
				}

				if sz.wantWide {
					// On wide screens, detail pane renders alongside task list without overlapping quick input.
					saveRect, ok := tester.Find("保存修改")
					if !ok {
						t.Fatal("wide layout should display detail save button")
					}
					if saveRect.X < quickRect.X+quickRect.W {
						t.Fatalf("detail pane overlaps task list: quick=%+v save=%+v", quickRect, saveRect)
					}
					if saveRect.X+saveRect.W > float32(sz.w)-8 || saveRect.Y+saveRect.H > float32(sz.h)-8 {
						t.Fatalf("detail save button clipped: %+v (w=%d h=%d)", saveRect, sz.w, sz.h)
					}
				} else {
					// On narrow screens, list fills canvas until detailOpen becomes true.
					if tester.HasText("保存修改") {
						t.Fatal("narrow layout should hide detail pane until opened")
					}
					model.detailOpen = true
					tester.Frame()
					backRect, ok := tester.Find("返回列表")
					if !ok {
						t.Fatal("narrow detail view missing back button")
					}
					if backRect.X < sidebarWidth || backRect.X+backRect.W > float32(sz.w)-10 {
						t.Fatalf("narrow back button out of bounds: %+v", backRect)
					}
					if err := tester.Click("返回列表"); err != nil {
						t.Fatal(err)
					}
					if model.detailOpen {
						t.Fatal("clicking back button did not return to task list")
					}
				}
			})
		}
	}
}

func TestSettingsDialogThemeSwitchAndDiagnostics(t *testing.T) {
	model, svc := newTestModel(t)
	tester := mygoui.NewTester(model.View, 1160, 740)
	tester.SetLocale("zh-Hans")

	tester.Key(mygoui.Cmd, mygoui.KeyComma)
	if !model.settingsOpen {
		t.Fatal("Cmd+, did not open settings dialog")
	}
	if !tester.HasText("设置与后端诊断") || !tester.HasText("Cookie 会话") || !tester.HasText("OpenAPI 凭据") {
		t.Fatalf("diagnostics card missing expected indicators: %q", tester.Texts())
	}
	if err := tester.Click("重新检查"); err != nil {
		t.Fatal(err)
	}
	if svc.healthCount != 1 {
		t.Fatalf("expected CheckHealth to be invoked once, got %d", svc.healthCount)
	}
	if err := tester.Click("深色"); err != nil {
		t.Fatal(err)
	}
	if model.appearance != "dark" || svc.Settings().Appearance != "dark" {
		t.Fatalf("appearance switch did not persist: model=%q svc=%q", model.appearance, svc.Settings().Appearance)
	}
}
