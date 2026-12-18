package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type Invocation struct {
	Terminal *IO
	Dir      string
	Config   project.Config // Validated local settings and saved passwords.
	Name     string         // The command name or alias used by the caller.
	Args     []string
	ClientOS string
	Entries  []Entry
	Dispatch func(context.Context, []string) error
}

type Handler struct {
	Run           func(context.Context, Invocation) error
	Help          func(*IO) error
	HelpWhen      func([]string) bool
	WithoutConfig func([]string) bool
}

// HandleHelp runs before loading the project or checking platform support.
func (h Handler) HandleHelp(call Invocation, entry Entry) (bool, error) {
	requested := RequestsHelp(call.Args)
	if h.HelpWhen != nil {
		requested = h.HelpWhen(call.Args)
	}
	if !requested {
		return false, nil
	}
	if h.Help != nil {
		return true, h.Help(call.Terminal)
	}
	_, err := fmt.Fprintf(call.Terminal.Out, "Использование: srvx %s\n\n%s\n", entry.ID, entry.Description)
	return true, err
}

func TextHelp(text string) func(*IO) error {
	return func(a *IO) error {
		_, err := fmt.Fprintln(a.Out, text)
		return err
	}
}

func RequestsHelp(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if IsHelp(arg) {
			return true
		}
	}
	return false
}

// HelpFirst keeps values passed to --exec or similar options literal.
func HelpFirst(args []string) bool {
	return len(args) > 0 && IsHelp(args[0])
}

// ExecCommand validates the shared --exec/-e syntax without changing the payload.
func ExecCommand(name string, args []string) (string, error) {
	if len(args) != 2 || (!strings.EqualFold(args[0], "--exec") && !strings.EqualFold(args[0], "-e")) || strings.TrimSpace(args[1]) == "" {
		return "", fmt.Errorf("использование: srvx %s --exec \"команда\"", name)
	}
	return args[1], nil
}
