package cli

import (
	"context"
	"slices"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
)

func demoCommand() Command {
	return Command{Label: "Demo", Description: "Run a demo", Run: func(context.Context, Invocation) error { return nil }}
}

func TestCommandDefaultsAndCatalogValidation(t *testing.T) {
	defaults := demoCommand()
	list, err := List(map[string]Command{"demo": defaults})
	if err != nil || len(list) != 1 || list[0].ID != "demo" || list[0].Hidden || list[0].Project != RequiredProject || !slices.Equal(list[0].Platforms, targets.Systems()) {
		t.Fatalf("unexpected defaults %v %v", list, err)
	}
	for name, edit := range map[string]func(*Command){
		"missing handler":          func(c *Command) { c.Run = nil },
		"missing description":      func(c *Command) { c.Description = "" },
		"duplicate default":        func(c *Command) { c.Default = true },
		"alias collision":          func(c *Command) { c.Aliases = []string{"DEMO"} },
		"reserved name":            func(c *Command) { c.Aliases = []string{"--help"} },
		"internal alias":           func(c *Command) { c.Aliases = []string{"__wait-report"} },
		"client":                   func(c *Command) { c.Platforms = []string{"unsupported"} },
		"duplicate server":         func(c *Command) { c.ServerPlatforms = []string{"linux", "linux"} },
		"missing flag description": func(c *Command) { c.Flags = []Flag{{Name: "--flag"}} },
		"global option":            func(c *Command) { c.Flags = []Flag{{Name: "--project", Description: "Project"}} },
		"help alias":               func(c *Command) { c.Flags = []Flag{{Name: "--other", Aliases: []string{"-H"}, Description: "Other"}} },
		"repeated flag":            func(c *Command) { c.Flags = []Flag{ExecFlag(), {Name: "-E", Description: "Other"}} },
		"legacy ambiguity": func(c *Command) {
			c.BareSwitches = true
			c.Flags = []Flag{{Name: "-long", Description: "a"}, {Name: "--long", Description: "b"}}
		},
		"invalid switch": func(c *Command) { c.Flags = []Flag{{Name: "--flag", Description: "flag", Literal: true}} },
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
	command := demoCommand()
	command.Flags = []Flag{
		{Name: "--first", Value: "text", Aliases: []string{"-f"}, AllowEmpty: true},
		{Name: "--check", BoolValue: true, NoProject: true},
	}
	command.Positionals = []string{"name"}
	command.ChildCommand = true
	child := []string{"app", "--project", "child", "--", "--help"}
	one, err := command.Parse(append([]string{"name", "-f=", "--check", "--"}, child...))
	if err != nil || !one.NoProject || !one.Has("--first") || one.Value("--first") != "" || !slices.Equal(one.Args, []string{"name"}) || !slices.Equal(one.Child, child) {
		t.Fatal("lost explicit empty value, positional, project mode or child arguments", err)
	}
	two, err := command.Parse([]string{"--check=false"})
	if err != nil || two.Has("--check") || two.NoProject || two.Lookup("--first") != nil || len(two.Args) != 0 || len(two.Child) != 0 {
		t.Fatal("options leaked from another invocation", err)
	}
}
