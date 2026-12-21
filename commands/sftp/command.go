package sftp

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:        "Файлы (SFTP)",
		Description:  "Графический SFTP через WinSCP или FileZilla",
		Order:        30,
		NeedsSSHUser: true,
	}, Index)
}
