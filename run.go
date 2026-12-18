package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spl33t/srvx/srvx-go/commands/setup-windows-access"
	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func run(ctx context.Context, term *cli.IO, dir string, args []string) error {
	selected, args, err := cli.ParseProject(args)
	if err != nil {
		return err
	}
	if selected != "" {
		dir = selected
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("путь к проекту: %w", err)
	}
	ctx = sshcmd.WithTerminal(ctx, term)
	if len(args) == 1 && args[0] == "__wait-report" {
		return setupwindowsaccess.WaitReport(ctx, dir, term.Err)
	}
	list, err := cli.List(slices.Sorted(maps.Keys(handlers)))
	if err != nil {
		return err
	}
	call := cli.Invocation{Terminal: term, Dir: dir, ClientOS: runtime.GOOS, Entries: list}
	call.Dispatch = func(ctx context.Context, args []string) error {
		return dispatch(ctx, call, args)
	}
	return call.Dispatch(ctx, args)
}

func dispatch(ctx context.Context, call cli.Invocation, args []string) error {
	if len(args) == 0 {
		for _, entry := range call.Entries {
			if entry.Default {
				return execute(ctx, call, entry)
			}
		}
		cli.WriteHelp(call.Terminal.Out, call.Entries)
		return nil
	}
	name := strings.ToLower(args[0])
	if name == "help" || cli.IsHelp(name) {
		cli.WriteHelp(call.Terminal.Out, call.Entries)
		return nil
	}
	for _, entry := range call.Entries {
		if strings.EqualFold(name, entry.ID) || slices.ContainsFunc(entry.Aliases, func(alias string) bool {
			return strings.EqualFold(name, alias)
		}) {
			call.Name = name
			call.Args = args[1:]
			return execute(ctx, call, entry)
		}
	}
	return fmt.Errorf("неизвестная команда %q. Список: srvx help", args[0])
}

func execute(ctx context.Context, call cli.Invocation, entry cli.Entry) error {
	handler := handlers[entry.ID]
	if handled, err := handler.HandleHelp(call, entry); handled {
		return err
	}
	if !entry.SupportsClient(call.ClientOS) {
		return fmt.Errorf("команда %q недоступна на %s. Поддерживаемые платформы — %s", entry.ID, call.ClientOS, strings.Join(entry.Platforms, ", "))
	}
	independent := handler.WithoutConfig != nil && handler.WithoutConfig(call.Args)
	if !independent {
		return call.Terminal.Action(ctx, entry.Label, func() error {
			return executeHandler(ctx, call, entry, handler)
		})
	}
	return handler.Run(ctx, call)
}

func executeHandler(ctx context.Context, call cli.Invocation, entry cli.Entry, handler cli.Handler) error {
	if !entry.NeedsConfig && !entry.OptionalConfig {
		return handler.Run(ctx, call)
	}
	cfg, err := project.Load(call.Dir, call.Terminal.Err)
	if err != nil && entry.OptionalConfig {
		fmt.Fprintln(call.Terminal.Err, "[!] Конфигурация проекта недоступна:", err)
		return handler.Run(ctx, call)
	}
	if errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(call.Terminal.Err, "[!] В этой папке ещё нет srvx.toml. Запускаем инициализацию.")
		init, ok := handlers["init"]
		if !ok {
			return fmt.Errorf("команда init недоступна")
		}
		setup := call
		setup.Args = nil
		if err := init.Run(ctx, setup); err != nil {
			return err
		}
		cfg, err = project.Load(call.Dir, call.Terminal.Err)
	}
	if err != nil {
		return err
	}
	if !entry.SupportsServer(cfg.ServerOS) {
		return fmt.Errorf("команда %q недоступна для сервера %s", entry.ID, cfg.ServerOS)
	}
	if !entry.OptionalConfig {
		if cfg.Tailscale {
			if err := setupwindowsaccess.ImportReport(&cfg, call.Terminal.Err); err != nil {
				return err
			}
		}
		if err := tailscale.CheckConfigured(ctx, cfg, call.Terminal.Err); err != nil {
			return err
		}
	}
	call.Config = cfg
	return handler.Run(ctx, call)
}
