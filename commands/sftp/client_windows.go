package sftp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

const clientName = "WinSCP"

func findClient() (string, error) {
	return platform.FindProgram("WinSCP.exe", platform.ProgramFiles("WinSCP", "WinSCP.exe")...)
}

func clientKey(ctx context.Context, a *cli.IO, program string, cfg project.Config) (string, error) {
	ppk := filepath.Join(cfg.Dir, "my_key.ppk")
	if platform.IsFile(ppk) {
		return ppk, nil
	}
	converter, err := platform.FindProgram("WinSCP.com", filepath.Join(filepath.Dir(program), "WinSCP.com"))
	if err != nil {
		return "", err
	}
	fmt.Fprintln(a.Err, "[*] Преобразуем SSH-ключ в PPK...")
	dir, err := os.MkdirTemp(cfg.Dir, ".srvx-key-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "key.ppk")
	if err := a.Execute(ctx, converter, "/keygen", cfg.Key, "/output="+tmp); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	info, err := os.Lstat(tmp)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", fmt.Errorf("WinSCP не создал PPK")
	}
	if err := os.Rename(tmp, ppk); err != nil {
		return "", err
	}
	return ppk, nil
}

func launchClient(ctx context.Context, program string, cfg project.Config, login credentials) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if login.password == "" {
		return platform.Launch(exec.Command(program, winSCPArgs(cfg, login.key, "")...))
	}
	dir, err := os.MkdirTemp("", "srvx-winscp-")
	if err != nil {
		return err
	}
	path, err := platform.WriteTemp(dir, "password.txt", []byte(login.password))
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	platform.FixPrivateKey(ctx, path)
	if err := ctx.Err(); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	return platform.LaunchPrivate(program, dir, nil, winSCPArgs(cfg, "", path)...)
}
