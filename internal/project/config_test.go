package project

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCompleteProject(t *testing.T) {
	dir := t.TempDir()
	config := "server = \"[2001:db8::1]\"\nuser = \"dev\"\nssh_key = \"keys/id_ed25519\"\npassword_file = \"secrets.txt\"\n"
	if err := os.WriteFile(filepath.Join(dir, Filename), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets.txt"), []byte("SSH=private-ssh\nSUDO=private-sudo\nRDP=private-rdp\n"), 0600); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "keys", "id_ed25519")
	if err := os.Mkdir(filepath.Dir(keyPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte("private-key-material"), 0600); err != nil {
		t.Fatal(err)
	}
	var feedback bytes.Buffer
	cfg, err := Load(dir, &feedback)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "2001:db8::1" || cfg.ServerOS != "linux" || cfg.User != "dev" || cfg.Port != 22 || cfg.Interval != 15 || cfg.Count != 20 || !cfg.Sudo || cfg.Tailscale || cfg.LXQtUser != "desktop" {
		t.Fatal("settings were not normalized or defaulted")
	}
	if cfg.Key != filepath.Join(dir, "keys", "id_ed25519") || cfg.PasswordFile != filepath.Join(dir, "secrets.txt") || cfg.Passwords.SSH != "private-ssh" || cfg.Passwords.Sudo != "private-sudo" || cfg.Passwords.RDP != "private-rdp" {
		t.Fatal("paths or passwords were not loaded")
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := cfg.SSHKey()
	if err != nil || string(key) != "private-key-material" {
		t.Fatal("key material was not loaded with the project")
	}
	keyRead := strings.Index(feedback.String(), "[OK] Файл SSH-ключа прочитан.")
	complete := strings.Index(feedback.String(), "[OK] Конфигурация проекта загружена.")
	if keyRead < 0 || keyRead >= complete {
		t.Fatal("project reported ready before reading the SSH key")
	}
	if strings.Contains(feedback.String(), "private-") || strings.Count(feedback.String(), "[OK] Конфигурация проекта загружена.") != 1 {
		t.Fatal("incorrect loader feedback")
	}
}

func TestLoadKeepsPasswordsAvailableWithoutSSHKey(t *testing.T) {
	for _, state := range []string{"missing", "empty", "directory"} {
		t.Run(state, func(t *testing.T) {
			dir := t.TempDir()
			if err := Write(Config{Dir: dir, Server: "linux.example.com", ServerOS: "linux", User: "dev", Port: 22}); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "password.txt"), []byte("SSH=private-value\n"), 0600); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "my_key")
			if state == "empty" {
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
			} else if state == "directory" {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			var feedback bytes.Buffer
			cfg, err := Load(dir, &feedback)
			if err != nil || cfg.Passwords.SSH != "private-value" {
				t.Fatalf("unavailable key prevented password login: %v", err)
			}
			if _, err := cfg.SSHKey(); err == nil {
				t.Fatal("unavailable key was accepted")
			}
			if !strings.Contains(feedback.String(), "[!] ") || !strings.Contains(feedback.String(), path) || strings.Contains(feedback.String(), "[OK] Файл SSH-ключа прочитан.") || strings.Contains(feedback.String(), "private-value") {
				t.Fatal("incorrect feedback for unavailable key")
			}
		})
	}
}

func TestLoadValidatesSettingsBeforePasswords(t *testing.T) {
	for _, test := range []struct{ settings, message string }{
		{"server = \"bad host\"", "server"},
		{"server_os = \"other\"", "server_os"},
		{"user = \"\"", "user: обязательное поле"},
		{"user = \"bad&user\"", "имя пользователя"},
		{"rdp_user = \"-option\"", "имя пользователя"},
		{"port = 65536", "port"},
		{"port = \"text\"", "port"},
		{"server_alive_interval = -1", "server_alive_interval"},
		{"server_alive_count_max = \"text\"", "server_alive_count_max"},
		{"tailscale = \"2\"", "tailscale"},
		{"auto_sudo = \"yes\"", "auto_sudo"},
	} {
		t.Run(test.message+test.settings, func(t *testing.T) {
			dir := t.TempDir()
			base := "server = \"linux.example.com\"\nuser = \"dev\"\n"
			if strings.HasPrefix(test.settings, "server =") {
				base = "user = \"dev\"\n"
			}
			if strings.HasPrefix(test.settings, "user =") {
				base = "server = \"linux.example.com\"\n"
			}
			data := base + test.settings + "\n"
			if err := os.WriteFile(filepath.Join(dir, Filename), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			var feedback bytes.Buffer
			cfg, err := Load(dir, &feedback)
			if err == nil || !strings.Contains(err.Error(), test.message) || cfg != (Config{}) || strings.Contains(feedback.String(), "файл паролей") || strings.Contains(feedback.String(), "[OK]") {
				t.Fatalf("invalid settings were accepted or loading continued: %v, %s", err, &feedback)
			}
		})
	}
}

func TestLoadAllowsWindowsWithoutSSHUserOrPasswords(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, Filename), []byte("server = \"win.example.com\"\nserver_os = \"windows\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir, io.Discard)
	if err != nil || !cfg.IsWindows() || cfg.User != "" || cfg.Passwords != (Passwords{}) {
		t.Fatalf("Windows setup requires optional credentials: %v", err)
	}
}

func TestPasswordFileFeedback(t *testing.T) {
	for _, state := range []struct {
		name, content, message string
		missing                bool
	}{
		{"missing", "", "Файл паролей, указанный в конфиге, не найден", true},
		{"empty", "", "пуст или не содержит заполненных паролей", false},
		{"template", "SSH=placeholder\nSUDO=placeholder\nRDP_PASSWORD=placeholder\n", "пуст или не содержит заполненных паролей", false},
		{"filled", "SSH=private-ssh-value\nSUDO=private-sudo-value\nRDP=private-rdp-value\n", "Файл паролей прочитан", false},
		{"unknown", "UNKNOWN=private-value\n", "неизвестный параметр", false},
	} {
		t.Run(state.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "custom-secrets.txt")
			if !state.missing {
				if err := os.WriteFile(path, []byte(state.content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var feedback bytes.Buffer
			p, err := readPasswords(path, &feedback)
			if err != nil || !strings.Contains(feedback.String(), state.message) || !strings.Contains(feedback.String(), path) {
				t.Fatalf("file feedback: %v %s", err, &feedback)
			}
			if state.name == "filled" && (p.SSH != "private-ssh-value" || p.Sudo != "private-sudo-value" || p.RDP != "private-rdp-value") {
				t.Fatal("password parsing changed")
			}
			for _, secret := range []string{"private-ssh-value", "private-sudo-value", "private-rdp-value", "private-value"} {
				if strings.Contains(feedback.String(), secret) {
					t.Fatal("password leaked into feedback")
				}
			}
		})
	}
}

func TestReadDoesNotExecuteLegacyBatchConfig(t *testing.T) {
	dir := t.TempDir()
	data := []byte("@echo off\r\necho legacy > should-not-exist.txt\r\n")
	if err := os.WriteFile(filepath.Join(dir, "config.bat"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir); !os.IsNotExist(err) {
		t.Fatalf("missing TOML config was not reported: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "should-not-exist.txt")); !os.IsNotExist(err) {
		t.Fatal("legacy batch config was executed")
	}
}

func TestExplicitFalseAndZeroOverrideDefaults(t *testing.T) {
	dir := t.TempDir()
	data := "server='linux.example.com'\nuser='dev'\nauto_sudo=false\nserver_alive_interval=0\nserver_alive_count_max=0\n"
	if err := os.WriteFile(filepath.Join(dir, Filename), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Read(dir)
	if err != nil || cfg.Sudo || cfg.Interval != 0 || cfg.Count != 0 || cfg.Port != DefaultPort {
		t.Fatalf("explicit values were replaced by defaults: sudo=%v interval=%d count=%d port=%d err=%v", cfg.Sudo, cfg.Interval, cfg.Count, cfg.Port, err)
	}
}

func TestStrictTOMLRejectsInvalidInputWithoutPrintingValues(t *testing.T) {
	for name, extra := range map[string]string{
		"unknown field": "unexpected='private-value'",
		"runtime field": "passwords='private-value'",
		"duplicate key": "user='private-value'",
		"wrong type":    "port='private-value'",
		"broken syntax": "ssh_key=private-value",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			data := "server='linux.example.com'\nuser='dev'\n" + extra + "\n"
			if err := os.WriteFile(filepath.Join(dir, Filename), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			var feedback bytes.Buffer
			cfg, err := Load(dir, &feedback)
			if err == nil || cfg != (Config{}) || strings.Contains(err.Error(), "private-value") || strings.Contains(feedback.String(), "private-value") || strings.Contains(feedback.String(), "файл паролей") {
				t.Fatal("invalid TOML was accepted, exposed a value, or reached credential loading")
			}
		})
	}
}
