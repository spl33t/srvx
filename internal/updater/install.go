package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func Executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func installPrepared(ctx context.Context, target, stage, tag string, feedback io.Writer) (bool, error) {
	lock := flock.New(filepath.Join(filepath.Dir(target), ".srvx-go.update.lock"))
	defer lock.Close()
	locked, err := lock.TryLock()
	if err != nil {
		return false, err
	}
	if !locked {
		return false, errors.New("другой процесс уже обновляет srvx; повторите позже")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	// An older running instance must not overwrite an update already installed
	// by another instance during its download.
	if installed, err := version.ReadFile(target); err == nil && version.Valid(installed.Version) && !version.Newer(tag, installed.Version) {
		fmt.Fprintln(feedback, "[OK] На диске уже установлена эта или более новая версия.")
		return false, nil
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return false, errors.Join(errors.New("установленный бинарник недоступен или не является обычным файлом"), err)
	}
	if err := os.Chmod(stage, info.Mode().Perm()); err != nil {
		return false, err
	}
	fmt.Fprintf(feedback, "[*] Заменяем только бинарник: %s...\n", target)
	if err := replace(target, stage, feedback); err != nil {
		return false, err
	}
	// Keep the installer metadata in step with the binary under the same lock.
	recordInstalledVersion(target, tag, feedback)
	return true, nil
}
