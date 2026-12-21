package winscp

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:        "Файлы (WinSCP)",
		Description:  "SFTP через WinSCP",
		Order:        30,
		Hidden:       true,
		NeedsSSHUser: true,
		Clients:      []cli.ClientOS{cli.WindowsClient},
	}, Index)
}
