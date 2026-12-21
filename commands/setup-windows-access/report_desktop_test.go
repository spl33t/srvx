//go:build windows || darwin

package setupwindowsaccess

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadsReportBoundary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	downloads := filepath.Join(home, "Downloads")
	if err := os.Mkdir(downloads, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(downloads, "srvx-ssh-user-"+testReportToken+".txt")
	cfg, marker := reportProject(t, "")
	var status strings.Builder
	if err := ImportReport(&cfg, &status); err != nil || status.Len() != 0 {
		t.Fatal("missing report must remain pending")
	}
	valid := "user" + strings.Repeat(" ", 252)
	for _, body := range []string{valid + "X", valid} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := ImportReport(&cfg, &status); err != nil {
			t.Fatal(err)
		}
		if len(body) > 256 {
			if cfg.User != "" || readMarker(cfg) != testReportToken || !strings.Contains(status.String(), "256") || strings.Contains(status.String(), testReportToken) {
				t.Fatal("invalid rejection")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != body {
				t.Fatal("oversized source changed")
			}
		} else {
			if cfg.User != "user" {
				t.Fatal("valid boundary rejected")
			}
			for _, f := range []string{path, marker} {
				if _, err := os.Stat(f); !os.IsNotExist(err) {
					t.Fatal("completed file retained")
				}
			}
		}
	}
}
