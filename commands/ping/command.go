package ping

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:       "Проверка связи",
		Description: "Проверка SSH/TCP связи с сервером",
		Order:       60,
	}, Index)
}
