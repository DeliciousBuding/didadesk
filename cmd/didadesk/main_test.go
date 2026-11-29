package main

import (
	"testing"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

func TestSelectBackend(t *testing.T) {
	defaults := domain.DefaultSettings()

	if b := selectBackend(true, false, "", defaults); b.Mode() != "mock" {
		t.Fatalf("expected mock mode, got %q", b.Mode())
	}
	if b := selectBackend(false, true, "dida", defaults); b.Mode() != "dida-cli" {
		t.Fatalf("expected dida-cli mode, got %q", b.Mode())
	}
	mockPref := defaults
	mockPref.BackendMode = "mock"
	if b := selectBackend(false, false, "", mockPref); b.Mode() != "mock" {
		t.Fatalf("expected mock mode from settings, got %q", b.Mode())
	}
	// Explicit --didacli overrides saved mock preference.
	if b := selectBackend(false, true, "", mockPref); b.Mode() != "dida-cli" {
		t.Fatalf("expected --didacli override, got %q", b.Mode())
	}
}
