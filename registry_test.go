package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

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
				for _, flag := range cmd.Flags {
					for _, spelling := range append([]string{flag.Name}, flag.Aliases...) {
						if !strings.Contains(out.String(), spelling) {
							t.Fatalf("help for %s omits %s", name, spelling)
						}
						// Only check spelling and value binding here. Combinations
						// such as --check-only with --run-file are tested separately.
						syntax := cmd
						syntax.Validate = nil
						args := []string{spelling}
						if flag.Value != "" {
							args = append(args, "value")
						}
						opts, err := syntax.Parse(args)
						if err != nil || !opts.Has(flag.Name) {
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

func TestFactoryDispatchPreservesSpecialArguments(t *testing.T) {
	dir := t.TempDir()
	cfg := project.Defaults(dir)
	cfg.Server, cfg.User, cfg.ServerOS = "server.example.com", "dev", "linux"
	if err := project.Write(cfg); err != nil {
		t.Fatal(err)
	}
	list, err := cli.List(handlers)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args        []string
		flag, value string
		child       []string
		standalone  bool
	}{
		{args: []string{"code", "-u"}, flag: "--update", standalone: true},
		{args: []string{"ssh", "-e", "--project"}, flag: "--exec", value: "--project"},
		{args: []string{"ssh", "--run-file", "--help", "--check-only"}, flag: "--run-file", value: "--help"},
		{args: []string{"sish", "3000", "--port=8443", "--", "node", "--project", "app", "--help"}, flag: "--port", value: "8443", child: []string{"node", "--project", "app", "--help"}},
	} {
		t.Run(strings.Join(tc.args[:2], " "), func(t *testing.T) {
			cmd, ok := cli.Find(list, tc.args[0])
			if !ok {
				t.Fatal("missing route")
			}
			original := handlers[cmd.ID]
			t.Cleanup(func() { handlers[cmd.ID] = original })
			invoked := false
			cmd.Run = func(_ context.Context, call cli.Invocation) error {
				invoked = true
				if call.ClientOS != runtime.GOOS || !call.Has(tc.flag) || call.Value(tc.flag) != tc.value || !slices.Equal(call.Child, tc.child) || (call.Config.Server == "") != tc.standalone {
					t.Fatal("parameters or project mode changed")
				}
				return nil
			}
			handlers[cmd.ID] = cmd
			selected := dir
			if tc.standalone {
				selected = filepath.Join(dir, "missing")
			}
			a, _, feedback := testutil.Terminal(t, "")
			if err := run(t.Context(), a, "", append([]string{"--project", selected}, tc.args...)); err != nil || !invoked {
				t.Fatalf("handler was not called: %v %s", err, feedback)
			}
		})
	}
}
