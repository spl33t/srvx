package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func FindProgram(name string, paths ...string) (string, error) {
	if exe, err := exec.LookPath(name); err == nil {
		return exe, nil
	}
	for _, path := range paths {
		if filepath.IsAbs(path) && IsFile(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("не найден %s", name)
}

func ProgramFiles(appName, name string) []string {
	return []string{
		filepath.Join(os.Getenv("ProgramFiles"), appName, name),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), appName, name),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", appName, name),
	}
}

func Launch(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func LaunchPrivate(program, dir string, env []string, args ...string) error {
	self, err := os.Executable()
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	cmd := exec.Command(self, append([]string{"__private-launch", dir, program}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	HideWindow(cmd)
	if err := Launch(cmd); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	return nil
}

func PrivateLaunch(args []string) error {
	dir := args[0]
	temp, err := filepath.Abs(os.TempDir())
	if err != nil {
		return err
	}
	if filepath.Dir(dir) != temp || !filepath.IsAbs(dir) ||
		!(strings.HasPrefix(filepath.Base(dir), "srvx-filezilla-") || strings.HasPrefix(filepath.Base(dir), "srvx-winscp-")) {
		return errors.New("invalid temporary launch directory")
	}
	defer os.RemoveAll(dir)
	return exec.Command(args[1], args[2:]...).Run()
}
