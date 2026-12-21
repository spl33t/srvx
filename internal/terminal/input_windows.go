package terminal

import (
	"bytes"
	"context"
	"io"
	"os"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

var cancelSyncIO = windows.NewLazySystemDLL("kernel32.dll").NewProc("CancelSynchronousIo")

type consoleReader struct {
	*io.PipeReader
	writer     *io.PipeWriter
	stop, done chan struct{}
	mu         sync.Mutex
	thread     windows.Handle
	once       sync.Once
}

func open(_ *os.File, line bool) (io.ReadCloser, error) {
	// Give the pending ReadConsole its own lifetime. Cancelling I/O on
	// stdin itself can consume the first key typed after the session.
	console, err := os.Open("CONIN$")
	if err != nil {
		return nil, err
	}
	reader, writer := io.Pipe()
	c := &consoleReader{PipeReader: reader, writer: writer, stop: make(chan struct{}), done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		process := windows.CurrentProcess()
		err := windows.DuplicateHandle(process, windows.CurrentThread(), process, &c.thread, 0, false, windows.DUPLICATE_SAME_ACCESS)
		ready <- err
		defer func() {
			_ = console.Close()
			c.mu.Lock()
			if c.thread != 0 {
				_ = windows.CloseHandle(c.thread)
				c.thread = 0
			}
			c.mu.Unlock()
			_ = writer.Close()
			close(c.done)
		}()
		if err != nil {
			return
		}
		buffer := make([]byte, 4096)
		for {
			select {
			case <-c.stop:
				return
			default:
			}
			n, err := console.Read(buffer)
			if n > 0 {
				if _, writeErr := writer.Write(buffer[:n]); writeErr != nil {
					return
				}
				// Leave subsequent input for the next prompt or application.
				if line && bytes.IndexByte(buffer[:n], '\n') >= 0 {
					return
				}
			}
			if err != nil {
				_ = writer.CloseWithError(err)
				return
			}
		}
	}()
	if err := <-ready; err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return nil, err
	}
	return c, nil
}
func (c *consoleReader) Close() error {
	c.once.Do(func() {
		close(c.stop)
		_ = c.PipeReader.Close()
		_ = c.writer.Close()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			c.mu.Lock()
			if c.thread != 0 {
				_, _, _ = cancelSyncIO.Call(uintptr(c.thread))
			}
			c.mu.Unlock()
			select {
			case <-c.done:
				return
			case <-ticker.C:
			}
		}
	})
	return nil
}

// ReadConsole can report zero bytes before Go receives CTRL_C_EVENT.
// On an empty terminal EOF allow that notification to reach the action.
// A genuine Ctrl+Z still returns EOF. Pipes never pass through this code.
func waitForInterrupt(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(200 * time.Millisecond):
	}
}
