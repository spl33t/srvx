package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type Invocation struct {
	Terminal *IO
	Dir      string
	Config   project.Config // Validated local settings and saved passwords.
	Name     string         // The command name or alias used by the caller.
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

// Meta contains the common behavior of a route. Clients and Servers are
// independent. Omitted restrictions allow all supported systems.
type Meta struct {
	Label, Description string
	Aliases            []string
	Order              int
	Hidden, Default    bool
	Project            ProjectMode
	NeedsSSHUser       bool
	Clients            []ClientOS
	Servers            []ServerOS
	SkipUpdateCheck    bool
	BareSwitches       bool
	HelpOnEmpty        bool
	Usage, Details     string
	ExtraHelp          func(io.Writer) error
}

type Handler func(context.Context, Invocation) error

// Definition keeps bindings, validation and the handler on exactly the same T.
type Definition[T any] struct {
	Meta
	Bind     func(*Flags, *T)
	Validate func(T) error
	Run      func(context.Context, Invocation, T) error
}

type Plain = Definition[struct{}]

func Simple(meta Meta, index Handler) Plain {
	d := Plain{Meta: meta}
	if index != nil {
		d.Run = func(ctx context.Context, call Invocation, _ struct{}) error { return index(ctx, call) }
	}
	return d
}

// Command is the common registry entry. Prepare closes over one typed value
// per call. The registry never stores parsed values or performs type assertions.
type Command struct {
	Meta
	syntax
	ID      string
	Prepare func([]string) (Prepared, error)
}

// Flags returns the help metadata without exposing runtime bindings.
func (c Command) Flags() []FlagInfo {
	flags := slices.Clone(c.flags)
	for i := range flags {
		flags[i].Aliases = slices.Clone(flags[i].Aliases)
	}
	return flags
}

type Prepared struct {
	Project ProjectMode
	Run     Handler
}

func (d Definition[T]) bindings(dst *T) Flags {
	f := Flags{syntax: syntax{bare: d.BareSwitches}}
	if d.Bind != nil {
		d.Bind(&f, dst)
	}
	return f
}

func (d Definition[T]) parse(args []string) (T, ProjectMode, error) {
	var values T
	f := d.bindings(&values)
	project, err := f.parse(args, d.Project)
	if err == nil && d.Validate != nil {
		err = d.Validate(values)
	}
	return values, project, err
}

func (d Definition[T]) Parse(args []string) (T, error) {
	values, _, err := d.parse(args)
	return values, err
}

func (d Definition[T]) Register() Command {
	c := Command{Meta: d.Meta, syntax: d.bindings(new(T)).syntax}
	if d.Run != nil {
		c.Prepare = func(args []string) (Prepared, error) {
			values, mode, err := d.parse(args)
			if err != nil {
				return Prepared{}, err
			}
			return Prepared{Project: mode, Run: func(ctx context.Context, call Invocation) error {
				return d.Run(ctx, call, values)
			}}, nil
		}
	}
	return c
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
		for _, arg := range c.positionals {
			fmt.Fprintf(&text, " [%s]", arg)
		}
		for _, flag := range c.flags {
			fmt.Fprintf(&text, " [%s]", flag.synopsis(false))
		}
		if c.childCommand {
			fmt.Fprint(&text, " [-- команда [аргументы...]]")
		}
	}
	fmt.Fprintln(&text)
	if len(c.Aliases) > 0 {
		fmt.Fprintln(&text, "Алиасы —", strings.Join(c.Aliases, ", "))
	}
	fmt.Fprintln(&text, c.Description)
	fmt.Fprintln(&text)
	for _, group := range [][]FlagInfo{c.flags, globalFlags} {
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
