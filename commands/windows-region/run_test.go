package region

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestRegionPowerShellBridge(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("local Windows PowerShell fixture")
	}
	a, out, errs := testutil.Terminal(t, "n\n")
	if err := Help(a); err != nil || !strings.Contains(out.String(), "Доступные пресеты") {
		t.Fatalf("help: %s (%v)", out, err)
	}
	out.Reset()
	bundle, err := buildRegionBundle("win.example.com", []string{"DE", "--hostname", "WS-DE-01", "--skip-lang"})
	if err != nil {
		t.Fatal(err)
	}
	bundle.Configure = "throw 'refused configuration reached apply'"
	data, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	cmd := func(in *os.File, stdout io.Writer) error {
		ps := exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", powershell.Encode(regionBootstrap))
		ps.Stdin, ps.Stdout, ps.Stderr = in, stdout, errs
		return ps.Run()
	}
	err = runRegion(a, base64.StdEncoding.EncodeToString(data)+"\n", cmd)
	if err != nil || !strings.Contains(out.String(), "WS-DE-01") {
		t.Fatalf("wizard result: %v\nstdout: %s\nstderr: %s", err, out, errs)
	}
}
