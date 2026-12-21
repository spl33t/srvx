package sish

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestChildExitCancelsApplicationStartup(t *testing.T) {
	clearSishEnvironment(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SRVX_SISH_CHILD_HELPER", "1")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	term, out, _ := testutil.Terminal(t, "")
	cfg := project.Defaults(t.TempDir())
	cfg.Server, cfg.User = "8.8.8.8", "dev"
	err = Index(ctx, cli.Invocation{
		Terminal: term, Config: cfg,
		Options: testutil.Options(t, Command(), strconv.Itoa(port), "--", self, "-test.run=^TestSishChildHelper$"),
	})
	if cli.ExitCode(err) != 37 || out.Len() != 0 {
		t.Fatalf("child exit was lost or a tunnel was advertised: %v, stdout=%s", err, out)
	}
}

func TestEnvironmentStartsChildWithoutPortPrompt(t *testing.T) {
	clearSishEnvironment(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PORT", port)
	t.Setenv("SRVX_SISH_IP", "8.8.8.8")
	t.Setenv("SRVX_SISH_PORT", "8443")
	t.Setenv("SRVX_SISH_CHILD_HELPER", "environment")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	term, out, feedback := testutil.Terminal(t, "")
	cfg := project.Defaults(t.TempDir())
	cfg.Server, cfg.User = "private.example.com", "dev"
	err = Index(ctx, cli.Invocation{
		Terminal: term, Config: cfg,
		Options: testutil.Options(t, Command(), "--", self, "-test.run=^TestSishChildHelper$"),
	})
	if cli.ExitCode(err) != 37 || out.Len() != 0 || strings.Contains(feedback.String(), "нужен ввод") || !strings.Contains(feedback.String(), "SRVX_SISH_IP") {
		t.Fatalf("bare sish failed or prompted: %v, stdout=%s, stderr=%s", err, out, feedback)
	}
}

func TestSishChildHelper(t *testing.T) {
	if os.Getenv("SRVX_SISH_CHILD_HELPER") == "environment" {
		if _, err := project.ParseSishLocalPort(os.Getenv("PORT")); err != nil || os.Getenv("SRVX_SISH_PORT") != "8443" || os.Getenv("SRVX_SISH_IP") != "8.8.8.8" {
			os.Exit(38)
		}
		os.Exit(37)
	}
	if os.Getenv("SRVX_SISH_CHILD_HELPER") == "1" {
		os.Exit(37)
	}
}
