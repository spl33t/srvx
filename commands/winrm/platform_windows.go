package winrmcmd

import (
	"context"
	"os/exec"
	"strings"
)

func trustedHTTPHost(ctx context.Context, host string) bool {
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-Item WSMan:\\localhost\\Client\\TrustedHosts -ErrorAction Stop).Value").Output()
	if err != nil {
		return false
	}
	for _, value := range strings.Split(string(out), ",") {
		if strings.EqualFold(strings.TrimSpace(value), host) {
			return true
		}
	}
	return false
}
