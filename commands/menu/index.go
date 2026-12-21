package menu

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func Index(ctx context.Context, call cli.Invocation) error {
	selected, err := selectCommand(call.Terminal, call.Dir, call.Config, call.ClientOS, call.Entries)
	if err != nil || selected == "" {
		return err
	}
	return call.Dispatch(ctx, []string{selected})
}

func selectCommand(a *cli.IO, dir string, cfg project.Config, clientOS string, list []cli.Command) (string, error) {
	serverOS := cmp.Or(cfg.ServerOS, "linux")
	fmt.Fprintln(a.Out, "srvx — меню действий")
	fmt.Fprintln(a.Out, "Проект:", dir)
	if cfg.Server == "" {
		fmt.Fprintln(a.Out, "[!] Конфигурация проекта недоступна — команды подключения скрыты.")
	}
	var shown []cli.Command
	for _, entry := range list {
		if entry.Hidden || !entry.SupportsClient(clientOS) || !entry.SupportsServer(serverOS) ||
			(entry.Project == cli.RequiredProject && cfg.Server == "") || (entry.NeedsSSHUser && cfg.IsWindows() && cfg.User == "") {
			continue
		}
		shown = append(shown, entry)
		fmt.Fprintf(a.Out, "  [%d] %s\n", len(shown), entry.Label)
	}
	fmt.Fprintln(a.Out, "  [h] Все команды и алиасы")
	fmt.Fprintln(a.Out, "  [0] Выход")
	for {
		raw, err := a.Prompt("Выберите действие", "0")
		if err == io.EOF || raw == "0" {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		choice := strings.ToLower(raw)
		if choice == "h" || choice == "help" || cli.IsHelp(choice) {
			cli.WriteHelp(a.Out, list)
			continue
		}
		i, err := strconv.Atoi(raw)
		if err != nil || i < 1 || i > len(shown) {
			return "", errors.New("недопустимый пункт меню")
		}
		return shown[i-1].ID, nil
	}
}
