package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

type refreshFlight struct {
	done chan struct{}
	err  error
}

type ServiceOptions struct {
	DisableCache bool
}

type identityState int

const (
	identityUnknown identityState = iota
	identityAllowed
	identityBlocked
)

type cacheKeyProvider interface {
	CacheKey() string
}

type Service struct {
	backend domain.Backend
	store   *Store
	opts    ServiceOptions
	// gate serializes backend mutations, sync and disk writes. mu only protects
	// short-lived in-memory operations and is never held across external I/O.
	gate     chan struct{}
	mu       sync.RWMutex
	snap     domain.Snapshot
	settings domain.Settings
	flight   *refreshFlight
	identity identityState // gate-protected; dida-cli writes require verified identityAllowed
}

var _ AppService = (*Service)(nil)

func clean(err error) error {
	if err == nil {
		return nil
	}
	if err == context.Canceled || err == context.DeadlineExceeded {
		return err
	}
	return errors.New(domain.RedactSecrets(err.Error()))
}

func (s *Service) cacheKey() string {
	if provider, ok := s.backend.(cacheKeyProvider); ok {
		if k := strings.TrimSpace(provider.CacheKey()); k != "" {
			return k
		}
	}
	return s.backend.Mode()
}

func NewService(b domain.Backend, store *Store) (*Service, error) {
	return NewServiceWithOptions(b, store, ServiceOptions{})
}

func NewServiceWithOptions(b domain.Backend, store *Store, opts ServiceOptions) (*Service, error) {
	if b == nil || store == nil {
		return nil, errors.New("缺少后端或存储")
	}
	settings, err := store.LoadSettings()
	if err != nil {
		return nil, err
	}
	s := &Service{backend: b, store: store, opts: opts, settings: settings, gate: make(chan struct{}, 1)}
	if b.Mode() != "dida-cli" {
		s.identity = identityAllowed
	}
	s.snap.BackendMode = b.Mode()
	s.snap.BackendLabel = b.Label()
	s.snap.SessionNoCache = opts.DisableCache
	s.snap.CacheDisabled = opts.DisableCache || !settings.OfflineCache
	if s.snap.CacheDisabled {
		return s, nil
	}
	cache, err := store.cache()
	if err != nil {
		return nil, err
	}
	if r, ok := cache[s.cacheKey()]; ok {
		domain.NormalizeSyncInbox(&r)
		s.setSync(r)
		s.snap.Offline = true
	}
	return s, nil
}

func (s *Service) setSync(r domain.SyncResult) {
	s.snap.Tasks = r.Tasks
	s.snap.Projects = r.Projects
	s.snap.InboxID = r.InboxID
	s.snap.Checkpoint = r.Checkpoint
	s.snap.SyncedAt = r.SyncedAt
}

func (s *Service) Snapshot() domain.Snapshot {
	s.mu.RLock()
	v := s.snap
	s.mu.RUnlock()
	v.Projects = slices.Clone(v.Projects)
	v.Tasks = cloneTasks(v.Tasks)
	return v
}

func cloneTasks(tasks []domain.Task) []domain.Task {
	out := slices.Clone(tasks)
	for i := range out {
		t := &out[i]
		t.Items = slices.Clone(t.Items)
		t.Tags = slices.Clone(t.Tags)
		t.ExDate = slices.Clone(t.ExDate)
	}
	return out
}

func (s *Service) Settings() domain.Settings { s.mu.RLock(); defer s.mu.RUnlock(); return s.settings }

func (s *Service) DataDir() string { return s.store.dir }

func (s *Service) enter(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case s.gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			s.leave()
			return err
		}
		return nil
	}
}

func (s *Service) leave() { <-s.gate }

func (s *Service) SaveSettings(ctx context.Context, next domain.Settings) error {
	if err := s.enter(ctx); err != nil {
		return err
	}
	defer s.leave()
	if !domain.ValidAppearance(next.Appearance) || next.UpcomingDays < 1 {
		return errors.New("外观或近期天数无效")
	}
	if s.settings.OfflineCache && !next.OfflineCache {
		if err := s.store.ClearCache(); err != nil {
			return err
		}
	}
	if err := s.store.write("settings.json", next); err != nil {
		return err
	}
	s.mu.Lock()
	s.settings = next
	s.snap.SessionNoCache = s.opts.DisableCache
	s.snap.CacheDisabled = s.opts.DisableCache || !next.OfflineCache
	s.mu.Unlock()
	return nil
}

// SaveSplitWidth updates only SplitListWidth under gate so dragging the divider
// can never overwrite concurrent privacy/settings changes.
func (s *Service) SaveSplitWidth(ctx context.Context, width float32) error {
	if width < 280 {
		return nil
	}
	if err := s.enter(ctx); err != nil {
		return err
	}
	defer s.leave()
	s.mu.RLock()
	next := s.settings
	s.mu.RUnlock()
	if next.SplitListWidth == width {
		return nil
	}
	next.SplitListWidth = width
	if err := s.store.write("settings.json", next); err != nil {
		return err
	}
	s.mu.Lock()
	s.settings = next
	s.mu.Unlock()
	return nil
}

// ClearCache removes only the persisted syncs. The current session keeps its view.
func (s *Service) ClearCache(ctx context.Context) error {
	if err := s.enter(ctx); err != nil {
		return err
	}
	defer s.leave()
	return s.store.ClearCache()
}

const verifyIdentityHint = "检测到多通道账号未校验一致，请先运行 dida account verify --json"

func (s *Service) checkHealthLocked(ctx context.Context) (domain.BackendHealth, error) {
	h, err := s.backend.Doctor(ctx)
	err = clean(err)
	h.Hint = domain.RedactSecrets(h.Hint)
	h.Message = domain.RedactSecrets(h.Message)
	if err != nil {
		h.Ready = false
		h.Message = err.Error()
	} else if s.backend.Mode() == "dida-cli" && h.CookiePresent && (h.OpenAPIPresent || h.MCPPresent) && !h.IdentityMatch {
		s.identity = identityBlocked
	} else {
		s.identity = identityAllowed
	}
	if s.identity == identityBlocked {
		h.Hint = strings.TrimSpace(h.Hint + " " + verifyIdentityHint)
	}
	s.mu.Lock()
	s.snap.Health = h
	s.mu.Unlock()
	return h, err
}

func (s *Service) CheckHealth(ctx context.Context) (domain.BackendHealth, error) {
	if err := s.enter(ctx); err != nil {
		return domain.BackendHealth{}, err
	}
	defer s.leave()
	return s.checkHealthLocked(ctx)
}

// syncLocked runs with gate held. A failed refresh changes status only.
func (s *Service) syncLocked(ctx context.Context) error {
	s.mu.Lock()
	s.snap.Syncing = true
	s.mu.Unlock()
	r, err := s.backend.SyncAll(ctx)
	err = clean(err)
	var diskErr error
	if err == nil {
		// Publish owned, immutable slices even if a backend reuses its buffers.
		r.Projects = slices.Clone(r.Projects)
		r.Tasks = cloneTasks(r.Tasks)
		domain.NormalizeSyncInbox(&r)
		if !s.snap.CacheDisabled {
			diskErr = s.store.saveCache(s.cacheKey(), r)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snap.Syncing = false
	s.snap.Offline = err != nil
	if err != nil {
		s.snap.LastError = err.Error()
		return err
	}
	s.setSync(r)
	s.snap.LastError = ""
	if diskErr != nil {
		s.snap.LastError = diskErr.Error()
	}
	return diskErr
}

func (s *Service) Refresh(ctx context.Context) (domain.Snapshot, error) {
	s.mu.Lock()
	if f := s.flight; f != nil {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return s.Snapshot(), ctx.Err()
		case <-f.done:
			return s.Snapshot(), f.err
		}
	}
	f := &refreshFlight{done: make(chan struct{})}
	s.flight = f
	s.mu.Unlock()
	err := s.enter(ctx)
	if err == nil {
		err = s.syncLocked(ctx)
		s.leave()
	}
	s.mu.Lock()
	f.err = err
	s.flight = nil
	close(f.done)
	s.mu.Unlock()
	return s.Snapshot(), err
}

func (s *Service) write(ctx context.Context, preview bool, change func() error) error {
	if !preview {
		s.mu.Lock()
		s.snap.PendingWrites++
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.snap.PendingWrites--
			s.mu.Unlock()
		}()
	}
	if err := s.enter(ctx); err != nil {
		return err
	}
	defer s.leave()
	if !preview {
		if s.identity == identityUnknown {
			if _, err := s.checkHealthLocked(ctx); err != nil {
				return fmt.Errorf("写入前账号状态校验失败：%w", err)
			}
		}
		if s.identity == identityBlocked {
			return errors.New(verifyIdentityHint)
		}
	}
	if err := change(); err != nil {
		return clean(err)
	}
	if preview {
		return nil
	}
	if err := s.syncLocked(ctx); err != nil {
		return fmt.Errorf("变更已提交，刷新或保存本地快照失败：%w", err)
	}
	return nil
}

func (s *Service) CreateTask(ctx context.Context, r domain.CreateTaskRequest) (domain.Task, error) {
	var t domain.Task
	err := s.write(ctx, false, func() error {
		var err error
		t, err = s.backend.CreateTask(ctx, r)
		return err
	})
	return t, err
}

func (s *Service) UpdateTask(ctx context.Context, r domain.UpdateTaskRequest) error {
	return s.write(ctx, false, func() error { return s.backend.UpdateTask(ctx, r) })
}

func (s *Service) RescheduleTask(ctx context.Context, r domain.RescheduleRequest) (domain.RescheduleResult, error) {
	var out domain.RescheduleResult
	err := s.write(ctx, r.DryRun, func() error {
		if strings.TrimSpace(r.NewStart) == "" && strings.TrimSpace(r.NewDue) == "" {
			return errors.New("请提供新的开始或截止时间")
		}
		switch r.Scope {
		case domain.ScopeSingleOccurrence:
			if strings.TrimSpace(r.Occurrence) == "" {
				return errors.New("缺少目标周期")
			}
			if err := s.checkOccurrence(r); err != nil {
				return err
			}
		case domain.ScopeWholeSeries:
		default:
			return errors.New("未知的改期范围")
		}
		var e error
		out, e = s.backend.RescheduleTask(ctx, r)
		return e
	})
	return out, err
}

func (s *Service) checkOccurrence(r domain.RescheduleRequest) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.snap.Tasks {
		if t.ID == r.TaskID && t.ProjectID == r.ProjectID && t.IsActive() {
			cap := domain.EvaluateSingleOccurrenceCapability(t)
			if !cap.Supported {
				return errors.New(cap.Reason)
			}
			return nil
		}
	}
	return errors.New("快照中找不到可编辑的目标任务")
}

func (s *Service) CompleteTask(ctx context.Context, id, pid string) error {
	return s.write(ctx, false, func() error { return s.backend.CompleteTask(ctx, id, pid) })
}

func (s *Service) DeleteTask(ctx context.Context, id, pid string) error {
	return s.write(ctx, false, func() error { return s.backend.DeleteTask(ctx, id, pid) })
}

func (s *Service) MoveTask(ctx context.Context, id, from, to string) error {
	return s.write(ctx, false, func() error { return s.backend.MoveTask(ctx, id, from, to) })
}
