package core

import (
	"bytes"
	"context"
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
