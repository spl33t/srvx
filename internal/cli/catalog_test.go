package cli

import (
	"context"
	"slices"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
)

func demoCommand() Command {
	return Simple(Meta{Label: "Demo", Description: "Run a demo"}, func(context.Context, Invocation) error { return nil }).Register()
}

func TestCommandDefaultsAndCatalogValidation(t *testing.T) {
	defaults := demoCommand()
	list, err := List(map[string]Command{"demo": defaults})
	if err != nil || len(list) != 1 || list[0].ID != "demo" || list[0].Hidden || list[0].Project != RequiredProject || !slices.Equal(list[0].ClientNames(), targets.Systems()) {
		t.Fatalf("unexpected defaults %v %v", list, err)
	}
	for name, edit := range map[string]func(*Command){
		"missing handler":          func(c *Command) { c.Prepare = nil },
		"missing description":      func(c *Command) { c.Description = "" },
		"duplicate default":        func(c *Command) { c.Default = true },
		"alias collision":          func(c *Command) { c.Aliases = []string{"DEMO"} },
		"reserved name":            func(c *Command) { c.Aliases = []string{"--help"} },
		"internal alias":           func(c *Command) { c.Aliases = []string{"__wait-report"} },
		"client":                   func(c *Command) { c.Clients = []ClientOS{ClientOS(99)} },
		"duplicate server":         func(c *Command) { c.Servers = []ServerOS{LinuxServer, LinuxServer} },
		"missing flag description": func(c *Command) { c.flags = []FlagInfo{{Name: "--flag"}} },
		"global option":            func(c *Command) { c.flags = []FlagInfo{{Name: "--project", Description: "Project"}} },
		"help alias": func(c *Command) {
			c.flags = []FlagInfo{{Name: "--other", Aliases: []string{"-H"}, Description: "Other"}}
		},
		"repeated flag": func(c *Command) {
			c.flags = []FlagInfo{{Name: "--exec", Aliases: []string{"-e"}, Description: "cmd"}, {Name: "-E", Description: "Other"}}
		},
		"legacy ambiguity": func(c *Command) {
			c.bare = true
			c.flags = []FlagInfo{{Name: "-long", Description: "a"}, {Name: "--long", Description: "b"}}
		},
		"invalid switch": func(c *Command) { c.flags = []FlagInfo{{Name: "--flag", Description: "flag", takesValue: true}} },
	} {
		t.Run(name, func(t *testing.T) {
			first, second := demoCommand(), demoCommand()
			first.Default = true
			edit(&second)
			if _, err := List(map[string]Command{"demo": first, "other": second}); err == nil {
				t.Fatal("invalid command registered")
			}
		})
	}
}

func TestCommandValuesAreIndependentAndAliasesUseCanonicalNames(t *testing.T) {
	type args struct {
		First *string
		Check bool
		Name  string
		Child []string
	}
	var calls []args
	def := Definition[args]{
		Bind: func(f *Flags, o *args) {
			f.OptionalString(&o.First, Value{Name: "--first", Metavar: "text", Aliases: []string{"-f"}, AllowEmpty: true})
			f.Bool(&o.Check, Switch{Name: "--check", BoolValue: true, NoProject: true})
			f.Argument(&o.Name, "name")
			f.Child(&o.Child)
		},
		Run: func(_ context.Context, _ Invocation, o args) error { calls = append(calls, o); return nil },
	}
	command := def.Register()
	child := []string{"app", "--project", "child", "--", "--help"}
	one, err := command.Prepare(append([]string{"name", "-f=", "--check", "--"}, child...))
	if err != nil || one.Project != NoProject {
		t.Fatal("no project override", err)
	}
	two, err := command.Prepare([]string{"--check=false"})
	if err != nil || two.Project != RequiredProject {
		t.Fatal("project mode leaked", err)
	}
	// Run after both are prepared to catch any shared binding destinations.
	for _, call := range []Prepared{two, one} {
		if err := call.Run(t.Context(), Invocation{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(calls) != 2 || calls[0].Check || calls[0].First != nil || calls[0].Name != "" || len(calls[0].Child) != 0 {
		t.Fatal("options leaked from another invocation")
	}
	if !calls[1].Check || calls[1].First == nil || *calls[1].First != "" || calls[1].Name != "name" || !slices.Equal(calls[1].Child, child) {
		t.Fatal("lost explicit empty value, positional or child arguments")
	}
}

func TestInvalidBindingsFailDuringRegistration(t *testing.T) {
	type args struct {
		Value string
		Child []string
	}
	for _, bind := range []func(*Flags, *args){
		func(f *Flags, _ *args) { f.Bool(nil, Switch{Name: "--flag"}) },
		func(f *Flags, o *args) { BindValue(f, &o.Value, Value{Name: "--name"}, nil) },
		func(f *Flags, o *args) { f.Argument(&o.Value, "") },
		func(f *Flags, o *args) { f.Child(&o.Child); f.Child(&o.Child) },
	} {
		d := Definition[args]{Meta: Meta{Label: "demo", Description: "Demo"}, Bind: bind, Run: func(context.Context, Invocation, args) error { return nil }}
		if _, err := List(map[string]Command{"demo": d.Register()}); err == nil {
			t.Fatal("invalid binding accepted")
		}
	}
}
