//go:build linux || darwin

package sshcmd

import (
	"context"
	"io"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/muesli/cancelreader"
)

func openAgent() (io.ReadWriteCloser, error) {
	return net.DialTimeout("unix", os.Getenv("SSH_AUTH_SOCK"), time.Second)
}

// Use the same terminal that was put into raw mode. A separate nonblocking
// /dev/tty can return EAGAIN immediately on macOS, ending SSH input.
func terminalInput(in *os.File) (io.ReadCloser, error) {
	reader, err := cancelreader.NewReader(in)
	if err != nil {
		return nil, err
	}
	return &consoleReader{reader: reader}, nil
}

type consoleReader struct {
	mu     sync.Mutex
	reader cancelreader.CancelReader
}

func (c *consoleReader) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reader.Read(p)
}

func (c *consoleReader) Close() error {
	// SSH may still be copying stdin after the server exits. Wake the read
	// and let it finish before releasing the poller or restoring the tty.
	c.reader.Cancel()
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reader.Close()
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
