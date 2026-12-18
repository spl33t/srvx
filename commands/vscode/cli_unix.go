//go:build !windows

package vscode

import (
	"context"
	"os/exec"
)

func codeCLI(ctx context.Context, program string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, program, args...)
}
