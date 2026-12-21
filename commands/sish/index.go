package sish

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/childprocess"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type options struct {
	action, ip, email string
	local, port       int
	command           []string
	environment       []string
}

func resolve(input cli.Options, server string) (options, error) {
	o := options{action: "tunnel", command: input.Child}
	explicit := project.SishOverrides{
		IP: input.Lookup("--ip"), Email: input.Lookup("--email"), Port: input.Lookup("--port"),
	}
	if len(input.Args) > 0 {
		if isServerAction(input.Args[0]) {
			o.action = input.Args[0]
		} else {
			explicit.LocalPort = &input.Args[0]
		}
	}
	settings, err := project.ResolveSish(o.action, server, explicit)
	if err != nil {
		return o, err
	}
	o.ip, o.email = settings.IP, settings.Email
	o.local, o.port = settings.LocalPort, settings.Port
	o.environment = settings.Environment
	return o, nil
}

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg := call.Terminal, call.Config
	o, err := resolve(call.Options, cfg.Server)
	if err != nil {
		return err
	}
	if len(o.environment) > 0 {
		fmt.Fprintln(a.Err, "[*] Параметры sish из окружения:", strings.Join(o.environment, ", "))
	}
	if cfg.IsWindows() {
		return errors.New("сервер sish поддерживается только на Linux")
	}
	switch o.action {
	case "install":
		return install(ctx, a, cfg, o)
	case "status":
		return status(ctx, a, cfg, o)
	}
	if o.local == 0 {
		fmt.Fprintln(a.Err, "[*] Локальный порт не задан аргументом, SRVX_SISH_LOCAL_PORT или PORT; нужен ввод.")
		answer, err := a.Prompt("Локальный порт приложения", "3000")
		if err != nil {
			return err
		}
		o.local, err = project.ParseSishLocalPort(answer)
		if err != nil {
			return fmt.Errorf("локальный порт: %w", err)
		}
	}
	if len(o.command) == 0 {
		return publish(ctx, a, cfg, o)
	}
	local := net.JoinHostPort("localhost", strconv.Itoa(o.local))
	fmt.Fprintf(a.Err, "[*] Проверяем, свободен ли локальный порт приложения: %s...\n", local)
	if err := requireFreePort(ctx, local); err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[OK] Локальный порт свободен.")
	return childprocess.Run(ctx, childprocess.Options{
		Args: o.command, Stdout: a.Err, Stderr: a.Err, Feedback: a.Err,
	}, func(ctx context.Context) error {
		return publish(ctx, a, cfg, o)
	})
}

func publish(ctx context.Context, a *cli.IO, cfg project.Config, o options) error {
	local := net.JoinHostPort("localhost", strconv.Itoa(o.local))
	var target sshcmd.ForwardTarget
	var localURL string
	var status int
	var err error
	if len(o.command) > 0 {
		fmt.Fprintf(a.Err, "[*] Ждём готовности приложения по HTTP/HTTPS: %s (до 30 с)...\n", local)
		a.SetStatus("Ожидаем готовности локального приложения: " + local)
		target, localURL, status, err = waitLocal(ctx, local, 30*time.Second)
	} else {
		fmt.Fprintf(a.Err, "[*] Определяем протокол локального приложения: %s...\n", local)
		target, localURL, status, err = probeLocal(ctx, local, nil)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "[OK] Локальное приложение отвечает: %s (код %d).\n", localURL, status)
	a.SetStatus("Подключаем туннель к локальному приложению: " + localURL)
	if err := checkTLS(ctx, a.Err, o.ip, o.port); err != nil {
		return err
	}
	cfg.Server, cfg.Port, cfg.User = o.ip, 2222, "srvx"
	remotePort := o.port
	if remotePort == 443 {
		remotePort = 80
	}
	remote := net.JoinHostPort(o.ip, strconv.Itoa(remotePort))
	fmt.Fprintln(a.Err, "[*] Создаём reverse SSH tunnel на порту 2222...")
	return sshcmd.ReverseTunnel(ctx, cfg, remote, target, a.Err, func() {
		a.SetStatus("Туннель активен: " + publicURL(o.ip, o.port))
		fmt.Fprintf(a.Err, "[OK] Туннель открыт: %s → %s. Для отключения нажмите Ctrl+C.\n", publicURL(o.ip, o.port), localURL)
		fmt.Fprintln(a.Out, publicURL(o.ip, o.port))
	})
}

func publicURL(ip string, port int) string {
	if port == 443 {
		return "https://" + ip
	}
	return "https://" + net.JoinHostPort(ip, strconv.Itoa(port))
}

func checkTLS(ctx context.Context, feedback io.Writer, ip string, port int) error {
	fmt.Fprintf(feedback, "[*] Проверяем доверенный TLS без SNI: %s...\n", publicURL(ip, port))
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Go validates the IP SAN but omits SNI for an IP literal.
	dialer := tls.Dialer{Config: &tls.Config{ServerName: ip, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(probe, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("HTTPS не готов: %w; проверьте srvx sish status и доступность портов", err)
	}
	_ = conn.Close()
	fmt.Fprintln(feedback, "[OK] Сертификат доверенный и выдан для IP.")
	return nil
}
