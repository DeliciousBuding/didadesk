package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/backend/mock"
	"github.com/DeliciousBuding/didadesk/internal/domain"
)

func TestInstanceAcrossProcessExit(t *testing.T) {
	if dir := os.Getenv("DIDADESK_TEST_LOCK"); dir != "" {
		f, err := AcquireInstance(dir)
		busy := os.Getenv("DIDADESK_EXPECT_LOCK_BUSY") == "1"
		if (err != nil) != busy {
			os.Exit(2)
		}
		runtime.KeepAlive(f)
		os.Exit(0)
	}
	dir := t.TempDir()
	f, err := AcquireInstance(dir)
	if err != nil {
		t.Fatal(err)
	}
	run := func(expectBusy string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestInstanceAcrossProcessExit$")
		cmd.Env = append(os.Environ(), "DIDADESK_TEST_LOCK="+dir, "DIDADESK_EXPECT_LOCK_BUSY="+expectBusy)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	run("1")
	other, err := AcquireInstance(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	run("0")
	f, err = AcquireInstance(dir)
	if err != nil {
		t.Fatal("lock left after subprocess exit", err)
	}
	defer f.Close()
}

func TestPrivateAtomicFilesAndDiskFailure(t *testing.T) {
	b := mock.New(clock)
	store, s := createService(t, b)
	if _, err := s.CheckHealth(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	settings := s.Settings()
	settings.Appearance = "dark"
	if err := s.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cache.json", "settings.json"} {
		info, err := os.Stat(filepath.Join(store.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal(name, info.Mode())
		}
	}
	var cached map[string]domain.SyncResult
	dec := json.NewDecoder(bytes.NewReader(disk(t, s)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cached); err != nil || len(cached) != 1 || len(cached["mock"].Tasks) == 0 {
		t.Fatal("expected only the normalized mock sync payload", err)
	}
	if err := os.Remove(filepath.Join(store.dir, "settings.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(store.dir, "settings.json"), 0700); err != nil {
		t.Fatal(err)
	}
	bad := settings
	bad.Appearance = "light"
	if err := s.SaveSettings(t.Context(), bad); err == nil || s.Settings() != settings {
		t.Fatal("failed atomic replace changed settings")
	}
	temp, err := filepath.Glob(filepath.Join(store.dir, ".didadesk-*"))
	if err != nil || len(temp) > 0 {
		t.Fatal("temporary file leak", temp, err)
	}
	before := s.Snapshot()
	if err := os.WriteFile(filepath.Join(store.dir, "cache.json"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTask(t.Context(), domain.CreateTaskRequest{Title: "已提交", ProjectID: "proj-life"})
	after := s.Snapshot()
	if err == nil || !strings.Contains(err.Error(), "已提交") || task.ID == "" || len(after.Tasks) != len(before.Tasks)+1 || after.Offline || after.PendingWrites != 0 || after.LastError == "" {
		t.Fatal("lost committed state or disk failure", err)
	}
	if !bytes.Equal(disk(t, s), []byte("invalid")) {
		t.Fatal("overwrote unreadable cache")
	}
}

func TestLoadOfflineCachePreference(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{`{"appearance":"dark"}`: true, `{"appearance":"dark","offlineCache":false}`: false} {
		if err := os.WriteFile(filepath.Join(store.dir, "settings.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		v, err := store.LoadSettings()
		if err != nil || v.OfflineCache != want || v.Appearance != "dark" || v.QuickCaptureKeys != "Alt+Shift+Space" {
			t.Fatal(v, err)
		}
	}
}

func TestDisableCacheRetriesFailedRemoval(t *testing.T) {
	store, s := createService(t, mock.New(clock))
	cache := filepath.Join(store.dir, "cache.json")
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	obstacle := filepath.Join(cache, "occupied")
	if err := os.WriteFile(obstacle, nil, 0600); err != nil {
		t.Fatal(err)
	}
	next := s.Settings()
	next.OfflineCache = false
	if err := s.SaveSettings(t.Context(), next); err == nil || s.Snapshot().CacheDisabled || !s.Settings().OfflineCache {
		t.Fatal("reported success before old cache could be removed", err)
	}
	if err := os.Remove(obstacle); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSettings(t.Context(), next); err != nil || !s.Snapshot().CacheDisabled {
		t.Fatal("retry did not finish disabling cache", err)
	}
}

type heldSync struct {
	domain.Backend
	started, release chan struct{}
	calls            atomic.Int32
}

func (b *heldSync) SyncAll(ctx context.Context) (domain.SyncResult, error) {
	if b.calls.Add(1) == 1 {
		close(b.started)
	}
	select {
	case <-b.release:
		return b.Backend.SyncAll(ctx)
	case <-ctx.Done():
		return domain.SyncResult{}, ctx.Err()
	}
}

type observedContext struct {
	context.Context
	once   sync.Once
	joined chan struct{}
}

func TestClearCacheWaitsForActiveRefresh(t *testing.T) {
	b := &heldSync{Backend: mock.New(clock), started: make(chan struct{}), release: make(chan struct{})}
	store, s := createService(t, b)
	refreshed := make(chan error, 1)
	go func() { _, err := s.Refresh(t.Context()); refreshed <- err }()
	<-b.started
	ctx := &observedContext{Context: t.Context(), joined: make(chan struct{})}
	cleared := make(chan error, 1)
	go func() { cleared <- s.ClearCache(ctx) }()
	select {
	case <-ctx.joined:
	case <-cleared:
		close(b.release)
		t.Fatal("clear overtook refresh")
	}
	close(b.release)
	if err := <-refreshed; err != nil {
		t.Fatal(err)
	}
	if err := <-cleared; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.dir, "cache.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("active refresh recreated cleared cache", err)
	}
}

func (c *observedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.joined) })
	return c.Context.Done()
}

func TestRefreshCoalescesAndWaiterCanCancel(t *testing.T) {
	b := &heldSync{Backend: mock.New(clock), started: make(chan struct{}), release: make(chan struct{})}
	_, s := createService(t, b)
	results := make(chan error, 2)
	go func() { _, err := s.Refresh(t.Context()); results <- err }()
	<-b.started
	if !s.Snapshot().Syncing {
		t.Fatal("missing sync state")
	}
	ctx := &observedContext{Context: t.Context(), joined: make(chan struct{})}
	go func() { _, err := s.Refresh(ctx); results <- err }()
	select {
	case <-ctx.joined:
	case <-time.After(5 * time.Second):
		t.Fatal("refresh waiter never joined")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Refresh(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(b.release)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if b.calls.Load() != 1 || s.Snapshot().Syncing {
		t.Fatal("refresh duplicated or left in progress")
	}
}
