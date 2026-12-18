package installdocker

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestInstallerTransport(t *testing.T) {
	for _, scenario := range []string{"root", "sudo", "passwordless", "upload failure", "install failure", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			a, out, feedback := testutil.Terminal(t, "")
			cfg := project.Config{Server: "linux.example.com", User: "deploy", Sudo: true}
			if scenario == "root" {
				cfg.User = "root"
			} else if scenario != "passwordless" {
				cfg.Passwords.Sudo = "private-sudo-password"
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var uploaded, cleaned, calls int
			remoteFailure := cli.Code(42)
			err := install(ctx, a, cfg, actions{
				withAuth: func(_ context.Context, _ project.Config, _ project.Passwords, run func(sshcmd.Auth) error) error {
					return run(sshcmd.Auth{})
				},
				run: func(_ context.Context, _ io.Writer, _ project.Config, _ sshcmd.Auth, shell string, input io.Reader, output io.Writer, _ ...string) error {
					calls++
					body, err := io.ReadAll(input)
					if err != nil {
						t.Fatal(err)
					}
					if calls == 1 {
						if !strings.HasPrefix(shell, "umask 077; cat > ") || !strings.HasPrefix(string(body), "#!/usr/bin/env bash\n") || strings.Contains(string(body), "\r") {
							t.Fatal("installer was not transferred privately with Unix line endings")
						}
						uploaded++
						if scenario == "upload failure" {
							return remoteFailure
						}
						if scenario == "cancel" {
							cancel()
						}
						return nil
					}
					wantInput, wantPrefix := "", "bash "
					if cfg.User != "root" {
						wantPrefix = "sudo -n -- bash "
						if cfg.Passwords.Sudo != "" {
							wantInput, wantPrefix = cfg.Passwords.Sudo+"\n", "sudo -S -p '' -- bash "
						}
					}
					if string(body) != wantInput || !strings.HasPrefix(shell, wantPrefix) || strings.Contains(shell, "private-sudo-password") {
						t.Fatal("sudo credentials must travel only over stdin")
					}
					if scenario == "install failure" {
						return remoteFailure
					}
					_, err = io.WriteString(output, "remote installation output\n")
					return err
				},
				clean: func(_ io.Writer, _ project.Config, _ sshcmd.Auth, shell string) {
					cleaned++
					if !strings.HasPrefix(shell, "rm -f -- './.srvx-docker-") {
						t.Fatal("unexpected cleanup target")
					}
				},
			})
			wantCode := 0
			if strings.HasSuffix(scenario, "failure") {
				wantCode = 42
			} else if scenario == "cancel" {
				wantCode = 130
			}
			if cli.ExitCode(err) != wantCode || uploaded != 1 || cleaned != 1 || out.Len() != 0 || strings.Contains(feedback.String(), "private-sudo-password") {
				t.Fatalf("result=%v uploads=%d cleanups=%d stdout=%s", err, uploaded, cleaned, out)
			}
			if (scenario == "upload failure" || scenario == "cancel") && calls != 1 {
				t.Fatal("installer ran after failed or cancelled upload")
			}
			if err != nil && strings.Contains(feedback.String(), "[OK]") {
				t.Fatal("failed installation reported success")
			}
		})
	}
}

func TestInstallerRejectsInvalidInvocationBeforeSSH(t *testing.T) {
	for _, cfg := range []project.Config{
		{ServerOS: "windows", User: "root"},
		{Server: "linux.example.com", User: "deploy", Sudo: false},
		{Server: "linux.example.com", Sudo: true},
	} {
		a, _, _ := testutil.Terminal(t, "")
		if err := install(t.Context(), a, cfg, actions{}); err == nil {
			t.Fatal("invalid installation reached SSH")
		}
	}
	a, _, _ := testutil.Terminal(t, "")
	if err := Index(t.Context(), cli.Invocation{Terminal: a, Args: []string{"--unknown"}}); err == nil {
		t.Fatal("unknown argument accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := install(ctx, a, project.Config{Server: "linux.example.com", User: "root"}, actions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled installation: %v", err)
	}
}
