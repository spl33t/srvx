package rdp

import (
	"bytes"
	"encoding/base64"
	"os/exec"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/powershell"
)

func TestWindowsCredentialPasswordSource(t *testing.T) {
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
