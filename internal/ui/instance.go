package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

// ClaimInstance uses MyGo's single-instance activation forwarding keyed by the
// normalized data directory so independent profiles can run side by side.
func ClaimInstance(dataDir string) bool {
	mygo.App.SetName(instanceName(dataDir))
	claimed := mygo.App.RequestSingleInstanceLock()
	mygo.App.SetName("DidaDesk")
	return claimed
}

func instanceName(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return "DidaDesk"
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if runtime.GOOS == "windows" {
		dir = strings.ToLower(dir)
	}
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	return "DidaDesk-" + hex.EncodeToString(sum[:12])
}
