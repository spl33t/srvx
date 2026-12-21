package ping

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func Index(ctx context.Context, call cli.Invocation) error {
	return ping(ctx, call, sshcmd.Probe, platform.DialTCP)
}

func ping(ctx context.Context, call cli.Invocation,
	probe func(context.Context, project.Config, string, io.Writer) error,
	dial func(context.Context, string, int, time.Duration) (net.Conn, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a, cfg := call.Terminal, call.Config
	if cfg.Tailscale {
		node, err := tailscale.Check(ctx, cfg.Server)
		if err != nil {
			return err
		}
		fmt.Fprintf(a.Out, "Tailscale: %-16s %-8s online   %s\n", node.HostName, node.OS, node.Address())
	}
	port := cfg.SSHPort()
	if cfg.IsWindows() {
		port = 3389
	} else {
		fmt.Fprintln(a.Err, "[*] Проверяем SSH и запрашиваем состояние сервера...")
		err := probe(ctx, cfg, "echo OK; hostname; uptime", a.Out)
		if err == nil {
			fmt.Fprintln(a.Err, "[OK] Проверка SSH завершена.")
			return nil
		}
		if !errors.Is(err, sshcmd.ErrNoCredentials) {
			return fmt.Errorf("SSH проверка не прошла: %w", err)
		}
		fmt.Fprintln(a.Err, "[!] Нет учётных данных SSH. Проверим доступность TCP-порта.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "[*] Проверяем TCP-порт %d...\n", port)
	conn, err := dial(ctx, cfg.Server, port, 3*time.Second)
	if err != nil {
		return err
	}
	_ = conn.Close()
	fmt.Fprintf(a.Out, "[OK] TCP %d открыт на %s\n", port, cfg.Server)
	return nil
}
