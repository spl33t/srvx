package updatecmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

type Args struct{ Check bool }

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:           "Обновить srvx",
			Description:     "Проверить и установить новый стабильный релиз клиента",
			Order:           910,
			Hidden:          true,
			Project:         cli.NoProject,
			SkipUpdateCheck: true,

			Details: `update загружает архив для текущей ОС/архитектуры, проверяет SHA256SUMS,
версию бинарника и заменяет только запущенный исполняемый файл.
Настройки проекта, пароли и SSH-ключи не изменяются.
Предварительные релизы и откат на старую версию не устанавливаются.
Для замены нужны права записи в папку бинарника.
Для установки из DEB или RPM используйте новый пакет из релиза.
В Windows обновляется также версия в списке установленных программ.
Работающие туннели продолжают использовать прежнюю версию до завершения.

При интерактивном запуске релизной сборки наличие обновлений проверяется
не чаще одного раза в сутки (таймаут 2 с). SRVX_UPDATE_CHECK=0 отключает
эту проверку. Сборки dev автоматически не проверяются.`,
		},
		Bind: func(f *cli.Flags, o *Args) {
			f.Bool(&o.Check, cli.Switch{Name: "--check", Aliases: []string{"-check"}, BoolValue: true, Description: "Проверить последний стабильный релиз без установки"})
		},
		Run: Index,
	}
}
