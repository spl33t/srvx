package installopenssh

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:           "Настроить OpenSSH на Windows",
		Description:     "Установить OpenSSH через WinRM или подготовить установку через RDP",
		Aliases:         []string{"setup-ssh"},
		Order:           55,
		ServerPlatforms: []string{"windows"},
		Run:             Index,
	}
}
