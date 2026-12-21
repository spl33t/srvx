package region

import (
	"bytes"
	"io"
	"os/exec"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/powershell"
)

// Exercise the actual Windows capability query without GeoIP requests. The
// write operation is replaced by a fixture that only decodes its input.
func TestRegionPowerShellBridge(t *testing.T) {
	run := executor(func(command string, in io.ReadCloser, out io.Writer) error {
		defer in.Close()
		if command != powershell.Command(regionBootstrap) {
			t.Fatal("unexpected command")
		}
		ps := exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", powershell.Encode(regionBootstrap))
		var feedback bytes.Buffer
		ps.Stdin, ps.Stdout, ps.Stderr = in, out, &feedback
		err := ps.Run()
		if err != nil {
			t.Log(feedback.String())
		}
		return err
	})
	info, err := inspect(run, false)
	if err != nil || info.Geo != nil || len(info.Cultures) == 0 || !info.hasZone("UTC") {
		t.Fatalf("inspect: %v", err)
	}
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.preset("DE")
	if err != nil {
		t.Fatal(err)
	}
	if err := info.supports(p); err != nil {
		t.Fatal(err)
	}
	p.ComputerName = "WS-DE-01"
	p.SkipLanguageInstall = true
	stub := `param([string]$ParamsBase64)
$p=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($ParamsBase64)) | ConvertFrom-Json
if ($p.Code -ne 'DE' -or $p.GeoId -ne 94 -or $p.Label -notmatch 'Германия' -or !$p.SkipLanguageInstall -or $p.DnsV4.Count -ne 2) {throw 'incorrect settings'}
Write-Output $p.ComputerName`
	var out bytes.Buffer
	if err := run(stub, p, &out); err != nil || strings.TrimSpace(out.String()) != "WS-DE-01" {
		t.Fatalf("bridge: %q, %v", out.String(), err)
	}
	// Parse the complete executor as data, without executing its system calls.
	parse := `param([string]$ParamsBase64)
$text=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($ParamsBase64)) | ConvertFrom-Json
$null=[ScriptBlock]::Create($text.Source)`
	if err := run(parse, struct{ Source string }{configureScript}, io.Discard); err != nil {
		t.Fatal(err)
	}
}
