//go:build linux || darwin

package updater

import (
	"io"
	"os"
)

func replace(target, stage string, _ io.Writer) error {
	// Rename within the same directory is atomic; running processes keep the
	// old inode and their active connections are unaffected.
	return os.Rename(stage, target)
}

func retryableCleanup(error) bool { return false }

func recordInstalledVersion(string, string, io.Writer) {}
