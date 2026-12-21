package updatecmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/updater"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func Index(ctx context.Context, call cli.Invocation, args Args) error {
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
	if args.Check {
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
