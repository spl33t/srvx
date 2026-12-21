package updatecmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/updater"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

const Help = `srvx update --check
srvx update

--check проверяет последний стабильный публичный релиз без установки.
update загружает архив для текущей ОС/архитектуры, проверяет SHA256SUMS,
версию бинарника и заменяет только запущенный исполняемый файл.
Настройки проекта, пароли и SSH-ключи не изменяются.
Предварительные релизы и откат на старую версию не устанавливаются.
Для замены нужны права записи в папку бинарника.
Для установки из DEB или RPM используйте новый пакет из релиза.
В Windows обновляется также версия в списке установленных программ.
Работающие туннели продолжают использовать прежнюю версию до завершения.

При интерактивном запуске релизной сборки наличие обновлений проверяется
не чаще одного раза в сутки (таймаут 2 с). SRVX_UPDATE_CHECK=0 отключает
эту проверку. Сборки dev автоматически не проверяются.`

func Index(ctx context.Context, call cli.Invocation) error {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	check := flags.Bool("check", false, "")
	if err := flags.Parse(call.Args); err != nil || flags.NArg() != 0 {
		return errors.New("использование: srvx update [--check]")
	}
	a := call.Terminal
	fmt.Fprintf(a.Err, "[*] Текущая версия: %s. Проверяем GitHub Releases...\n", version.Value)
	client := updater.NewClient()
	release, err := client.Latest(ctx)
	if errors.Is(err, updater.ErrNoRelease) {
		fmt.Fprintln(a.Out, "Стабильный публичный релиз пока не найден. Установленный бинарник не изменён.")
		return nil
	}
	if err != nil {
		return err
	}
	if !version.Newer(release.Tag, version.Value) {
		fmt.Fprintf(a.Out, "Установлена %s; последний стабильный релиз — %s. Обновление не требуется.\n", version.Value, release.Tag)
		return nil
	}
	if *check {
		fmt.Fprintf(a.Out, "Доступна %s (установлена %s).\n%s\n%s\n", release.Tag, version.Value, release.URL(), client.UpdateHint(ctx))
		return nil
	}
	target, err := updater.Executable()
	if err != nil {
		return err
	}
	changed, err := client.Apply(ctx, release, target, a.Err)
	if err != nil {
		return err
	}
	if !changed {
		fmt.Fprintln(a.Out, "На диске уже установлена эта или более новая версия.")
		return nil
	}
	fmt.Fprintf(a.Out, "srvx обновлён до %s. Новая версия будет использоваться при следующем запуске.\n", release.Tag)
	return nil
}
