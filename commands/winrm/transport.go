package winrmcmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/masterzen/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func Connect(ctx context.Context, a *cli.IO, cfg project.Config) (*winrm.Client, string, error) {
	port := 5986
	fmt.Fprintf(a.Err, "[*] Проверяем WinRM HTTPS на %s:5986...\n", cfg.Server)
	https := platform.TCPAvailable(ctx, cfg.Server, port, 2500*time.Millisecond)
	if !https {
		fmt.Fprintln(a.Err, "[*] WinRM HTTPS недоступен. Проверяем WinRM HTTP на порту 5985...")
		port = 5985
		if !platform.TCPAvailable(ctx, cfg.Server, port, 2500*time.Millisecond) {
			return nil, "", errors.New("WinRM недоступен")
		}
		if !trustedHTTPHost(ctx, cfg.Server) {
			approved, err := a.Confirm("Доверяете WinRM/NTLM на "+cfg.Server+":5985?", false)
			if err != nil || !approved {
				return nil, "", errors.New("WinRM на 5985 требует доверия к указанному серверу")
			}
		}
	}
	fmt.Fprintf(a.Err, "[OK] Порт WinRM %d доступен. Учётные данные запрашиваются вручную.\n", port)
	login, err := a.Prompt(fmt.Sprintf("Администратор WinRM (%s:%d)", cfg.Server, port), cmp.Or(cfg.RDPUser, cfg.User))
	if err != nil || login == "" {
		return nil, "", errors.New("не задан пользователь WinRM")
	}
	password, err := a.Secret("Пароль WinRM")
	if err != nil {
		return nil, "", err
	}
	params := *winrm.DefaultParameters
	if https {
		params.TransportDecorator = func() winrm.Transporter { return &winrm.ClientNTLM{} }
	} else {
		transport, err := winrm.NewEncryptionWithSettings("ntlm", &winrm.Settings{
			NTLMKeyExchangeOptions: winrm.NTLMKeyExchangeOptions{MinimumKeyBits: 128},
		})
		if err != nil {
			return nil, "", err
		}
		params.TransportDecorator = func() winrm.Transporter { return transport }
	}
	endpoint := winrm.NewEndpoint(cfg.Server, port, https, false, nil, nil, nil, 30*time.Second)
	client, err := winrm.NewClientWithParameters(endpoint, login, password, &params)
	return client, login, err
}

func Run(ctx context.Context, errs io.Writer, client *winrm.Client, command string, in io.ReadCloser, out io.Writer) error {
	defer in.Close()
	fmt.Fprintln(errs, "[*] Открываем сеанс WinRM и проверяем авторизацию...")
	shell, err := client.CreateShell()
	if err != nil {
		return err
	}
	defer shell.Close()
	fmt.Fprintln(errs, "[OK] Сеанс WinRM открыт.")
	fmt.Fprintln(errs, "[*] Выполняем команду через WinRM...")
	process, err := shell.ExecuteWithContext(ctx, command)
	if err != nil {
		return err
	}
	defer process.Close()
	var streams sync.WaitGroup
	streams.Go(func() {
		_, _ = io.Copy(process.Stdin, in)
		_ = process.Stdin.Close()
	})
	streams.Go(func() { _, _ = io.Copy(out, process.Stdout) })
	streams.Go(func() { _, _ = io.Copy(errs, process.Stderr) })
	process.Wait()
	_ = in.Close()
	streams.Wait()
	if err := process.Error(); err != nil {
		return err
	}
	if result := process.ExitCode(); result != 0 {
		return cli.Code(result)
	}
	fmt.Fprintln(errs, "[OK] Команда WinRM завершена.")
	return nil
}
