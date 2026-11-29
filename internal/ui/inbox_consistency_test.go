package ui_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DeliciousBuding/didadesk/internal/backend/didacli"
	"github.com/DeliciousBuding/didadesk/internal/core"
	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/DeliciousBuding/didadesk/internal/ui"
	mygoui "github.com/egoist/mygo/ui"
)

func TestMissingInboxIDSyncCacheAndUIStayConsistent(t *testing.T) {
	createdCalls := 0
	runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) >= 2 && args[0] == "sync" && args[1] == "all" {
			// Valid DidaCLI sync all envelope, but top-level inboxId is omitted/empty.
			return []byte(`{
				"ok": true,
				"command": "sync all",
				"meta": {"checkpoint": 9001},
				"data": {
					"projects": [{"id": "proj-work", "name": "工作"}],
					"tasks": [
						{"id": "t-work-1", "projectId": "proj-work", "title": "普通工作项目活动任务", "status": 0, "deleted": 0}
					]
				}
			}`), nil
		}
		if len(args) >= 2 && args[0] == "task" && args[1] == "create" {
			createdCalls++
			var proj, title string
			for i := 0; i < len(args)-1; i++ {
				if args[i] == "--project" {
					proj = args[i+1]
				}
				if args[i] == "--title" {
					title = args[i+1]
				}
			}
			if proj == "" {
				t.Fatalf("UI attempted task create with empty projectId: %v", args)
			}
			out, _ := json.Marshal(map[string]any{
				"ok":      true,
				"command": "task create",
				"data":    map[string]any{"taskId": "t-created-1", "projectId": proj, "title": title},
			})
			return out, nil
		}
		if len(args) >= 1 && args[0] == "doctor" {
			return []byte(`{"ok":true,"command":"doctor","data":{"auth_sources":{"cookie":true},"version":"test","identity_match":true}}`), nil
		}
		t.Fatalf("unexpected CLI args: %v", args)
		return nil, nil
	}

	store, err := core.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	backend := didacli.NewWithRunner("fake-dida", runner)
	svc, err := core.NewService(backend, store)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := svc.Refresh(t.Context())
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if snap.InboxID != "" || len(snap.Tasks) != 1 {
		t.Fatalf("unexpected sync snapshot: inboxId=%q tasks=%d", snap.InboxID, len(snap.Tasks))
	}

	// Simulate app restart loading persisted cache.json from disk.
	restarted, err := core.NewService(backend, store)
	if err != nil {
		t.Fatal(err)
	}
	model := ui.NewModel(restarted)
	tester := mygoui.NewTester(model.View, 1160, 740)
	tester.SetLocale("zh-Hans")

	// Navigate to 收件箱.
	if err := tester.Click("收件箱"); err != nil {
		t.Fatal(err)
	}
	// Inbox badge and task list must BOTH show 0 items, never leaking "普通工作项目活动任务".
	if tester.HasText("普通工作项目活动任务") {
		t.Fatalf("ViewInbox leaked task from ordinary named project when InboxID is missing; texts=%q", tester.Texts())
	}
	if !tester.HasText("0 项") || !tester.HasText("未识别到收件箱") {
		t.Fatalf("expected Inbox header '0 项' and missing-inbox explanation; texts=%q", tester.Texts())
	}

	// Quick capture inside ViewInbox with missing InboxID must fail closed without calling CreateTask.
	if err := tester.Click("速记任务输入框"); err != nil {
		t.Fatal(err)
	}
	tester.Type("不应发送到空收件箱")
	tester.Key(0, mygoui.KeyEnter)
	if createdCalls != 0 {
		t.Fatalf("expected quick capture in missing-inbox ViewInbox to not call CLI, got %d calls", createdCalls)
	}
	if !strings.Contains(strings.Join(tester.Texts(), " "), "未识别到收件箱标识") {
		t.Fatalf("expected missing-inbox error banner; texts=%q", tester.Texts())
	}

	// 全部 and 工作 must still contain the ordinary project's active task.
	if err := tester.Click("全部"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("普通工作项目活动任务") || !tester.HasText("1 项") {
		t.Fatalf("ViewAll lost ordinary project task when InboxID is missing; texts=%q", tester.Texts())
	}
	if err := tester.Click("工作"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("普通工作项目活动任务") || !tester.HasText("1 项") {
		t.Fatalf("ViewProject lost ordinary project task when InboxID is missing; texts=%q", tester.Texts())
	}

	// Quick capture inside named project 工作 succeeds normally even with empty InboxID.
	if err := tester.Click("速记任务输入框"); err != nil {
		t.Fatal(err)
	}
	tester.Type("工作清单新任务")
	tester.Key(0, mygoui.KeyEnter)
	if createdCalls != 1 {
		t.Fatalf("expected quick capture inside 工作 project to call CLI once, got %d", createdCalls)
	}

	// QuickCaptureView floating launcher defaults to open named project "工作" when InboxID is empty,
	// and switching 今日/无日期 preserves the selected project instead of overwriting with fake "收件箱".
	launcher := ui.NewQuickCaptureView(restarted)
	lTester := mygoui.NewTester(launcher.View, 640, 210)
	lTester.SetLocale("zh-Hans")
	if err := lTester.Click("无日期"); err != nil {
		t.Fatal(err)
	}
	if err := lTester.Click("全局速记输入框"); err != nil {
		t.Fatal(err)
	}
	lTester.Type("浮窗无日期工作任务")
	lTester.Key(0, mygoui.KeyEnter)
	if createdCalls != 2 {
		t.Fatalf("expected QuickCaptureView to keep 工作 project after mode switch, calls=%d", createdCalls)
	}
	_ = domain.ViewInbox
}

func TestOrdinaryProjectNamedInboxAndNoProjectsLauncherGuard(t *testing.T) {
	var createdProj string
	runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) >= 2 && args[0] == "sync" && args[1] == "all" {
			return []byte(`{
				"ok": true,
				"command": "sync all",
				"meta": {"checkpoint": 42},
				"data": {
					"projects": [{"id": "proj-user-inbox", "name": "收件箱"}],
					"tasks": [{"id": "t1", "projectId": "proj-user-inbox", "title": "同名普通清单任务", "status": 0, "deleted": 0}]
				}
			}`), nil
		}
		if len(args) >= 2 && args[0] == "task" && args[1] == "create" {
			for i := 0; i < len(args)-1; i++ {
				if args[i] == "--project" {
					createdProj = args[i+1]
				}
			}
			out, _ := json.Marshal(map[string]any{
				"ok":      true,
				"command": "task create",
				"data":    map[string]any{"taskId": "t2", "projectId": createdProj, "title": "新任务"},
			})
			return out, nil
		}
		return []byte(`{"ok":true,"command":"doctor","data":{"auth_sources":{"cookie":true},"identity_match":true}}`), nil
	}
	store, err := core.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := core.NewService(didacli.NewWithRunner("fake", runner), store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}

	// QuickCaptureView resolves user project named "收件箱" to proj-user-inbox when InboxID is empty.
	launcher := ui.NewQuickCaptureView(svc)
	lt := mygoui.NewTester(launcher.View, 640, 210)
	lt.SetLocale("zh-Hans")
	if err := lt.Click("全局速记输入框"); err != nil {
		t.Fatal(err)
	}
	lt.Type("同名清单速记")
	lt.Key(0, mygoui.KeyEnter)
	if createdProj != "proj-user-inbox" {
		t.Fatalf("expected ordinary project named 收件箱 resolved to proj-user-inbox, got %q", createdProj)
	}

	// Empty workspace (no InboxID, no projects): launcher shows "暂无可用清单" and disables creation.
	emptyStore, _ := core.NewStore(t.TempDir())
	emptySvc, _ := core.NewService(didacli.NewWithRunner("fake", func(_ context.Context, _ string, args ...string) ([]byte, error) {
		return []byte(`{"ok":true,"command":"sync all","meta":{"checkpoint":1},"data":{"projects":[],"tasks":[]}}`), nil
	}), emptyStore)
	_, _ = emptySvc.Refresh(t.Context())
	emptyLauncher := ui.NewQuickCaptureView(emptySvc)
	elt := mygoui.NewTester(emptyLauncher.View, 640, 210)
	elt.SetLocale("zh-Hans")
	if !elt.HasText("暂无可用清单") {
		t.Fatalf("expected 暂无可用清单 when InboxID and projects are both empty; texts=%q", elt.Texts())
	}
}
