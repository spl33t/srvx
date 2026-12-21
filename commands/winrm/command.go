package winrmcmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

type Args struct{ Exec string }

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:       "PowerShell (WinRM)",
			Description: "Выполнить PowerShell-команду на Windows-сервере через WinRM",
			Order:       12,
			Hidden:      true,
			Servers:     []cli.ServerOS{cli.WindowsServer},
			Usage:       "--exec <команда>",
			HelpOnEmpty: true,

			Details: `Выполняет PowerShell-команду на Windows-сервере из srvx.toml.
WinRM на сервере должен быть включён. Клиент работает на Windows, macOS и Linux.
Сначала проверяет HTTPS на 5986 с проверкой сертификата, затем HTTP на 5985
с шифрованием NTLM и подтверждением доверия к серверу.
Логин и пароль WinRM запрашиваются вручную. Пароль вводится скрыто.
Вывод команды идёт в stdout, служебные сообщения — в stderr.
Команды выполняются без интерактивного PowerShell-терминала.
Без параметров и с --help показывает эту справку без загрузки проекта.

Пример запуска
  srvx winrm -e "Get-Service sshd"`,
		},
		Bind: func(f *cli.Flags, o *Args) {
			f.Exec(&o.Exec)
		},
		Run: Index,
	}
}
