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

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func openAgent() (io.ReadWriteCloser, error) {
	return net.DialTimeout("unix", os.Getenv("SSH_AUTH_SOCK"), time.Second)
}

func terminalInput(in *os.File) (io.ReadCloser, error) {
	fd, err := unix.Open("/dev/tty", unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "srvx-terminal"), nil
}

func prepareOutput(io.Writer) func() { return func() {} }
func watchResize(ctx context.Context, in *os.File, session *ssh.Session) {
	events := make(chan os.Signal, 1)
	signal.Notify(events, syscall.SIGWINCH)
	defer signal.Stop(events)
	for {
		select {
		case <-ctx.Done():
			return
		case <-events:
			if w, h, err := term.GetSize(int(in.Fd())); err == nil {
				_ = session.WindowChange(h, w)
			}
		}
	}
}
