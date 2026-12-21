//go:build linux || darwin

package childprocess

import (
	"errors"
	"syscall"
	"testing"
	"testing/synctest"
)

func TestSignalConfirmsGroupExitAfterPermissionError(t *testing.T) {
	for _, test := range []struct {
		name        string
		probe, want error
	}{
		{"group disappeared", syscall.ESRCH, nil},
		{"permission still denied", syscall.EPERM, syscall.EPERM},
		{"group still exists", nil, syscall.EPERM},
		{"probe failed", syscall.EINVAL, syscall.EPERM},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tree := processTree{pid: 123}
				calls := 0
				send := func(pid int, sig syscall.Signal) error {
					calls++
					if pid != -123 || (calls == 1 && sig != syscall.SIGKILL) || (calls > 1 && sig != 0) {
						t.Fatalf("unexpected signal %d to %d on call %d", sig, pid, calls)
					}
					if calls <= 2 {
						return syscall.EPERM
					}
					return test.probe
				}
				if err := tree.signal(syscall.SIGKILL, send); !errors.Is(err, test.want) || calls < 3 {
					t.Fatalf("after %d calls got %v, want %v", calls, err, test.want)
				}
				if (tree.pid == 0) != (test.want == nil) {
					t.Fatalf("unexpected group retained after cleanup: %d", tree.pid)
				}
			})
		})
	}
}
