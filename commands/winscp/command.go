package winscp

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:        "Файлы (WinSCP)",
		Description:  "SFTP через WinSCP",
		Order:        30,
		Hidden:       true,
		NeedsSSHUser: true,
		Platforms:    []string{"windows"},
		Run:          Index,
	}
}
