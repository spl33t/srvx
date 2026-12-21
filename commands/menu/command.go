package menu

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:       "Все действия (Меню)...",
		Description: "Интерактивное меню доступных действий",
		Order:       80,
		Hidden:      true,
		Default:     true,
		Project:     cli.OptionalProject,
		Run:         Index,
	}
}
