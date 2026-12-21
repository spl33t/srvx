package region

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Index(ctx context.Context, call cli.Invocation, args Args) error {
	return runRegion(ctx, call, args, func(run func(remote) error) error {
		return withRemote(ctx, call, run)
	})
}

func runRegion(ctx context.Context, call cli.Invocation, args Args, connect func(func(remote) error) error) error {
	a, cfg := call.Terminal, call.Config
	if !cfg.IsWindows() {
		return errors.New("windows-region применима только к Windows-серверу")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	o := regionOptions(args)
	c, err := loadCatalog()
	if err != nil {
		return err
	}
	if o.wizard {
		ok, err := c.selectRegion(a, cfg.Server, &o)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(a.Err, "[*] Выход без изменений.")
			return nil
		}
	}
	auditOnly := o.check && o.code == "" && !o.automatic
	var p profile
	prepare := func(base profile) (bool, error) {
		p = base
		if err := c.apply(&p, o); err != nil {
			return false, err
		}
		if o.wizard && !p.CheckOnly {
			if err := c.askSettings(a, &p); err != nil {
				return false, err
			}
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		ok, err := confirm(a, cfg.Server, p, o.yes)
		if err == nil && !ok {
			fmt.Fprintln(a.Err, "[*] Настройка отменена. Изменений нет.")
		}
		return ok, err
	}

	// No credentials or connection are needed to decline a manual plan.
	if auditOnly {
		p = profile{Label: "Audit", CheckOnly: true}
	} else if !o.automatic {
		base, err := c.preset(o.code)
		if err != nil {
			return err
		}
		if ok, err := prepare(base); err != nil || !ok {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return connect(func(run remote) error {
		if !auditOnly {
			fmt.Fprintln(a.Err, "[*] Получаем список локалей и часовых поясов Windows...")
			if o.automatic {
				fmt.Fprintln(a.Err, "[*] Определяем GeoIP удалённого компьютера...")
			}
			info, err := inspect(run, o.automatic)
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if o.automatic {
				base, err := c.geoChoice(a, info, o.wizard)
				if err != nil {
					return err
				}
				if ok, err := prepare(base); err != nil || !ok {
					return err
				}
			}
			if err := info.supports(p); err != nil {
				return err
			}
			fmt.Fprintln(a.Err, "[OK] Выбранные локали и часовой пояс поддерживаются.")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.CheckOnly {
			fmt.Fprintln(a.Err, "[*] Проверяем настройки региона Windows без изменений...")
		} else {
			fmt.Fprintln(a.Err, "[*] Применяем настройки региона Windows...")
		}
		if err := run(configureScript, p, a.Out); err != nil {
			return err
		}
		if p.CheckOnly {
			fmt.Fprintln(a.Err, "[OK] Аудит региона завершён.")
		} else {
			fmt.Fprintln(a.Err, "[OK] Настройки региона применены.")
		}
		return nil
	})
}

func (c catalog) geoChoice(a *cli.IO, s systemInfo, wizard bool) (profile, error) {
	g := s.Geo
	if g == nil {
		return profile{}, errors.New("сервер не вернул GeoIP")
	}
	fmt.Fprintf(a.Err, "[OK] GeoIP %q, %q (%q), %q, %q, %q. Источники %q.\n", g.Query, g.Country, g.CountryCode, g.City, g.TimeZone, g.Isp, g.Sources)
	if wizard {
		value, err := a.Prompt("Enter — принять определённый регион, либо введите другой код страны", "")
		if err != nil {
			return profile{}, err
		}
		if value != "" {
			return c.preset(strings.ToUpper(value))
		}
	}
	return c.automatic(s)
}
