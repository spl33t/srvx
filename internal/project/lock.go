package project

import (
	"os"
	"path/filepath"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

func WithLock(dir string, run func() error) error {
	path := filepath.Join(dir, ".srvx")
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	return platform.WithFileLock(filepath.Join(path, ".srvx-go.lock"), run)
}
