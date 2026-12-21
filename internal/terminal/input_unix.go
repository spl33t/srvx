//go:build linux || darwin

package terminal

import (
	"context"
	"io"
	"os"
	"sync"

	"github.com/muesli/cancelreader"
)

// Use the same terminal as the calling command. A separate nonblocking
// /dev/tty can return EAGAIN immediately on macOS, ending SSH input.
func open(in *os.File, _ bool) (io.ReadCloser, error) {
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

func waitForInterrupt(context.Context) {}
