package sshcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/term"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

const Help = `srvx ssh
srvx ssh --exec "команда"
srvx ssh --run-file script.ps1 [--require-elevated|--check-only]

Встроенный SSH/SFTP: внешние ssh и scp не требуются.
Авторизация: SSH-ключ, затем пароль из password.txt или скрытый ввод.
Linux: auto_sudo=true включает sudo; при отказе интерактивная сессия остаётся обычной.
Windows: --exec выполняется в оболочке сервера, --run-file передаёт и удаляет PowerShell-сценарий.`

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg, args := call.Terminal, call.Config, call.Args
	ctx = WithTerminal(ctx, a)
	p := cfg.Passwords
	if len(args) > 0 && strings.EqualFold(args[0], "--run-file") {
		if !cfg.IsWindows() || len(args) < 2 || !platform.IsFile(args[1]) {
			return errors.New("--run-file требует файл .ps1 и Windows-сервер")
		}
		path, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		if user := os.Getenv("SRVX_SETUP_SSH_USER"); user != "" {
			if !project.ValidLogin(user) {
				return errors.New("некорректный SRVX_SETUP_SSH_USER")
			}
			cfg.User = user
		}
		var scriptArgs []string
		for _, option := range args[2:] {
			switch strings.ToLower(option) {
			case "--require-elevated":
				scriptArgs = append(scriptArgs, "-RequireElevated")
			case "--check-only":
				scriptArgs = append(scriptArgs, "-CheckOnly")
			default:
				return fmt.Errorf("неизвестный параметр --run-file: %s", option)
			}
		}
		return WindowsScript(ctx, a.Err, cfg, p, path, scriptArgs, a.Out)
	}
	command := ""
	if len(args) > 0 {
		var err error
		command, err = cli.ExecCommand("ssh", args)
		if err != nil {
			return err
		}
	}
	return Session(ctx, a, cfg, p, command, a.Out)
}

func HelpRequested(args []string) bool {
	return cli.HelpFirst(args)
}

func Session(ctx context.Context, a *cli.IO, cfg project.Config, p project.Passwords, command string, out io.Writer) error {
	ctx = WithTerminal(ctx, a)
	return WithAuth(ctx, cfg, p, func(auth Auth) error {
		if command != "" {
			input := io.Reader(a.In)
			if term.IsTerminal(int(a.In.Fd())) {
				reader, err := terminalInput(a.In)
				if err != nil {
					return err
				}
				defer reader.Close()
				input = reader
			}
			remote := command
			if !cfg.IsWindows() {
				remote = "bash -c " + Quote(command)
				if cfg.Sudo && cfg.User != "root" {
					fmt.Fprintln(a.Err, "[*] auto_sudo включён: выполняем команду через sudo.")
					var prefix string
					var err error
					remote, prefix, err = RootCommand(cfg, p, remote)
					if err != nil {
						return err
					}
					if prefix != "" {
						input = io.MultiReader(strings.NewReader(prefix), input)
					}
				}
			}
			return Run(ctx, a.Err, cfg, auth, remote, input, out)
		}
		remote := ""
		prefix := ""
		if !cfg.IsWindows() && cfg.Sudo && cfg.User != "root" {
			fmt.Fprintln(a.Err, "[*] Проверяем доступ к sudo...")
			check := "sudo -n -- true"
			if p.Sudo != "" {
				fmt.Fprintln(a.Err, "[*] Для sudo используем сохранённый пароль.")
				check = "sudo -S -k -p '' -- true"
				prefix = p.Sudo + "\n"
			} else {
				fmt.Fprintln(a.Err, "[*] Сохранённый пароль sudo не задан. Проверяем вход без пароля (NOPASSWD).")
			}
			var diagnostics strings.Builder
			err := Run(ctx, &diagnostics, cfg, auth, check, strings.NewReader(prefix), io.Discard)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				var exit *RemoteError
				if !errors.As(err, &exit) {
					return err
				}
				fmt.Fprintln(a.Err, "[!] Не удалось выполнить sudo. Открываем обычную сессию.")
				prefix = ""
			} else {
				fmt.Fprintln(a.Err, "[OK] sudo доступен. Открываем сессию root.")
				sudo := "sudo -n"
				if prefix != "" {
					sudo = "sudo -S -k -p ''"
				}
				remote = sudo + " -i -- bash -c " + Quote("stty echo 2>/dev/null || true; exec bash -l")
			}
		} else if cfg.IsWindows() {
			fmt.Fprintln(a.Err, "[*] Сервер Windows: sudo не используется.")
		} else if cfg.User == "root" {
			fmt.Fprintln(a.Err, "[*] Подключение от root: sudo не требуется.")
		} else {
			fmt.Fprintln(a.Err, "[*] auto_sudo отключён в конфиге. Открываем сессию обычного пользователя.")
		}
		fmt.Fprintln(a.Err, "[*] Открываем SSH-терминал...")
		err := runShell(ctx, a, cfg, auth, remote, prefix, out)
		if err == nil {
			fmt.Fprintln(a.Err, "[OK] SSH-сеанс завершён.")
		}
		return err
	})
}

func runShell(ctx context.Context, a *cli.IO, cfg project.Config, auth Auth, command, prefix string, out io.Writer) error {
	session, err := NewSession(ctx, cfg, auth)
	if err != nil {
		return err
	}
	defer session.Close()
	resume := a.PauseFeedback()
	defer resume()
	input := io.Reader(a.In)
	if prefix != "" {
		input = io.MultiReader(strings.NewReader(prefix), a.In)
	}
	session.Stdout, session.Stderr = out, a.Err
	if term.IsTerminal(int(a.In.Fd())) {
		width, height, err := term.GetSize(int(a.In.Fd()))
		if err != nil {
			width, height = 80, 24
		}
		name := os.Getenv("TERM")
		if name == "" {
			name = "xterm-256color"
		}
		echo := uint32(1)
		if prefix != "" {
			echo = 0
		}
		if err := session.RequestPty(name, height, width, ssh.TerminalModes{ssh.ECHO: echo, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400}); err != nil {
			return err
		}
		state, err := term.MakeRaw(int(a.In.Fd()))
		if err != nil {
			return err
		}
		defer term.Restore(int(a.In.Fd()), state)
		reader, err := terminalInput(a.In)
		if err != nil {
			return err
		}
		defer reader.Close()
		input = reader
		if prefix != "" {
			input = io.MultiReader(strings.NewReader(prefix), reader)
		}
		restoreOutput := prepareOutput(out)
		defer restoreOutput()
		resizeCtx, stop := context.WithCancel(ctx)
		defer stop()
		go watchResize(resizeCtx, a.In, session)
	}
	session.Stdin = input
	stop := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer stop()
	if command == "" {
		err = session.Shell()
	} else {
		err = session.Start(command)
	}
	if err == nil {
		err = session.Wait()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return Result(err)
}

func SFTP(ctx context.Context, cfg project.Config, errs io.Writer) (project.Config, string, error) {
	if err := project.RequireSSH(cfg); err != nil {
		return project.Config{}, "", err
	}
	if !KeyWorks(ctx, cfg, "exit", io.Discard) {
		fmt.Fprintln(errs, "[*] Вход по ключу для SFTP недоступен. Клиент будет использовать пароль.")
		cfg.Key = ""
	}
	return cfg, cfg.Passwords.SSH, nil
}
