package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/childprocess"
)

// Switch and Value deliberately have different fields. For example, a switch
// cannot be declared with a value name or a literal payload.
type Switch struct {
	Name        string
	Aliases     []string
	Description string
	BoolValue   bool // Also accept an explicit =true or =false.
	NoProject   bool
}

type Value struct {
	Name                 string
	Aliases              []string
	Metavar, Description string
	Literal              bool // An opaque command or filename may be --project or --help.
	AllowEmpty           bool
	More                 func(first, next string) bool
}

// FlagInfo is the read-only description used for routing and help.
type FlagInfo struct {
	Name                                      string
	Aliases                                   []string
	Value, Description                        string
	Literal, AllowEmpty, BoolValue, NoProject bool
	More                                      func(first, next string) bool
	takesValue                                bool
}

type syntax struct {
	flags        []FlagInfo
	positionals  []string
	childCommand bool
	bindErr      error
	bare         bool
}

// Flags binds a new argument struct for each invocation. Keep Bind deterministic.
// The same declaration is also used to build the catalog without running the action.
type Flags struct {
	syntax
	assign    map[string]func(string) error
	positions []func(string) error
	child     *[]string
}

func (f *Flags) add(flag FlagInfo, assign func(string) error) {
	f.flags = append(f.flags, flag)
	if f.assign == nil {
		f.assign = make(map[string]func(string) error)
	}
	f.assign[flag.Name] = assign
}

func (f *Flags) Bool(dst *bool, flag Switch) {
	if dst == nil {
		f.bindErr = fmt.Errorf("у флага %s не задано поле", flag.Name)
		return
	}
	f.add(FlagInfo{
		Name: flag.Name, Aliases: flag.Aliases, Description: flag.Description,
		BoolValue: flag.BoolValue, NoProject: flag.NoProject,
	}, func(string) error {
		*dst = true
		return nil
	})
}

// BindValue infers T from the destination and checks the converter's result
// type at compile time. Converters must return errors safe to display.
func BindValue[T any](f *Flags, dst *T, flag Value, parse func(string) (T, error)) {
	if dst == nil || parse == nil {
		f.bindErr = fmt.Errorf("проверьте поле и разбор параметра %s", flag.Name)
		return
	}
	f.add(FlagInfo{
		Name: flag.Name, Aliases: flag.Aliases, Value: flag.Metavar, Description: flag.Description,
		Literal: flag.Literal, AllowEmpty: flag.AllowEmpty, More: flag.More, takesValue: true,
	}, func(raw string) error {
		value, err := parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", flag.Name, err)
		}
		*dst = value
		return nil
	})
}

func (f *Flags) String(dst *string, flag Value) {
	BindValue(f, dst, flag, func(v string) (string, error) { return v, nil })
}

// OptionalString distinguishes an omitted argument from an explicit empty one.
func (f *Flags) OptionalString(dst **string, flag Value) {
	BindValue(f, dst, flag, func(v string) (*string, error) { return &v, nil })
}

func (f *Flags) Exec(dst *string) {
	f.String(dst, Value{Name: "--exec", Aliases: []string{"-e"}, Metavar: "команда", Literal: true, Description: "Выполнить команду на сервере"})
}

func BindArgument[T any](f *Flags, dst *T, name string, parse func(string) (T, error)) {
	if dst == nil || parse == nil || name == "" {
		f.bindErr = errors.New("укажите имя, поле и разбор позиционного аргумента")
		return
	}
	f.positionals = append(f.positionals, name)
	f.positions = append(f.positions, func(raw string) error {
		v, err := parse(raw)
		if err != nil {
			return err
		}
		*dst = v
		return nil
	})
}

func (f *Flags) Argument(dst *string, name string) {
	BindArgument(f, dst, name, func(v string) (string, error) { return v, nil })
}

func (f *Flags) Child(dst *[]string) {
	if dst == nil || f.child != nil {
		f.bindErr = errors.New("укажите одно поле для дочерней команды")
		return
	}
	f.childCommand = true
	f.child = dst
}

var (
	projectFlag = FlagInfo{Name: "--project", Value: "папка", Description: "Выбрать проект для этой команды", takesValue: true}
	helpFlag    = FlagInfo{Name: "--help", Aliases: []string{"-h", "/?"}, Description: "Показать справку без загрузки проекта"}
	globalFlags = []FlagInfo{projectFlag, helpFlag}
)

func (f FlagInfo) synopsis(aliases bool) string {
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
	if c.bindErr != nil {
		return fmt.Errorf("команда %q: %w", c.ID, c.bindErr)
	}
	seen := map[string]bool{}
	for _, group := range [][]FlagInfo{globalFlags, c.flags} {
		for _, f := range group {
			if f.Description == "" || f.takesValue != (f.Value != "") {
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

func (c syntax) flagKey(name string) string {
	if c.bare {
		name = strings.TrimLeft(name, "-")
	}
	return strings.ToLower(name)
}

func (c syntax) matches(f FlagInfo, name string) bool {
	// Windows region also accepts -Name and bare switches.
	if c.bare && f.Value != "" && !strings.HasPrefix(name, "-") {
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

func (c syntax) flag(name string) FlagInfo {
	for _, f := range c.flags {
		if c.matches(f, name) {
			return f
		}
	}
	return FlagInfo{}
}

func (f *Flags) parse(args []string, mode ProjectMode) (ProjectMode, error) {
	if f.bindErr != nil {
		return mode, f.bindErr
	}
	position := 0
	if f.child != nil {
		var err error
		args, *f.child, err = childprocess.Split(args)
		if err != nil {
			return mode, err
		}
	}
	seen := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		raw := args[i]
		name, value, inline := strings.Cut(raw, "=")
		spec := f.flag(name)
		if spec.Name == "" {
			if strings.HasPrefix(raw, "-") {
				return mode, errors.New("неизвестный параметр")
			}
			if position >= len(f.positions) {
				return mode, errors.New("лишний аргумент команды")
			}
			if err := f.positions[position](raw); err != nil {
				return mode, err
			}
			position++
			continue
		}
		if seen[spec.Name] {
			return mode, fmt.Errorf("параметр %s указан повторно", spec.Name)
		}
		seen[spec.Name] = true
		if spec.Value == "" {
			if inline {
				set, err := strconv.ParseBool(value)
				if !spec.BoolValue || err != nil {
					return mode, fmt.Errorf("недопустимое значение параметра %s", spec.Name)
				}
				if !set {
					continue
				}
			}
			value = ""
		} else {
			if !inline {
				i++
				if i >= len(args) || (!spec.Literal && strings.HasPrefix(args[i], "-")) {
					return mode, fmt.Errorf("параметр %s требует значение", spec.Name)
				}
				value = args[i]
			}
			if !spec.AllowEmpty && strings.TrimSpace(value) == "" {
				return mode, fmt.Errorf("параметр %s требует непустое значение", spec.Name)
			}
			for spec.More != nil && i+1 < len(args) && spec.More(value, args[i+1]) {
				i++
				value += "," + args[i]
			}
		}
		if err := f.assign[spec.Name](value); err != nil {
			return mode, err
		}
		if spec.NoProject {
			mode = NoProject
		}
	}
	return mode, nil
}
