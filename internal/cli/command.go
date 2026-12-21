package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type Invocation struct {
	Terminal *IO
	Dir      string
	Config   project.Config // Validated local settings and saved passwords.
	Name     string         // The command name or alias used by the caller.
	Options                 // Parsed separately for every invocation.
	ClientOS string
	Entries  []Command
	Dispatch func(context.Context, []string) error
}

type ProjectMode uint8

const (
	RequiredProject ProjectMode = iota
	OptionalProject
	NoProject
)

// Command is returned by commands/<id>/command.go. The directory supplies ID.
// The defaults are a required project, a visible menu item and all client OSes.
type Command struct {
	ID, Label, Description     string
	Aliases                    []string
	Order                      int
	Hidden, Default            bool
	Project                    ProjectMode
	NeedsSSHUser               bool
	Platforms, ServerPlatforms []string
	SkipUpdateCheck            bool

	Flags          []Flag
	Positionals    []string
	ChildCommand   bool
	BareSwitches   bool // Also accept legacy switch names without a dash.
	HelpOnEmpty    bool
	Usage, Details string
	ExtraHelp      func(io.Writer) error
	Validate       func(Options) error
	Run            func(context.Context, Invocation) error
}

// RequestsHelp skips opaque values and the child command after --.
func (c Command) RequestsHelp(args []string) bool {
	if c.HelpOnEmpty && len(args) == 0 {
		return true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if c.matches(helpFlag, arg) {
			return true
		}
		if c.flag(arg).Literal {
			i++
		}
	}
	return false
}

// WriteHelp uses the same flags as Parse and runs before loading any project.
func (c Command) WriteHelp(out io.Writer) error {
	var text strings.Builder
	fmt.Fprintf(&text, "Использование: srvx %s", c.ID)
	if c.Usage != "" {
		fmt.Fprint(&text, " ", c.Usage)
	} else {
		for _, arg := range c.Positionals {
			fmt.Fprintf(&text, " [%s]", arg)
		}
		for _, flag := range c.Flags {
			fmt.Fprintf(&text, " [%s]", flag.synopsis(false))
		}
		if c.ChildCommand {
			fmt.Fprint(&text, " [-- команда [аргументы...]]")
		}
	}
	fmt.Fprintln(&text)
	if len(c.Aliases) > 0 {
		fmt.Fprintln(&text, "Алиасы —", strings.Join(c.Aliases, ", "))
	}
	fmt.Fprintln(&text, c.Description)
	fmt.Fprintln(&text)
	for _, group := range [][]Flag{c.Flags, globalFlags} {
		for _, flag := range group {
			fmt.Fprintf(&text, "  %-30s %s\n", flag.synopsis(true), flag.Description)
		}
	}
	if c.Details != "" {
		fmt.Fprintln(&text, "\n"+c.Details)
	}
	if c.ExtraHelp != nil {
		if err := c.ExtraHelp(&text); err != nil {
			return err
		}
	}
	_, err := io.WriteString(out, text.String())
	return err
}
