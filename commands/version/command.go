package versioncmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:           "Версия srvx",
		Description:     "Версия и сведения о сборке клиента",
		Aliases:         []string{"--version", "-v"},
		Order:           900,
		Hidden:          true,
		Project:         cli.NoProject,
		Run:             Index,
		SkipUpdateCheck: true,
		Flags: []cli.Flag{
			{Name: "--json", Description: "Показать сведения о сборке в формате JSON"},
		},
		Details: `Показывает версию, commit, дату сборки, ОС и архитектуру.
Локальные сборки без тега обозначаются dev.`,
	}
}
