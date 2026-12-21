package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// The daily cache is shared by all copies of srvx. Determine ownership for
// the executable being used now, even when the release came from the cache.
func (c *Client) UpdateHint(ctx context.Context) string {
	target, err := Executable()
	if err != nil {
		return "Не удалось определить путь к srvx. Проверьте способ установки."
	}
	if err := c.checkSelfUpdate(ctx, target); err != nil {
		return err.Error()
	}
	return "Обновить: srvx update"
}

func (c *Client) checkSelfUpdate(ctx context.Context, target string) error {
	format, err := c.packageOwner(ctx, target)
	if err != nil {
		return fmt.Errorf("Не удалось проверить принадлежность srvx к системному пакету: %w. Повторите проверку позже.", err)
	}
	if format != "" {
		return fmt.Errorf("srvx установлен из пакета %s. Скачайте srvx-linux-%s.%s из релиза и установите через пакетный менеджер.", strings.ToUpper(format), runtime.GOARCH, format)
	}
	return nil
}

func systemPackage(ctx context.Context, target string) (string, error) {
	// CPack installs both Linux packages at this path. A portable copy
	// elsewhere must not inherit the policy of an installed package.
	if runtime.GOOS != "linux" || target != "/usr/bin/srvx" {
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
