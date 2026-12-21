package setupwindowsaccess

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

const testReportToken = "0123456789abcdef0123456789abcdef"

func reportProject(t *testing.T, user string) (project.Config, string) {
	t.Helper()
	dir := t.TempDir()
	config := fmt.Sprintf("server = \"win.example.com\"\nserver_os = \"windows\"\ntailscale = true\nuser = %q\n", user)
	if err := os.WriteFile(filepath.Join(dir, project.Filename), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Passwords = project.Passwords{SSH: "loaded-password"}
	marker := filepath.Join(dir, ".srvx-ssh-setup")
	if err := os.WriteFile(marker, []byte(cfg.Server+"\r\n"+testReportToken+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return cfg, marker
}

func TestSetupReportUpdatesUserWithoutReplacingLoadedCredentials(t *testing.T) {
	for _, existing := range []string{"", "manual-user"} {
		cfg, marker := reportProject(t, existing)
		removed := false
		err := importReport(&cfg, io.Discard, func(name string) ([]byte, func(), error) {
			if name != "srvx-ssh-user-"+testReportToken+".txt" {
				t.Fatal("report identity changed")
			}
			return []byte("setup-user\r\n"), func() { removed = true }, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		want := existing
		if want == "" {
			want = "setup-user"
		}
		stored, err := project.Read(cfg.Dir)
		if err != nil || cfg.User != want || stored.User != want || !removed {
			t.Fatalf("report did not preserve the correct user: loaded=%q stored=%q removed=%v err=%v", cfg.User, stored.User, removed, err)
		}
		if cfg.Passwords.SSH != "loaded-password" {
			t.Fatal("import replaced credentials already loaded by project.Load")
		}
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("completed report marker was not removed")
		}
	}
}

func TestSetupReportIgnoresMismatchedMarker(t *testing.T) {
	for _, markerBody := range []string{"another.example.com\n" + testReportToken, "win.example.com\ninvalid-token"} {
		cfg, marker := reportProject(t, "")
		if err := os.WriteFile(marker, []byte(markerBody), 0600); err != nil {
			t.Fatal(err)
		}
		err := importReport(&cfg, io.Discard, func(string) ([]byte, func(), error) {
			t.Fatal("a mismatched marker must not read Taildrop files")
			return nil, nil, nil
		})
		if err != nil || cfg.User != "" {
			t.Fatalf("mismatched marker changed project: %v", err)
		}
	}
}

func TestSetupReportRejectsInvalidUserAndChangedServer(t *testing.T) {
	for _, changeServer := range []bool{false, true} {
		cfg, marker := reportProject(t, "")
		removed := false
		err := importReport(&cfg, io.Discard, func(string) ([]byte, func(), error) {
			user := "invalid user & command"
			if changeServer {
				user = "setup-user"
				data := "server = \"another.example.com\"\nserver_os = \"windows\"\n"
				if err := os.WriteFile(filepath.Join(cfg.Dir, project.Filename), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			return []byte(user), func() { removed = true }, nil
		})
		if err != nil || removed || cfg.User != "" {
			t.Fatalf("invalid or stale report was accepted: %v", err)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatal("unconsumed report marker was removed")
		}
		stored, err := project.Read(cfg.Dir)
		if err != nil || stored.User != "" {
			t.Fatalf("invalid or stale report changed saved user: %v", err)
		}
	}
}

func TestUnreadableReportLeavesProjectAndMarkerIntact(t *testing.T) {
	cfg, marker := reportProject(t, "")
	var feedback strings.Builder
	err := importReport(&cfg, &feedback, func(string) ([]byte, func(), error) {
		return []byte("valid-prefix"), func() { t.Fatal("report removed") }, errors.New("больше 256 байт")
	})
	stored, readErr := project.Read(cfg.Dir)
	if err != nil || readErr != nil || stored.User != "" || cfg.User != "" || readMarker(cfg) != testReportToken || !strings.Contains(feedback.String(), "256") || strings.Contains(feedback.String(), testReportToken) {
		t.Fatalf("rejected report %s: %v %v %s", marker, err, readErr, &feedback)
	}
}
