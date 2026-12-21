package sish

import (
	"archive/tar"
	"bytes"
	"io"
	"strings"
	"testing"
)

func parse(args []string, server string) (options, error) {
	input, err := Command().Parse(args)
	if err != nil {
		return options{}, err
	}
	return resolve(input, server)
}

func TestRejectUnsafePublicationOptions(t *testing.T) {
	clearSishEnvironment(t)
	for _, args := range [][]string{
		{"0"}, {"65536"}, {"3000", "--port", "22"}, {"3000", "--port", "8500"},
		{"install", "--email", "a@b\nInjected"}, {"status", "--email", "a@example.com"},
		{"install", "--port", "8443"}, {"3000", "--unknown"}, {"3000", "extra"},
		{"3000", "--ip", "127.0.0.1"}, {"3000", "--ip", "100.64.1.2"},
		{"3000", "--ip", "192.168.1.1"}, {"3000", "--ip", "203.0.113.1"},
		{"3000", "--ip", "example.com"}, {"3000", "--ip", "8.8.8.8;id"},
		{"3000", "--"}, {"3000", "--", ""},
		{"install", "--", "node", "app.js"}, {"status", "--", "node", "app.js"},
	} {
		if _, err := parse(args, "8.8.8.8"); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	o, err := parse([]string{"5173", "--port", "8443"}, "8.8.8.8")
	if err != nil || o.local != 5173 || o.port != 8443 || publicURL(o.ip, o.port) != "https://8.8.8.8:8443" {
		t.Fatalf("%+v %v", o, err)
	}
}

func TestPublicationKeepsChildArgumentsLiteral(t *testing.T) {
	clearSishEnvironment(t)
	command := []string{"pnpm", "run", "dev:app", "--", "--project", "child-project", "--help", "a b"}
	args := append([]string{"3000", "--port", "8443", "--"}, command...)
	o, err := parse(args, "8.8.8.8")
	if err != nil || o.local != 3000 || o.port != 8443 || strings.Join(o.command, "\x00") != strings.Join(command, "\x00") {
		t.Fatalf("child command was parsed as sish arguments: %+v %v", o, err)
	}
}

func TestDeploymentIsSelfContainedAndPreservesShellQuoting(t *testing.T) {
	clearSishEnvironment(t)
	o, err := parse([]string{"install", "--email", "o'neil@example.com"}, "8.8.8.8")
	if err != nil {
		t.Fatal(err)
	}
	key := []byte("ssh-ed25519 AAAATEST public-only\n")
	data, err := deployment(o, key)
	if err != nil {
		t.Fatal(err)
	}
	archive := tar.NewReader(bytes.NewReader(data))
	entries := map[string]string{}
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(header.Name, "/\\") || header.Mode != 0600 {
			t.Fatalf("unsafe archive entry %+v", header)
		}
		body, err := io.ReadAll(archive)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(body, []byte("@@")) {
			t.Fatalf("unrendered placeholder in %s", header.Name)
		}
		entries[header.Name] = string(body)
	}
	for _, required := range []string{"setup.sh", "compose.yaml", "haproxy.cfg", "renew.sh", "sync-cert.sh", "status.sh", "README.md", "client.pub", "settings"} {
		if entries[required] == "" {
			t.Errorf("missing %s", required)
		}
	}
	if entries["client.pub"] != string(key) || !strings.Contains(entries["settings"], `ACME_EMAIL='o'"'"'neil@example.com'`) {
		t.Fatal("identity or quoted email lost")
	}
	if !strings.Contains(entries["README.md"], "srvx@8.8.8.8") {
		t.Fatal("SSH command was not rendered")
	}
}

func clearSishEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{"PORT", "SRVX_SISH_LOCAL_PORT", "SRVX_SISH_PORT", "SRVX_SISH_IP", "SRVX_SISH_EMAIL"} {
		t.Setenv(name, "")
	}
}

func TestExplicitArgumentsOverrideInvalidEnvironment(t *testing.T) {
	clearSishEnvironment(t)
	for _, name := range []string{"PORT", "SRVX_SISH_LOCAL_PORT", "SRVX_SISH_PORT", "SRVX_SISH_IP", "SRVX_SISH_EMAIL"} {
		t.Setenv(name, "invalid")
	}
	o, err := parse([]string{"3000", "--port=443", "--ip", "1.1.1.1", "--", "pnpm", "run", "dev:app"}, "private.example.com")
	if err != nil || o.local != 3000 || o.port != 443 || o.ip != "1.1.1.1" || len(o.environment) != 0 || len(o.command) != 3 {
		t.Fatalf("explicit tunnel settings did not override environment: %+v, %v", o, err)
	}
	o, err = parse([]string{"install", "--ip=1.1.1.1", "--email="}, "private.example.com")
	if err != nil || o.email != "" || len(o.environment) != 0 {
		t.Fatalf("explicit empty email did not override environment: %+v, %v", o, err)
	}
}
