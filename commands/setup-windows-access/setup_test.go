package setupwindowsaccess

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

func TestSetupModesFallbackAndSave(t *testing.T) {
	for _, mode := range []string{"Full", "OpenSSHOnly"} {
		for _, outcome := range []string{"winrm", "rdp", "cancel"} {
			t.Run(mode+"-"+outcome, func(t *testing.T) {
				cfg, _ := reportProject(t, "")
				a, _, feedback := testutil.Terminal(t, "")
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				calls := ""
				err := configureRemote(ctx, a, cfg, mode, "node", func(_ context.Context, _ *cli.IO, _ project.Config, got string) (string, error) {
					calls += "w"
					if got != mode {
						t.Fatal(got)
					}
					if outcome == "winrm" {
						return "domain\\user", nil
					}
					if outcome == "cancel" {
						cancel()
					}
					return "", errors.New("unavailable")
				}, func(_ context.Context, _ *cli.IO, _ project.Config, got, address string) error {
					calls += "r"
					if got != mode || address != "node" {
						t.Fatal("wrong RDP target")
					}
					return cli.Code(2)
				})
				if outcome == "winrm" && (err != nil || calls != "w") || outcome == "cancel" && (!errors.Is(err, context.Canceled) || calls != "w") ||
					outcome == "rdp" && (err != cli.Code(2) || calls != "wr" || !strings.Contains(feedback.String(), "Переходим к RDP")) {
					t.Fatalf("%s %v", calls, err)
				}
				stored, err := project.Read(cfg.Dir)
				if err != nil || (stored.User == "user") != (mode == "Full" && outcome == "winrm") {
					t.Fatalf("saved %q %v", stored.User, err)
				}
			})
		}
	}
}

func TestKitDeliveryNeverPrintsInlineScript(t *testing.T) {
	for _, success := range []string{"smb", "taildrop", "files", "text", "manual", "cancel"} {
		t.Run(success, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a, out, feedback := testutil.Terminal(t, "")
			cfg := project.Config{Tailscale: true}
			calls := ""
			ops := kitActions{
				smb: func(context.Context, io.Writer, project.Config, string, []string) error {
					calls += "s"
					if success == "smb" {
						return nil
					}
					if success == "cancel" {
						cancel()
					}
					return errors.New("smb")
				},
				send: func(context.Context, string, []string) error {
					calls += "t"
					if success == "taildrop" {
						return nil
					}
					return errors.New("send")
				},
				clipboard: func(_ context.Context, _ io.Writer, _ []string, text string) (bool, error) {
					calls += "c"
					if !strings.Contains(text, testReportToken) || !strings.Contains(text, "-ReportTarget") {
						t.Fatal("missing report parameters")
					}
					if success == "manual" {
						return false, errors.New(text)
					}
					return success == "files", nil
				},
			}
			bundle := setupKit{mode: "OpenSSHOnly", files: []string{"file"}, dir: "kit-dir", base: "setup", target: "100.64.0.1", token: testReportToken}
			kit, err := bundle.deliver(ctx, a, cfg, "server", ops)
			log := out.String() + feedback.String()
			want := "stc"
			if success == "smb" || success == "cancel" {
				want = "s"
			} else if success == "taildrop" {
				want = "st"
			}
			if calls != want || errors.Is(err, context.Canceled) != (success == "cancel") || (kit == "kit-dir") != (success == "manual") || strings.Contains(log, testReportToken) || strings.Contains(log, "-ReportTarget") || strings.Contains(log, "-RequireElevated") || out.Len() != 0 {
				t.Fatalf("%v %s %s", err, kit, calls)
			}
			if success == "manual" && (!strings.Contains(log, "kit-dir") || !strings.Contains(log, "setup.cmd")) {
				t.Fatal("missing instructions")
			}
		})
	}
}

func TestCopyDesktop(t *testing.T) {
	dir := t.TempDir()
	files := []string{filepath.Join(dir, "one"), filepath.Join(dir, "two")}
	for _, file := range files {
		if err := os.WriteFile(file, []byte(filepath.Base(file)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	err := copyDesktop(t.Context(), files, func(path string, data []byte, mode os.FileMode) error {
		want := filepath.Base(files[count])
		if path != `Users\Public\Desktop\`+want || string(data) != want || mode != 0600 {
			t.Fatal(path)
		}
		count++
		if count == 2 {
			return os.ErrPermission
		}
		return nil
	})
	if !errors.Is(err, os.ErrPermission) || count != 2 || !strings.Contains(err.Error(), "two") {
		t.Fatalf("%d: %v", count, err)
	}
}
