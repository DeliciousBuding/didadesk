//go:build !windows

package didacli

import (
	"context"
	"os/exec"
)

func command(ctx context.Context, path string, args []string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, path, args...), nil
}
