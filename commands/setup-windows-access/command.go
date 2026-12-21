package setupwindowsaccess

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
	return cli.Command{
		Label:           "Надёжный доступ к Windows",
		Description:     "Настроить RDP и SSH через SSH, WinRM или RDP",
		Aliases:         []string{"ensure-access"},
		Order:           56,
		ServerPlatforms: []string{"windows"},
		Run:             Index,
	}
}
