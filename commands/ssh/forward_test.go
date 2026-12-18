package sshcmd

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"golang.org/x/crypto/ssh"
)

func TestForwardTargetTLSValidatesCertificate(t *testing.T) {
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "forwarded over TLS") }))
	app.Config.ErrorLog = log.New(io.Discard, "", 0)
	app.StartTLS()
	defer app.Close()
	target := ForwardTarget{Address: strings.TrimPrefix(app.URL, "https://"), TLS: &tls.Config{MinVersion: tls.VersionTLS12}}
	if conn, err := target.dial(t.Context()); err == nil {
		conn.Close()
		t.Fatal("forward target accepted an untrusted certificate")
	}
	roots := x509.NewCertPool()
	roots.AddCert(app.Certificate())
	target.TLS = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	conn, err := target.dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestReverseTunnelNeverFallsBackToPassword(t *testing.T) {
	f := newFixture(t, false)
	cfg := f.cfg
	cfg.Passwords = project.Passwords{SSH: "fixture-password"}
	ctx := WithSettings(t.Context(), Settings{
		Terminal:        cli.New(nil, io.Discard, io.Discard),
		HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()),
		Secret: func(string) (string, error) {
			t.Error("password prompt must not be called")
			return "fixture-password", nil
		},
	})
	if err := ReverseTunnel(ctx, cfg, "127.0.0.1:80", ForwardTarget{Address: "localhost:3000"}, io.Discard, nil); err == nil {
		t.Fatal("rejected key authorized a tunnel")
	}
	if f.passwords.Load() != 0 || f.commands.Load() != 0 {
		t.Fatal("password authentication or remote command attempted")
	}
}

func TestAuthorizedKeyContainsNoPrivateData(t *testing.T) {
	f := newFixture(t, true)
	public, err := AuthorizedKey(f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(public, ssh.MarshalAuthorizedKey(f.clientSigner.PublicKey())) {
		t.Fatal("public key does not match configured identity")
	}
	if bytes.Contains(public, []byte("PRIVATE")) {
		t.Fatal("private key leaked")
	}
	ctx, cancel := context.WithCancel(f.context(t))
	cancel()
	if err := ReverseTunnel(ctx, f.cfg, "127.0.0.1:80", ForwardTarget{Address: "localhost:3000"}, io.Discard, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}
