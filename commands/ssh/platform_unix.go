//go:build linux || darwin

package sshcmd

import (
	"context"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func openAgent() (io.ReadWriteCloser, error) {
	return net.DialTimeout("unix", os.Getenv("SSH_AUTH_SOCK"), time.Second)
}

func prepareOutput(io.Writer) func() { return func() {} }

func watchResize(ctx context.Context, check func()) {
	events := make(chan os.Signal, 1)
	signal.Notify(events, syscall.SIGWINCH)
	defer signal.Stop(events)
	for {
		select {
		case <-ctx.Done():
			return
		case <-events:
			check()
		}
	}
}
