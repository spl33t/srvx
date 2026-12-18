package lxqt

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestInstallerUsesLocalPayload(t *testing.T) {
	source, err := os.ReadFile("files/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	vnc, https := "A'$\\&!b9", "$'\\Safe_HTTPS_123!"
	body := installerScript("dev'ops", vnc, https)
	if !bytes.HasPrefix(source, []byte("#!/usr/bin/env bash\n")) {
		t.Fatal("Bash installer is missing its interpreter")
	}
	want := strings.ReplaceAll(string(source), "\r\n", "\n")
	want = strings.ReplaceAll(want, "__VNC_PASSWORD_B64__", base64.StdEncoding.EncodeToString([]byte(vnc)))
	want = strings.ReplaceAll(want, "__HTTPS_PASSWORD_B64__", base64.StdEncoding.EncodeToString([]byte(https)))
	if body != "export DESKTOP_USER='dev'\"'\"'ops'\n"+want {
		t.Fatal("Go changed or truncated the local Ubuntu installer")
	}
	for _, forbidden := range []string{"__VNC_PASSWORD_B64__", "__HTTPS_PASSWORD_B64__", "\r", vnc, https} {
		if strings.Contains(body, forbidden) {
			t.Fatal("installer contains a placeholder, CRLF, or unencoded password")
		}
	}
}

func TestConfirmPassword(t *testing.T) {
	for _, tt := range []struct {
		name, password, confirmation string
		min, max                     int
		valid                        bool
	}{
		{"VNC", "12345678", "12345678", 8, 8, true},
		{"VNC symbols", "A'$\\&!b9", "A'$\\&!b9", 8, 8, true},
		{"VNC too short", "1234567", "1234567", 8, 8, false},
		{"VNC too long", "123456789", "123456789", 8, 8, false},
		{"mismatch", "12345678", "1234567X", 8, 8, false},
		{"non ASCII", "пароль12", "пароль12", 8, 8, false},
		{"space", "1234 678", "1234 678", 8, 8, false},
		{"control", "1234\x7f678", "1234\x7f678", 8, 8, false},
		{"HTTPS min", strings.Repeat("X", 12), strings.Repeat("X", 12), 12, 128, true},
		{"HTTPS max", strings.Repeat("X", 128), strings.Repeat("X", 128), 12, 128, true},
		{"HTTPS too short", strings.Repeat("X", 11), strings.Repeat("X", 11), 12, 128, false},
		{"HTTPS too long", strings.Repeat("X", 129), strings.Repeat("X", 129), 12, 128, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := []string{tt.password, tt.confirmation}
			got, err := confirmPassword(func(string) (string, error) {
				value := values[0]
				values = values[1:]
				return value, nil
			}, "VNC/HTTPS", tt.min, tt.max)
			if tt.valid && (err != nil || got != tt.password) || !tt.valid && (err == nil || got != "") {
				t.Fatalf("valid = %t, error = %v", tt.valid, err)
			}
			if err != nil && (strings.Contains(err.Error(), tt.password) || strings.Contains(err.Error(), tt.confirmation)) {
				t.Fatal("password leaked into the error message")
			}
		})
	}
	inputErr := errors.New("terminal closed")
	if _, err := confirmPassword(func(string) (string, error) { return "", inputErr }, "VNC", 8, 8); !errors.Is(err, inputErr) {
		t.Fatalf("input error = %v", err)
	}
}

func TestInstallChecksPrivilegesBeforePasswords(t *testing.T) {
	a, out, _ := testutil.Terminal(t, "")
	err := installDesktop(t.Context(), a, project.Config{Server: "linux.example.com", User: "dev", Sudo: false})
	if err == nil || !strings.Contains(err.Error(), "auto_sudo=true") || out.Len() != 0 {
		t.Fatalf("privilege check = %v, output: %s", err, out)
	}
}

func TestInstallerTransportAndFailureHandling(t *testing.T) {
	for _, tt := range []struct {
		name, wantSteps, cancelAt string
		root, noPassword          bool
		firstUploadErr, runErr    error
		wantCode                  int
	}{
		{name: "sudo password", wantSteps: "upload,run,clean"},
		{name: "root", root: true, wantSteps: "upload,run,clean"},
		{name: "passwordless sudo", noPassword: true, wantSteps: "upload,run,clean"},
		{name: "transfer disconnect does not rerun installer", firstUploadErr: cli.Code(255), wantSteps: "upload,clean", wantCode: 255},
		{name: "transfer failed", firstUploadErr: cli.Code(42), wantSteps: "upload,clean", wantCode: 42},
		{name: "installer failed", runErr: cli.Code(43), wantSteps: "upload,run,clean", wantCode: 43},
		{name: "SSH disconnect never retries installer", runErr: cli.Code(255), wantSteps: "upload,run,clean", wantCode: 255},
		{name: "cancel transfer", cancelAt: "upload", firstUploadErr: cli.Code(255), wantSteps: "upload,clean", wantCode: 130},
		{name: "cancel installer", cancelAt: "run", runErr: cli.Code(255), wantSteps: "upload,run,clean", wantCode: 130},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, out, errs := testutil.Terminal(t, "")
			cfg := project.Config{Server: "linux.example.com", User: "dev", Sudo: true, PasswordFile: filepath.Join(t.TempDir(), "password.txt")}
			if tt.firstUploadErr == cli.Code(255) && tt.cancelAt == "" {
				cfg.Key = filepath.Join(t.TempDir(), "my_key")
				if err := os.WriteFile(cfg.Key, []byte("test key"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tt.root {
				cfg.User = "root"
			}
			if !tt.noPassword {
				cfg.Passwords = project.Passwords{SSH: "ssh-only", Sudo: "sudo-only"}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			secrets := []string{"Vnc12!?9", "Vnc12!?9", "SecureHTTPS12!?", "SecureHTTPS12!?"}
			var steps []string
			var remote string
			var authenticated sshcmd.Auth
			uploads := 0
			actions := installerActions{
				secret: func(string) (string, error) {
					value := secrets[0]
					secrets = secrets[1:]
					return value, nil
				},
				withAuth: func(ctx context.Context, cfg project.Config, p project.Passwords, run func(sshcmd.Auth) error) error {
					return run(sshcmd.Auth{})
				},
				run: func(ctx context.Context, errs io.Writer, cfg project.Config, auth sshcmd.Auth, shell string, in io.Reader, stdout io.Writer, flags ...string) error {
					if !slices.Contains(flags, "-T") || !slices.Contains(flags, "StrictHostKeyChecking=accept-new") {
						t.Fatalf("missing SSH flags: %v", flags)
					}
					input, err := io.ReadAll(in)
					if err != nil {
						t.Fatal(err)
					}
					if strings.HasPrefix(shell, "umask 077; cat > ") {
						steps = append(steps, "upload")
						uploads++
						name := strings.TrimPrefix(shell, "umask 077; cat > ")
						if !strings.HasPrefix(name, "./.srvx-lxqt-") || remote != "" && remote != name {
							t.Fatalf("unexpected remote path: %q", name)
						}
						remote, authenticated = name, auth
						if !bytes.HasPrefix(input, []byte("export DESKTOP_USER=")) || len(input) < 1000 {
							t.Fatal("installer was not transferred via stdin")
						}
						if tt.cancelAt == "upload" {
							cancel()
						}
						if uploads == 1 {
							return tt.firstUploadErr
						}
						return nil
					}
					steps = append(steps, "run")
					wantShell, wantInput := "sudo -S -p '' -- bash "+remote, "sudo-only\n"
					if tt.root {
						wantShell, wantInput = "bash "+remote, ""
					} else if tt.noPassword {
						wantShell, wantInput = "sudo -n -- bash "+remote, ""
					}
					if shell != wantShell || string(input) != wantInput || auth != authenticated {
						t.Fatal("installer used the wrong shell, sudo input, or SSH authentication")
					}
					fmt.Fprintln(stdout, "server installer output")
					if tt.cancelAt == "run" {
						cancel()
					}
					return tt.runErr
				},
				clean: func(_ io.Writer, _ project.Config, auth sshcmd.Auth, shell string) {
					steps = append(steps, "clean")
					if shell != "rm -f -- "+remote || auth != authenticated {
						t.Fatal("cleanup used the wrong file or authentication")
					}
				},
			}
			err := install(ctx, a, cfg, actions)
			if cli.ExitCode(err) != tt.wantCode || strings.Join(steps, ",") != tt.wantSteps {
				t.Fatalf("error = %v, actions = %v; want code %d, actions %s", err, steps, tt.wantCode, tt.wantSteps)
			}
			if (err == nil) != strings.Contains(out.String(), "[OK]") {
				t.Fatalf("incorrect installation result: %v, %s", err, out)
			}
			for _, secret := range []string{"Vnc12!?9", "SecureHTTPS12!?", "ssh-only", "sudo-only"} {
				if strings.Contains(out.String()+errs.String(), secret) {
					t.Fatal("credentials leaked into installer output")
				}
			}
		})
	}
}
