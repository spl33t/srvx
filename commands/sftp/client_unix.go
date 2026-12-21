//go:build linux || darwin

package sftp

import (
	"context"
	"os"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

const clientName = "FileZilla"

func findClient() (string, error) {
	return platform.FindProgram("filezilla", "/Applications/FileZilla.app/Contents/MacOS/filezilla")
}

func clientKey(_ context.Context, _ *cli.IO, _ string, cfg project.Config) (string, error) {
	return cfg.Key, nil
}

func launchClient(ctx context.Context, program string, cfg project.Config, login credentials) error {
	configDir, err := os.MkdirTemp("", "srvx-filezilla-")
	if err != nil {
		return err
	}
	if err := filezillaProfile(configDir, cfg, login); err != nil {
		_ = os.RemoveAll(configDir)
		return err
	}
	if err := ctx.Err(); err != nil {
		_ = os.RemoveAll(configDir)
		return err
	}
	return platform.LaunchPrivate(program, configDir, []string{"XDG_CONFIG_HOME=" + configDir, "HOME=" + configDir}, "--site", "0/srvx")
}
