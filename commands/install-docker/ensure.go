package installdocker

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

//go:embed files/check.sh
var checker string

// Ensure checks Docker and Compose and offers installation when unavailable.
// It reuses the caller's authenticated SSH connection for checking and installing.
func Ensure(ctx context.Context, a *cli.IO, cfg project.Config, auth sshcmd.Auth) error {
	return ensure(ctx, a, cfg, auth, actions{
		withAuth: func(_ context.Context, _ project.Config, _ project.Passwords, run func(sshcmd.Auth) error) error {
			return run(auth)
		},
		run: sshcmd.Run, clean: sshcmd.Clean,
	})
}

func ensure(ctx context.Context, a *cli.IO, cfg project.Config, auth sshcmd.Auth, ops actions) error {
	if cfg.IsWindows() {
		return errors.New("проверка Docker для серверных команд поддерживает только Linux")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	shell, input, err := sshcmd.RootCommand(cfg, cfg.Passwords, "bash -c "+sshcmd.Quote(strings.ReplaceAll(checker, "\r\n", "\n")))
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[*] Проверяем Docker Engine и Compose на сервере...")
	var output strings.Builder
	probe, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = ops.run(probe, a.Err, cfg, auth, shell, strings.NewReader(input), &output)
	cancel()
	if err != nil {
		return fmt.Errorf("не удалось проверить Docker на сервере: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	state := strings.TrimSpace(output.String())
	switch state {
	case "ready":
		fmt.Fprintln(a.Err, "[OK] Docker Engine и Compose работают.")
		return nil
	case "missing-docker auto", "missing-docker manual":
		fmt.Fprintln(a.Err, "[!] На сервере не найдена команда Docker.")
	case "missing-compose auto", "missing-compose manual":
		fmt.Fprintln(a.Err, "[!] На сервере недоступен Docker Compose.")
	default:
		return errors.New("сервер вернул неизвестный результат проверки Docker; установка не выполнялась")
	}
	if strings.HasSuffix(state, " manual") {
		return errors.New("автоустановка Docker поддерживается на Ubuntu/Debian; установите Docker Engine и Compose вручную и повторите команду")
	}
	fmt.Fprintln(a.Err, "[*] Можно установить отдельно: srvx install-docker, затем повторить исходную команду.")
	fmt.Fprintln(a.Err, "[*] Автоустановка добавит Docker Engine, Compose и Buildx и включит автозапуск Docker на этом сервере.")
	approved, err := a.Confirm("Установить Docker Engine и Compose на сервер автоматически и продолжить?", false)
	if err != nil {
		return fmt.Errorf("не получено подтверждение установки Docker: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !approved {
		return errors.New("установка Docker отменена; выполните srvx install-docker и повторите исходную команду")
	}
	return install(ctx, a, cfg, ops)
}
