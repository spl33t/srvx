//go:build linux || darwin

package updater

import (
	"io"
	"os"
	"path/filepath"
)

func replace(target, stage string, _ io.Writer) error {
	// Rename within the same directory is atomic; running processes keep the
	// old inode and their active connections are unaffected.
	return os.Rename(stage, target)
}

func retryableCleanup(error) bool { return false }

func recordInstalledVersion(string, string, io.Writer) {}

func samePath(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

func CleanupPending(string) error { return nil }
