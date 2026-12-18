package childprocess

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type processTree struct {
	job windows.Handle
	pid uint32
}

func command(args []string) (*exec.Cmd, error) {
	program, err := exec.LookPath(args[0])
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(program))
	if ext != ".cmd" && ext != ".bat" {
		return exec.Command(program, args[1:]...), nil
	}
	// cmd.exe parses batch shims twice (including npm/pnpm). Escape each
	// literal argument for both passes, rather than treating it as shell code.
	for _, value := range append([]string{program}, args[1:]...) {
		if strings.ContainsAny(value, "\r\n\x00") {
			return nil, errors.New("аргументы .cmd/.bat не могут содержать переносы строк или NUL")
		}
	}
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = "cmd.exe"
	}
	cmd := exec.Command(shell)
	script := escapeMeta(program)
	for _, arg := range args[1:] {
		script += " " + escapeMeta(escapeMeta(quoteArgument(arg)))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: windows.EscapeArg(shell) + " /d /v:off /s /c \"" + script + "\""}
	return cmd, nil
}

func escapeMeta(value string) string {
	var escaped strings.Builder
	for _, char := range value {
		if strings.ContainsRune("()[]%!^\"`<>&|;, *?", char) {
			escaped.WriteByte('^')
		}
		escaped.WriteRune(char)
	}
	return escaped.String()
}

func quoteArgument(value string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	slashes := 0
	for _, char := range value {
		if char == '\\' {
			slashes++
			continue
		}
		if char == '"' {
			quoted.WriteString(strings.Repeat("\\", 2*slashes+1))
		} else {
			quoted.WriteString(strings.Repeat("\\", slashes))
		}
		quoted.WriteRune(char)
		slashes = 0
	}
	quoted.WriteString(strings.Repeat("\\", 2*slashes))
	quoted.WriteByte('"')
	return quoted.String()
}

func prepareTree(cmd *exec.Cmd) (*processTree, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// Assign the suspended process before it can create any descendants.
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED | windows.CREATE_NEW_PROCESS_GROUP
	cmd.SysProcAttr.HideWindow = true
	return &processTree{job: job}, nil
}

func (t *processTree) started(process *os.Process) error {
	t.pid = uint32(process.Pid)
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, t.pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	if err := windows.AssignProcessToJobObject(t.job, handle); err != nil {
		return err
	}
	// os/exec closes CreateProcess's primary thread handle, so find that
	// suspended thread using the documented Toolhelp API and resume it.
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err := windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != t.pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		_, err = windows.ResumeThread(thread)
		_ = windows.CloseHandle(thread)
		return err
	}
	return errors.New("не найден начальный поток дочернего процесса")
}

func (t *processTree) interrupt() error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, t.pid)
}

func (t *processTree) kill() error {
	return windows.TerminateJobObject(t.job, 1)
}

func (t *processTree) close() error {
	return windows.CloseHandle(t.job)
}
