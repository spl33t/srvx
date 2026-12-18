package vscode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

// TestCodeCLIProcess runs as the CLI behind a temporary code/code.cmd wrapper.
func TestCodeCLIProcess(t *testing.T) {
	if os.Getenv("SRVX_TEST_CODE_HELPER") != "1" {
		return
	}
	separator := slices.Index(os.Args, "--")
	if separator < 0 || separator+1 == len(os.Args) {
		os.Exit(99)
	}
	args := os.Args[separator+1:]
	dir, scenario := os.Getenv("SRVX_TEST_CODE_DIR"), os.Getenv("SRVX_TEST_CODE_SCENARIO")
	log, err := os.OpenFile(filepath.Join(dir, "calls"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		os.Exit(98)
	}
	fmt.Fprintln(log, strings.Join(args, " "))
	_ = log.Close()
	_, installedErr := os.Stat(filepath.Join(dir, "installed"))
	switch args[0] {
	case "--list-extensions":
		if scenario == "list failure" || scenario == "verify failure" && installedErr == nil {
			fmt.Fprintln(os.Stdout, "CLI stdout diagnostic")
			fmt.Fprintln(os.Stderr, "Cannot find module cli.js")
			os.Exit(37)
		}
		if scenario == "silent failure" {
			os.Exit(38)
		}
		fmt.Fprintln(os.Stdout, remoteSSH+"-edit")
		if scenario == "installed" || installedErr == nil && scenario != "install ineffective" {
			fmt.Fprintln(os.Stdout, remoteSSH)
		}
		if scenario == "uppercase" {
			fmt.Fprint(os.Stdout, strings.ToUpper(remoteSSH)+"\r\n")
		}
	case "--install-extension":
		if scenario == "install failure" {
			fmt.Fprintln(os.Stdout, "Extension installation failed")
			fmt.Fprintln(os.Stderr, "Marketplace connection refused")
			os.Exit(42)
		}
		if err := os.WriteFile(filepath.Join(dir, "installed"), nil, 0600); err != nil {
			os.Exit(97)
		}
		fmt.Fprintln(os.Stdout, "Extension successfully installed")
	default:
		os.Exit(96)
	}
	os.Exit(0)
}

func fakeCodeCLI(t *testing.T, scenario string) (program, dir string) {
	t.Helper()
	// Exercise cmd.exe quoting and avoid any dependency on the installed VS Code.
	dir = filepath.Join(t.TempDir(), "VS Code & (test) ! %PATH% ^")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SRVX_TEST_CODE_HELPER", "1")
	t.Setenv("SRVX_TEST_CODE_EXE", exe)
	t.Setenv("SRVX_TEST_CODE_DIR", dir)
	t.Setenv("SRVX_TEST_CODE_SCENARIO", scenario)
	program = filepath.Join(dir, "code")
	wrapper := program
	script := "#!/bin/sh\nexec \"$SRVX_TEST_CODE_EXE\" -test.run=^TestCodeCLIProcess$ -- \"$@\"\n"
	if runtime.GOOS == "windows" {
		program = filepath.Join(dir, "Code.exe")
		wrapper = filepath.Join(dir, "bin", "code.cmd")
		script = "@echo off\r\n\"%SRVX_TEST_CODE_EXE%\" -test.run=TestCodeCLIProcess -- %*\r\nexit /b %errorlevel%\r\n"
	}
	if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return program, dir
}

func TestRemoteSSHExtensionWorkflow(t *testing.T) {
	for _, tt := range []struct {
		scenario, wantCalls, wantText, wantError string
		update                                   bool
		wantCode                                 int
	}{
		{scenario: "installed", wantCalls: "--list-extensions", wantText: "установлено"},
		{scenario: "uppercase", wantCalls: "--list-extensions", wantText: "установлено"},
		{scenario: "missing", wantCalls: "--list-extensions\n--install-extension " + remoteSSH + "\n--list-extensions", wantText: "Устанавливаем автоматически"},
		{scenario: "update", update: true, wantCalls: "--install-extension " + remoteSSH + " --force\n--list-extensions", wantText: "Обновляем"},
		{scenario: "list failure", wantCalls: "--list-extensions", wantError: "Cannot find module cli.js", wantCode: 37},
		{scenario: "silent failure", wantCalls: "--list-extensions", wantError: "CLI не вывел подробности", wantCode: 38},
		{scenario: "install failure", wantCalls: "--list-extensions\n--install-extension " + remoteSSH, wantError: "Marketplace connection refused", wantCode: 42},
		{scenario: "install ineffective", wantCalls: "--list-extensions\n--install-extension " + remoteSSH + "\n--list-extensions", wantError: "отсутствует после установки", wantCode: 1},
		{scenario: "verify failure", wantCalls: "--list-extensions\n--install-extension " + remoteSSH + "\n--list-extensions", wantError: "проверить результат установки", wantCode: 37},
	} {
		t.Run(tt.scenario, func(t *testing.T) {
			program, dir := fakeCodeCLI(t, tt.scenario)
			a, out, feedback := testutil.Terminal(t, "")
			err := ensureRemoteSSH(t.Context(), a, program, tt.update)
			if cli.ExitCode(err) != tt.wantCode {
				t.Fatalf("error = %v, want exit code %d; feedback: %s", err, tt.wantCode, feedback)
			}
			if tt.wantError != "" && (!strings.Contains(err.Error(), tt.wantError) || !strings.Contains(err.Error(), remoteSSH)) {
				t.Fatalf("error = %v, want extension ID and %q", err, tt.wantError)
			}
			if tt.scenario == "list failure" && !strings.Contains(err.Error(), "CLI stdout diagnostic") {
				t.Fatalf("stdout diagnostic missing: %v", err)
			}
			if !strings.Contains(feedback.String(), remoteSSH) || !strings.Contains(feedback.String(), tt.wantText) {
				t.Errorf("feedback = %s", feedback)
			}
			if out.Len() != 0 {
				t.Errorf("CLI diagnostics leaked into stdout: %s", out)
			}
			if err != nil && strings.Contains(feedback.String(), "[OK]") {
				t.Errorf("success reported after failure: %s", feedback)
			}
			calls, readErr := os.ReadFile(filepath.Join(dir, "calls"))
			if readErr != nil || strings.TrimSpace(string(calls)) != tt.wantCalls {
				t.Errorf("calls = %q (%v), want %q", calls, readErr, tt.wantCalls)
			}
		})
	}
}

func TestRemoteSSHCancelled(t *testing.T) {
	program, dir := fakeCodeCLI(t, "missing")
	a, out, _ := testutil.Terminal(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := ensureRemoteSSH(ctx, a, program, false)
	if !errors.Is(err, context.Canceled) || cli.ExitCode(err) != 130 || out.Len() != 0 {
		t.Fatalf("cancellation = %v, stdout = %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("CLI started after cancellation: %v", err)
	}
}
