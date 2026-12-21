package installdocker

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Plain {
	return cli.Simple(cli.Meta{
		Label:       "Установить Docker",
		Description: "Установить Docker Engine, Compose и Buildx на удалённый Ubuntu/Debian",
		Order:       45,
		Servers:     []cli.ServerOS{cli.LinuxServer},
		Details: `Устанавливает Docker Engine, Docker Compose и Buildx на сервер из srvx.toml.
Поддерживаются Ubuntu и Debian с systemd. Нужен root или auto_sudo=true.
Использует официальный apt-репозиторий Docker и включает автозапуск службы.
Повторный запуск проверяет установленный Docker без обновления пакетов.
Конфликтующие пакеты требуют ручного удаления перед установкой.`,
	}, Index)
}
