package rdp

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:       "Рабочий стол Windows (RDP)",
		Description: "Открыть Windows-сервер через удалённый рабочий стол",
		Aliases:     []string{"mstsc"},
		Order:       10,
		Servers:     []cli.ServerOS{cli.WindowsServer},
	}, Index)
}
