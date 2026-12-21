package sshcmd

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"testing"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

// Run the same SSH client and loopback server under a real controlling terminal
// on all three platforms. The stdin provided by go test is normally a pipe.
func TestNativeTTYConsole(t *testing.T) {
	testutil.RunPTY(t, testTerminalSession, []testutil.Exchange{
		{Prompt: "SHELL_READY", Keys: "a\x03z"},
		{Prompt: "EXEC_READY", Keys: "command\r"},
		{Prompt: "INTERRUPT_READY", Keys: "\x03"},
		{Prompt: "LOCAL_READY", Keys: "local\r"},
	})
}

func testTerminalSession(t *testing.T) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		t.Fatal("expected a terminal on stdin")
	}
	a := cli.New(os.Stdin, os.Stdout, io.Discard)
	for _, args := range [][]string{nil, {"--exec", "first"}, {"--exec", "immediate-exit"}} {
		f := newFixture(t, true)
		f.cfg.Sudo = false
		f.interact = func(ch ssh.Channel) (string, int) {
			if len(args) == 0 {
				fmt.Fprintln(ch, "SHELL_READY")
				var keys [3]byte
				if _, err := io.ReadFull(ch, keys[:]); err != nil || string(keys[:]) != "a\x03z" {
					return fmt.Sprintf("shell input %q: %v", keys, err), 1
				}
			} else if args[1] == "first" {
				fmt.Fprintln(ch, "EXEC_READY")
				line, err := bufio.NewReader(ch).ReadString('\n')
				if err != nil || strings.TrimSpace(line) != "command" {
					return fmt.Sprintf("exec input %q: %v", line, err), 1
				}
			}
			// The server may finish even before the first local read.
			return "TTY_OK\n", 0
		}
		ctx := f.context(t)
		err := a.Action(ctx, "SSH console", func() error {
			return Index(ctx, cli.Invocation{Terminal: a, Config: f.cfg, Options: testutil.Options(t, Command(), args...)})
		})
		wantPTY := int32(0)
		if len(args) == 0 {
			wantPTY = 1
		}
		if err != nil || f.ptys.Load() != wantPTY {
			t.Fatalf("console: %v PTYs=%d", err, f.ptys.Load())
		}
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	fmt.Println("INTERRUPT_READY")
	select {
	case <-interrupt:
	case <-time.After(4 * time.Second):
		t.Fatal("local Ctrl+C did not deliver an interrupt")
	}
	// A stale SSH reader must not consume input meant for the parent shell.
	fmt.Println("LOCAL_READY")
	if line, err := a.Input.ReadString('\n'); err != nil || strings.TrimSpace(line) != "local" {
		t.Fatalf("local input %q: %v", line, err)
	}
}

func TestSessionInputPreservesRedirectedBytes(t *testing.T) {
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	payload := []byte{0, '\r', '\n', 3, 0xff}
	_, err = w.Write(payload)
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := withSessionInput(in, "prefix\n", func(r io.Reader) error {
		want := append([]byte("prefix\n"), payload...)
		got, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			t.Error("redirected input or prefix changed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Stat(); err != nil {
		t.Fatalf("borrowed stdin was closed: %v", err)
	}
}
