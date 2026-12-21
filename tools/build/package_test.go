package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPackageVersion(t *testing.T) {
	for _, tc := range []struct{ system, tag, want string }{
		{"windows", "dev", "0.0.0-dev"},
		{"linux", "dev", "0.0.0~dev"},
		{"darwin", "dev", "0.0.0"},
		{"windows", "v2.13.4-rc.2+ci.9", "2.13.4-rc.2"},
		{"linux", "v2.13.4-rc.2+ci.9", "2.13.4~rc.2"},
		{"darwin", "v2.13.4-rc.2+ci.9", "2.13.4"},
		{"linux", "v2.13.4", "2.13.4"},
	} {
		if got := packageVersion(tc.system, tc.tag); got != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.system, tc.tag, got, tc.want)
		}
	}
}

func TestChecksumsOnlyIncludeCurrentBuild(t *testing.T) {
	dir := t.TempDir()
	names := []string{"srvx-darwin-amd64.tar.gz", "srvx-darwin-universal.pkg"}
	var want string
	for _, name := range names {
		data := []byte(name)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		want += fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
	}
	stale := "srvx-windows-amd64-setup.exe"
	if err := os.WriteFile(filepath.Join(dir, stale), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checksums(dir, names); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{stale, "missing.deb"} {
		if err := checksums(dir, []string{names[0], bad}); err == nil {
			t.Fatalf("accepted missing or empty file %q", bad)
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil || string(got) != want {
		t.Fatalf("manifest: %q, %v", got, err)
	}
}
