package platform

import "os/exec"

func OpenBrowser(address string) error {
	return Launch(exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address))
}
