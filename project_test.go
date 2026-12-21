package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func captureInvocation(cmd cli.Command, run cli.Handler) cli.Command {
	prepare := cmd.Prepare
	cmd.Prepare = func(args []string) (cli.Prepared, error) {
		prepared, err := prepare(args)
		prepared.Run = run
		return prepared, err
	}
	return cmd
}

func TestProjectFlagReachesEveryCommand(t *testing.T) {
	entries, err := cli.List(handlers)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Run(entry.ID, func(t *testing.T) {
			if !entry.SupportsClient(runtime.GOOS) {
				t.Skip("command does not support this client OS")
			}
			dir := t.TempDir()
			cfg := project.Defaults(dir)
			cfg.Server, cfg.User = "selected.example.com", "dev"
			if len(entry.ServerNames()) > 0 {
				cfg.ServerOS = entry.ServerNames()[0]
			}
			if err := project.Write(cfg); err != nil {
				t.Fatal(err)
			}
			original := handlers[entry.ID]
			t.Cleanup(func() { handlers[entry.ID] = original })
			var args []string
			if entry.HelpOnEmpty {
				args = []string{"--exec", "probe"}
			}
			invoked := false
			handler := captureInvocation(original, func(_ context.Context, call cli.Invocation) error {
				invoked = true
				if call.Dir != dir {
					t.Fatalf("wrong project: dir=%q", call.Dir)
				}
				if entry.Project != cli.NoProject && (call.Config.Dir != dir || call.Config.Server != cfg.Server) {
					t.Fatal("configuration was loaded from another project")
				}
				return nil
			})
			handlers[entry.ID] = handler
			term, _, _ := testutil.Terminal(t, "")
			params := append([]string{entry.ID}, args...)
			if err := run(t.Context(), term, t.TempDir(), append(params, "--project", dir)); err != nil || !invoked {
				t.Fatalf("project selector did not reach command: %v, invoked=%v", err, invoked)
			}
		})
	}
}

func TestProjectFlagLoadsSelectedFilesWithoutChangingWorkingDirectory(t *testing.T) {
	caller, selected := t.TempDir(), t.TempDir()
	t.Chdir(caller)
	cfg := project.Defaults(selected)
	cfg.Server, cfg.User = "selected.example.com", "dev"
	if err := project.Write(cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(selected, "password.txt"), []byte("SSH=selected-password\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(selected, "my_key"), []byte("selected-key"), 0600); err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(caller, selected)
	if err != nil {
		t.Fatal(err)
	}
	original := handlers["ssh"]
	t.Cleanup(func() { handlers["ssh"] = original })
	handler := sshcmd.Command()
	invoked := false
	handler.Run = func(_ context.Context, call cli.Invocation, opts sshcmd.Args) error {
		invoked = true
		key, err := call.Config.SSHKey()
		if err != nil || string(key) != "selected-key" || call.Config.Passwords.SSH != "selected-password" || call.Config.Dir != selected {
			t.Fatal("key, passwords or configuration came from the wrong project")
		}
		if opts.RunFile != "./script.ps1" {
			t.Fatal("local script argument changed")
		}
		return nil
	}
	handlers["ssh"] = handler.Register()
	term, out, feedback := testutil.Terminal(t, "")
	if err := run(t.Context(), term, t.TempDir(), []string{"--project=" + relative, "ssh", "--run-file", "./script.ps1"}); err != nil || !invoked {
		t.Fatalf("selected project failed: %v, invoked=%v", err, invoked)
	}
	if cwd, err := os.Getwd(); err != nil || cwd != caller {
		t.Fatalf("working directory changed: %q, %v", cwd, err)
	}
	if out.Len() != 0 || !strings.Contains(feedback.String(), selected) || strings.Contains(feedback.String(), "selected-password") || strings.Contains(feedback.String(), "selected-key") {
		t.Fatal("project selection polluted stdout or leaked secrets")
	}
}

func TestProjectFlagSelectsDefaultMenuAndPreservesHelp(t *testing.T) {
	dir := t.TempDir()
	original := handlers["menu"]
	t.Cleanup(func() { handlers["menu"] = original })
	invoked := false
	handler := captureInvocation(original, func(_ context.Context, call cli.Invocation) error {
		invoked = call.Dir == dir
		return nil
	})
	handlers["menu"] = handler
	term, _, _ := testutil.Terminal(t, "")
	if err := run(t.Context(), term, t.TempDir(), []string{"--project", dir}); err != nil || !invoked {
		t.Fatalf("default menu did not receive project: %v", err)
	}
	for name := range handlers {
		term, out, feedback := testutil.Terminal(t, "")
		if err := run(t.Context(), term, "", []string{name, "--project", filepath.Join(dir, "missing"), "--help"}); err != nil || out.Len() == 0 || feedback.Len() != 0 {
			t.Fatalf("%s help loaded the selected project: %v", name, err)
		}
	}
	term, out, _ := testutil.Terminal(t, "")
	if err := run(t.Context(), term, "", []string{"--help"}); err != nil || !strings.Contains(out.String(), "--project") {
		t.Fatal("global project flag is missing from help")
	}
}

func TestProjectEnvironmentAndFlagPrecedence(t *testing.T) {
	caller, legacy, environment, explicit := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Chdir(caller)
	t.Setenv("SRVX_PROJECT", "")
	t.Setenv("PROJECT_DIR", "")
	original := handlers["version"]
	t.Cleanup(func() { handlers["version"] = original })
	var selected string
	handler := captureInvocation(original, func(_ context.Context, call cli.Invocation) error {
		selected = call.Dir
		return nil
	})
	handlers["version"] = handler
	for _, test := range []struct {
		name, project, projectDir, want string
		args                            []string
	}{
		{"cwd", "", "", caller, []string{"version"}},
		{"legacy", "", legacy, legacy, []string{"version"}},
		{"environment", environment, legacy, environment, []string{"version"}},
		{"flag", environment, legacy, explicit, []string{"version", "--project", explicit}},
		{"empty", "  ", legacy, legacy, []string{"version"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SRVX_PROJECT", test.project)
			t.Setenv("PROJECT_DIR", test.projectDir)
			term, _, _ := testutil.Terminal(t, "")
			selected = ""
			if err := run(t.Context(), term, project.DirectoryFromEnv(), test.args); err != nil || selected != test.want {
				t.Fatalf("project=%q, want %q; error=%v", selected, test.want, err)
			}
			if cwd, err := os.Getwd(); err != nil || cwd != caller {
				t.Fatalf("working directory changed: %q, %v", cwd, err)
			}
		})
	}
}
