package menu

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:       "Все действия (Меню)...",
		Description: "Интерактивное меню доступных действий",
		Order:       80,
		Hidden:      true,
		Default:     true,
		Project:     cli.OptionalProject,
	}, Index)
}
