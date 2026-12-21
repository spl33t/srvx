package initcmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:       "Инициализировать (создать конфиг)",
		Description: "Создать srvx.toml и password.txt. При запущенном Tailscale — выбор узла",
		Order:       90,
		Project:     cli.NoProject,
	}, Index)
}
