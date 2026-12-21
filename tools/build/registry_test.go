package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverCommandFactories(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain", "other-command", "notes"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"plain", "other-command"} {
		write(name + "/command.go")
		if _, err := registrySource(dir); err == nil || !strings.Contains(err.Error(), "index.go") {
			t.Fatalf("factory without handler: %v", err)
		}
		write(name + "/index.go")
	}
	source, err := registrySource(dir)
	if err != nil || strings.Count(string(source), ".Command()") != 2 || strings.Contains(string(source), "notes") ||
		!strings.Contains(string(source), "\"other-command\": cmd0.Command().Register()") {
		t.Fatalf("registry %s, error %v", source, err)
	}
	write("notes/index.go")
	if _, err := registrySource(dir); err == nil || !strings.Contains(err.Error(), "command.go") {
		t.Fatalf("handler without factory: %v", err)
	}
}

func TestRegistryIncludesEveryCommand(t *testing.T) {
	want, err := registrySource("../../commands")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../registry_generated.go")
	if err != nil || !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Fatal("обновите реестр команд из корня проекта через go run ./tools/build generate", err)
	}
}
