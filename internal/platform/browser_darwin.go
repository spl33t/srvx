package platform

import "os/exec"

func OpenBrowser(address string) error {
	return Launch(exec.Command("open", address))
}
