package winrmcmd

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/masterzen/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestInvalidCommandDoesNotConnect(t *testing.T) {
	for _, tc := range []struct {
		args []string
		os   string
	}{
		{[]string{"--exec"}, "windows"},
		{[]string{"--exec", " "}, "windows"},
		{[]string{"--exec", "Get-Date", "extra"}, "windows"},
		{[]string{"--unknown", "Get-Date"}, "windows"},
		{[]string{"--exec", "Get-Date"}, "linux"},
	} {
		a, out, _ := testutil.Terminal(t, "")
		// Empty actions fail immediately if validation attempts network access.
		opts, err := Command().Parse(tc.args)
		if err == nil {
			err = execute(t.Context(), cli.Invocation{Terminal: a, Config: project.Config{ServerOS: tc.os}, Options: opts}, actions{})
		}
		if err == nil || out.Len() != 0 {
			t.Fatalf("invalid command accepted: %q, %s: %v", tc.args, tc.os, err)
		}
	}
	a, _, _ := testutil.Terminal(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := execute(ctx, cli.Invocation{Terminal: a, Config: project.Config{ServerOS: "windows"}, Options: testutil.Options(t, Command(), "--exec", "Get-Date")}, actions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestCommandPreservesOutputAndRemoteExit(t *testing.T) {
	for _, option := range []string{"--exec", "-e"} {
		a, out, feedback := testutil.Terminal(t, "")
		cfg := project.Config{ServerOS: "windows", Server: "windows.example.com", RDPUser: "Administrator"}
		client := new(winrm.Client)
		const script = "Write-Output 'Привет'; exit 17"
		connected, executed := false, false
		err := execute(t.Context(), cli.Invocation{Terminal: a, Config: cfg, Options: testutil.Options(t, Command(), option, script)}, actions{
			connect: func(_ context.Context, terminal *cli.IO, received project.Config) (*winrm.Client, string, error) {
				connected = true
				if terminal != a || received.Server != cfg.Server || received.RDPUser != cfg.RDPUser {
					t.Fatal("WinRM did not receive the loaded project and terminal")
				}
				return client, cfg.RDPUser, nil
			},
			run: func(_ context.Context, errs io.Writer, received *winrm.Client, command string, input io.ReadCloser, stdout io.Writer) error {
				executed = true
				defer input.Close()
				if !connected || received != client || errs != a.Err || stdout != a.Out {
					t.Fatal("WinRM connection or output streams were replaced")
				}
				if command != powershell.Command(powershell.UTF8Input+script) {
					t.Fatal("PowerShell script was not encoded for remote execution")
				}
				data, err := io.ReadAll(input)
				if err != nil || len(data) != 0 {
					t.Fatal("noninteractive command unexpectedly reads terminal input")
				}
				_, _ = io.WriteString(stdout, "payload")
				_, _ = io.WriteString(errs, "diagnostic")
				return cli.Code(17)
			},
		})
		if !executed || cli.ExitCode(err) != 17 || out.String() != "payload" || feedback.String() != "diagnostic" {
			t.Fatalf("remote result was lost: %v, output=%s, stderr=%s", err, out, feedback)
		}
		if strings.Contains(out.String(), script) || strings.Contains(feedback.String(), script) {
			t.Fatal("remote script was printed in the terminal")
		}
	}
}
