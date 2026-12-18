package childprocess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func helperCommand(t *testing.T, args ...string) []string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SRVX_CHILD_HELPER", "1")
	return append([]string{self, "-test.run=^TestChildHelper$", "--"}, args...)
}

func TestRunPreservesChildExitCodeAndCancelsOperation(t *testing.T) {
	for _, code := range []int{0, 37} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			var feedback bytes.Buffer
			cancelled := false
			err := Run(t.Context(), Options{
				Args:   helperCommand(t, "exit", strconv.Itoa(code), "private-argument"),
				Stdout: io.Discard, Stderr: io.Discard, Feedback: &feedback,
			}, func(ctx context.Context) error {
				<-ctx.Done()
				cancelled = true
				return ctx.Err()
			})
			if code == 0 && err != nil {
				t.Fatal(err)
			}
			if code != 0 {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != code {
					t.Fatalf("exit code lost: %v", err)
				}
			}
			if !cancelled || strings.Contains(feedback.String(), "private-argument") {
				t.Fatal("operation was not cancelled or child arguments were exposed")
			}
		})
	}
}

func TestRunInheritsWorkingDirectoryEnvironmentAndLiteralArguments(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("SRVX_CHILD_TEST_VALUE", "inherited-value")
	args := []string{"with space", "", "--project", "--help", "a=b", "quote\"value", "a&b", "trailing\\"}
	var output bytes.Buffer
	err := Run(t.Context(), Options{Args: helperCommand(t, append([]string{"output"}, args...)...), Stdout: &output, Stderr: io.Discard}, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Dir, Value string
		Args       []string
	}
	if err := json.Unmarshal(output.Bytes(), &got); err != nil || got.Dir != dir || got.Value != "inherited-value" || !slices.Equal(got.Args, args) {
		t.Fatalf("child environment or arguments changed: %s (%v)", &output, err)
	}
}

func TestRunStopsWholeTreeOnOperationExitAndCancellation(t *testing.T) {
	for _, reason := range []string{"success", "error", "cancel", "child-exit", "child-exit-output"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			ready := &readyWriter{ready: make(chan struct{})}
			marker := filepath.Join(t.TempDir(), "child.json")
			mode := "tree"
			if strings.HasPrefix(reason, "child-exit") {
				mode = "leave-tree"
			}
			if reason == "child-exit-output" {
				mode = "leave-tree-output"
			}
			failure := errors.New("operation failed")
			err := Run(ctx, Options{
				Args: helperCommand(t, mode, marker), Stdout: ready, Stderr: io.Discard, GracePeriod: 50 * time.Millisecond,
			}, func(ctx context.Context) error {
				select {
				case <-ready.ready:
				case <-ctx.Done():
					return ctx.Err()
				}
				switch reason {
				case "success":
					return nil
				case "error":
					return failure
				case "cancel":
					cancel()
				}
				<-ctx.Done()
				return ctx.Err()
			})
			if reason == "error" && !errors.Is(err, failure) || reason == "cancel" && !errors.Is(err, context.Canceled) || (reason == "success" || strings.HasPrefix(reason, "child-exit")) && err != nil {
				t.Fatalf("wrong lifecycle result: %v", err)
			}
			var leaf struct {
				PID     int
				Address string
			}
			data, err := os.ReadFile(marker)
			if err != nil || json.Unmarshal(data, &leaf) != nil {
				t.Fatalf("grandchild did not start: %v", err)
			}
			t.Cleanup(func() {
				if process, err := os.FindProcess(leaf.PID); err == nil {
					_ = process.Kill()
					_ = process.Release()
				}
			})
			deadline := time.Now().Add(2 * time.Second)
			for {
				conn, err := net.DialTimeout("tcp", leaf.Address, 50*time.Millisecond)
				if err != nil {
					break
				}
				_ = conn.Close()
				if time.Now().After(deadline) {
					t.Fatal("grandchild kept its listening socket after the runner returned")
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}

func TestRunDoesNotStartAfterCancellationOrOnMissingExecutable(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false
	operation := func(context.Context) error { called = true; return nil }
	if err := Run(ctx, Options{Args: helperCommand(t, "exit", "0")}, operation); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	if err := Run(t.Context(), Options{Args: []string{filepath.Join(t.TempDir(), "missing-executable")}}, operation); err == nil {
		t.Fatal("missing executable was accepted")
	}
	if called {
		t.Fatal("operation started without its child")
	}
}

func TestSplitKeepsChildArgumentsLiteral(t *testing.T) {
	args := []string{"3000", "--port", "8443", "--", "pnpm", "run", "dev", "--", "--project", "other", "--help"}
	options, command, err := Split(args)
	if err != nil || !slices.Equal(options, args[:3]) || !slices.Equal(command, args[4:]) {
		t.Fatalf("child arguments changed: %q, %q, %v", options, command, err)
	}
	for _, args := range [][]string{{"3000", "--"}, {"3000", "--", ""}} {
		if _, _, err := Split(args); err == nil {
			t.Fatal("missing child executable accepted")
		}
	}
}

type readyWriter struct {
	ready chan struct{}
	once  sync.Once
}

func (w *readyWriter) Write(data []byte) (int, error) {
	if strings.Contains(string(data), "ready") {
		w.once.Do(func() { close(w.ready) })
	}
	return len(data), nil
}

// TestChildHelper is also a real child executable for process-tree tests.
func TestChildHelper(t *testing.T) {
	if os.Getenv("SRVX_CHILD_HELPER") != "1" {
		return
	}
	index := slices.Index(os.Args, "--")
	if index < 0 || index+1 == len(os.Args) {
		os.Exit(90)
	}
	args := os.Args[index+1:]
	switch args[0] {
	case "exit":
		code, _ := strconv.Atoi(args[1])
		os.Exit(code)
	case "output":
		dir, _ := os.Getwd()
		_ = json.NewEncoder(os.Stdout).Encode(struct {
			Dir, Value string
			Args       []string
		}{dir, os.Getenv("SRVX_CHILD_TEST_VALUE"), args[1:]})
		os.Exit(0)
	case "leaf":
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(91)
		}
		data, _ := json.Marshal(struct {
			PID     int
			Address string
		}{os.Getpid(), listener.Addr().String()})
		if os.WriteFile(args[1], data, 0600) != nil {
			os.Exit(92)
		}
		for {
			conn, err := listener.Accept()
			if err != nil {
				os.Exit(93)
			}
			_ = conn.Close()
		}
	case "tree", "leave-tree", "leave-tree-output":
		self, _ := os.Executable()
		leaf := exec.Command(self, "-test.run=^TestChildHelper$", "--", "leaf", args[1])
		if args[0] == "leave-tree-output" {
			leaf.Stdout, leaf.Stderr = os.Stdout, os.Stderr
		}
		if leaf.Start() != nil {
			os.Exit(94)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			if _, err := os.Stat(args[1]); err == nil {
				break
			}
			if time.Now().After(deadline) {
				os.Exit(95)
			}
			time.Sleep(10 * time.Millisecond)
		}
		fmt.Fprintln(os.Stdout, "ready")
		if strings.HasPrefix(args[0], "leave-tree") {
			os.Exit(0)
		}
		for {
			time.Sleep(time.Second)
		}
	}
	os.Exit(96)
}
