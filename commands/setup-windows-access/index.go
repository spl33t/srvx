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
	if err := ctx.Err(); err != nil {
		return err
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
			fmt.Fprintln(term.Err, "[!] Автоматическая настройка по SSH не завершилась. Проверяем WinRM.")
		} else {
			fmt.Fprintln(term.Err, "[*] Пользователь SSH не задан или не подходит для настройки. Переходим к WinRM/RDP.")
		}
	}
	return configureRemote(ctx, term, cfg, "Full", address, setupWinRM, prepareRDP)
}

func InstallOpenSSH(ctx context.Context, term *cli.IO, cfg project.Config) error {
	return configureRemote(ctx, term, cfg, "OpenSSHOnly", cfg.Server, setupWinRM, prepareRDP)
}

func configureRemote(ctx context.Context, term *cli.IO, cfg project.Config, mode, address string,
	winrm func(context.Context, *cli.IO, project.Config, string) (string, error),
	rdp func(context.Context, *cli.IO, project.Config, string, string) error) error {
	if !cfg.IsWindows() {
		return errors.New("эта команда требует Windows-сервер")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintln(term.Err, "[*] Пытаемся настроить доступ через WinRM...")
	login, err := winrm(ctx, term, cfg, mode)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		fmt.Fprintln(term.Err, "[!] Настройка через WinRM не завершилась. Переходим к RDP.", err)
		return rdp(ctx, term, cfg, mode, address)
	}
	if mode == "Full" {
		if err := SaveUser(cfg, login); err != nil {
			return err
		}
		fmt.Fprintln(term.Err, "[OK] Доступ настроен, логин SSH сохранён.")
	} else {
		fmt.Fprintln(term.Err, "[OK] OpenSSH настроен. Укажите user в srvx.toml для SSH-команд.")
	}
	return nil
}
