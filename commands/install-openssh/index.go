package installopenssh

import (
	"context"
	"errors"
	"fmt"

	"github.com/spl33t/srvx/srvx-go/commands/setup-windows-access"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Index(ctx context.Context, call cli.Invocation) error {
	term, cfg := call.Terminal, call.Config
	if !cfg.IsWindows() {
		return errors.New("эта команда требует Windows-сервер")
	}
	const mode = "OpenSSHOnly"
	if _, err := setupwindowsaccess.SetupWinRM(ctx, term, cfg, mode); err == nil {
		fmt.Fprintln(term.Out, "OpenSSH настроен. Укажите user в srvx.toml для SSH-команд.")
		return nil
	} else {
		fmt.Fprintln(term.Err, "WinRM:", err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return setupwindowsaccess.PrepareRDP(ctx, term, cfg, mode, cfg.Server)
}
