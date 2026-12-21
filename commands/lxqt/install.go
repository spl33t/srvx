package lxqt

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

//go:embed files/install.sh
var installerTemplate string

func installDesktop(ctx context.Context, a *cli.IO, cfg project.Config) error {
	return install(ctx, a, cfg, installerActions{
		secret: a.Secret, withAuth: sshcmd.WithAuth, run: sshcmd.Run, clean: sshcmd.Clean,
	})
}

type installerActions struct {
	secret   func(string) (string, error)
	withAuth func(context.Context, project.Config, project.Passwords, func(sshcmd.Auth) error) error
	run      sshcmd.RunCommand
	clean    sshcmd.CleanCommand
}

func install(ctx context.Context, a *cli.IO, cfg project.Config, actions installerActions) error {
	if cfg.IsWindows() {
		return errors.New("установка LXQt требует Linux-сервер")
	}
	if err := project.RequireSSH(cfg); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p := cfg.Passwords
	remote, err := sshcmd.NewInstaller(cfg, "LXQt", nil)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "\nУстановка LXQt + TigerVNC + noVNC HTTPS на Ubuntu\nСервер: %s\nПользователь рабочего стола: %s\n", cfg.Server, cfg.User)
	vnc, err := confirmPassword(actions.secret, "VNC (ровно 8 символов ASCII без пробелов)", 8, 8)
	if err != nil {
		return err
	}
	https, err := confirmPassword(actions.secret, "HTTPS (12–128 символов ASCII без пробелов)", 12, 128)
	if err != nil {
		return err
	}
	body := installerScript(cfg.User, vnc, https)
	err = actions.withAuth(ctx, cfg, p, func(auth sshcmd.Auth) error {
		return remote.Execute(ctx, a.Err, auth, strings.NewReader(body), actions.run, actions.clean)
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[OK] LXQt + TigerVNC + noVNC HTTPS установлен.")
	return nil
}

func installerScript(user, vnc, https string) string {
	body := strings.ReplaceAll(installerTemplate, "\r\n", "\n")
	body = strings.NewReplacer("__VNC_PASSWORD_B64__", base64.StdEncoding.EncodeToString([]byte(vnc)),
		"__HTTPS_PASSWORD_B64__", base64.StdEncoding.EncodeToString([]byte(https))).Replace(body)
	return "export DESKTOP_USER=" + sshcmd.Quote(user) + "\n" + body
}

func confirmPassword(secret func(string) (string, error), label string, min, max int) (string, error) {
	password, err := secret("Новый пароль " + label)
	if err != nil {
		return "", err
	}
	confirm, err := secret("Повторите пароль " + label)
	if err != nil {
		return "", err
	}
	if confirm != password {
		return "", fmt.Errorf("пароли %s не совпадают", label)
	}
	if len(password) < min || len(password) > max || strings.ContainsFunc(password, func(ch rune) bool { return ch < 0x21 || ch > 0x7e }) {
		return "", fmt.Errorf("пароль должен соответствовать формату %s", label)
	}
	return password, nil
}
