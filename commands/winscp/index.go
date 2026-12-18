package winscp

import (
	"context"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func Index(ctx context.Context, call cli.Invocation) error {
	a := call.Terminal
	cfg, password, err := sshcmd.SFTP(ctx, call.Config, a.Err)
	if err != nil {
		return err
	}
	return openWinSCP(ctx, a, cfg, password)
}

func openWinSCP(ctx context.Context, a *cli.IO, cfg project.Config, password string) error {
	paths := platform.ProgramFiles("WinSCP", "WinSCP.exe")
	program, err := platform.FindProgram("WinSCP.exe", paths...)
	if err != nil {
		if err := a.InstallWithWinget(ctx, "WinSCP", "WinSCP.WinSCP"); err != nil {
			return err
		}
		program, err = platform.FindProgram("WinSCP.exe", paths...)
		if err != nil {
			return err
		}
	}
	addr := (&url.URL{Scheme: "sftp", Host: net.JoinHostPort(cfg.Server, strconv.Itoa(cfg.Port)), User: url.User(cfg.User)}).String()
	args := []string{addr, "/newinstance", "/rawsettings", "LocalDirectory=" + cfg.Dir}
	if cfg.Key != "" {
		ppk := filepath.Join(cfg.Dir, "my_key.ppk")
		if !platform.IsFile(ppk) {
			if cli, err := platform.FindProgram("WinSCP.com", filepath.Join(filepath.Dir(program), "WinSCP.com")); err == nil {
				_ = a.Execute(ctx, cli, "/keygen", cfg.Key, "/output="+ppk)
			}
		}
		if platform.IsFile(ppk) {
			return platform.Launch(exec.Command(program, append(args, "/privatekey="+ppk)...))
		}
	}
	if password == "" {
		return platform.Launch(exec.Command(program, args...))
	}
	dir, err := os.MkdirTemp("", "srvx-winscp-")
	if err != nil {
		return err
	}
	path, err := platform.WriteTemp(dir, "password.txt", []byte(password))
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	platform.FixPrivateKey(ctx, path)
	return platform.LaunchPrivate(program, dir, nil, append(args, "/passwordsfromfiles", "/password="+path)...)
}
