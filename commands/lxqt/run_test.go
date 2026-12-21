package lxqt

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestDesktopWorkflow(t *testing.T) {
	active := serviceStatus{unitStatus{"loaded", "active"}, unitStatus{"loaded", "active"}}
	missing := serviceStatus{unitStatus{"not-found", "inactive"}, unitStatus{"not-found", "inactive"}}
	stopped := serviceStatus{unitStatus{"loaded", "active"}, unitStatus{"loaded", "failed"}}
	partial := serviceStatus{unitStatus{"loaded", "active"}, unitStatus{"not-found", "inactive"}}
	sshErr := errors.New("Permission denied (publickey)")
	portErr := errors.New("connection refused")
	installErr := cli.Code(42)
	browserErr := errors.New("browser launcher missing")
	for _, tt := range []struct {
		name, input, server, wantText, wantSteps string
		status                                   serviceStatus
		sshErr, portErr, installErr, browserErr  error
		wantErr                                  error
		noKey, wantMenu, forceInstall            bool
	}{
		{name: "active", status: active, wantText: "[OK] Сервисы", wantSteps: "ssh,browser"},
		{name: "missing", status: missing, input: "3\n", wantText: "не установлен (службы не найдены)", wantSteps: "ssh", wantMenu: true},
		{name: "stopped", status: stopped, input: "3\n", wantText: "loaded / failed", wantSteps: "ssh", wantMenu: true},
		{name: "partial", status: partial, input: "3\n", wantText: "Установка LXQt / noVNC неполная", wantSteps: "ssh", wantMenu: true},
		{name: "SSH failed but port open", sshErr: sshErr, wantText: "Permission denied", wantSteps: "ssh,port,browser"},
		{name: "no credentials and port open", noKey: true, wantText: "Порт 6080 доступен", wantSteps: "ssh,port,browser"},
		{name: "unreachable default exit", sshErr: sshErr, portErr: portErr, input: "\n", wantText: "Это не означает, что он не установлен", wantSteps: "ssh,port", wantMenu: true},
		{name: "no credentials and port closed", noKey: true, portErr: portErr, input: "3\n", wantText: "connection refused", wantSteps: "ssh,port", wantMenu: true},
		{name: "force browser", status: stopped, input: "2\n", wantText: "URL: https://", wantSteps: "ssh,browser", wantMenu: true},
		{name: "install then browser", status: missing, input: "1\n", wantText: "Установка завершена", wantSteps: "ssh,install,browser", wantMenu: true},
		{name: "failed install", status: missing, input: "1\n", installErr: installErr, wantErr: installErr, wantSteps: "ssh,install", wantMenu: true},
		{name: "invalid choice retries", status: missing, input: "bad\n2\n", wantText: "Введите 1, 2 или 3", wantSteps: "ssh,browser", wantMenu: true},
		{name: "browser failure", status: active, browserErr: browserErr, wantErr: browserErr, wantSteps: "ssh,browser"},
		{name: "IPv6", server: "2001:db8::1", status: active, wantText: "https://[2001:db8::1]:6080/vnc.html", wantSteps: "ssh,browser"},
		{name: "explicit installation skips readiness probe", forceInstall: true, wantText: "Установка завершена", wantSteps: "install,browser"},
		{name: "explicit installation failure", forceInstall: true, installErr: installErr, wantErr: installErr, wantSteps: "install"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, out, errs := testutil.Terminal(t, tt.input)
			cfg := project.Config{Server: "linux.example.com", ServerOS: "linux", User: "dev", LXQtUser: "desktop", Key: filepath.Join(t.TempDir(), "my_key")}
			if tt.server != "" {
				cfg.Server = tt.server
			}
			if !tt.noKey {
				if err := os.WriteFile(cfg.Key, []byte("test key"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var steps []string
			actions := desktopActions{
				services: func(context.Context, project.Config) (serviceStatus, error) {
					steps = append(steps, "ssh")
					if tt.noKey {
						return serviceStatus{}, sshcmd.ErrNoCredentials
					}
					return tt.status, tt.sshErr
				},
				port: func(context.Context, project.Config) error {
					steps = append(steps, "port")
					return tt.portErr
				},
				install: func(context.Context, *cli.IO, project.Config) error {
					steps = append(steps, "install")
					return tt.installErr
				},
				browser: func(address string) error {
					steps = append(steps, "browser")
					want := "https://linux.example.com:6080/vnc.html"
					if tt.server != "" {
						want = "https://[2001:db8::1]:6080/vnc.html"
					}
					if address != want {
						t.Errorf("URL = %q, want %q", address, want)
					}
					return tt.browserErr
				},
			}
			err := openDesktop(t.Context(), a, cfg, actions, tt.forceInstall)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got := strings.Join(steps, ","); got != tt.wantSteps {
				t.Errorf("actions = %s, want %s", got, tt.wantSteps)
			}
			if text := out.String() + errs.String(); tt.wantText != "" && !strings.Contains(text, tt.wantText) {
				t.Errorf("missing %q in %s", tt.wantText, text)
			}
			if strings.Contains(out.String(), "[1]") != tt.wantMenu {
				t.Errorf("unexpected menu: %s", out)
			}
			if tt.sshErr != nil && strings.Contains(out.String(), "не установлен (службы не найдены)") {
				t.Error("SSH failure was reported as a missing installation")
			}
			if tt.installErr != nil && strings.Contains(errs.String(), "[OK] Установка завершена") {
				t.Error("failed installation reported success")
			}
		})
	}
}

func TestDesktopCancellationStopsFallbackAndBrowser(t *testing.T) {
	a, out, _ := testutil.Terminal(t, "1\n")
	cfg := project.Config{Server: "linux.example.com", Key: filepath.Join(t.TempDir(), "my_key")}
	if err := os.WriteFile(cfg.Key, []byte("test key"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := openDesktop(ctx, a, cfg, desktopActions{
		services: func(context.Context, project.Config) (serviceStatus, error) {
			cancel()
			return serviceStatus{}, context.Canceled
		},
	}, false)
	if !errors.Is(err, context.Canceled) || strings.Contains(out.String(), "[1]") {
		t.Fatalf("cancellation = %v, output: %s", err, out)
	}
}

func TestDesktopRejectsWindowsBeforeProbing(t *testing.T) {
	a, _, _ := testutil.Terminal(t, "")
	if err := openDesktop(t.Context(), a, project.Config{ServerOS: "windows"}, desktopActions{}, false); err == nil {
		t.Fatal("Windows server was accepted")
	}
}

func TestUnifiedCommandOptions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		args    []string
		install bool
	}{
		{name: "lxqt"},
		{name: "desktop"},
		{name: "lxqt", args: []string{"--install"}, install: true},
		{name: "desktop", args: []string{"--install"}, install: true},
		{name: "install-lxqt", install: true},
		{name: "INSTALL_LXQT", install: true},
		{name: "installlxqt", install: true},
	} {
		args, err := Command().Parse(tt.args)
		install := forceInstallation(cli.Invocation{Name: tt.name, Options: args})
		if err != nil || install != tt.install {
			t.Errorf("options %s %v: install %t, error %v", tt.name, tt.args, install, err)
		}
	}
	if _, err := Command().Parse([]string{"--unknown"}); err == nil {
		t.Fatal("unknown option was accepted")
	}
}

func TestParseSystemctlStates(t *testing.T) {
	output := "Id=lxqt-vnc.service\nLoadState=loaded\nActiveState=active\n\n" +
		"ActiveState=inactive\nId=lxqt-novnc.service\nLoadState=not-found\n"
	for _, data := range []string{output, strings.ReplaceAll(output, "\n", "\r\n")} {
		status, err := parseServiceStatus(data)
		if err != nil || status.ready() || status.vnc.active != "active" || status.novnc.load != "not-found" {
			t.Fatalf("status = %+v, error = %v", status, err)
		}
	}
	for _, data := range []string{"", "SSH banner\n", "Id=lxqt-vnc.service\nLoadState=loaded\nActiveState=active\n", strings.ReplaceAll(output, "LoadState=", "Other=")} {
		if _, err := parseServiceStatus(data); err == nil {
			t.Fatalf("accepted incomplete status: %q", data)
		}
	}
}
