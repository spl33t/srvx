package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/version"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\srvx`

func recordInstalledVersion(target, tag string, feedback io.Writer) {
	fmt.Fprintln(feedback, "[*] Проверяем запись srvx в списке установленных программ Windows...")
	changed, err := updateDisplayVersion(uninstallKey, target, tag)
	switch {
	case err != nil:
		// The executable has already been replaced. A registry error is not
		// grounds for rolling it back or reporting the update as failed.
		fmt.Fprintf(feedback, "[!] Файл обновлён, но версию в списке программ Windows записать не удалось: %v. Проверьте версию командой srvx version.\n", err)
	case changed:
		fmt.Fprintln(feedback, "[OK] Версия srvx в списке программ Windows обновлена.")
	default:
		fmt.Fprintln(feedback, "[*] Для этой копии нет записи установщика. Список программ Windows не изменён.")
	}
}

func updateDisplayVersion(subkey, target, tag string) (bool, error) {
	if !strings.EqualFold(filepath.Base(target), "srvx.exe") {
		return false, nil
	}
	// NSIS uses the 32-bit view. Never create an entry for a portable copy.
	key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE|registry.SET_VALUE|registry.WOW64_32KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	dir, _, err := key.GetStringValue("InstallLocation")
	if errors.Is(err, registry.ErrNotExist) {
		// Earlier installers only recorded the quoted uninstaller path.
		command, _, err := key.GetStringValue("UninstallString")
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		path := strings.Trim(command, "\"")
		if !strings.EqualFold(filepath.Base(path), "Uninstall.exe") {
			return false, nil
		}
		dir = filepath.Dir(path)
	} else if err != nil {
		return false, err
	}
	if !filepath.IsAbs(dir) {
		return false, nil
	}
	dir, err = filepath.EvalSymlinks(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !samePath(filepath.Join(dir, "srvx.exe"), target) {
		return false, nil
	}
	if err := key.SetStringValue("DisplayVersion", version.PackageVersion(tag)); err != nil {
		return false, err
	}
	return true, nil
}
