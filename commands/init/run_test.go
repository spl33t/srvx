package initcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestInitPreservesProjectFiles(t *testing.T) {
	a, _, _ := testutil.Terminal(t, "vps.example.com\n1\n2222\nadmin\n0\n")
	dir := t.TempDir()
	call := cli.Invocation{Terminal: a, Dir: dir}
	if err := Index(t.Context(), call); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "vps.example.com" || cfg.User != "admin" || cfg.Port != 2222 || cfg.Sudo ||
		cfg.Key != filepath.Join(dir, "my_key") || cfg.PasswordFile != filepath.Join(dir, "password.txt") {
		t.Fatalf("config = %+v", cfg)
	}
	password := []byte("SSH=some%=password\r\nRDP_PASSWORD=other\r\n")
	if err := os.WriteFile(cfg.PasswordFile, password, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, project.Filename))
	if err != nil {
		t.Fatal(err)
	}
	a.Input.Reset(strings.NewReader("n\n"))
	if err := Index(t.Context(), call); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{filepath.Join(dir, project.Filename): before, cfg.PasswordFile: password} {
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, want) {
			t.Fatalf("%s changed: %v", filepath.Base(path), err)
		}
	}
}
