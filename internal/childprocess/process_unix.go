//go:build linux || darwin

package childprocess

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type processTree struct{ pid int }

func command(args []string) (*exec.Cmd, error) {
	return exec.Command(args[0], args[1:]...), nil
}

func prepareTree(cmd *exec.Cmd) (*processTree, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return &processTree{}, nil
}

func (t *processTree) started(process *os.Process) error {
	t.pid = process.Pid
	return nil
}

func (t *processTree) signal(sig syscall.Signal, send func(int, syscall.Signal) error) error {
	if t.pid == 0 {
		return nil
	}
	err := send(-t.pid, sig)
	if errors.Is(err, syscall.EPERM) {
		// Darwin can still see the group while its last members are being
		// reaped. Probe without delivering another signal. Only ESRCH
		// confirms that the group is gone, never EPERM or a successful probe.
		for range 10 {
			time.Sleep(10 * time.Millisecond)
			probe := send(-t.pid, 0)
			if errors.Is(probe, syscall.ESRCH) {
				err = probe
				break
			}
			if !errors.Is(probe, syscall.EPERM) {
				break
			}
		}
	}
	if errors.Is(err, syscall.ESRCH) {
		t.pid = 0
		return nil
	}
	return err
}

func (t *processTree) interrupt() error { return t.signal(syscall.SIGTERM, syscall.Kill) }
func (t *processTree) kill() error {
	err := t.signal(syscall.SIGKILL, syscall.Kill)
	if err == nil {
		t.pid = 0
	}
	return err
}
func (t *processTree) close() error { return t.kill() }
