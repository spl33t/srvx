//go:build linux || darwin

package childprocess

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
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

func (t *processTree) signal(signal syscall.Signal) error {
	if t.pid == 0 {
		return nil
	}
	err := syscall.Kill(-t.pid, signal)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func (t *processTree) interrupt() error { return t.signal(syscall.SIGTERM) }
func (t *processTree) kill() error {
	err := t.signal(syscall.SIGKILL)
	if err == nil {
		t.pid = 0
	}
	return err
}
func (t *processTree) close() error { return t.kill() }
