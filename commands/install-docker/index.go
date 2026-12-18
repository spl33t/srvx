package installdocker

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"strings"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

//go:embed files/install.sh
var installer string

const Help = `Использование: srvx install-docker

Устанавливает Docker Engine, Docker Compose и Buildx на сервер из srvx.toml.
Поддерживаются Ubuntu и Debian с systemd; нужен root или auto_sudo=true.
Использует официальный apt-репозиторий Docker и включает автозапуск службы.
Повторный запуск проверяет установленный Docker без обновления пакетов.
Конфликтующие пакеты требуют ручного удаления перед установкой.

  --help  Показать эту справку без загрузки проекта.`

func Index(ctx context.Context, call cli.Invocation) error {
	if len(call.Args) != 0 {
		return errors.New("использование: srvx install-docker; справка: srvx install-docker --help")
	}
	return install(ctx, call.Terminal, call.Config, actions{
		withAuth: sshcmd.WithAuth, run: sshcmd.Run, clean: sshcmd.Clean,
	})
}

type actions struct {
	withAuth func(context.Context, project.Config, project.Passwords, func(sshcmd.Auth) error) error
	run      func(context.Context, io.Writer, project.Config, sshcmd.Auth, string, io.Reader, io.Writer, ...string) error
	clean    func(io.Writer, project.Config, sshcmd.Auth, string)
}

func install(ctx context.Context, a *cli.IO, cfg project.Config, ops actions) error {
	if cfg.IsWindows() {
		return errors.New("установка Docker Engine поддерживает Linux-серверы Ubuntu и Debian")
	}
	if err := project.RequireSSH(cfg); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	name := "./.srvx-docker-" + platform.RandomID()
	shell, input, err := sshcmd.RootCommand(cfg, cfg.Passwords, "bash "+sshcmd.Quote(name))
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "[*] Устанавливаем Docker Engine, Compose и Buildx на %s...\n", cfg.Server)
	err = ops.withAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
		defer ops.clean(a.Err, cfg, auth, "rm -f -- "+sshcmd.Quote(name))
		fmt.Fprintln(a.Err, "[*] Передаём установщик Docker по SSH...")
		body := strings.ReplaceAll(installer, "\r\n", "\n")
		if err := ops.run(ctx, a.Err, cfg, auth, "umask 077; cat > "+sshcmd.Quote(name), strings.NewReader(body), io.Discard); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("не удалось передать установщик Docker: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintln(a.Err, "[*] Проверяем сервер, устанавливаем пакеты и запускаем Docker...")
		if err := ops.run(ctx, a.Err, cfg, auth, shell, strings.NewReader(input), a.Err); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("установка Docker завершилась с ошибкой: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[OK] Docker Engine, Compose и Buildx готовы; автозапуск включён.")
	return nil
}
