package ping

import (
	"context"
	"errors"
	"fmt"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg := call.Terminal, call.Config
	if cfg.Tailscale {
		node, err := tailscale.Check(ctx, cfg.Server)
		if err != nil {
			return err
		}
		fmt.Fprintf(a.Out, "Tailscale: %-16s %-8s online   %s\n", node.HostName, node.OS, node.Address())
	}
	port := cfg.Port
	if cfg.IsWindows() {
		port = 3389
	} else {
		err := sshcmd.Probe(ctx, cfg, "echo OK; hostname; uptime", a.Out)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sshcmd.ErrNoCredentials) {
			return fmt.Errorf("SSH проверка не прошла: %w", err)
		}
	}
	conn, err := platform.DialTCP(ctx, cfg.Server, port, 3*time.Second)
	if err != nil {
		return err
	}
	_ = conn.Close()
	fmt.Fprintf(a.Out, "[OK] TCP %d открыт на %s\n", port, cfg.Server)
	return nil
}
