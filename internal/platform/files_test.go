package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

func TestWithFileLockExcludesProcessesAndReleases(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []error{nil, errors.New("action failed")} {
		name := "success"
		if result != nil {
			name = "action error"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lock")
			probe := func(wantAcquired bool) {
				t.Helper()
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, executable, "-test.run=^TestFileLockProbe$")
				cmd.Env = append(os.Environ(), "SRVX_TEST_FILE_LOCK="+path)
				output, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(output), fmt.Sprintf("acquired=%t", wantAcquired)) {
					t.Fatalf("lock probe: %v, %s", err, output)
				}
			}
			err := WithFileLock(path, func() error {
				probe(false)
				return result
			})
			if !errors.Is(err, result) {
				t.Fatalf("action result changed: %v", err)
			}
			probe(true)
		})
	}
}

func TestFileLockProbe(t *testing.T) {
	path := os.Getenv("SRVX_TEST_FILE_LOCK")
	if path == "" {
		return
	}
	lock := flock.New(path)
	defer lock.Close()
	acquired, err := lock.TryLock()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("acquired=%t\n", acquired)
}

func TestWithFileLockFailureSkipsAction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "lock")
	err := WithFileLock(path, func() error {
		t.Fatal("action ran without a lock")
		return nil
	})
	if err == nil {
		t.Fatal("missing lock directory was accepted")
	}
}
