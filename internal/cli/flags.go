package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/childprocess"
)

// Value names the argument in help. An empty Value declares a switch.
type Flag struct {
	Name               string
	Aliases            []string
	Value, Description string
	Literal            bool // The next argument may itself be --help, --project or --.
	AllowEmpty         bool
	BoolValue          bool // Also accept an explicit =true or =false.
	NoProject          bool
	More               func(first, next string) bool
}

var (
	projectFlag = Flag{Name: "--project", Value: "папка", Description: "Выбрать проект для этой команды"}
	helpFlag    = Flag{Name: "--help", Aliases: []string{"-h", "/?"}, Description: "Показать справку без загрузки проекта"}
	globalFlags = []Flag{projectFlag, helpFlag}
)

func ExecFlag() Flag {
	return Flag{Name: "--exec", Aliases: []string{"-e"}, Value: "команда", Literal: true, Description: "Выполнить команду на сервере"}
}

func (f Flag) synopsis(aliases bool) string {
	name := f.Name
	if aliases && len(f.Aliases) != 0 {
		name += ", " + strings.Join(f.Aliases, ", ")
	}
	if f.Value != "" {
		name += " <" + f.Value + ">"
	}
	return name
}

func (c Command) validateFlags() error {
	seen := map[string]bool{}
	for _, group := range [][]Flag{globalFlags, c.Flags} {
		for _, f := range group {
			if f.Description == "" || (f.Value == "" && (f.Literal || f.AllowEmpty || f.More != nil)) || (f.Value != "" && f.BoolValue) {
				return fmt.Errorf("команда %q: проверьте описание и тип параметра %q", c.ID, f.Name)
			}
			for _, name := range append([]string{f.Name}, f.Aliases...) {
				key := c.flagKey(name)
				if seen[key] || (name != "/?" && (!strings.HasPrefix(name, "-") || strings.TrimLeft(name, "-") == "" || strings.ContainsAny(name, " \t\r\n="))) {
					return fmt.Errorf("команда %q: недопустимый или повторный параметр %q", c.ID, name)
				}
				seen[key] = true
			}
		}
	}
	return nil
}

func (c Command) flagKey(name string) string {
	if c.BareSwitches {
		name = strings.TrimLeft(name, "-")
	}
	return strings.ToLower(name)
}

func (c Command) matches(f Flag, name string) bool {
	// Windows region also accepts -Name and bare switches.
	if c.BareSwitches && f.Value != "" && !strings.HasPrefix(name, "-") {
		return false
	}
	key := c.flagKey(name)
	if key == c.flagKey(f.Name) {
		return true
	}
	for _, alias := range f.Aliases {
		if key == c.flagKey(alias) {
			return true
		}
	}
	return false
}

func (c Command) flag(name string) Flag {
	for _, f := range c.Flags {
		if c.matches(f, name) {
			return f
		}
	}
	return Flag{}
}

type Option struct{ Name, Value string }

type Options struct {
	Flags     []Option // Canonical names in command-line order.
	Args      []string // Positional arguments only.
	Child     []string // Literal arguments after --.
	NoProject bool
}

// Lookup distinguishes an explicitly empty value from an omitted flag.
func (o Options) Lookup(name string) *string {
	for i := range o.Flags {
		if o.Flags[i].Name == name {
			return &o.Flags[i].Value
		}
	}
	return nil
}

func (o Options) Has(name string) bool { return o.Lookup(name) != nil }

func (o Options) Value(name string) string {
	if v := o.Lookup(name); v != nil {
		return *v
	}
	return ""
}

// Parse checks the invocation before configuration, prompts and network access.
// Error messages never echo an untrusted argument or the remote command.
func (c Command) Parse(args []string) (Options, error) {
	var o Options
	if c.ChildCommand {
		var err error
		args, o.Child, err = childprocess.Split(args)
		if err != nil {
			return o, err
		}
	}
	seen := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		raw := args[i]
		name, value, inline := strings.Cut(raw, "=")
		f := c.flag(name)
		if f.Name == "" {
			if strings.HasPrefix(raw, "-") {
				return o, errors.New("неизвестный параметр")
			}
			if len(o.Args) >= len(c.Positionals) {
				return o, errors.New("лишний аргумент команды")
			}
			o.Args = append(o.Args, raw)
			continue
		}
		if seen[f.Name] {
			return o, fmt.Errorf("параметр %s указан повторно", f.Name)
		}
		seen[f.Name] = true
		if f.Value == "" {
			if inline {
				set, err := strconv.ParseBool(value)
				if !f.BoolValue || err != nil {
					return o, fmt.Errorf("недопустимое значение параметра %s", f.Name)
				}
				if !set {
					continue
				}
			}
			value = ""
		} else {
			if !inline {
				i++
				if i >= len(args) || (!f.Literal && strings.HasPrefix(args[i], "-")) {
					return o, fmt.Errorf("параметр %s требует значение", f.Name)
				}
				value = args[i]
			}
			if !f.AllowEmpty && strings.TrimSpace(value) == "" {
				return o, fmt.Errorf("параметр %s требует непустое значение", f.Name)
			}
			for f.More != nil && i+1 < len(args) && f.More(value, args[i+1]) {
				i++
				value += "," + args[i]
			}
		}
		o.Flags = append(o.Flags, Option{f.Name, value})
		o.NoProject = o.NoProject || f.NoProject
	}
	if c.Validate != nil {
		if err := c.Validate(o); err != nil {
			return o, err
		}
	}
	return o, nil
}
