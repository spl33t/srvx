package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"golang.org/x/sys/windows"
)

func replace(target, stage string, feedback io.Writer) error {
	backup, err := os.CreateTemp(filepath.Dir(target), ".srvx-go-old-*.exe")
	if err != nil {
		return err
	}
	backupPath := backup.Name()
	if err := backup.Close(); err != nil {
		_ = os.Remove(backupPath)
		return err
	}
	_ = os.Remove(backupPath)
	digest, err := fileHash(target)
	if err != nil {
		return err
	}
	record := pendingUpdate{Target: target, Backup: backupPath, SHA256: digest}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	marker := backupPath + ".json"
	if err := os.WriteFile(marker, data, 0600); err != nil {
		return err
	}
	// Windows allows renaming a running executable, but not overwriting it.
	// Existing tunnels continue to use the old mapped image.
	if err := os.Rename(target, backupPath); err != nil {
		_ = os.Remove(marker)
		return fmt.Errorf("подготовить замену работающего exe: %w", err)
	}
	if err := os.Rename(stage, target); err != nil {
		if rollback := os.Rename(backupPath, target); rollback != nil {
			return errors.Join(err, fmt.Errorf("не удалось вернуть прежний бинарник; его копия: %s: %w", backupPath, rollback))
		}
		_ = os.Remove(marker)
		return fmt.Errorf("установить обновление; прежняя версия восстановлена: %w", err)
	}
	// The new executable can remove the old image after this process exits.
	// If another old tunnel still holds it, the next startup retries cleanup.
	helper := exec.Command(target, "__cleanup-update", marker)
	platform.HideWindow(helper)
	if err := helper.Start(); err == nil {
		_ = helper.Process.Release()
	} else {
		fmt.Fprintln(feedback, "[*] Временная копия предыдущего exe будет удалена при следующем запуске после завершения старых экземпляров.")
	}
	return nil
}

func retryableCleanup(err error) bool {
	return errors.Is(err, os.ErrPermission) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

func CleanupPending(target string) error {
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
