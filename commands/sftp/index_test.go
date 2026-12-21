package sftp

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func TestSFTPLoginAndProfile(t *testing.T) {
	for _, tc := range []struct {
		name, key, password   string
		rejected, convertFail bool
		want                  credentials
		status                string
		mode                  int
	}{
		{"prefer key", "identity", "secret", false, false, credentials{key: "prepared"}, "выбран SSH-ключ", 5},
		{"conversion failed", "identity", "secret", false, true, credentials{password: "secret"}, "PPK", 1},
		{"rejected", "identity", "secret", true, false, credentials{password: "secret"}, "не прошла", 1},
		{"password", "", "secret", false, false, credentials{password: "secret"}, "сохранённый пароль", 1},
		{"prompt", "", "", false, false, credentials{}, "Введите", 2},
		{"conversion failed prompt", "identity", "", false, true, credentials{}, "Введите", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := project.Config{Server: "server", User: "user", Key: tc.key, Passwords: project.Passwords{SSH: tc.password}}
			var status strings.Builder
			login, err := chooseLogin(t.Context(), &status, cfg, func() bool {
				if tc.key == "" {
					t.Fatal("unexpected SSH check")
				}
				return !tc.rejected
			}, func() (string, error) {
				if tc.rejected {
					t.Fatal("rejected key converted")
				}
				if tc.convertFail {
					return "", errors.New("secret")
				}
				return "prepared", nil
			})
			if err != nil || login != tc.want || !strings.Contains(status.String(), tc.status) || strings.Contains(status.String(), "secret") {
				t.Fatalf("%v %v %s", login, err, &status)
			}
			path := ""
			if login.password != "" {
				path = "private-file"
			}
			line := strings.Join(winSCPArgs(cfg, login.key, path), " ")
			if strings.Contains(line, "secret") || strings.Contains(line, "/privatekey=prepared") != (tc.mode == 5) || strings.Contains(line, "/passwordsfromfiles /password=private-file") != (tc.mode == 1) {
				t.Fatal("unexpected WinSCP credential arguments")
			}
			dir := t.TempDir()
			if err := filezillaProfile(dir, cfg, login); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "filezilla", "sitemanager.xml"))
			var profile siteFile
			if err != nil || xml.Unmarshal(data, &profile) != nil || profile.Site.Keyfile != login.key || profile.Site.LogonType != tc.mode || (profile.Site.Password != nil) != (login.password != "") {
				t.Fatalf("invalid profile: %v", err)
			}
		})
	}
}

func TestCancelledKeyConversionNeverFallsBack(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := project.Config{Key: "identity", Passwords: project.Passwords{SSH: "secret"}}
	var status strings.Builder
	login, err := chooseLogin(ctx, &status, cfg, func() bool { return true }, func() (string, error) { cancel(); return "", ctx.Err() })
	if !errors.Is(err, context.Canceled) || login != (credentials{}) || strings.Contains(status.String(), "парол") {
		t.Fatalf("unexpected fallback: %s", &status)
	}
}
