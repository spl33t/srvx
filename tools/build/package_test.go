package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
	"github.com/spl33t/srvx/srvx-go/internal/updater"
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

func TestPortableArchivesMatchUpdater(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("README.md", []byte("docs"), 0600); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"srvx-windows-amd64.zip": "srvx.exe", "srvx-windows-arm64.zip": "srvx.exe",
		"srvx-darwin-amd64.tar.gz": "srvx", "srvx-darwin-arm64.tar.gz": "srvx",
		"srvx-linux-amd64.tar.gz": "srvx", "srvx-linux-arm64.tar.gz": "srvx",
	}
	for _, system := range targets.Systems() {
		for _, arch := range targets.Architectures() {
			target, err := targets.For(system, arch)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join("dist", system+"-"+arch)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, target.Binary), []byte(dir), 0755); err != nil {
				t.Fatal(err)
			}
			name, err := pack(target)
			if err != nil || name != target.Archive() || want[name] != target.Binary {
				t.Fatalf("%v %q %v", target, name, err)
			}
			delete(want, name)
			stage, err := updater.ExtractBinary(filepath.Join("dist", name), t.TempDir(), target)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(stage)
			if err != nil || string(data) != dir {
				t.Fatalf("extracted %q from %q: %v", data, name, err)
			}
		}
	}
	if len(want) != 0 {
		t.Fatal("missing targets", want)
	}
	for _, invalid := range [][2]string{{"linux", "386"}, {"unknown", "arm64"}} {
		if _, err := targets.For(invalid[0], invalid[1]); err == nil {
			t.Fatal("unsupported target accepted", invalid)
		}
	}
}
