package winrmcmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:           "PowerShell (WinRM)",
		Description:     "Выполнить PowerShell-команду на Windows-сервере через WinRM",
		Order:           12,
		Hidden:          true,
		ServerPlatforms: []string{"windows"},
		Run:             Index,
		Usage:           "--exec <команда>",
		HelpOnEmpty:     true,
		Flags:           []cli.Flag{cli.ExecFlag()},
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
	}
}
