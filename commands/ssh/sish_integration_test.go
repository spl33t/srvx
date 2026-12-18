package sshcmd

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"golang.org/x/crypto/ssh"
)

func TestLiveSishAuthentication(t *testing.T) {
	dir := os.Getenv("SRVX_SISH_TEST_PROJECT")
	if dir == "" {
		t.Skip("set SRVX_SISH_TEST_PROJECT to test an installed sish VPS")
	}
	cfg, err := project.Load(dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithTerminal(t.Context(), cli.New(os.Stdin, io.Discard, os.Stderr))
	var hostKey bytes.Buffer
	if err := WithAuth(ctx, cfg, cfg.Passwords, func(auth Auth) error {
		return Run(ctx, os.Stderr, cfg, auth, "cat /opt/sish/host_key.pub", nil, &hostKey)
	}); err != nil {
		t.Fatal(err)
	}
	public, _, _, _, err := ssh.ParseAuthorizedKey(hostKey.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfg.Key)
	if err != nil {
		t.Fatal(err)
	}
	correct, err := ssh.ParsePrivateKey(data)
	if err != nil {
		t.Fatal(err)
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		auth     []ssh.AuthMethod
		accepted bool
	}{
		{"authorized-key", []ssh.AuthMethod{ssh.PublicKeys(correct)}, true},
		{"anonymous", nil, false},
		{"unknown-key", []ssh.AuthMethod{ssh.PublicKeys(wrong)}, false},
		{"password-disabled", []ssh.AuthMethod{ssh.Password("not-an-account-password")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := ssh.Dial("tcp", net.JoinHostPort(cfg.Server, "2222"), &ssh.ClientConfig{User: "srvx", Auth: tc.auth, HostKeyCallback: ssh.FixedHostKey(public), Timeout: 8 * time.Second})
			if client != nil {
				client.Close()
			}
			if tc.accepted && err != nil {
				t.Fatal(err)
			}
			if !tc.accepted && (err == nil || !strings.Contains(err.Error(), "unable to authenticate")) {
				t.Fatalf("expected authentication rejection, got %v", err)
			}
			if tc.name == "password-disabled" && strings.Contains(err.Error(), "none password") {
				t.Fatal("server offered password authentication")
			}
		})
	}
}
