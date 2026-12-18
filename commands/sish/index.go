package sish

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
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

const Help = `srvx sish install [--ip IPv4] [--email адрес]
srvx sish status [--ip IPv4]
srvx sish [3000] [--port 443|8443..8499] [--ip IPv4] [-- команда [аргументы...]]

install один раз настраивает /opt/sish: Docker Compose, sish, HAProxy,
сертификат Let's Encrypt для IP и автоматическое продление каждые 6 часов.
Нужны Linux с systemd, Docker Compose и root или auto_sudo=true.
Если Docker или Compose недоступны на Ubuntu/Debian, предложит установку
через srvx install-docker и продолжит развёртывание после согласия.
Обычный SSH и существующие контейнеры не перенастраиваются.

3000 — локальный HTTP/HTTPS-порт; протокол определяется автоматически.
Локальный HTTPS-сертификат проверяется по системному хранилищу доверия.
Соединение держится до Ctrl+C.
По умолчанию адрес https://IP; --port 8443 даёт https://IP:8443.
Другому приложению выберите другой порт из 8443..8499.
Для туннеля используется только SSH-ключ из srvx.toml, без SSH-паролей.
Если SERVER содержит непубличный IP или имя, укажите публичный --ip.
Пропущенные параметры читаются из окружения:
  локальный порт: SRVX_SISH_LOCAL_PORT, затем PORT;
  --port: SRVX_SISH_PORT (иначе 443);
  --ip: SRVX_SISH_IP (иначе server из srvx.toml);
  --email: SRVX_SISH_EMAIL (только install);
  --project: SRVX_PROJECT, затем PROJECT_DIR (иначе текущая папка).
Явные аргументы имеют приоритет. Пустые переменные пропускаются.
Если локальный порт не задан ни аргументом, ни окружением, спрашиваем его.

Команда после -- запускает локальное приложение из текущей рабочей папки
с текущим окружением. Например: srvx sish 3000 -- pnpm run dev:app.
С окружением: workspace-env --watch -- srvx sish -- pnpm run dev:app.
Ждём ответа HTTP/HTTPS до 30 секунд, затем открываем туннель.
При завершении приложения закрываем туннель; при ошибке туннеля и Ctrl+C
останавливаем приложение вместе с его дочерними процессами.
Вывод приложения идёт в stderr; stdin остаётся у srvx для SSH-авторизации.
Общий --project выбирает настройки srvx и не меняет папку приложения.

Стандартный SSH тоже работает; готовые команды находятся в /opt/sish/README.md.
HTTPS-порты сохраняют корневые URL, WebSocket, SSE и Vite HMR.
Cookies одного IP общие для портов: задавайте приложениям разные имена cookies.`

type options struct {
	action, ip, email string
	local, port       int
	command           []string
	environment       []string
}

func parse(args []string, server string) (options, error) {
	o := options{action: "tunnel", port: 443}
	var explicit project.SishOverrides
	var err error
	args, o.command, err = childprocess.Split(args)
	if err != nil {
		return o, err
	}
	if len(args) > 0 && (args[0] == "install" || args[0] == "status") {
		o.action, args = args[0], args[1:]
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		explicit.LocalPort = &args[0]
		args = args[1:]
	}
	f := flag.NewFlagSet("sish", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	ip := f.String("ip", "", "")
	email := f.String("email", "", "")
	port := f.String("port", "", "")
	if err := f.Parse(args); err != nil {
		return o, fmt.Errorf("sish: %w; справка: srvx sish --help", err)
	}
	if f.NArg() != 0 {
		return o, fmt.Errorf("неизвестные аргументы sish: %s", strings.Join(f.Args(), " "))
	}
	if o.action != "tunnel" && len(o.command) != 0 {
		return o, errors.New("дочерняя команда после -- используется только при публикации приложения")
	}
	f.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "ip":
			explicit.IP = ip
		case "email":
			explicit.Email = email
		case "port":
			explicit.Port = port
		}
	})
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
	o, err := parse(call.Args, cfg.Server)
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
