package tailscale

import "github.com/spl33t/srvx/srvx-go/internal/platform"

func Program() (string, error) {
	return platform.FindProgram("tailscale.exe", platform.ProgramFiles("Tailscale", "tailscale.exe")...)
}
