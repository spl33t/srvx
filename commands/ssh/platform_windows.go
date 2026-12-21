package sshcmd

import (
	"context"
	"io"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func openAgent() (io.ReadWriteCloser, error) {
	return os.OpenFile("\\\\.\\pipe\\openssh-ssh-agent", os.O_RDWR, 0)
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
