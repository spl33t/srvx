package sshcmd

import (
	"context"
	"io"
	"os"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

func openAgent() (io.ReadWriteCloser, error) {
	return os.OpenFile("\\\\.\\pipe\\openssh-ssh-agent", os.O_RDWR, 0)
}

var cancelSyncIO = windows.NewLazySystemDLL("kernel32.dll").NewProc("CancelSynchronousIo")

type consoleReader struct {
	*io.PipeReader
	writer     *io.PipeWriter
	stop, done chan struct{}
	mu         sync.Mutex
	thread     windows.Handle
	once       sync.Once
}

func terminalInput(_ *os.File) (io.ReadCloser, error) {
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

func prepareOutput(out io.Writer) func() {
	file, ok := out.(*os.File)
	if !ok {
		return func() {}
	}
	handle := windows.Handle(file.Fd())
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) != nil {
		return func() {}
	}
	_ = windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	return func() { _ = windows.SetConsoleMode(handle, mode) }
}

func watchResize(ctx context.Context, check func()) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}
