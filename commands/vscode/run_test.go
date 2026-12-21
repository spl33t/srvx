package vscode

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestVSCodeKeepsUserAndFolderSelection(t *testing.T) {
	a, out, _ := testutil.Terminal(t, "2\n3\n/opt/project\n")
	dir := t.TempDir()
	cfg := project.Config{Dir: dir, Server: "linux.example.com", ServerOS: "linux", User: "dev", Sudo: true, Port: 22, Interval: 15, Count: 20}
	user, folder, err := chooseFolder(t.Context(), a, cfg, false, "")
	if err != nil || user != "dev" || folder != "/opt/project" || !strings.Contains(out.String(), "/root") {
		t.Fatalf("profile %q %q: %v (%s)", user, folder, err, out)
	}
	home := t.TempDir()
	path := filepath.Join(home, ".ssh", "config")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	alias := sshAlias(filepath.Join(dir, "dev @ repo"))
	if !strings.HasSuffix(alias, "dev__at__repo") {
		t.Fatal(alias)
	}
	existing := "Host unrelated\n    HostName other.example.com\n# BEGIN VPS-CONNECT [" + alias + "]\nold\n# END VPS-CONNECT [" + alias + "]\n"
	if err := os.WriteFile(path, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := syncSSHConfig(home, cfg, alias, user, false); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Count(data, []byte("# BEGIN SRVX")) != 1 || bytes.Contains(data, []byte("VPS-CONNECT")) ||
		!bytes.Contains(data, []byte("HostName other.example.com")) || !bytes.Contains(data, []byte("PasswordAuthentication yes")) {
		t.Fatalf("ssh config = %q (%v)", data, err)
	}
}

func TestSSHConfigRetainsLineEndings(t *testing.T) {
	for _, nl := range []string{"\r\n", "\n", ""} {
		home := t.TempDir()
		path := filepath.Join(home, ".ssh", "config")
		want := nl
		if nl == "" {
			want = defaultNewline
		} else {
			if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			old := strings.Join([]string{"# BEGIN SRVX [test]", "old", "# END SRVX [test]", ""}, nl)
			if err := os.WriteFile(path, []byte(old), 0600); err != nil {
				t.Fatal(err)
			}
		}
		var first string
		for range 2 {
			if err := syncSSHConfig(home, project.Config{Server: "example.org", Port: 22}, "test", "dev", false); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil || !strings.HasSuffix(string(data), want) || strings.ContainsAny(strings.ReplaceAll(string(data), want, ""), "\r\n") || (first != "" && string(data) != first) {
				t.Fatalf("format %q: %q, %v", nl, data, err)
			}
			first = string(data)
		}
	}
}
