package installopenssh

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:       "Настроить OpenSSH на Windows",
		Description: "Установить OpenSSH через WinRM или подготовить установку через RDP",
		Aliases:     []string{"setup-ssh"},
		Order:       55,
		Servers:     []cli.ServerOS{cli.WindowsServer},
	}, Index)
}
