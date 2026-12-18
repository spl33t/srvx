package setupwindowsaccess

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func TestSaveWindowsUserKeepsOtherSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, project.Filename)
	start := "server='win.example.com'\nserver_os='windows'\nport=2222\nssh_key='keys/custom'\npassword_file='secrets.txt'\nauto_sudo=false\nserver_alive_interval=0\n"
	if err := os.WriteFile(path, []byte(start), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveUser(cfg, "WORKGROUP\\admin"); err != nil {
		t.Fatal(err)
	}
	got, err := project.Read(dir)
	if err != nil || got.User != "admin" || got.Port != 2222 || got.Key != cfg.Key || got.PasswordFile != cfg.PasswordFile || got.Sudo || got.Interval != 0 {
		t.Fatalf("user update changed the project settings: %v", err)
	}
}
