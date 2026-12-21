package installdocker

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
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
	run      sshcmd.RunCommand
	clean    sshcmd.CleanCommand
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
	remote, err := sshcmd.NewInstaller(cfg, "Docker", nil)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "[*] Устанавливаем Docker Engine, Compose и Buildx на %s...\n", cfg.Server)
	err = ops.withAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
		body := strings.ReplaceAll(installer, "\r\n", "\n")
		return remote.Execute(ctx, a.Err, auth, strings.NewReader(body), ops.run, ops.clean)
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[OK] Docker Engine, Compose и Buildx готовы; автозапуск включён.")
	return nil
}
