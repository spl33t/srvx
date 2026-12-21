//go:build linux || darwin

package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

func HideWindow(*exec.Cmd) {}

func FixPrivateKey(_ context.Context, path string) {
	if IsFile(path) {
		_ = os.Chmod(path, 0600)
	}
}

func NativeSMBWriter(string) (SMBWriter, error) { return nil, errors.ErrUnsupported }
