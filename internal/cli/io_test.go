package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type feedbackCapture struct {
	mu      sync.Mutex
	data    bytes.Buffer
	changed chan struct{}
}

func (c *feedbackCapture) Write(data []byte) (int, error) {
	c.mu.Lock()
	n, err := c.data.Write(data)
	c.mu.Unlock()
	select {
	case c.changed <- struct{}{}:
	default:
	}
	return n, err
}
func (c *feedbackCapture) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data.String()
}
func feedbackConsole(t *testing.T) (*IO, *bytes.Buffer, *feedbackCapture) {
	t.Helper()
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close() })
	out := new(bytes.Buffer)
	feedback := &feedbackCapture{changed: make(chan struct{}, 32)}
	return New(in, out, feedback), out, feedback
}
func awaitFeedback(t *testing.T, feedback *feedbackCapture, text string) {
	t.Helper()
	limit := time.NewTimer(2 * time.Second)
	defer limit.Stop()
	for !strings.Contains(feedback.String(), text) {
		select {
		case <-feedback.changed:
		case <-limit.C:
			t.Fatalf("missing feedback %q: %s", text, feedback.String())
		}
	}
}

func TestActionReportsWaitAndStopsBeforeReturning(t *testing.T) {
	a, out, feedback := feedbackConsole(t)
	err := a.action(t.Context(), "operation", 5*time.Millisecond, func() error {
		awaitFeedback(t, feedback, "выполнение продолжается")
		return nil
	})
	if err != nil || out.Len() != 0 || !strings.Contains(feedback.String(), "[OK] operation: команда завершена") {
		t.Fatalf("feedback or stdout changed: %v %q", err, feedback.String())
	}
	finished := feedback.String()
	time.Sleep(20 * time.Millisecond)
	if feedback.String() != finished {
		t.Fatal("waiting messages continued after command completion")
	}
}

func TestActionStatusIsScopedAndRestored(t *testing.T) {
	a, out, feedback := feedbackConsole(t)
	err := a.action(t.Context(), "parent", time.Hour, func() error {
		a.SetStatus("parent status")
		if err := a.action(t.Context(), "tunnel", 5*time.Millisecond, func() error {
			a.SetStatus("Туннель активен")
			awaitFeedback(t, feedback, "[*] Туннель активен\n")
			return nil
		}); err != nil {
			return err
		}
		a.feedbackMu.Lock()
		restored := a.status == "parent status"
		a.feedbackMu.Unlock()
		if !restored {
			t.Error("nested action did not restore parent status")
		}
		return nil
	})
	if err != nil || out.Len() != 0 || a.status != "" || strings.Contains(feedback.String(), "tunnel: выполнение продолжается") {
		t.Fatalf("custom status did not replace generic waiting: %v %s", err, feedback.String())
	}
}

func TestActionDoesNotInterruptPrompt(t *testing.T) {
	a, out, feedback := feedbackConsole(t)
	input, writer := io.Pipe()
	defer input.Close()
	defer writer.Close()
	a.Input.Reset(input)
	done := make(chan error, 1)
	go func() {
		done <- a.action(t.Context(), "operation", 5*time.Millisecond, func() error {
			_, err := a.Prompt("Input", "")
			return err
		})
	}()
	awaitFeedback(t, feedback, "Input: ")
	prompted := feedback.String()
	time.Sleep(25 * time.Millisecond)
	if feedback.String() != prompted {
		t.Error("waiting messages interrupted input")
	}
	_, _ = io.WriteString(writer, "private-user-input\n")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("prompt did not finish")
	}
	if out.Len() != 0 || strings.Contains(feedback.String(), "private-user-input") {
		t.Fatal("user input exposed in feedback")
	}
}

func TestNestedActionOnlyReportsActiveCommandWait(t *testing.T) {
	a, _, feedback := feedbackConsole(t)
	err := a.action(t.Context(), "menu", 5*time.Millisecond, func() error {
		return a.action(t.Context(), "child", 5*time.Millisecond, func() error {
			awaitFeedback(t, feedback, "child: выполнение продолжается")
			text := feedback.String()
			start := strings.Index(text, "[*] child: запускаем команду")
			if strings.Contains(text[start:], "menu: выполнение продолжается") {
				t.Error("parent command reported waiting during child execution")
			}
			return Code(7)
		})
	})
	if ExitCode(err) != 7 || !strings.Contains(feedback.String(), "[!] child: команда завершилась с ошибкой (код 7)") {
		t.Fatalf("command failure was hidden: %v %s", err, feedback.String())
	}
}

func TestActionReportsCancellation(t *testing.T) {
	a, _, feedback := feedbackConsole(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := a.Action(ctx, "operation", func() error { return ctx.Err() })
	if ExitCode(err) != 130 || !strings.Contains(feedback.String(), "действие отменено") || strings.Contains(feedback.String(), "[OK]") {
		t.Fatalf("cancellation reported as success: %v %s", err, feedback.String())
	}
}

func TestFindProgramAndOptionalInstall(t *testing.T) {
	for _, tc := range []struct {
		name                                    string
		available, canInstall, decline, missing bool
		calls                                   string
		success                                 bool
	}{
		{"present", true, true, false, false, "f", true},
		{"unavailable", false, false, false, false, "f", false},
		{"declined", false, true, true, false, "fi", false},
		{"installed", false, true, false, false, "fif", true},
		{"still missing", false, true, false, true, "fif", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, feedback := feedbackConsole(t)
			var calls string
			find := func() (string, error) {
				calls += "f"
				if tc.available || (calls == "fif" && !tc.missing) {
					return "program", nil
				}
				return "", os.ErrNotExist
			}
			var install func() error
			if tc.canInstall {
				install = func() error {
					calls += "i"
					if tc.decline {
						return context.Canceled
					}
					return nil
				}
			}
			got, err := a.findProgram(t.Context(), "editor", find, install)
			if (err == nil) != tc.success || (got != "") != tc.success || calls != tc.calls || out.Len() != 0 || strings.Contains(feedback.String(), "[OK]") != tc.success {
				t.Fatalf("%q %v %s %s", got, err, calls, feedback)
			}
		})
	}
}
