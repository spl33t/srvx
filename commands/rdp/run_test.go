package rdp

import (
	"bytes"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func TestWindowsCredentialPasswordSource(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows credential bridge")
	}
	// Exercise the stdin bridge without writing to Windows Credential Manager.
	prefix, _, ok := strings.Cut(strings.TrimPrefix(credentialScript, "\uFEFF"), "Add-Type -TypeDefinition")
	if !ok {
		t.Fatal("credential writer boundary is missing")
	}
	for name, want := range map[string]string{
		"unicode and spaces": "  Загруженный=!?# пароль  ",
		"equals and symbols": "one=two$'\\!?",
	} {
		t.Run(name, func(t *testing.T) {
			encoded := base64.StdEncoding.EncodeToString([]byte(want))
			script := "& {\n" + prefix + "\nif ([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($password)) -cne '" + encoded + "') { throw 'incorrect password source' }; Write-Output 'OK'\n} -Server fixture -UserName dev"
			cmd := exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", powershell.Encode(script))
			cmd.Stdin = strings.NewReader(encoded + "\n")
			var feedback bytes.Buffer
			cmd.Stderr = &feedback
			if output, err := cmd.Output(); err != nil || strings.TrimSpace(string(output)) != "OK" {
				t.Fatalf("credential input: %v, stdout=%s, stderr=%s", err, output, &feedback)
			}
		})
	}
}

func TestPasswordAndRDPFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "password.txt")
	if err := os.WriteFile(path, []byte("legacy\nSSH=one=two\nSUDO=different\nRDP_PASSWORD=placeholder\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := project.Write(project.Config{Dir: dir, Server: "win.example.com", ServerOS: "windows", Port: 22}); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.Load(dir, io.Discard)
	p := cfg.Passwords
	if err != nil || p.SSH != "one=two" || p.Sudo != "different" {
		t.Fatalf("password parsing failed: %v", err)
	}
	if Password(project.Config{User: "dev", RDPUser: "dev"}, p) != "one=two" ||
		Password(project.Config{User: "dev", RDPUser: "admin"}, p) != "legacy" {
		t.Fatal("RDP password fallback changed")
	}
}
