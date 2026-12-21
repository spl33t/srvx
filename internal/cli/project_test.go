package cli

import (
	"slices"
	"strings"
	"testing"
)

var projectCommands = func() []Command {
	ssh, winrm := execDefinition().Register(), execDefinition().Register()
	ssh.ID, winrm.ID = "ssh", "winrm"
	return []Command{ssh, winrm}
}()

func TestProjectFlagPreservesCommandArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		dir  string
		rest []string
	}{
		{"prefix", []string{"--project", "my project", "ssh"}, "my project", []string{"ssh"}},
		{"suffix", []string{"sish", "3000", "--port", "8443", "--project", "../server"}, "../server", []string{"sish", "3000", "--port", "8443"}},
		{"inline", []string{"sish", "--project=folder=one", "3000"}, "folder=one", []string{"sish", "3000"}},
		{"menu", []string{"--project", "."}, ".", nil},
		{"default", []string{"ssh", "--exec", "hostname"}, "", []string{"ssh", "--exec", "hostname"}},
		{"delimiter", []string{"ssh", "--", "--project", "literal"}, "", []string{"ssh", "--", "--project", "literal"}},
		{"exec literal", []string{"ssh", "--exec", "--project", "--project", "server"}, "server", []string{"ssh", "--exec", "--project"}},
		{"short exec literal", []string{"winrm", "-e", "--project=literal"}, "", []string{"winrm", "-e", "--project=literal"}},
		{"exec case", []string{"ssh", "--EXEC", "--project"}, "", []string{"ssh", "--EXEC", "--project"}},
		{"script filename", []string{"ssh", "--run-file", "--project", "--project=server"}, "server", []string{"ssh", "--run-file", "--project"}},
		{"flaglike folder", []string{"--project=--folder", "help"}, "--folder", []string{"help"}},
		{"spaces in folder", []string{"--project", " folder ", "help"}, " folder ", []string{"help"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := slices.Clone(tc.args)
			dir, rest, err := ParseProject(tc.args, projectCommands)
			if err != nil || dir != tc.dir || !slices.Equal(rest, tc.rest) {
				t.Fatalf("dir=%q args=%q err=%v", dir, rest, err)
			}
			if !slices.Equal(original, tc.args) {
				t.Fatal("original arguments changed")
			}
		})
	}
}

func TestProjectFlagRejectsMissingEmptyAndRepeatedValues(t *testing.T) {
	for _, args := range [][]string{
		{"--project"}, {"ssh", "--project"}, {"--project="},
		{"--project", ""}, {"--project", " \t"}, {"--project", "--help"},
		{"--project", "--"}, {"--project", "one", "--project=two"},
		{"--project=one", "ssh", "--project", "two"},
		{"ssh", "--exec", "sensitive-command", "--project"},
	} {
		if _, _, err := ParseProject(args, projectCommands); err == nil || !strings.Contains(err.Error(), "--project") || strings.Contains(err.Error(), "sensitive-command") {
			t.Fatalf("missing error or command exposed for %q: %v", args, err)
		}
	}
}
