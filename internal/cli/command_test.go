package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestHelpHandlesFlagsAndLiteralArguments(t *testing.T) {
	for _, tc := range []struct {
		args              []string
		firstOnly, wanted bool
	}{
		{args: []string{"--HELP"}, wanted: true},
		{args: []string{"install", "--help"}, wanted: true},
		{args: []string{"--", "--help"}},
		{args: []string{"--exec", "--help"}, firstOnly: true},
		{args: []string{"--run-file", "--help"}, firstOnly: true},
	} {
		a, out, feedback := feedbackConsole(t)
		handler := Handler{Help: TextHelp("command help")}
		if tc.firstOnly {
			handler.HelpWhen = HelpFirst
		}
		handled, err := handler.HandleHelp(Invocation{Terminal: a, Args: tc.args}, Entry{ID: "example"})
		if err != nil || handled != tc.wanted {
			t.Fatalf("help for %q: %v %v", tc.args, handled, err)
		}
		if tc.wanted && out.String() != "command help\n" || !tc.wanted && out.Len() != 0 || feedback.String() != "" {
			t.Fatalf("help affected the wrong output stream: stdout=%s stderr=%s", out, feedback.String())
		}
	}
}

type helpFailureWriter struct{}

func (helpFailureWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestHelpFallsBackToMetadataAndPreservesOutputErrors(t *testing.T) {
	a, out, _ := feedbackConsole(t)
	entry := Entry{ID: "example", Description: "Example command"}
	call := Invocation{Terminal: a, Args: []string{"--help"}}
	if handled, err := (Handler{}).HandleHelp(call, entry); !handled || err != nil || !strings.Contains(out.String(), "srvx example") || !strings.Contains(out.String(), entry.Description) {
		t.Fatalf("metadata help: %v %v %s", handled, err, out)
	}
	a.Out = helpFailureWriter{}
	if handled, err := (Handler{Help: TextHelp("help")}).HandleHelp(call, entry); !handled || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("output error was hidden: %v %v", handled, err)
	}
}

func TestExecCommandPreservesPayloadAndRejectsInvalidArguments(t *testing.T) {
	for _, payload := range []string{"--help", "  Write-Output 'Привет'\nexit 17  "} {
		for _, option := range []string{"--exec", "-e", "--EXEC"} {
			got, err := ExecCommand("example", []string{option, payload})
			if err != nil || got != payload {
				t.Fatalf("payload changed: %q %v", got, err)
			}
		}
	}
	const sensitive = "sensitive-payload"
	for _, args := range [][]string{nil, {"--exec"}, {"--exec", " "}, {"--unknown", sensitive}, {"--exec", sensitive, "extra"}} {
		if _, err := ExecCommand("example", args); err == nil || strings.Contains(err.Error(), sensitive) {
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
