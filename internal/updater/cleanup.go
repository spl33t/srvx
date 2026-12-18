package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type pendingUpdate struct {
	Target string `json:"target"`
	Backup string `json:"backup"`
	SHA256 string `json:"sha256"`
}

func fileHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// cleanupOnce accepts only a hash-verified backup next to this executable.
// A caller cannot turn the private helper into an arbitrary file remover.
func cleanupOnce(marker, target string) (bool, error) {
	if !filepath.IsAbs(marker) || !samePath(filepath.Dir(marker), filepath.Dir(target)) ||
		!strings.HasPrefix(filepath.Base(marker), ".srvx-go-old-") || !strings.HasSuffix(marker, ".exe.json") {
		return false, errors.New("неверный путь временной копии обновления")
	}
	file, err := os.Open(marker)
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	data, err := readLimited(file, maxMetadata)
	_ = file.Close()
	if err != nil {
		return false, err
	}
	var record pendingUpdate
	if json.Unmarshal(data, &record) != nil || !samePath(record.Target, target) || record.Backup != strings.TrimSuffix(marker, ".json") || samePath(record.Backup, target) {
		return false, errors.New("неверное описание временной копии обновления")
	}
	info, err := os.Lstat(record.Backup)
	if os.IsNotExist(err) {
		err := os.Remove(marker)
		if os.IsNotExist(err) {
			err = nil
		}
		return true, err
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("временная копия обновления не является обычным файлом")
	}
	digest, err := fileHash(record.Backup)
	if err != nil {
		if os.IsNotExist(err) {
			_ = os.Remove(marker)
			return true, nil
		}
		if retryableCleanup(err) {
			return false, nil
		}
		return false, err
	}
	if digest != record.SHA256 || len(record.SHA256) != 64 {
		return false, errors.New("временная копия обновления изменилась; удаление отменено")
	}
	if err := os.Remove(record.Backup); err != nil && !os.IsNotExist(err) {
		if retryableCleanup(err) {
			return false, nil
		}
		return false, err
	}
	err = os.Remove(marker)
	if os.IsNotExist(err) {
		err = nil
	}
	return true, err
}

func CleanupPending(target string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".srvx-go-old-") || !strings.HasSuffix(entry.Name(), ".exe.json") || entry.IsDir() {
			continue
		}
		marker := filepath.Join(filepath.Dir(target), entry.Name())
		if _, err := cleanupOnce(marker, target); err != nil {
			return fmt.Errorf("очистка временной копии обновления: %w", err)
		}
	}
	return nil
}

func CleanupWorker(marker string) error {
	target, err := Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	delay := 250 * time.Millisecond
	for {
		done, err := cleanupOnce(marker, target)
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return nil // An active old tunnel still holds the image; retry later.
		case <-time.After(delay):
		}
		if delay < 4*time.Second {
			delay *= 2
		}
	}
}
