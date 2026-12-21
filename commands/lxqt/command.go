package lxqt

import (
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

var installAliases = []string{"install-lxqt", "install_lxqt", "installlxqt"}

func Command() cli.Command {
	return cli.Command{
		Label:           "Рабочий стол (LXQt)",
		Description:     "Установка и запуск LXQt/noVNC в браузере",
		Aliases:         append([]string{"desktop"}, installAliases...),
		Order:           40,
		ServerPlatforms: []string{"linux"},
		Run:             Index,
		Flags: []cli.Flag{
			{Name: "--install", Description: "Установить или переустановить LXQt/noVNC и открыть рабочий стол"},
		},
		Details: `Без параметров проверяет LXQt/noVNC и открывает рабочий стол в браузере.
Если рабочий стол не готов, предлагает установить и открыть, открыть URL или выйти.

Для принудительной установки также подходят ` + strings.Join(installAliases, ", ") + `.
Установка поддерживает Ubuntu и требует root или auto_sudo=true.`,
	}
}
