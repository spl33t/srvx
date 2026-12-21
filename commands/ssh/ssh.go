package sshcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"golang.org/x/crypto/ssh"
)

var ErrNoCredentials = errors.New("для автоматической проверки укажите SSH_KEY или SSH-пароль в password.txt")

type Auth struct {
	client *Client
}

func WithAuth(ctx context.Context, cfg project.Config, p project.Passwords, run func(Auth) error) error {
	return withAuth(ctx, cfg, p, true, run)
}
func withAuth(ctx context.Context, cfg project.Config, p project.Passwords, manual bool, run func(Auth) error) error {
	client, err := connect(ctx, cfg, p, manual, false)
	if err != nil {
		return err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() {
		select {
		case <-client.done:
		case <-time.After(10 * time.Second):
			_ = client.Close()
		}
	})
	defer stop()
	return run(Auth{client: client})
}
func clientFor(auth Auth) (*Client, error) {
	if auth.client != nil {
		return auth.client, nil
	}
	return nil, errors.New("SSH-операция требует открытого соединения WithAuth")
}
func NewSession(ctx context.Context, cfg project.Config, auth Auth) (*ssh.Session, error) {
	if auth.client == nil {
		return nil, errors.New("SSH-сеанс требует открытого соединения WithAuth")
	}
	return auth.client.NewSession()
}

func runSession(ctx context.Context, session *ssh.Session, command string) error {
	stop := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer stop()
	var err error
	if command == "" {
		err = session.Shell()
		if err == nil {
			err = session.Wait()
		}
	} else {
		err = session.Run(command)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return Result(err)
}

func Run(ctx context.Context, errs io.Writer, cfg project.Config, auth Auth, shell string, input io.Reader, stdout io.Writer) error {
	client, err := clientFor(auth)
	if err != nil {
		return err
	}
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdin, session.Stdout, session.Stderr = input, stdout, errs
	client.report("[*] Выполняем команду на сервере...")
	runErr := runSession(ctx, session, shell)
	if ctx.Err() != nil {
		client.report("[!] Выполнение удалённой команды отменено.")
		return ctx.Err()
	}
	if runErr == nil {
		client.report("[OK] Команда завершена.")
	} else {
		var exit *RemoteError
		if errors.As(runErr, &exit) {
			client.report("[!] Команда завершилась с кодом %d.", exit.ExitCode())
		} else {
			client.report("[!] Выполнение удалённой команды прервано.")
		}
	}
	return runErr
}
func Transfer(ctx context.Context, errs io.Writer, cfg project.Config, auth Auth, local, remote string) error {
	client, err := clientFor(auth)
	if err != nil {
		return err
	}
	client.report("[*] Передаём файл на сервер по SFTP...")
	files, err := client.fileClient()
	if err != nil {
		return fmt.Errorf("SFTP: %w", err)
	}
	source, err := os.Open(local)
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := files.Create(remote)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = dest.Close() })
	defer stop()
	_, copyErr := io.Copy(dest, source)
	closeErr := dest.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	result := errors.Join(copyErr, closeErr)
	if result == nil {
		client.report("[OK] Файл передан на сервер.")
	}
	return result
}
func Quote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
func Option(value string) string {
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(value) + "\""
}
func Clean(errs io.Writer, cfg project.Config, auth Auth, shell string) {
	fmt.Fprintln(errs, "[*] Удаляем временные файлы на SSH-сервере...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := Run(ctx, errs, cfg, auth, shell, nil, io.Discard); err != nil {
		fmt.Fprintln(errs, "[!] Не удалось удалить временный SSH-файл:", err)
	}
}
func WindowsScript(ctx context.Context, errs io.Writer, cfg project.Config, p project.Passwords, path string, args []string, out io.Writer) error {
	return WithAuth(ctx, cfg, p, func(auth Auth) (result error) {
		remote := "srvx-" + platform.RandomID() + ".ps1"
		files, err := auth.client.fileClient()
		if err != nil {
			return fmt.Errorf("SFTP: %w", err)
		}
		defer func() {
			fmt.Fprintln(errs, "[*] Удаляем временный PowerShell-файл на сервере...")
			removed := make(chan error, 1)
			go func() { removed <- files.Remove(remote) }()
			var err error
			select {
			case err = <-removed:
			case <-time.After(10 * time.Second):
				_ = auth.client.Close()
				err = context.DeadlineExceeded
			}
			if err != nil && !os.IsNotExist(err) {
				result = errors.Join(result, fmt.Errorf("не удалось удалить временный PowerShell-файл %s: %w", remote, err))
			} else {
				fmt.Fprintln(errs, "[OK] Временный PowerShell-файл удалён.")
			}
		}()
		if err := Transfer(ctx, errs, cfg, auth, path, remote); err != nil {
			return err
		}
		shell := "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File " + remote
		if len(args) > 0 {
			shell += " " + strings.Join(args, " ")
		}
		return Run(ctx, errs, cfg, auth, shell, nil, out)
	})
}
func RootCommand(cfg project.Config, p project.Passwords, command string) (string, string, error) {
	if cfg.User == "root" {
		return command, "", nil
	}
	if !cfg.Sudo {
		return "", "", errors.New("команда требует root или auto_sudo=true")
	}
	sudo, prefix := sudoCommand(p, false)
	return sudo + " -- " + command, prefix, nil
}

// Interactive login needs a fresh password check even after the initial probe.
func sudoCommand(p project.Passwords, fresh bool) (string, string) {
	if p.Sudo == "" {
		return "sudo -n", ""
	}
	flags := "-S"
	if fresh {
		flags += " -k"
	}
	return "sudo " + flags + " -p ''", p.Sudo + "\n"
}

func KeyWorks(ctx context.Context, cfg project.Config, command string, stdout io.Writer) bool {
	return ProbeKey(ctx, cfg, command, stdout) == nil
}
func ProbeKey(ctx context.Context, cfg project.Config, command string, stdout io.Writer) error {
	return probeSSH(ctx, cfg, command, stdout, true)
}

func Probe(ctx context.Context, cfg project.Config, command string, stdout io.Writer) error {
	return probeSSH(ctx, cfg, command, stdout, false)
}

func probeSSH(ctx context.Context, cfg project.Config, command string, stdout io.Writer, keyOnly bool) error {
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	passwords := cfg.Passwords
	if keyOnly {
		passwords = project.Passwords{}
	}
	client, err := connect(probe, cfg, passwords, false, keyOnly)
	if err != nil {
		return err
	}
	defer client.Close()
	return Run(probe, io.Discard, cfg, Auth{client: client}, command, nil, stdout)
}

func Banner(ctx context.Context, cfg project.Config) (string, error) {
	client, err := platform.DialTCP(ctx, cfg.Server, cfg.Port, 2500*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer client.Close()
	_ = client.SetReadDeadline(time.Now().Add(2500 * time.Millisecond))
	data := make([]byte, 1)
	var line strings.Builder
	for range 5 * 256 {
		if _, err := io.ReadFull(client, data); err != nil {
			return "", err
		}
		if data[0] == '\n' {
			if text := strings.TrimSpace(line.String()); strings.HasPrefix(text, "SSH-") {
				return text, nil
			}
			line.Reset()
		} else {
			line.WriteByte(data[0])
		}
	}
	return "", errors.New("приветствие SSH не получено")
}
