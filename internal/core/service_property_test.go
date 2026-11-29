package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/backend/mock"
	"github.com/DeliciousBuding/didadesk/internal/domain"
)

var clock = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
var sentinel = strings.Repeat("synthetic", 3)

func diagnostic() error {
	return fmt.Errorf("sync failed Bearer %s dp_%s t=%s", sentinel, sentinel, sentinel)
}

type faulty struct {
	domain.Backend
	failSync bool
	occCalls int
}

func (b *faulty) SyncAll(ctx context.Context) (domain.SyncResult, error) {
	if b.failSync {
		return domain.SyncResult{}, diagnostic()
	}
	return b.Backend.SyncAll(ctx)
}

func (b *faulty) RescheduleTask(ctx context.Context, r domain.RescheduleRequest) (domain.RescheduleResult, error) {
	b.occCalls++
	return b.Backend.RescheduleTask(ctx, r)
}

func createService(t *testing.T, b domain.Backend) (*Store, *Service) {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewService(b, store)
	if err != nil {
		t.Fatal(err)
	}
	return store, s
}

func disk(t *testing.T, s *Service) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.DataDir(), "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func serialized(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func get(t *testing.T, s domain.Snapshot, id string) domain.Task {
	t.Helper()
	for _, task := range s.Tasks {
		if task.ID == id {
			return task
		}
	}
	t.Fatalf("task %s missing", id)
	return domain.Task{}
}

// Each seed shuffles all transitions, including successful and rejected ones.
// Reads intentionally mutate returned slices while the state machine writes.
func TestServiceStateSequences(t *testing.T) {
	for seed := int64(0); seed < 100; seed++ {
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			ctx := t.Context()
			rng := rand.New(rand.NewSource(seed))
			b := &faulty{Backend: mock.New(clock)}
			store, s := createService(t, b)
			_, err := s.Refresh(ctx)
			if err != nil {
				t.Fatal(err)
			}
			settings := s.Settings()
			settings.Appearance = "dark"
			settings.UpcomingDays = 1 + rng.Intn(20)
			if err = s.SaveSettings(ctx, settings); err != nil {
				t.Fatal(err)
			}
			missing, err := s.CreateTask(ctx, domain.CreateTaskRequest{ProjectID: "proj-life", Title: "缺少开始时间", RepeatFlag: "RRULE:FREQ=DAILY"})
			if err != nil {
				t.Fatal(err)
			}
			stop, done := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				for {
					select {
					case <-stop:
						return
					default:
					}
					snap := s.Snapshot()
					if len(snap.Projects) > 0 {
						snap.Projects[0].Name = "read-only copy"
					}
					for _, task := range snap.Tasks {
						if len(task.Tags) > 0 {
							task.Tags[0] = "copy"
						}
						if len(task.Items) > 0 {
							task.Items[0].Title = "copy"
						}
						if len(task.ExDate) > 0 {
							task.ExDate[0] = "copy"
						}
					}
					runtime.Gosched()
					time.Sleep(100 * time.Microsecond)
				}
			}()
			defer func() { close(stop); <-done }()
			for _, op := range rng.Perm(15) {
				before := s.Snapshot()
				var err error
				switch op {
				case 0:
					_, err = s.Refresh(ctx)
				case 1:
					oldCache := disk(t, s)
					b.failSync = true
					_, err = s.Refresh(ctx)
					b.failSync = false
					offline := s.Snapshot()
					if err == nil || !offline.Offline || offline.LastError == "" || strings.Contains(offline.LastError, sentinel) || strings.Contains(err.Error(), sentinel) || !reflect.DeepEqual(before.Tasks, offline.Tasks) || !bytes.Equal(oldCache, disk(t, s)) {
						t.Fatal("failed sync lost data or exposed diagnostics", offline.LastError, err)
					}
					err = nil
				case 2:
					var created domain.Task
					created, err = s.CreateTask(ctx, domain.CreateTaskRequest{ProjectID: "inbox-mock", Title: fmt.Sprintf("合成 %d", seed)})
					if err == nil && get(t, s.Snapshot(), created.ID).Title != created.Title {
						t.Fatal("create not synchronized")
					}
				case 3:
					title := fmt.Sprintf("走查 %d", seed)
					err = s.UpdateTask(ctx, domain.UpdateTaskRequest{TaskID: "mock-prototype", ProjectID: "proj-dev", Title: &title})
					if err == nil && get(t, s.Snapshot(), "mock-prototype").Title != title {
						t.Fatal("update lost")
					}
				case 4:
					err = s.CompleteTask(ctx, "mock-reading", "proj-study")
					if err == nil && get(t, s.Snapshot(), "mock-reading").Status != domain.StatusCompleted {
						t.Fatal("complete lost")
					}
				case 5:
					err = s.MoveTask(ctx, "mock-note", "inbox-mock", "proj-life")
					if err == nil && get(t, s.Snapshot(), "mock-note").ProjectID != "proj-life" {
						t.Fatal("move lost")
					}
				case 6:
					err = s.DeleteTask(ctx, "mock-weekend", "proj-life")
					if err == nil && get(t, s.Snapshot(), "mock-weekend").IsActive() {
						t.Fatal("delete lost")
					}
				case 7, 8, 9:
					series := get(t, before, "mock-daily")
					start, _ := domain.ParseTime(series.StartDate)
					preview := op == 8
					scope := domain.ScopeSingleOccurrence
					if op == 9 {
						scope = domain.ScopeWholeSeries
					}
					r := domain.RescheduleRequest{TaskID: series.ID, ProjectID: series.ProjectID, Scope: scope, Occurrence: series.StartDate, NewStart: start.Add(2 * time.Hour).Format(time.RFC3339), NewDue: start.Add(3 * time.Hour).Format(time.RFC3339), DryRun: preview}
					old := disk(t, s)
					var out domain.RescheduleResult
					out, err = s.RescheduleTask(ctx, r)
					if preview {
						if !reflect.DeepEqual(before, s.Snapshot()) || !bytes.Equal(old, disk(t, s)) {
							t.Fatal("preview mutated state")
						}
					} else if err == nil {
						if scope == domain.ScopeSingleOccurrence {
							if get(t, s.Snapshot(), out.ExceptionTaskID).RepeatTaskID != series.ID {
								t.Fatal("lost detached instance")
							}
						} else if get(t, s.Snapshot(), series.ID).StartUnix != start.Add(2*time.Hour).Unix() {
							t.Fatal("series update lost")
						}
					}
				case 10, 11, 12, 13:
					id := []string{"mock-vocab", "mock-filter", missing.ID, "mock-release"}[op-10]
					bad := get(t, before, id)
					old := disk(t, s)
					calls := b.occCalls
					_, err = s.RescheduleTask(ctx, domain.RescheduleRequest{TaskID: id, ProjectID: bad.ProjectID, Scope: domain.ScopeSingleOccurrence, Occurrence: clock.Format(time.RFC3339), NewDue: clock.Add(time.Hour).Format(time.RFC3339), DryRun: rng.Intn(2) == 0})
					if err == nil || b.occCalls != calls || !reflect.DeepEqual(before, s.Snapshot()) || !bytes.Equal(old, disk(t, s)) {
						t.Fatal("core failed to reject unsupported cycle", id)
					}
					err = nil
				case 14:
					r := domain.RescheduleRequest{TaskID: "mock-note", ProjectID: get(t, before, "mock-note").ProjectID, Scope: domain.ScopeWholeSeries, NewDue: clock.Format(time.RFC3339), DryRun: true}
					old := disk(t, s)
					_, err = s.RescheduleTask(ctx, r)
					if !reflect.DeepEqual(before, s.Snapshot()) || !bytes.Equal(old, disk(t, s)) {
						t.Fatal("whole-series preview mutated state")
					}
				}
				if err != nil {
					t.Fatalf("operation %d: %v", op, err)
				}
				after := s.Snapshot()
				if after.PendingWrites != 0 || after.Syncing {
					t.Fatal("unfinished transition", op)
				}
				truth, err := b.SyncAll(ctx)
				if err != nil || !reflect.DeepEqual(truth.Tasks, after.Tasks) || !reflect.DeepEqual(truth.Projects, after.Projects) {
					t.Fatalf("operation %d diverged from backend", op)
				}
			}
			restart, err := NewService(mock.New(clock), store)
			if err != nil {
				t.Fatal(err)
			}
			loaded, final := restart.Snapshot(), s.Snapshot()
			if !bytes.Equal(serialized(t, loaded.Tasks), serialized(t, final.Tasks)) || !reflect.DeepEqual(loaded.Projects, final.Projects) || loaded.InboxID != final.InboxID || loaded.Checkpoint != final.Checkpoint || !loaded.SyncedAt.Equal(final.SyncedAt) || restart.Settings() != settings || loaded.PendingWrites != 0 {
				t.Fatal("restart lost cached data/preferences")
			}
			if bytes.Contains(disk(t, s), []byte(sentinel)) {
				t.Fatal("diagnostic persisted")
			}
		})
	}
}

type blocking struct {
	domain.Backend
	entered, proceed chan struct{}
	writes           atomic.Int32
}

func (b *blocking) CreateTask(ctx context.Context, r domain.CreateTaskRequest) (domain.Task, error) {
	b.writes.Add(1)
	close(b.entered)
	select {
	case <-ctx.Done():
		return domain.Task{}, ctx.Err()
	case <-b.proceed:
		return domain.Task{}, diagnostic()
	}
}

func TestPendingWritesCancellationAndFailure(t *testing.T) {
	b := &blocking{Backend: mock.New(clock), entered: make(chan struct{}), proceed: make(chan struct{})}
	_, s := createService(t, b)
	if _, err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := s.Snapshot()
	old := disk(t, s)
	first := make(chan error, 1)
	go func() { _, err := s.CreateTask(t.Context(), domain.CreateTaskRequest{}); first <- err }()
	<-b.entered
	ctx, cancel := context.WithCancel(t.Context())
	second := make(chan error, 1)
	go func() { second <- s.DeleteTask(ctx, "mock-note", "inbox-mock") }()
	limit := time.Now().Add(time.Second * 5)
	for s.Snapshot().PendingWrites != 2 {
		if time.Now().After(limit) {
			t.Fatal("snapshot blocked or count incorrect")
		}
		runtime.Gosched()
	}
	cancel()
	if err := <-second; !errors.Is(err, context.Canceled) || s.Snapshot().PendingWrites != 1 {
		t.Fatal(err)
	}
	close(b.proceed)
	if err := <-first; err == nil || strings.Contains(err.Error(), sentinel) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, s.Snapshot()) || !bytes.Equal(old, disk(t, s)) || b.writes.Load() != 1 {
		t.Fatal("failed writes changed state")
	}
}

func TestCachePreferenceAcrossSessions(t *testing.T) {
	ctx := t.Context()
	b := mock.New(clock)
	store, s := createService(t, b)
	before, err := s.Refresh(ctx)
	if err != nil || len(before.Tasks) == 0 {
		t.Fatal(err)
	}
	settings := s.Settings()
	settings.OfflineCache = false
	if err = s.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	after := s.Snapshot()
	if !after.CacheDisabled || !reflect.DeepEqual(before.Tasks, after.Tasks) {
		t.Fatal("disabling cache lost the active view")
	}
	if _, err := os.Stat(filepath.Join(store.dir, "cache.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("plaintext cache retained", err)
	}
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.dir, "cache.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refresh recreated disabled cache", err)
	}
	if err := os.WriteFile(filepath.Join(store.dir, "cache.json"), []byte("unreadable"), 0600); err != nil {
		t.Fatal(err)
	}
	restart, err := NewService(b, store)
	if err != nil || !restart.Snapshot().CacheDisabled || len(restart.Snapshot().Tasks) != 0 {
		t.Fatal("restart consumed disabled cache", err)
	}
	if err := restart.ClearCache(ctx); err != nil {
		t.Fatal(err)
	}
	settings.OfflineCache = true
	if err := restart.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if snap, err := restart.Refresh(ctx); err != nil || snap.CacheDisabled || len(disk(t, restart)) == 0 {
		t.Fatal("failed to reenable disk cache", err)
	}
}

func TestSessionCacheOverride(t *testing.T) {
	store, s := createService(t, mock.New(clock))
	oldSettings := []byte(`{"appearance":"dark"}`)
	settingsPath := filepath.Join(store.dir, "settings.json")
	if err := os.WriteFile(settingsPath, oldSettings, 0600); err != nil {
		t.Fatal(err)
	}
	oldCache := []byte("unreadable")
	if err := os.WriteFile(filepath.Join(store.dir, "cache.json"), oldCache, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := NewServiceWithOptions(s.backend, store, ServiceOptions{DisableCache: true})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Settings().OfflineCache || !s.Snapshot().CacheDisabled || len(s.Snapshot().Tasks) != 0 {
		t.Fatal("session override lost")
	}
	if snap, err := s.Refresh(t.Context()); err != nil || len(snap.Tasks) == 0 || !bytes.Equal(disk(t, s), oldCache) {
		t.Fatal("override did not isolate disk cache", err)
	}
	if raw, err := os.ReadFile(settingsPath); err != nil || !bytes.Equal(raw, oldSettings) {
		t.Fatal("override rewrote preferences", err)
	}
	if err := s.SaveSettings(t.Context(), s.Settings()); err != nil || !s.Snapshot().CacheDisabled {
		t.Fatal("saved preference bypassed override", err)
	}
}

func TestClearCacheRemovesOnlyPersistedViews(t *testing.T) {
	ctx := t.Context()
	b := mock.New(clock)
	store, online := createService(t, b)
	if _, err := online.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	offline, err := NewService(b, store)
	if err != nil || !offline.Snapshot().Offline {
		t.Fatal(err)
	}
	for _, s := range []*Service{offline, online} {
		before := s.Snapshot()
		if err := s.ClearCache(ctx); err != nil || !reflect.DeepEqual(before, s.Snapshot()) {
			t.Fatal("clear changed current in-memory view", err)
		}
	}
	empty, err := NewService(b, store)
	if err != nil || len(empty.Snapshot().Tasks) != 0 {
		t.Fatal("cleared cache survived restart", err)
	}
}

type healthBackend struct {
	domain.Backend
	health domain.BackendHealth
	err    error
}

func (b *healthBackend) Mode() string { return b.health.Mode }

func (b *healthBackend) Doctor(context.Context) (domain.BackendHealth, error) { return b.health, b.err }

func TestIdentityWriteGuard(t *testing.T) {
	for _, h := range []domain.BackendHealth{
		{Mode: "dida-cli", CookiePresent: true, MCPPresent: true},
		{Mode: "dida-cli", CookiePresent: true, OpenAPIPresent: true},
	} {
		b := &healthBackend{Backend: mock.New(clock), health: h}
		b.health.Hint = "现有提示"
		_, s := createService(t, b)
		ctx := t.Context()
		h, err := s.CheckHealth(ctx)
		if err != nil || !strings.Contains(h.Hint, "现有提示") || !strings.Contains(h.Hint, "dida account verify --json") || h != s.Snapshot().Health {
			t.Fatal(h, err)
		}
		before, err := s.Refresh(ctx)
		if err != nil {
			t.Fatal(err)
		}
		r := domain.RescheduleRequest{TaskID: "mock-note", ProjectID: "inbox-mock", Scope: domain.ScopeWholeSeries, NewDue: clock.Format(time.RFC3339), DryRun: true}
		if _, err := s.RescheduleTask(ctx, r); err != nil {
			t.Fatal("read-only preview blocked", err)
		}
		b.err = errors.New("doctor unavailable")
		if _, err := s.CheckHealth(ctx); err == nil {
			t.Fatal("lost doctor failure")
		}
		req := domain.CreateTaskRequest{ProjectID: "proj-life", Title: "test"}
		if _, err := s.CreateTask(ctx, req); err == nil || !strings.Contains(err.Error(), "dida account verify --json") {
			t.Fatal("unverified write allowed", err)
		}
		after, err := b.SyncAll(ctx)
		if err != nil || before.Checkpoint != after.Checkpoint || len(before.Tasks) != len(after.Tasks) {
			t.Fatal("unverified write reached backend", err)
		}
		b.err = nil
		b.health.IdentityMatch = true
		if h, err := s.CheckHealth(ctx); err != nil || h.Hint != "现有提示" {
			t.Fatal(h, err)
		}
		if _, err := s.CreateTask(ctx, req); err != nil {
			t.Fatal("verified write blocked", err)
		}
	}
}

func TestIdentityGuardBlocksFirstWriteBeforeExplicitDoctor(t *testing.T) {
	ctx := t.Context()
	// Case 1: unverified multi-channel identity blocks write even when CheckHealth was never called.
	b := &healthBackend{
		Backend: mock.New(clock),
		health:  domain.BackendHealth{Mode: "dida-cli", CookiePresent: true, OpenAPIPresent: true, IdentityMatch: false},
	}
	_, s := createService(t, b)
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTask(ctx, domain.CreateTaskRequest{ProjectID: "proj-life", Title: "should-block"}); err == nil || !strings.Contains(err.Error(), "dida account verify --json") {
		t.Fatalf("expected first write blocked by lazy identity check, got %v", err)
	}

	// Case 2: first doctor failure also blocks real writes rather than failing open.
	b2 := &healthBackend{
		Backend: mock.New(clock),
		health:  domain.BackendHealth{Mode: "dida-cli"},
		err:     errors.New("doctor timeout"),
	}
	_, s2 := createService(t, b2)
	if _, err := s2.CreateTask(ctx, domain.CreateTaskRequest{ProjectID: "proj-life", Title: "should-block-on-err"}); err == nil {
		t.Fatal("expected first write blocked when doctor fails")
	}
}

type keyedBackend struct {
	domain.Backend
	mode string
	key  string
}

func (k *keyedBackend) Mode() string     { return k.mode }
func (k *keyedBackend) CacheKey() string { return k.key }

func TestCachePartitionedByAccountKeyAndSplitWidthPreservesPrivacy(t *testing.T) {
	ctx := t.Context()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bA := &keyedBackend{Backend: mock.New(clock), mode: "dida-cli", key: "dida-cli:acctA"}
	svcA, err := NewService(bA, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcA.Refresh(ctx); err != nil {
		t.Fatal(err)
	}

	// Account B sharing the same --data dir must NOT see Account A's cached tasks.
	bB := &keyedBackend{Backend: mock.New(clock), mode: "dida-cli", key: "dida-cli:acctB"}
	svcB, err := NewService(bB, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(svcB.Snapshot().Tasks) != 0 {
		t.Fatalf("account B leaked %d cached tasks from account A", len(svcB.Snapshot().Tasks))
	}

	// SaveSplitWidth must never overwrite OfflineCache=false.
	prefs := svcA.Settings()
	prefs.OfflineCache = false
	if err := svcA.SaveSettings(ctx, prefs); err != nil {
		t.Fatal(err)
	}
	if err := svcA.SaveSplitWidth(ctx, 512); err != nil {
		t.Fatal(err)
	}
	if svcA.Settings().OfflineCache || svcA.Settings().SplitListWidth != 512 {
		t.Fatalf("SaveSplitWidth clobbered privacy setting: %+v", svcA.Settings())
	}
}

type rotatingSyncBackend struct {
	domain.Backend
	results []domain.SyncResult
	idx     int
}

func (r *rotatingSyncBackend) SyncAll(context.Context) (domain.SyncResult, error) {
	res := r.results[min(r.idx, len(r.results)-1)]
	r.idx++
	return res, nil
}

func TestSyncDoesNotCarryOverPreviousInboxAcrossUnverifiedSyncsAndRespectsOldCache(t *testing.T) {
	ctx := t.Context()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. Account A syncs with InboxID="in-acctA"; later sync (e.g. after switching to Account B)
	// omits InboxID -> must NOT leak Account A's InboxID into Account B's snapshot.
	rb := &rotatingSyncBackend{
		Backend: mock.New(clock),
		results: []domain.SyncResult{
			{
				InboxID:    "in-acctA",
				Checkpoint: 1,
				Projects:   []domain.Project{{ID: "proj-a", Name: "A项目"}},
				Tasks:      []domain.Task{{ID: "t-a", ProjectID: "in-acctA", Title: "A收件箱任务"}},
				SyncedAt:   clock,
			},
			{
				InboxID:    "", // Account B sync omitted InboxID
				Checkpoint: 2,
				Projects:   []domain.Project{{ID: "proj-b", Name: "B工作"}},
				Tasks:      []domain.Task{{ID: "t-b", ProjectID: "proj-b", Title: "B工作任务"}},
				SyncedAt:   clock.Add(time.Minute),
			},
		},
	}
	svc, err := NewService(rb, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	snap, err := svc.Refresh(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.InboxID != "" {
		t.Fatalf("stale previous InboxID leaked into subsequent sync without InboxID: got %q", snap.InboxID)
	}
	inboxTasks := domain.FilterTasks(snap.Tasks, domain.FilterQuery{View: domain.ViewInbox, InboxID: snap.InboxID, Now: clock})
	_, inboxCount, _, allCount, perProj := domain.ViewCounts(snap.Tasks, snap.InboxID, 7, clock)
	if len(inboxTasks) != 0 || inboxCount != 0 || allCount != 1 || perProj["proj-b"] != 1 {
		t.Fatalf("unexpected counts/tasks after missing InboxID: tasks=%v inboxCount=%d all=%d perProj=%v", inboxTasks, inboxCount, allCount, perProj)
	}

	// 2. Old cache.json with empty InboxID and ordinary named project -> stays empty (does not leak all projects).
	oldStore, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := oldStore.saveCache("mock", domain.SyncResult{
		InboxID:    "",
		Checkpoint: 5,
		Projects:   []domain.Project{{ID: "proj-work", Name: "工作"}},
		Tasks:      []domain.Task{{ID: "t-work", ProjectID: "proj-work", Title: "旧缓存工作任务"}},
		SyncedAt:   clock,
	}); err != nil {
		t.Fatal(err)
	}
	oldSvc, err := NewService(mock.New(clock), oldStore)
	if err != nil {
		t.Fatal(err)
	}
	oldSnap := oldSvc.Snapshot()
	if oldSnap.InboxID != "" {
		t.Fatalf("expected empty InboxID for old cache without inbox, got %q", oldSnap.InboxID)
	}
	if got := domain.FilterTasks(oldSnap.Tasks, domain.FilterQuery{View: domain.ViewInbox, InboxID: oldSnap.InboxID, Now: clock}); len(got) != 0 {
		t.Fatalf("old cache leaked tasks into ViewInbox: %+v", got)
	}
	if all := domain.FilterTasks(oldSnap.Tasks, domain.FilterQuery{View: domain.ViewAll, InboxID: oldSnap.InboxID, Now: clock}); len(all) != 1 {
		t.Fatalf("old cache lost ViewAll tasks: %+v", all)
	}

	// 3. Old cache.json with empty InboxID but unique Project.Inbox=true -> recovers InboxID on startup.
	flaggedStore, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := flaggedStore.saveCache("mock", domain.SyncResult{
		InboxID:    "",
		Checkpoint: 6,
		Projects:   []domain.Project{{ID: "in-legacy", Name: "收件箱", Inbox: true}, {ID: "proj-work", Name: "工作"}},
		Tasks:      []domain.Task{{ID: "t-in", ProjectID: "in-legacy", Title: "旧缓存收件箱任务"}, {ID: "t-work", ProjectID: "proj-work", Title: "旧缓存工作任务"}},
		SyncedAt:   clock,
	}); err != nil {
		t.Fatal(err)
	}
	flaggedSvc, err := NewService(mock.New(clock), flaggedStore)
	if err != nil {
		t.Fatal(err)
	}
	if flaggedSvc.Snapshot().InboxID != "in-legacy" {
		t.Fatalf("expected flagged inbox recovered from old cache, got %q", flaggedSvc.Snapshot().InboxID)
	}
}
