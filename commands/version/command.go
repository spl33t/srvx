package versioncmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

type Args struct{ JSON bool }

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:           "Версия srvx",
			Description:     "Версия и сведения о сборке клиента",
			Aliases:         []string{"--version", "-v"},
			Order:           900,
			Hidden:          true,
			Project:         cli.NoProject,
			SkipUpdateCheck: true,

			Details: `Показывает версию, commit, дату сборки, ОС и архитектуру.
Локальные сборки без тега обозначаются dev.`,
		},
		Bind: func(f *cli.Flags, o *Args) {
			f.Bool(&o.JSON, cli.Switch{Name: "--json", Description: "Показать сведения о сборке в формате JSON"})
		},
		Run: Index,
	}
}
