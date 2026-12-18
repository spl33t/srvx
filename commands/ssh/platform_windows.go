package sshcmd

import (
	"context"
	"io"
	"os"
	"runtime"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
	"golang.org/x/term"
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

func terminalInput(in *os.File) (io.ReadCloser, error) {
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
			n, err := in.Read(buffer)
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
func watchResize(ctx context.Context, in *os.File, session *ssh.Session) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	width, height, _ := term.GetSize(int(in.Fd()))
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w, h, err := term.GetSize(int(in.Fd()))
			if err == nil && (w != width || h != height) {
				width, height = w, h
				_ = session.WindowChange(h, w)
			}
		}
	}
}
