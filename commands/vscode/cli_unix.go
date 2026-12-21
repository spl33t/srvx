//go:build !windows

package vscode

import (
	"context"
	"os/exec"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

const defaultNewline = "\n"

func findVSCode() (string, error) {
	return platform.FindProgram("code", "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code")
}

func codeCLI(ctx context.Context, program string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, program, args...)
}
