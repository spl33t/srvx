package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscoverCommands(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain", "optional-config", "text-help", "dynamic-help", "notes"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for name, source := range map[string]string{
		"plain":           "package plain\nfunc Index() {}",
		"optional-config": "package optional\nfunc Index() {}\nfunc WithoutConfig([]string) bool { return true }",
		"text-help":       "package text\nconst Help = \"usage\"\nfunc Index() {}\nfunc HelpRequested([]string) bool { return true }",
		"dynamic-help":    "package dynamic\nfunc Index() {}\nfunc Help() {}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name, "index.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := discoverCommands(dir)
	want := []commandIndex{{id: "dynamic-help", helpFunc: true}, {id: "optional-config", withoutConfig: true}, {id: "plain"}, {id: "text-help", helpText: true, helpRequested: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("discovered %v, error %v", got, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "notes", "command.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverCommands(dir); err == nil || !strings.Contains(err.Error(), "no index.go") {
		t.Fatalf("command without index: %v", err)
	}
}
