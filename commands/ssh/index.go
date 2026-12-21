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
	"github.com/spl33t/srvx/srvx-go/internal/terminal"
)

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg := call.Terminal, call.Config
	ctx = WithTerminal(ctx, a)
	p := cfg.Passwords
	if file := call.Value("--run-file"); file != "" {
		if !cfg.IsWindows() || !platform.IsFile(file) {
			return errors.New("--run-file требует файл .ps1 и Windows-сервер")
		}
		path, err := filepath.Abs(file)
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
		if call.Has("--require-elevated") {
			scriptArgs = append(scriptArgs, "-RequireElevated")
		}
		if call.Has("--check-only") {
			scriptArgs = append(scriptArgs, "-CheckOnly")
		}
		return WindowsScript(ctx, a.Err, cfg, p, path, scriptArgs, a.Out)
	}
	return Session(ctx, a, cfg, p, call.Value("--exec"), a.Out)
}

func Session(ctx context.Context, a *cli.IO, cfg project.Config, p project.Passwords, command string, out io.Writer) error {
	ctx = WithTerminal(ctx, a)
	return WithAuth(ctx, cfg, p, func(auth Auth) error {
		if command != "" {
			remote := command
			var prefix string
			if !cfg.IsWindows() {
				remote = "bash -c " + Quote(command)
				if cfg.Sudo && cfg.User != "root" {
					fmt.Fprintln(a.Err, "[*] auto_sudo включён: выполняем команду через sudo.")
					var err error
					remote, prefix, err = RootCommand(cfg, p, remote)
					if err != nil {
						return err
					}
				}
			}
			return withSessionInput(a.In, prefix, func(input io.Reader) error {
				return Run(ctx, a.Err, cfg, auth, remote, input, out)
			})
		}
		remote := ""
		prefix := ""
		if !cfg.IsWindows() && cfg.Sudo && cfg.User != "root" {
			fmt.Fprintln(a.Err, "[*] Проверяем доступ к sudo...")
			sudo, input := sudoCommand(p, true)
			prefix = input
			if prefix != "" {
				fmt.Fprintln(a.Err, "[*] Для sudo используем сохранённый пароль.")
			} else {
				fmt.Fprintln(a.Err, "[*] Сохранённый пароль sudo не задан. Проверяем вход без пароля (NOPASSWD).")
			}
			err := Run(ctx, io.Discard, cfg, auth, sudo+" -- true", strings.NewReader(prefix), io.Discard)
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

// Both interactive shells and --exec borrow stdin. Only terminal reads need
// cancellation, and they must stop before the caller restores terminal modes.
func withSessionInput(in *os.File, prefix string, run func(io.Reader) error) error {
	var input io.Reader = in
	if term.IsTerminal(int(in.Fd())) {
		reader, err := terminal.Stream(in)
		if err != nil {
			return fmt.Errorf("подготовить ввод с терминала: %w", err)
		}
		defer reader.Close()
		input = reader
	}
	if prefix != "" {
		input = io.MultiReader(strings.NewReader(prefix), input)
	}
	return run(input)
}

func runShell(ctx context.Context, a *cli.IO, cfg project.Config, auth Auth, command, prefix string, out io.Writer) error {
	session, err := NewSession(ctx, cfg, auth)
	if err != nil {
		return err
	}
	defer session.Close()
	resume := a.PauseFeedback()
	defer resume()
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
		restoreOutput := prepareOutput(out)
		defer restoreOutput()
		resizeCtx, stop := context.WithCancel(ctx)
		defer stop()
		go watchResize(resizeCtx, func() {
			w, h, err := term.GetSize(int(a.In.Fd()))
			if err == nil && (w != width || h != height) {
				width, height = w, h
				_ = session.WindowChange(h, w)
			}
		})
	}
	return withSessionInput(a.In, prefix, func(input io.Reader) error {
		session.Stdin = input
		return runSession(ctx, session, command)
	})
}
