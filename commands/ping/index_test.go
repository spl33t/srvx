package ping

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestPingProbes(t *testing.T) {
	denied := errors.New("auth rejected")
	for _, tt := range []struct {
		name, os string
		probeErr error
		tcp      int
	}{
		{"windows port", "windows", nil, 3389},
		{"ssh", "linux", nil, 0},
		{"missing credentials", "linux", sshcmd.ErrNoCredentials, 2222},
		{"no fallback after rejection", "linux", denied, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, out, feedback := testutil.Terminal(t, "")
			call := cli.Invocation{Terminal: a, Config: project.Config{ServerOS: tt.os, Server: "server", Port: 2222}}
			ssh, port := false, 0
			err := ping(t.Context(), call, func(ctx context.Context, cfg project.Config, command string, w io.Writer) error {
				ssh = true
				if tt.probeErr == nil {
					_, _ = io.WriteString(w, "remote result")
				}
				return tt.probeErr
			}, func(_ context.Context, host string, p int, _ time.Duration) (net.Conn, error) {
				port = p
				r, w := net.Pipe()
				_ = w.Close()
				return r, nil
			})
			if port != tt.tcp || ssh != (tt.os == "linux") || errors.Is(err, denied) != (tt.probeErr == denied) || (tt.tcp == 2222 && !strings.Contains(feedback.String(), "Нет учётных")) || (tt.name == "ssh" && out.String() != "remote result") {
				t.Fatalf("%t %d %v %s", ssh, port, err, feedback)
			}
		})
	}
}
