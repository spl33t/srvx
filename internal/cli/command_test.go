package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

type execArgs struct{ Exec, File string }

func execDefinition() Definition[execArgs] {
	return Definition[execArgs]{
		Meta: Meta{Label: "Example", Description: "Example command"},
		Bind: func(f *Flags, o *execArgs) {
			f.Exec(&o.Exec)
			f.String(&o.File, Value{Name: "--run-file", Metavar: "file", Literal: true, Description: "Run file"})
		},
	}
}

func TestHelpHandlesFlagsAndLiteralArguments(t *testing.T) {
	cmd := execDefinition().Register()
	for _, tc := range []struct {
		args   []string
		wanted bool
	}{
		{[]string{"--HELP"}, true},
		{[]string{"install", "--help"}, true},
		{[]string{"--", "--help"}, false},
		{[]string{"--exec", "--help"}, false},
		{[]string{"--run-file", "--help"}, false},
		{[]string{"--run-file", "script.ps1", "--help"}, true},
	} {
		if cmd.RequestsHelp(tc.args) != tc.wanted {
			t.Fatalf("help for %q", tc.args)
		}
	}
}

type helpFailureWriter struct{}

func (helpFailureWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestHelpUsesMetadataAndPreservesOutputErrors(t *testing.T) {
	a, out, feedback := feedbackConsole(t)
	entry := execDefinition().Register()
	entry.ID = "example"
	if err := entry.WriteHelp(a.Out); err != nil || feedback.String() != "" {
		t.Fatal(err, feedback)
	}
	for _, want := range []string{"srvx example", entry.Description, "--exec, -e", "--help", "--project"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("metadata help missing %q in %s", want, out)
		}
	}
	if err := entry.WriteHelp(helpFailureWriter{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("output error was hidden: %v", err)
	}
}

func TestExecCommandPreservesPayloadAndRejectsInvalidArguments(t *testing.T) {
	cmd := execDefinition()
	for _, payload := range []string{"--help", "  Write-Output 'Привет'\nexit 17  "} {
		for _, option := range []string{"--exec", "-e", "--EXEC"} {
			got, err := cmd.Parse([]string{option, payload})
			if err != nil || got.Exec != payload {
				t.Fatalf("payload changed: %q %v", got.Exec, err)
			}
		}
	}
	const sensitive = "sensitive-payload"
	for _, args := range [][]string{{"--exec"}, {"--exec", " "}, {"--unknown", sensitive}, {"--exec", sensitive, "extra"}} {
		if _, err := cmd.Parse(args); err == nil || strings.Contains(err.Error(), sensitive) {
			t.Fatal("invalid arguments accepted or command payload exposed")
		}
	}
}

func TestConfirmDefaultsAndClosedInput(t *testing.T) {
	for _, tc := range []struct {
		input                 string
		fallback, wanted, eof bool
	}{
		{input: "\n"},
		{input: "\n", fallback: true, wanted: true},
		{input: "да\n", wanted: true},
		{input: "No\n", fallback: true},
		{fallback: true, eof: true},
	} {
		a, out, feedback := feedbackConsole(t)
		a.Input.Reset(strings.NewReader(tc.input))
		approved, err := a.Confirm("Продолжить?", tc.fallback)
		if approved != tc.wanted || errors.Is(err, io.EOF) != tc.eof || err != nil && !tc.eof {
			t.Fatalf("confirmation: approved=%v err=%v", approved, err)
		}
		hint := "[y/N]"
		if tc.fallback {
			hint = "[Y/n]"
		}
		if out.Len() != 0 || !strings.Contains(feedback.String(), hint) || a.paused != 0 {
			t.Fatal("confirmation polluted stdout or left feedback paused")
		}
	}
}
