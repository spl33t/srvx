package sshcmd

import (
	"errors"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

type Args struct {
	Exec, RunFile              string
	RequireElevated, CheckOnly bool
}

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:        "Терминал (SSH)",
			Description:  "SSH-подключение к серверу",
			Order:        10,
			NeedsSSHUser: true,
			Usage:        "[--exec <команда> | --run-file <script.ps1> [параметры]]",

			Details: `Встроенный клиент SSH/SFTP работает без внешних ssh и scp.
Для входа сначала используется SSH-ключ, затем пароль из password.txt
или скрытый ввод. В Linux auto_sudo=true включает sudo. При отказе
интерактивная сессия остаётся с обычными правами.
На Windows --exec выполняется в оболочке сервера. С --run-file клиент
передаёт PowerShell-сценарий и удаляет его после выполнения.

Примеры запуска
  srvx ssh --exec "команда"
  srvx ssh --run-file script.ps1 --check-only`,
		},
		Bind: func(f *cli.Flags, o *Args) {
			f.Exec(&o.Exec)
			f.String(&o.RunFile, cli.Value{Name: "--run-file", Metavar: "script.ps1", Literal: true, Description: "Передать и запустить сценарий на Windows-сервере"})
			f.Bool(&o.RequireElevated, cli.Switch{Name: "--require-elevated", Description: "Потребовать права администратора для --run-file"})
			f.Bool(&o.CheckOnly, cli.Switch{Name: "--check-only", Description: "Выполнить проверку через --run-file"})
		},
		Validate: func(o Args) error {
			if o.Exec != "" && (o.RunFile != "" || o.CheckOnly || o.RequireElevated) {
				return errors.New("--exec используется отдельно от параметров сценария")
			}
			if o.RunFile == "" && (o.RequireElevated || o.CheckOnly) {
				return errors.New("--check-only и --require-elevated требуют --run-file")
			}
			return nil
		},
		Run: Index,
	}
}
