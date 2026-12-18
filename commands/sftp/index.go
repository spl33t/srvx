package sftp

import (
	"context"
	"fmt"
	"os"
	"runtime"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/commands/winscp"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

func Index(ctx context.Context, call cli.Invocation) error {
	if runtime.GOOS == "windows" {
		return winscp.Index(ctx, call)
	}
	cfg, password, err := sshcmd.SFTP(ctx, call.Config, call.Terminal.Err)
	if err != nil {
		return err
	}
	program, err := platform.FindProgram("filezilla", "/Applications/FileZilla.app/Contents/MacOS/filezilla")
	if err != nil {
		return fmt.Errorf("для графического SFTP установите FileZilla: %w", err)
	}
	configDir, err := os.MkdirTemp("", "srvx-filezilla-")
	if err != nil {
		return err
	}
	if err := filezillaProfile(configDir, cfg, password); err != nil {
		_ = os.RemoveAll(configDir)
		return err
	}
	return platform.LaunchPrivate(program, configDir, []string{"XDG_CONFIG_HOME=" + configDir, "HOME=" + configDir}, "--site", "0/srvx")
}
