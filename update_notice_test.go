package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/testutil"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func TestVersionCommandsDoNotLoadProject(t *testing.T) {
	for _, args := range [][]string{{"version", "--json"}, {"--version"}, {"-v"}} {
		term, out, feedback := testutil.Terminal(t, "")
		if err := run(t.Context(), term, filepath.Join(t.TempDir(), "missing"), args); err != nil || !strings.Contains(out.String(), "srvx") && args[0] != "version" {
			t.Fatalf("version command failed: %v, %s", err, out)
		}
		if strings.Contains(feedback.String(), "Загружаем конфигурацию") || strings.Contains(feedback.String(), "инициализацию") {
			t.Fatal("version attempted to load or initialize a project")
		}
		if args[0] == "version" {
			var info version.Info
			if err := json.Unmarshal(out.Bytes(), &info); err != nil || info.Version != version.Value {
				t.Fatalf("invalid machine-readable version: %s (%v)", out, err)
			}
		}
	}
}

func TestUpdateNoticeDoesNotAffectHelpVersionOrExplicitUpdate(t *testing.T) {
	old := version.Value
	t.Cleanup(func() { version.Value = old })
	version.Value = "v1.0.0"
	for _, args := range [][]string{{"version"}, {"--version"}, {"-v"}, {"update"}, {"update", "--check"}, {"help"}, {"sish", "--help"}, {"region", "DE", "help"}, {"winrm"}, {"__wait-report"}} {
		if shouldNotifyUpdate(args) {
			t.Fatalf("unexpected startup check for %q", args)
		}
	}
	if !shouldNotifyUpdate([]string{"sish", "3000"}) || !shouldNotifyUpdate(nil) {
		t.Fatal("ordinary commands cannot receive update notices")
	}
	t.Setenv("SRVX_UPDATE_CHECK", "0")
	if shouldNotifyUpdate([]string{"sish", "3000"}) {
		t.Fatal("disabled update check was enabled")
	}
	t.Setenv("SRVX_UPDATE_CHECK", "1")
	version.Value = "dev"
	if shouldNotifyUpdate(nil) {
		t.Fatal("development build performed an automatic check")
	}
}
