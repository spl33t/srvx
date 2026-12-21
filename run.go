package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spl33t/srvx/srvx-go/commands/setup-windows-access"
	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func run(ctx context.Context, term *cli.IO, dir string, args []string) error {
	list, err := cli.List(handlers)
	if err != nil {
		return err
	}
	selected, args, err := cli.ParseProject(args, list)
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
				call.Name = entry.ID
				return execute(ctx, call, entry, nil)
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
	entry, ok := cli.Find(call.Entries, name)
	if !ok {
		return fmt.Errorf("неизвестная команда %q. Список: srvx help", args[0])
	}
	call.Name = name
	return execute(ctx, call, entry, args[1:])
}

func execute(ctx context.Context, call cli.Invocation, entry cli.Command, args []string) error {
	if entry.RequestsHelp(args) {
		return entry.WriteHelp(call.Terminal.Out)
	}
	if !entry.SupportsClient(call.ClientOS) {
		return fmt.Errorf("команда %q недоступна на %s. Поддерживаемые платформы — %s", entry.ID, call.ClientOS, strings.Join(entry.ClientNames(), ", "))
	}
	prepared, err := entry.Prepare(args)
	if err != nil {
		return fmt.Errorf("%s: %w. Справка: srvx %s --help", entry.ID, err, entry.ID)
	}
	return call.Terminal.Action(ctx, entry.Label, func() error {
		if prepared.Project == cli.NoProject {
			return prepared.Run(ctx, call)
		}
		return executeWithProject(ctx, call, entry, prepared)
	})
}

func executeWithProject(ctx context.Context, call cli.Invocation, entry cli.Command, prepared cli.Prepared) error {
	cfg, err := project.Load(call.Dir, call.Terminal.Err)
	if err != nil && prepared.Project == cli.OptionalProject {
		fmt.Fprintln(call.Terminal.Err, "[!] Конфигурация проекта недоступна:", err)
		return prepared.Run(ctx, call)
	}
	if errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(call.Terminal.Err, "[!] В этой папке ещё нет srvx.toml. Запускаем инициализацию.")
		init, ok := handlers["init"]
		if !ok {
			return fmt.Errorf("команда init недоступна")
		}
		setup := call
		setup.Name = "init"
		initializer, prepareErr := init.Prepare(nil)
		if prepareErr != nil {
			return prepareErr
		}
		if err := initializer.Run(ctx, setup); err != nil {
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
	if prepared.Project == cli.RequiredProject {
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
	return prepared.Run(ctx, call)
}
