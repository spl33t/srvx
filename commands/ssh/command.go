package sshcmd

import (
	"errors"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Command() cli.Command {
	return cli.Command{
		Label:        "Терминал (SSH)",
		Description:  "SSH-подключение к серверу",
		Order:        10,
		NeedsSSHUser: true,
		Run:          Index,
		Usage:        "[--exec <команда> | --run-file <script.ps1> [параметры]]",
		Flags: []cli.Flag{
			cli.ExecFlag(),
			{Name: "--run-file", Value: "script.ps1", Literal: true, Description: "Передать и запустить сценарий на Windows-сервере"},
			{Name: "--require-elevated", Description: "Потребовать права администратора для --run-file"},
			{Name: "--check-only", Description: "Выполнить проверку через --run-file"},
		},
		Validate: func(o cli.Options) error {
			if o.Has("--exec") && len(o.Flags) != 1 {
				return errors.New("--exec используется отдельно от параметров сценария")
			}
			if !o.Has("--run-file") && (o.Has("--check-only") || o.Has("--require-elevated")) {
				return errors.New("--check-only и --require-elevated требуют --run-file")
			}
			return nil
		},
		Details: `Встроенный клиент SSH/SFTP работает без внешних ssh и scp.
Для входа сначала используется SSH-ключ, затем пароль из password.txt
или скрытый ввод. В Linux auto_sudo=true включает sudo. При отказе
интерактивная сессия остаётся с обычными правами.
На Windows --exec выполняется в оболочке сервера. С --run-file клиент
передаёт PowerShell-сценарий и удаляет его после выполнения.

Примеры запуска
  srvx ssh --exec "команда"
  srvx ssh --run-file script.ps1 --check-only`,
	}
}
