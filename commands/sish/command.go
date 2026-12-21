package sish

import (
	"errors"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type Args struct {
	Target    Target
	Port      project.SishHTTPSPort
	IP, Email *string
	Child     []string
}

type Target struct {
	Action    project.SishAction
	LocalPort project.SishLocalPort
}

func parseTarget(raw string) (Target, error) {
	switch raw {
	case "install":
		return Target{Action: project.SishInstall}, nil
	case "status":
		return Target{Action: project.SishStatus}, nil
	default:
		port, err := project.ParseSishLocalPort(raw)
		return Target{Action: project.SishTunnel, LocalPort: port}, err
	}
}

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:        "Опубликовать локальное приложение (sish)",
			Description:  "Доверенный HTTPS по IP для локального dev-сервера через SSH",
			Order:        45,
			NeedsSSHUser: true,
			Servers:      []cli.ServerOS{cli.LinuxServer},

			Details: `srvx sish install [--ip IPv4] [--email адрес]
srvx sish status [--ip IPv4]
srvx sish [3000] [--port 443|8443..8499] [--ip IPv4] [-- команда [аргументы...]]

Для install нужны Linux с systemd, Docker Compose и root или auto_sudo=true.
На Ubuntu и Debian при отсутствии Docker или Compose можно согласиться
на установку через srvx install-docker. В /opt/sish будут настроены sish,
HAProxy, сертификат Let's Encrypt для IP и его продление каждые 6 часов.
Текущая конфигурация SSH и других контейнеров сохранится.

При публикации укажите локальный порт, например 3000. Протокол HTTP или
HTTPS определяется автоматически. Для локального HTTPS используется
системное хранилище доверия. По умолчанию адрес имеет вид https://IP.
С --port 8443 он станет https://IP:8443. Для других приложений доступны
отдельные порты 8443..8499. Cookie одного IP общие для всех портов.
Используйте разные имена cookie для разных приложений.

Туннель использует только SSH-ключ из srvx.toml. Если server содержит
имя или частный адрес, передайте публичный адрес через --ip.
Явные аргументы имеют приоритет над окружением. Пустые переменные пропускаются.

  Локальный порт  SRVX_SISH_LOCAL_PORT, затем PORT или запрос в терминале
  --port          SRVX_SISH_PORT или 443
  --ip            SRVX_SISH_IP или server из srvx.toml
  --email         SRVX_SISH_EMAIL для install
  --project       SRVX_PROJECT, затем PROJECT_DIR или текущая папка

Локальная команда после -- наследует окружение и текущую папку независимо
от --project. Можно запустить приложение вместе с туннелем.

  srvx sish 3000 -- pnpm run dev:app
  workspace-env --watch -- srvx sish -- pnpm run dev:app

Клиент ждёт ответа HTTP/HTTPS до 30 секунд и открывает туннель. Вывод
приложения идёт в stderr. Ввод остаётся у srvx для SSH-авторизации.
При выходе приложения туннель закрывается. При ошибке туннеля или Ctrl+C
приложение останавливается вместе с дочерними процессами.

Примеры для стандартного SSH находятся в /opt/sish/README.md.
HTTPS-порты сохраняют корневые URL, WebSocket, SSE и Vite HMR.`,
		},
		Bind: func(f *cli.Flags, o *Args) {
			cli.BindArgument(f, &o.Target, "install|status|порт", parseTarget)
			f.Child(&o.Child)
			f.OptionalString(&o.IP, cli.Value{Name: "--ip", Aliases: []string{"-ip"}, Metavar: "IPv4", Description: "Публичный IPv4 сервера"})
			cli.BindValue(f, &o.Port, cli.Value{Name: "--port", Aliases: []string{"-port"}, Metavar: "443|8443..8499", Description: "HTTPS-порт туннеля"}, project.ParseSishHTTPSPort)
			f.OptionalString(&o.Email, cli.Value{Name: "--email", Aliases: []string{"-email"}, Metavar: "адрес", AllowEmpty: true, Description: "Адрес для Let's Encrypt при установке"})
		},
		Validate: func(o Args) error {
			if len(o.Child) != 0 && o.Target.Action != project.SishTunnel {
				return errors.New("дочерняя команда после -- используется только при публикации приложения")
			}
			return nil
		},
		Run: Index,
	}
}
