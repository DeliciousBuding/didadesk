package didacli

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func command(ctx context.Context, path string, args []string) (*exec.Cmd, error) {
	if !strings.EqualFold(filepath.Ext(path), ".cmd") {
		return exec.CommandContext(ctx, path, args...), nil
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// cmd.exe /s strips the outer quote pair. Quote every forwarded argument,
	// and reject characters batch expansion cannot preserve as literal text.
	words := append([]string{path}, args...)
	for i, value := range words {
		if strings.ContainsAny(value, "\"%!\r\n\x00") {
			return nil, errors.New("此参数需要使用 dida.exe")
		}
		words[i] = `"` + value + `"`
	}
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c "` + strings.Join(words, " ") + `"`}
	return cmd, nil
}
