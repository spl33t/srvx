package lxqt

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type desktopActions struct {
	services func(context.Context, project.Config) (serviceStatus, error)
	port     func(context.Context, project.Config) error
	install  func(context.Context, *cli.IO, project.Config) error
	browser  func(string) error
}

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg := call.Terminal, call.Config
	forceInstall, err := desktopOptions(call.Name, call.Args)
	if err != nil {
		return err
	}
	return openDesktop(ctx, a, cfg, desktopActions{
		services: checkServices, port: checkPort, install: installDesktop, browser: openBrowser,
	}, forceInstall)
}

const Help = `Использование: srvx lxqt [--install]

Без параметров проверяет LXQt/noVNC и открывает рабочий стол в браузере.
Если рабочий стол не готов, предлагает установить и открыть, открыть URL или выйти.
  --install  Установить или переустановить LXQt/noVNC и открыть рабочий стол.
  --help     Показать эту справку без загрузки проекта.

Алиас запуска: desktop.
Алиасы установки и запуска: install-lxqt, install_lxqt, installlxqt.
Установка поддерживает Ubuntu и требует root или auto_sudo=true.`

func desktopOptions(name string, args []string) (bool, error) {
	forceInstall := slices.Contains([]string{"install-lxqt", "install_lxqt", "installlxqt"}, strings.ToLower(name))
	for _, arg := range args {
		if arg != "--install" {
			return false, fmt.Errorf("неизвестный параметр LXQt %q. Справка: srvx lxqt --help", arg)
		}
		forceInstall = true
	}
	return forceInstall, nil
}

func openDesktop(ctx context.Context, a *cli.IO, cfg project.Config, actions desktopActions, forceInstall bool) error {
	if cfg.IsWindows() {
		return errors.New("LXQt/noVNC поддерживается только на Linux-сервере")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "\nLXQt / noVNC\nСервер: %s\n\n", cfg.Server)
	if !forceInstall {
		active, err := desktopReady(ctx, a, cfg, actions)
		if err != nil {
			return err
		}
		if !active {
			choice, err := chooseAction(a)
			if err != nil {
				return err
			}
			switch choice {
			case "1":
				forceInstall = true
			case "3":
				return nil
			}
		}
	}
	if forceInstall {
		if err := actions.install(ctx, a, cfg); err != nil {
			return err
		}
		fmt.Fprintln(a.Out, "[OK] Установка завершена. Открываем noVNC...")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	address := "https://" + net.JoinHostPort(cfg.Server, "6080") + "/vnc.html"
	fmt.Fprintf(a.Out, "URL: %s\nHTTPS login: %s\n", address, cfg.LXQtUser)
	if err := actions.browser(address); err != nil {
		return fmt.Errorf("не удалось открыть браузер; откройте %s вручную: %w", address, err)
	}
	return nil
}

func chooseAction(a *cli.IO) (string, error) {
	fmt.Fprintln(a.Out, "\n  [1] Установить и открыть рабочий стол\n  [2] Всё равно открыть URL в браузере\n  [3] Выход")
	for {
		choice, err := a.Prompt("Выберите [1/2/3]", "3")
		if err != nil {
			return "", err
		}
		switch choice {
		case "1", "2", "3":
			return choice, nil
		default:
			fmt.Fprintln(a.Err, "[!] Введите 1, 2 или 3.")
		}
	}
}

func openBrowser(address string) error {
	switch runtime.GOOS {
	case "windows":
		return platform.Launch(exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address))
	case "darwin":
		return platform.Launch(exec.Command("open", address))
	default:
		return platform.Launch(exec.Command("xdg-open", address))
	}
}
