package initcmd

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spl33t/srvx/srvx-go/commands/setup-windows-access"
	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func Index(ctx context.Context, call cli.Invocation) error {
	a, dir := call.Terminal, call.Dir
	fmt.Fprintln(a.Out, "Папка проекта:", dir)
	path := filepath.Join(dir, project.Filename)
	if platform.IsFile(path) {
		approved, err := a.Confirm("srvx.toml уже существует. Перезаписать?", false)
		if err != nil {
			return err
		}
		if !approved {
			return project.EnsurePasswordFile(dir, a.Err)
		}
	}
	cfg := project.Defaults(dir)
	p, err := tailscale.Choose(ctx, a)
	if err != nil {
		return err
	}
	if p.OS != "" {
		cfg.Server, cfg.ServerOS, cfg.Tailscale = p.Address(), p.OS, true
	}
	if cfg.Server == "" {
		cfg.Server, err = a.Prompt("IP / hostname сервера", "")
		if err != nil {
			return err
		}
		flavor, err := a.Prompt("Тип сервера [1] Linux [2] Windows", "1")
		if err != nil {
			return err
		}
		cfg.ServerOS = "linux"
		if flavor == "2" || strings.EqualFold(flavor, "windows") {
			cfg.ServerOS = "windows"
		}
	}
	cfg.Server, err = project.ParseServer(cfg.Server)
	if err != nil {
		return err
	}
	if cfg.IsWindows() {
		cfg.Sudo = false
	} else {
		raw, err := a.Prompt("SSH порт", fmt.Sprint(project.DefaultPort))
		if err != nil {
			return err
		}
		cfg.Port, err = project.ParsePort(raw)
		if err != nil {
			return err
		}
		cfg.User, err = a.Prompt("SSH пользователь", "")
		if err != nil {
			return err
		}
		if !project.ValidLogin(cfg.User) {
			return fmt.Errorf("укажите допустимого SSH-пользователя")
		}
		cfg.Sudo, err = a.Confirm("Использовать sudo для Linux-команд?", cfg.Sudo)
		if err != nil {
			return err
		}
	}
	if cfg.Tailscale {
		banner, err := sshcmd.Banner(ctx, cfg)
		if err != nil {
			fmt.Fprintln(a.Out, "[!] OpenSSH не обнаружен:", err)
		} else {
			fmt.Fprintln(a.Out, "Приветствие SSH:", banner)
		}
	}
	if err := project.Initialize(cfg, a.Err); err != nil {
		return err
	}
	fmt.Fprintln(a.Out, "[OK] Создан:", path)
	if cfg.IsWindows() && cfg.Tailscale {
		approved, err := a.Confirm("Настроить Tailscale, RDP и SSH на сервере сейчас?", false)
		if err != nil {
			return err
		}
		if approved {
			ready, err := project.Load(dir, a.Err)
			if err != nil {
				return err
			}
			if err := setupwindowsaccess.ImportReport(&ready, a.Err); err != nil {
				return err
			}
			if err := tailscale.CheckConfigured(ctx, ready, a.Err); err != nil {
				return err
			}
			if err := setupwindowsaccess.Configure(ctx, a, ready); err != nil {
				fmt.Fprintln(a.Out, "[!] srvx.toml создан, но настройка доступа ещё не завершена.")
				return cli.Code(1)
			}
		}
	}
	if cfg.IsWindows() {
		fmt.Fprintln(a.Out, "Для подключения: srvx rdp")
	} else {
		fmt.Fprintln(a.Out, "Путь к приватному ключу:", filepath.Join(dir, "my_key"))
		fmt.Fprintln(a.Out, "Для подключения: srvx ssh, srvx code или srvx menu")
	}
	return nil
}
