package setupwindowsaccess

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func Index(ctx context.Context, call cli.Invocation) error {
	return Configure(ctx, call.Terminal, call.Config)
}

func Configure(ctx context.Context, term *cli.IO, cfg project.Config) error {
	if !cfg.IsWindows() {
		return errors.New("эта команда требует Windows-сервер")
	}
	if !cfg.Tailscale {
		return errors.New("setup-windows-access требует TAILSCALE=1")
	}
	node, err := tailscale.Check(ctx, cfg.Server)
	if err != nil {
		return err
	}
	address := cmp.Or(node.IPv4(), cfg.Server)
	fmt.Fprintln(term.Err, "[*] Проверяем доступность OpenSSH на Windows-сервере...")
	banner, bannerErr := sshcmd.Banner(ctx, cfg)
	if bannerErr != nil {
		fmt.Fprintln(term.Err, "[!] Проверка OpenSSH не удалась. Попробуем WinRM:", bannerErr)
	} else if !strings.Contains(strings.ToLower(banner), "openssh") {
		fmt.Fprintln(term.Err, "[*] Сервис не определён как OpenSSH. Попробуем WinRM.")
	}
	if strings.Contains(strings.ToLower(banner), "openssh") {
		login := cfg.User
		if login == "" {
			var err error
			login, err = term.Prompt("SSH пользователь (Enter для WinRM/RDP)", "")
			if err != nil {
				return err
			}
		}
		if project.ValidSSHSetupUser(login) {
			dir, err := os.MkdirTemp("", "srvx-setup-ssh-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			file, err := platform.WriteTemp(dir, "setup.ps1", setupScript)
			if err != nil {
				return err
			}
			remote := cfg
			remote.User = login
			if err := sshcmd.WindowsScript(ctx, term.Err, remote, cfg.Passwords, file, []string{"-RequireElevated"}, term.Out); err == nil {
				return SaveUser(cfg, login)
			}
			fmt.Fprintln(term.Err, "Автоматическая настройка по SSH не завершилась. Проверяем WinRM.")
		} else {
			fmt.Fprintln(term.Err, "[*] Пользователь SSH не задан или не подходит для настройки. Переходим к WinRM/RDP.")
		}
	}
	const mode = "Full"
	login, err := SetupWinRM(ctx, term, cfg, mode)
	if err == nil {
		return SaveUser(cfg, login)
	}
	fmt.Fprintln(term.Err, "WinRM:", err)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return PrepareRDP(ctx, term, cfg, mode, address)
}
