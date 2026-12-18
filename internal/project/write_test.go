package project

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestReadAndWriteRejectTheSameInvalidSettings(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Config)
	}{
		{"server", func(c *Config) { c.Server = "bad host" }},
		{"OS", func(c *Config) { c.ServerOS = "other" }},
		{"missing user", func(c *Config) { c.User = "" }},
		{"invalid user", func(c *Config) { c.User = "bad&user" }},
		{"RDP user", func(c *Config) { c.RDPUser = "-option" }},
		{"zero port", func(c *Config) { c.Port = 0 }},
		{"negative port", func(c *Config) { c.Port = -1 }},
		{"large port", func(c *Config) { c.Port = 65536 }},
		{"negative interval", func(c *Config) { c.Interval = -1 }},
		{"negative count", func(c *Config) { c.Count = -1 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Defaults(t.TempDir())
			cfg.Server, cfg.User = "linux.example.com", "dev"
			if err := Write(cfg); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(cfg.Dir, Filename)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			tt.change(&cfg)
			writeErr := Write(cfg)
			if writeErr == nil {
				t.Fatal("invalid settings were saved")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("failed validation changed the existing config")
			}
			invalid, err := toml.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, invalid, 0600); err != nil {
				t.Fatal(err)
			}
			if _, readErr := Read(cfg.Dir); readErr == nil || readErr.Error() != writeErr.Error() {
				t.Fatalf("read and write disagree: read=%v write=%v", readErr, writeErr)
			}
		})
	}
}

func TestInitializePreservesLoginsOnlyForTheSameServer(t *testing.T) {
	for _, tt := range []struct {
		name, server, os, user, wantUser, wantRDP string
	}{
		{"same Windows server", "WIN.example.com", "windows", "", "saved-ssh", "saved-rdp"},
		{"different server", "other.example.com", "windows", "", "", ""},
		{"different OS", "win.example.com", "linux", "new-user", "new-user", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			old := "server='win.example.com'\nserver_os='windows'\nuser='saved-ssh'\nrdp_user='saved-rdp'\nport=0\n"
			if err := os.WriteFile(filepath.Join(dir, Filename), []byte(old), 0600); err != nil {
				t.Fatal(err)
			}
			passwordPath := filepath.Join(dir, "password.txt")
			passwords := []byte("SSH=keep-this-password\n")
			if err := os.WriteFile(passwordPath, passwords, 0600); err != nil {
				t.Fatal(err)
			}
			cfg := Defaults(dir)
			cfg.Server, cfg.ServerOS, cfg.User, cfg.Port = tt.server, tt.os, tt.user, 2222
			if err := Initialize(cfg, io.Discard); err != nil {
				t.Fatal(err)
			}
			got, err := Read(dir)
			if err != nil || got.User != tt.wantUser || got.RDPUser != tt.wantRDP || got.Port != 2222 {
				t.Fatalf("incorrect reinitialization: user=%q RDP=%q port=%d err=%v", got.User, got.RDPUser, got.Port, err)
			}
			after, err := os.ReadFile(passwordPath)
			if err != nil || !bytes.Equal(after, passwords) {
				t.Fatal("reinitialization changed the existing password file")
			}
		})
	}
}

func TestInitializeRejectsInvalidPreservedLoginsBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Filename)
	before := []byte("server='win.example.com'\nserver_os='windows'\nuser='bad&user'\n")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults(dir)
	cfg.Server, cfg.ServerOS = "win.example.com", "windows"
	err := Initialize(cfg, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "имя пользователя") {
		t.Fatalf("invalid preserved login was accepted: %v", err)
	}
	after, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(before, after) {
		t.Fatal("failed initialization overwrote the existing config")
	}
	if _, err := os.Stat(filepath.Join(dir, "password.txt")); !os.IsNotExist(err) {
		t.Fatal("failed validation created a password file")
	}
}

func TestWriteDoesNotPersistRuntimeData(t *testing.T) {
	cfg := Defaults(t.TempDir())
	cfg.Server, cfg.User = "linux.example.com", "dev"
	cfg.Passwords = Passwords{SSH: "private-value", Sudo: "private-value", RDP: "private-value"}
	cfg.key = &keyFile{path: "my_key", data: []byte("private-key-material")}
	if err := Write(cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(cfg.Dir, Filename))
	if err != nil || bytes.Contains(data, []byte("private-value")) || bytes.Contains(data, []byte("private-key-material")) || bytes.Contains(data, []byte(cfg.Dir)) {
		t.Fatal("runtime data was persisted in the config")
	}
}

func TestWriteUserPreservesRelativePathsAndOtherSettings(t *testing.T) {
	cfg := Defaults(t.TempDir())
	cfg.Server, cfg.ServerOS = "win.example.com", "windows"
	cfg.Key, cfg.PasswordFile = "keys/custom", "secrets/custom.txt"
	cfg.Port, cfg.Interval, cfg.Count, cfg.Sudo = 2222, 0, 0, false
	if err := Write(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Read(cfg.Dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Passwords.SSH = "private-value"
	if err := WriteUser(loaded, "new-user"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(cfg.Dir, Filename))
	if err != nil {
		t.Fatal(err)
	}
	var stored Config
	if err := toml.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.User != "new-user" || stored.Key != cfg.Key || stored.PasswordFile != cfg.PasswordFile || stored.Port != cfg.Port || stored.Interval != 0 || stored.Count != 0 || stored.Sudo || stored.Dir != "" || stored.Passwords != (Passwords{}) || bytes.Contains(data, []byte("private-value")) {
		t.Fatal("user update changed paths/settings or persisted runtime data")
	}
}
