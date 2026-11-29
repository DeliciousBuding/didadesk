package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateChannelPolicyAndFailClosedPortableGuard(t *testing.T) {
	if selfUpdateExecutableSupported("didadesk-0.1.0-alpha.1-windows-amd64.exe", "windows") {
		t.Fatal("version-named standalone Windows exe must use manual updates instead of self-update")
	}
	if !selfUpdateExecutableSupported("DidaDesk.exe", "windows") {
		t.Fatal("official DidaDesk.exe must support signed self-update")
	}
	if !selfUpdateExecutableSupported("didadesk", "linux") {
		t.Fatal("Linux binary should support signed update when enabled")
	}

	for ver, want := range map[string]string{
		"0.1.0-alpha.1": "preview",
		"1.0.0-rc.1":    "preview",
		"1.0.0":         "stable",
		"1.0.0+meta":    "stable",
	} {
		if got := updateChannelForVersion(ver); got != want {
			t.Fatalf("updateChannelForVersion(%q) = %q, want %q", ver, got, want)
		}
	}

	path := filepath.Join(t.TempDir(), "update-channel.json")
	if ch, err := loadUpdateChannel(path); err != nil || ch != defaultUpdateChannel() {
		t.Fatalf("missing file fallback: ch=%q err=%v", ch, err)
	}
	for _, ch := range []string{"preview", "stable"} {
		if err := saveUpdateChannel(path, ch); err != nil {
			t.Fatal(err)
		}
		if got, err := loadUpdateChannel(path); err != nil || got != ch {
			t.Fatalf("roundtrip ch=%q got=%q err=%v", ch, got, err)
		}
	}
	if err := saveUpdateChannel(path, "nightly"); err == nil {
		t.Fatal("invalid update channel should be rejected")
	}
	if err := os.WriteFile(path, []byte(`{"channel":"nightly"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ch, err := loadUpdateChannel(path); err == nil || ch != defaultUpdateChannel() {
		t.Fatalf("corrupted channel should fail closed to default: ch=%q err=%v", ch, err)
	}
}
