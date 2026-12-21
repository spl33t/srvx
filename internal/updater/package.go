package updater

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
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
		for _, pkg := range targets.Installers("linux") {
			if pkg.Arch == runtime.GOARCH {
				return fmt.Errorf("srvx установлен из пакета %s. Скачайте %s.%s из релиза и установите через пакетный менеджер.", strings.ToUpper(format), pkg.Base, format)
			}
		}
		return fmt.Errorf("srvx установлен из пакета %s. Обновите его через пакетный менеджер.", strings.ToUpper(format))
	}
	return nil
}
