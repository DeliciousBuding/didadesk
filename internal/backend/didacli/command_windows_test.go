package didacli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCmdShimEcho(t *testing.T) {
	if os.Getenv("DIDADESK_ECHO_ARGV") != "1" {
		return
	}
	i := slices.Index(os.Args, "--")
	if i < 0 {
		os.Exit(3)
	}
	_ = json.NewEncoder(os.Stdout).Encode(os.Args[i+1:])
	os.Exit(0)
}

func TestRealWindowsCmdShim(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test shim.cmd")
	if err = os.WriteFile(path, []byte("@echo off\r\n@\"%DIDADESK_TEST_EXE%\" -test.run=^TestCmdShimEcho$ -- %*\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DIDADESK_TEST_EXE", exe)
	t.Setenv("DIDADESK_ECHO_ARGV", "1")
	args := []string{"task", "create", "--title", "A & B (C) | D", "--json"}
	raw, err := runCommand(t.Context(), path, args...)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err = json.Unmarshal(raw, &got); err != nil || !slices.Equal(got, args) {
		t.Fatal(string(raw), err)
	}
	if _, err = command(context.Background(), path, []string{"%PATH%"}); err == nil {
		t.Fatal("unsafe batch expansion accepted")
	}
}
