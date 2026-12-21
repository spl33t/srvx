//go:build windows || darwin

package tailscale

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func openWaitingFile(name string) (io.ReadCloser, func(), error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, errors.New("не удалось найти домашний каталог для Taildrop")
	}
	path := filepath.Join(home, "Downloads", name)
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, errors.New("не удалось открыть отчёт Taildrop в Downloads")
	}
	return file, func() { _ = os.Remove(path) }, nil
}
