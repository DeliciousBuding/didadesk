package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

func TestSelectBackend(t *testing.T) {
	defaults := domain.DefaultSettings()

	if b := selectBackend(true, false, "", "", defaults); b.Mode() != "mock" {
		t.Fatalf("expected mock mode, got %q", b.Mode())
	}
	if b := selectBackend(false, true, "dida", "", defaults); b.Mode() != "dida-cli" {
		t.Fatalf("expected dida-cli mode, got %q", b.Mode())
	}
	mockPref := defaults
	mockPref.BackendMode = "mock"
	if b := selectBackend(false, false, "", "", mockPref); b.Mode() != "mock" {
		t.Fatalf("expected mock mode from settings, got %q", b.Mode())
	}
	// Explicit --didacli overrides saved mock preference.
	if b := selectBackend(false, true, "", "", mockPref); b.Mode() != "dida-cli" {
		t.Fatalf("expected --didacli override, got %q", b.Mode())
	}
}

func TestMain(m *testing.M) {
	// Act as a synthetic CLI that reports which configuration directory it received.
	if slices.Equal(os.Args[1:], []string{"doctor", "--json"}) {
		if err := json.NewEncoder(os.Stdout).Encode(map[string]any{
			"ok": true, "command": "doctor", "data": map[string]string{"version": os.Getenv("DIDA_CONFIG_DIR")},
		}); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestBackendConfigDirectoryPrecedence(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	settings := domain.DefaultSettings()
	settings.DidaConfigDir = t.TempDir()
	flagDir := t.TempDir()
	t.Setenv("DIDA_CONFIG_DIR", t.TempDir())
	for override, want := range map[string]string{"": settings.DidaConfigDir, flagDir: flagDir} {
		b := selectBackend(false, true, exe, override, settings)
		h, err := b.Doctor(t.Context())
		if err != nil || h.Version != want {
			t.Fatal("wrong config directory passed to synthetic CLI", err)
		}
	}
}

func TestScreenshotRequiresExplicitMockBeforeStartup(t *testing.T) {
	if i := slices.Index(os.Args, "--"); i >= 0 {
		os.Args = append([]string{os.Args[0]}, os.Args[i+1:]...)
		main()
		return
	}
	for _, flags := range [][]string{nil, {"--didacli"}} {
		data := filepath.Join(t.TempDir(), "unused")
		args := []string{"-test.run=^TestScreenshotRequiresExplicitMockBeforeStartup$", "--", "--data", data, "--screenshot", filepath.Join(data, "screen.png")}
		cmd := exec.CommandContext(t.Context(), os.Args[0], append(args, flags...)...)
		output, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "--screenshot 需要显式指定 --mock") {
			t.Fatalf("flags %v: %s, %v", flags, output, err)
		}
		if _, err := os.Stat(data); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("started app before checking screenshot mode", err)
		}
	}
}
