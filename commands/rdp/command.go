package rdp

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:           "Рабочий стол Windows (RDP)",
		Description:     "Открыть Windows-сервер через удалённый рабочий стол",
		Aliases:         []string{"mstsc"},
		Order:           10,
		ServerPlatforms: []string{"windows"},
		Run:             Index,
	}
}
