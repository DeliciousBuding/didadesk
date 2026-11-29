package updates

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSignedReleaseArtifactsRejectTampering(t *testing.T) {
	dir := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("synthetic signed release payload")
	archive := filepath.Join(dir, "didadesk-0.1.0-alpha.1-windows-amd64.tar.gz")
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	release := map[string]any{
		"version":   "0.1.0-alpha.1",
		"url":       "https://github.com/DeliciousBuding/didadesk/releases/download/v0.1.0-alpha.1/" + filepath.Base(archive),
		"size":      len(data),
		"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, digest[:])),
	}
	writeManifest := func() {
		raw, err := json.Marshal(release)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "update-windows-amd64.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeManifest()
	key := base64.StdEncoding.EncodeToString(pub)

	// Valid manifest + archive passes.
	if count, err := VerifyDirectory(dir, key, "0.1.0-alpha.1", "DeliciousBuding/didadesk", true); err != nil || count != 1 {
		t.Fatalf("expected valid artifact to pass: count=%d err=%v", count, err)
	}

	// Wrong GitHub repository URL rejected even if local filename matches.
	if _, err := VerifyDirectory(dir, key, "0.1.0-alpha.1", "other-owner/didadesk", true); err == nil {
		t.Fatal("mismatched repository URL was accepted")
	}

	// Tampered archive bytes rejected.
	if err := os.WriteFile(archive, []byte("tampered  signed release payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyDirectory(dir, key, "0.1.0-alpha.1", "DeliciousBuding/didadesk", true); err == nil {
		t.Fatal("tampered archive was accepted")
	}
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}

	// Wrong version rejected.
	if _, err := VerifyDirectory(dir, key, "9.9.9", "DeliciousBuding/didadesk", true); err == nil {
		t.Fatal("version mismatch manifest was accepted")
	}

	// Non-HTTPS URL rejected.
	release["url"] = "http://github.com/DeliciousBuding/didadesk/releases/download/v0.1.0-alpha.1/" + filepath.Base(archive)
	writeManifest()
	if _, err := VerifyDirectory(dir, key, "0.1.0-alpha.1", "DeliciousBuding/didadesk", true); err == nil {
		t.Fatal("non-HTTPS manifest URL was accepted")
	}

	// Wrong public key rejected.
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	release["url"] = "https://github.com/DeliciousBuding/didadesk/releases/download/v0.1.0-alpha.1/" + filepath.Base(archive)
	writeManifest()
	if _, err := VerifyDirectory(dir, base64.StdEncoding.EncodeToString(otherPub), "0.1.0-alpha.1", "DeliciousBuding/didadesk", true); err == nil {
		t.Fatal("wrong public key accepted signature")
	}
}

func TestRequiredSignedReleaseRejectsMissingManifestAndBadKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyDirectory(t.TempDir(), base64.StdEncoding.EncodeToString(pub), "", "", true); err == nil {
		t.Fatal("required signing accepted empty directory")
	}
	if _, err := VerifyDirectory(t.TempDir(), "not-base64-key", "", "", false); err == nil {
		t.Fatal("invalid base64 public key accepted")
	}
}
