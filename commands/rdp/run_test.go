package rdp

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestPasswordAndRDPFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "password.txt")
	if err := os.WriteFile(path, []byte("legacy\nSSH=one=two\nSUDO=different\nRDP_PASSWORD=placeholder\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := project.Write(project.Config{Dir: dir, Server: "win.example.com", ServerOS: "windows", Port: 22}); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Load(dir, io.Discard)
	p := cfg.Passwords
	if err != nil || p.SSH != "one=two" || p.Sudo != "different" {
		t.Fatalf("password parsing failed: %v", err)
	}
	if Password(project.Config{User: "dev", RDPUser: "dev"}, p) != "one=two" ||
		Password(project.Config{User: "dev", RDPUser: "admin"}, p) != "legacy" {
		t.Fatal("RDP password fallback changed")
	}
}

func TestRDPClients(t *testing.T) {
	for _, tc := range []struct {
		name, folder, login, want  string
		foreground, redirect, fail bool
	}{
		{"MSTSC", "", "admin", "запущен", false, false, false},
		{"SDL", "kit", "admin", "запущен", false, true, false},
		{"X11", "kit", "admin", "завершил работу", true, true, false},
		{"prompt", "", "", "вручную", false, false, false},
		{"failed", "kit", "admin", "запросы", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, feedback := testutil.Terminal(t, "yes\n")
			cfg := project.Config{Server: "server", User: "other", RDPUser: tc.login, Passwords: project.Passwords{RDP: "secret"}}
			if tc.login == "" {
				cfg.User = ""
			}
			called := false
			failed := errors.New("fail")
			c := client{name: tc.name, interactive: tc.foreground, folderRedirect: tc.redirect, launch: func(ctx context.Context, term *cli.IO, got connection) error {
				called = true
				if got.host != "server" || got.folder != tc.folder || got.login != tc.login || (got.password == "secret") != (tc.login != "") {
					t.Fatal("wrong RDP options")
				}
				if tc.foreground {
					if !strings.Contains(feedback.String(), "запросы") {
						t.Fatal("missing prompt")
					}
					if line, err := term.Input.ReadString('\n'); err != nil || line != "yes\n" {
						t.Fatal("stdin unavailable")
					}
				}
				if tc.fail {
					return failed
				}
				return nil
			}}
			err := openClient(t.Context(), a, cfg, "kit", c)
			status := feedback.String()
			if !called || errors.Is(err, failed) != tc.fail || !strings.Contains(status, tc.want) || strings.Contains(status, "secret") || out.Len() > 0 || (tc.fail && strings.Contains(status, "[OK] Клиент RDP")) {
				t.Fatalf("%v %s", err, status)
			}
		})
	}
}
