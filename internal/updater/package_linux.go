package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func systemPackage(ctx context.Context, target string) (string, error) {
	// CPack installs both Linux packages at this path. A portable copy
	// elsewhere must not inherit the policy of an installed package.
	if target != "/usr/bin/srvx" {
		return "", nil
	}
	return packageForFile(ctx, target, "/usr/bin/dpkg-query", "/usr/bin/rpm")
}

func packageForFile(ctx context.Context, target, dpkg, rpm string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, query := range []struct{ tool, flag, format string }{
		{dpkg, "--search", "deb"},
		{rpm, "-qf", "rpm"},
	} {
		// Query the local database directly, without a shell or elevation.
		err := exec.CommandContext(ctx, query.tool, query.flag, target).Run()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err == nil {
			return query.format, nil
		}
		var exit *exec.ExitError
		if errors.Is(err, os.ErrNotExist) || (errors.As(err, &exit) && exit.ExitCode() == 1) {
			continue // manager absent, or no package owns the file
		}
		return "", fmt.Errorf("%s: %w", query.tool, err)
	}
	return "", nil
}
