package lxqt

import (
	"context"
	"errors"
	"fmt"
	"net"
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

func forceInstallation(name string, args Args) bool {
	return args.Install || slices.Contains(installAliases, strings.ToLower(name))
}

func Index(ctx context.Context, call cli.Invocation, args Args) error {
	a, cfg := call.Terminal, call.Config
	forceInstall := forceInstallation(call.Name, args)
	return openDesktop(ctx, a, cfg, desktopActions{
		services: checkServices, port: checkPort, install: installDesktop, browser: platform.OpenBrowser,
	}, forceInstall)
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
		fmt.Fprintln(a.Err, "[OK] Установка завершена.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	address := "https://" + net.JoinHostPort(cfg.Server, "6080") + "/vnc.html"
	fmt.Fprintf(a.Out, "URL: %s\nHTTPS login: %s\n", address, cfg.LXQtUser)
	fmt.Fprintln(a.Err, "[*] Открываем noVNC в браузере...")
	if err := actions.browser(address); err != nil {
		return fmt.Errorf("не удалось открыть браузер; откройте %s вручную: %w", address, err)
	}
	fmt.Fprintln(a.Err, "[OK] Адрес передан браузеру.")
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
