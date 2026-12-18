package winrmcmd

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/masterzen/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

const Help = `srvx winrm --exec "Get-Service sshd"
srvx winrm -e "Get-ComputerInfo"

Выполняет PowerShell-команду на Windows-сервере из srvx.toml.
WinRM на сервере должен быть включён. Клиент работает на Windows, macOS и Linux.
Сначала проверяет HTTPS на 5986 с проверкой сертификата, затем HTTP на 5985
с шифрованием NTLM и подтверждением доверия к серверу.
Логин и пароль WinRM запрашиваются вручную; пароль вводится скрыто.
Вывод команды идёт в stdout, служебные сообщения — в stderr.
Команды выполняются без интерактивного PowerShell-терминала.
Без параметров и с --help показывает эту справку без загрузки проекта.`

func HelpRequested(args []string) bool {
	return len(args) == 0 || cli.HelpFirst(args)
}

type actions struct {
	connect func(context.Context, *cli.IO, project.Config) (*winrm.Client, string, error)
	run     func(context.Context, io.Writer, *winrm.Client, string, io.ReadCloser, io.Writer) error
}

func Index(ctx context.Context, call cli.Invocation) error {
	return execute(ctx, call, actions{connect: Connect, run: Run})
}

func execute(ctx context.Context, call cli.Invocation, steps actions) error {
	a := call.Terminal
	script, err := cli.ExecCommand("winrm", call.Args)
	if err != nil {
		return err
	}
	if !call.Config.IsWindows() {
		return errors.New("WinRM требует Windows-сервер")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	client, _, err := steps.connect(ctx, a, call.Config)
	if err != nil {
		return err
	}
	command := powershell.Command(powershell.UTF8Input + script)
	return steps.run(ctx, a.Err, client, command, io.NopCloser(strings.NewReader("")), a.Out)
}
