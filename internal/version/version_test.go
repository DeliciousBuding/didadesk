package version

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestMyGoConfigVersionAndUpdateKeyContract is an in-package guard test ensuring
// internal/version.Version, mygo.json version, and updates.publicKey stay valid and aligned.
func TestMyGoConfigVersionAndUpdateKeyContract(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("unable to locate test file")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	raw, err := os.ReadFile(filepath.Join(root, "mygo.json"))
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg struct {
		Name    string `json:"name"`
		Slug    string `json:"slug"`
		Version string `json:"version"`
		Updates *struct {
			PublicKey string `json:"publicKey"`
			GitHub    string `json:"github"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if cfg.Version != Version {
		t.Fatalf("mygo.json version (%q) != internal/version.Version (%q)", cfg.Version, Version)
	}
	if cfg.Updates == nil || cfg.Updates.GitHub != "DeliciousBuding/didadesk" {
		t.Fatalf("mygo.json updates.github missing or wrong: %+v", cfg.Updates)
	}
	pub, err := base64.StdEncoding.DecodeString(cfg.Updates.PublicKey)
	if err != nil || len(pub) != 32 {
		t.Fatalf("mygo.json updates.publicKey must be a valid 32-byte Ed25519 base64 key (len=%d err=%v)", len(pub), err)
	}
}
