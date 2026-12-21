package vscode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

const defaultNewline = "\r\n"

func findVSCode() (string, error) {
	return platform.FindProgram("Code.exe", platform.ProgramFiles("Microsoft VS Code", "Code.exe")...)
}

func codeCLI(ctx context.Context, program string, args ...string) *exec.Cmd {
	// The installed wrapper knows the active version's CLI path, including
	// installations that keep resources under a version-specific directory.
	// Expand the path from an environment variable so percent signs in it
	// are not interpreted as cmd.exe variable references.
	wrapper := filepath.Join(filepath.Dir(program), "bin", "code.cmd")
	line := `cmd.exe /d /v:off /s /c ""%SRVX_VSCODE_CLI%" ` + strings.Join(args, " ") + `"`
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line, HideWindow: true}
	cmd.Env = append(os.Environ(), "SRVX_VSCODE_CLI="+wrapper)
	return cmd
}
