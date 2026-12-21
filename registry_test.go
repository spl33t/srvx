package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	sish "github.com/spl33t/srvx/srvx-go/commands/sish"
	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	vscode "github.com/spl33t/srvx/srvx-go/commands/vscode"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestFactoriesDescribeEveryFlagAndAlias(t *testing.T) {
	list, err := cli.List(handlers)
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range list {
		t.Run(cmd.ID, func(t *testing.T) {
			for _, name := range append([]string{cmd.ID}, cmd.Aliases...) {
				got, ok := cli.Find(list, strings.ToUpper(name))
				if !ok || got.ID != cmd.ID {
					t.Fatalf("route %s did not resolve", name)
				}
				a, out, feedback := testutil.Terminal(t, "")
				if err := run(t.Context(), a, t.TempDir(), []string{name, "--help"}); err != nil || feedback.Len() != 0 {
					t.Fatalf("help for %s started an action: %v %s", name, err, feedback)
				}
				for _, flag := range cmd.Flags() {
					for _, spelling := range append([]string{flag.Name}, flag.Aliases...) {
						if !strings.Contains(out.String(), spelling) {
							t.Fatalf("help for %s omits %s", name, spelling)
						}
						args := []string{spelling}
						switch flag.Name {
						case "--check-only", "--require-elevated":
							args = append(args, "--run-file", "example.ps1")
						case "--geoid":
							args = append(args, "244")
						case "--port":
							args = append(args, "8443")
						case "--ip":
							args = append(args, "8.8.8.8")
						default:
							if flag.Value != "" {
								args = append(args, "value")
							}
						}
						if _, err := cmd.Prepare(args); err != nil {
							t.Fatalf("option %s was not bound to %s: %v", spelling, flag.Name, err)
						}
					}
				}
			}
		})
	}
}

func TestInvalidSyntaxStopsBeforeProjectOrHandler(t *testing.T) {
	dir := t.TempDir()
	const sensitive = "opaque-payload"
	for _, args := range [][]string{
		{"ssh", "--exec", sensitive, "--run-file", "file"},
		{"ssh", "--require-elevated"},
		{"ssh", "-e", "one", "--exec", sensitive},
		{"code", "--update", "/remote"},
		{"region", "DE", "--region", "US"},
		{"region", "--yes=false"},
		{"region", "--timezone"},
		{"sish", "3000", "--"},
		{"sish", "bad-port"},
		{"sish", "3000", "--port=80"},
		{"region", "--geoid", sensitive},
		{"sish", "install", "--", "node"},
		{"update", "--check=false", "-check"},
		{"version", "--json", sensitive},
		{"ping", "--unknown=" + sensitive},
		{"rdp", sensitive},
	} {
		a, out, feedback := testutil.Terminal(t, "")
		err := run(t.Context(), a, dir, args)
		if err == nil || !strings.Contains(err.Error(), "--help") || strings.Contains(err.Error(), sensitive) || out.Len() != 0 || feedback.Len() != 0 {
			t.Fatalf("%s accepted invalid input or started an action: %v %s", args[0], err, feedback)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("bad syntax modified the project")
	}
}

// Capture the typed value at the real handler boundary, after dispatch.
func captureArgs[T any](t *testing.T, dir, id string, d cli.Definition[T], args ...string) (cli.Invocation, T) {
	t.Helper()
	original := handlers[id]
	defer func() { handlers[id] = original }()
	var got T
	var invocation cli.Invocation
	d.Run = func(_ context.Context, call cli.Invocation, opts T) error {
		got, invocation = opts, call
		return nil
	}
	handlers[id] = d.Register()
	a, _, feedback := testutil.Terminal(t, "")
	if err := run(t.Context(), a, "", append([]string{"--project", dir}, args...)); err != nil || invocation.ClientOS != runtime.GOOS {
		t.Fatalf("%s handler not reached: %v %s", id, err, feedback)
	}
	return invocation, got
}

func TestFactoryDispatchPreservesSpecialArguments(t *testing.T) {
	dir := t.TempDir()
	cfg := project.Defaults(dir)
	cfg.Server, cfg.User, cfg.ServerOS = "server.example.com", "dev", "linux"
	if err := project.Write(cfg); err != nil {
		t.Fatal(err)
	}
	call, code := captureArgs(t, filepath.Join(dir, "missing"), "vscode", vscode.Command(), "code", "-u")
	if !code.Update || call.Config.Server != "" {
		t.Fatal("standalone update loaded a project")
	}
	call, ssh := captureArgs(t, dir, "ssh", sshcmd.Command(), "ssh", "-e", "--project")
	if ssh.Exec != "--project" || call.Config.Server != cfg.Server {
		t.Fatal("literal command or project lost")
	}
	_, script := captureArgs(t, dir, "ssh", sshcmd.Command(), "ssh", "--run-file", "--help", "--check-only")
	if script.RunFile != "--help" || !script.CheckOnly || script.RequireElevated {
		t.Fatal("script flags changed")
	}
	_, tunnel := captureArgs(t, dir, "sish", sish.Command(), "sish", "3000", "--port=8443", "--", "node", "--project", "app", "--help")
	port, err := project.ParseSishHTTPSPort("8443")
	if err != nil || tunnel.Port != port || tunnel.Target.LocalPort.Number() != 3000 || !slices.Equal(tunnel.Child, []string{"node", "--project", "app", "--help"}) {
		t.Fatal("typed ports or child arguments changed")
	}
}
