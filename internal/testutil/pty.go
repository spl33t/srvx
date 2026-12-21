package testutil

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"testing"
	"time"

	pty "github.com/aymanbagabas/go-pty"
)

type Exchange struct{ Prompt, Keys string }

// RunPTY starts the current test in a real controlling terminal, drives it
// from the parent and fails if a prompt is missing or the child hangs.
func RunPTY(t *testing.T, child func(*testing.T), steps []Exchange) {
	t.Helper()
	if os.Getenv("SRVX_TEST_TTY_CHILD") == "1" {
		child(t)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	console, err := pty.New()
	if err != nil {
		t.Fatal(err)
	}
	cmd := console.Command(exe, "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SRVX_TEST_TTY_CHILD=1")
	if err := cmd.Start(); err != nil {
		_ = console.Close()
		t.Fatal(err)
	}
	timeout := time.AfterFunc(25*time.Second, func() { _ = cmd.Process.Kill() })
	defer timeout.Stop()

	// Keep draining output while the child runs and while ConPTY shuts down.
	done := make(chan struct{})
	var output bytes.Buffer
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := console.Read(buf)
			output.Write(buf[:n])
			if len(steps) > 0 && bytes.Contains(output.Bytes(), []byte(steps[0].Prompt)) {
				// Allow a read to block before sending the first key.
				time.Sleep(100 * time.Millisecond)
				for _, key := range steps[0].Keys {
					if _, err := io.WriteString(console, string(key)); err != nil {
						fmt.Fprintln(&output, err)
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				steps = steps[1:]
			}
			if err != nil {
				return
			}
		}
	}()
	err = cmd.Wait()
	_ = console.Close()
	<-done
	if err != nil || len(steps) != 0 {
		t.Fatalf("terminal: %v, %d prompts missing\n%s", err, len(steps), &output)
	}
}
