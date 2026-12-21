package initcmd

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:       "Инициализировать (создать конфиг)",
		Description: "Создать srvx.toml и password.txt. При запущенном Tailscale — выбор узла",
		Order:       90,
		Project:     cli.NoProject,
		Run:         Index,
	}
}
