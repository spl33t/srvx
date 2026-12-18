package installdocker

import (
	"context"
	"io"
	"strings"
	"testing"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestEnsureDocker(t *testing.T) {
	for _, tt := range []struct {
		name, state, answer, failAt, wantSteps string
		wantCode                               int
		wantPrompt                             bool
	}{
		{name: "already ready", state: "ready\r\n", wantSteps: "check"},
		{name: "install missing Docker", state: "missing-docker auto", answer: "y\n", wantPrompt: true, wantSteps: "check,auth,upload,install,clean"},
		{name: "install missing Compose", state: "missing-compose auto", answer: "да\n", wantPrompt: true, wantSteps: "check,auth,upload,install,clean"},
		{name: "declined", state: "missing-docker auto", answer: "n\n", wantPrompt: true, wantCode: 1, wantSteps: "check"},
		{name: "Enter declines", state: "missing-compose auto", answer: "\n", wantPrompt: true, wantCode: 1, wantSteps: "check"},
		{name: "closed input", state: "missing-docker auto", wantPrompt: true, wantCode: 1, wantSteps: "check"},
		{name: "unsupported distribution", state: "missing-docker manual", answer: "y\n", wantCode: 1, wantSteps: "check"},
		{name: "Compose on unsupported distribution", state: "missing-compose manual", answer: "y\n", wantCode: 1, wantSteps: "check"},
		{name: "unexpected response", state: "unexpected", answer: "y\n", wantCode: 1, wantSteps: "check"},
		{name: "empty response", answer: "y\n", wantCode: 1, wantSteps: "check"},
		{name: "SSH or daemon error", state: "missing-docker auto", failAt: "check", answer: "y\n", wantCode: 42, wantSteps: "check"},
		{name: "cancelled check", state: "missing-docker auto", failAt: "cancel", answer: "y\n", wantCode: 130, wantSteps: "check"},
		{name: "upload failed", state: "missing-docker auto", answer: "y\n", failAt: "upload", wantPrompt: true, wantCode: 42, wantSteps: "check,auth,upload,clean"},
		{name: "installation failed", state: "missing-docker auto", answer: "y\n", failAt: "install", wantPrompt: true, wantCode: 42, wantSteps: "check,auth,upload,install,clean"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, out, feedback := testutil.Terminal(t, tt.answer)
			cfg := project.Config{Server: "linux.example.com", User: "deploy", Sudo: true, Passwords: project.Passwords{Sudo: "private-sudo-password"}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var steps []string
			err := ensure(ctx, a, cfg, sshcmd.Auth{}, actions{
				withAuth: func(_ context.Context, _ project.Config, _ project.Passwords, run func(sshcmd.Auth) error) error {
					steps = append(steps, "auth")
					return run(sshcmd.Auth{})
				},
				run: func(runCtx context.Context, _ io.Writer, _ project.Config, _ sshcmd.Auth, shell string, input io.Reader, output io.Writer, _ ...string) error {
					step := "install"
					if len(steps) == 0 {
						step = "check"
					} else if strings.HasPrefix(shell, "umask 077; cat > ") {
						step = "upload"
					}
					steps = append(steps, step)
					body, err := io.ReadAll(input)
					if err != nil {
						t.Fatal(err)
					}
					if step != "upload" && (string(body) != cfg.Passwords.Sudo+"\n" || !strings.HasPrefix(shell, "sudo -S -p '' -- bash ") || strings.Contains(shell, cfg.Passwords.Sudo)) {
						t.Fatal("root check or installation did not preserve private sudo input")
					}
					if step == "check" {
						if _, ok := runCtx.Deadline(); !ok {
							t.Fatal("Docker check has no timeout")
						}
						if tt.failAt == "cancel" {
							cancel()
							return ctx.Err()
						}
						if _, err := io.WriteString(output, tt.state); err != nil {
							return err
						}
					}
					if step == tt.failAt {
						return cli.Code(42)
					}
					return nil
				},
				clean: func(io.Writer, project.Config, sshcmd.Auth, string) { steps = append(steps, "clean") },
			})
			if cli.ExitCode(err) != tt.wantCode || strings.Join(steps, ",") != tt.wantSteps {
				t.Fatalf("result=%v steps=%v, want code=%d steps=%s", err, steps, tt.wantCode, tt.wantSteps)
			}
			if strings.Contains(feedback.String(), "[y/N]") != tt.wantPrompt {
				t.Fatalf("unexpected confirmation prompt: %s", feedback)
			}
			if tt.wantPrompt && !strings.Contains(feedback.String(), "srvx install-docker") {
				t.Fatal("missing separate installation instructions")
			}
			if out.Len() != 0 || strings.Contains(feedback.String(), cfg.Passwords.Sudo) {
				t.Fatal("feedback used stdout or revealed credentials")
			}
			if err != nil && strings.Contains(feedback.String(), "[OK]") {
				t.Fatal("failed check or installation reported success")
			}
		})
	}
}
