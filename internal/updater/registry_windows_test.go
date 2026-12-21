package updater

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestDisplayVersionIsScopedToRegisteredExecutable(t *testing.T) {
	// Exercise the registry API in an isolated key, never the real uninstall entry.
	path := fmt.Sprintf("Software\\srvx-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	dir := filepath.Join(t.TempDir(), "srvx с пробелами")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "srvx.exe")
	if err := os.WriteFile(target, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	target, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	const tag = "v2.3.4+ci.5"
	if changed, err := updateDisplayVersion(path, target, tag); err != nil || changed {
		t.Fatalf("portable update: %v, %v", changed, err)
	}
	key, exists, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS|registry.WOW64_32KEY)
	if err != nil || exists {
		t.Fatalf("unexpected existing key or create error: %v, %v", exists, err)
	}
	t.Cleanup(func() {
		key.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Error(err)
		}
	})
	value := func(name, want string) {
		t.Helper()
		got, _, err := key.GetStringValue(name)
		if got != want || err != nil {
			t.Fatalf("%s = %q, want %q (%v)", name, got, want, err)
		}
	}
	installDir := updateTestPath(t, dir)
	uninstaller := `"` + filepath.Join(dir, "Uninstall.exe") + `"`
	for name, data := range map[string]string{
		"DisplayName": "srvx", "DisplayVersion": "1.0.0", "InstallLocation": installDir, "UninstallString": uninstaller,
	} {
		if err := key.SetStringValue(name, data); err != nil {
			t.Fatal(err)
		}
	}
	for _, other := range []string{filepath.Join(t.TempDir(), "srvx.exe"), filepath.Join(dir, "other.exe")} {
		if changed, err := updateDisplayVersion(path, other, tag); err != nil || changed {
			t.Fatalf("updated unrelated copy: %v, %v", changed, err)
		}
		value("DisplayVersion", "1.0.0")
	}
	if changed, err := updateDisplayVersion(path, target, tag); err != nil || !changed {
		t.Fatalf("registered update: %v, %v", changed, err)
	}
	value("DisplayVersion", "2.3.4")
	value("InstallLocation", installDir)
	value("UninstallString", uninstaller)
	if err := key.DeleteValue("InstallLocation"); err != nil {
		t.Fatal(err)
	}
	if changed, err := updateDisplayVersion(path, target, "v2.4.0"); err != nil || !changed {
		t.Fatalf("older installer: %v, %v", changed, err)
	}
	value("DisplayVersion", "2.4.0")
	if _, _, err := key.GetStringValue("InstallLocation"); !errors.Is(err, registry.ErrNotExist) {
		t.Fatal("updater wrote installer-owned fields")
	}
}
