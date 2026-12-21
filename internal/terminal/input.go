// Package terminal owns cancellable terminal reads. Closing a reader always
// leaves the caller's stdin open and waits for pending reads to finish.
package terminal

import (
	"bufio"
	"context"
	"io"
	"os"
	"sync"
)

func Stream(in *os.File) (io.ReadCloser, error) { return open(in, false) }

func ReadLine(ctx context.Context, in *os.File) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	reader, err := open(in, true)
	if err != nil {
		return "", err
	}
	closeInput := sync.OnceFunc(func() { _ = reader.Close() })
	stop := context.AfterFunc(ctx, closeInput)
	line, err := bufio.NewReader(reader).ReadString('\n')
	stop()
	closeInput()
	if err == io.EOF && line == "" {
		waitForInterrupt(ctx)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return line, err
}
