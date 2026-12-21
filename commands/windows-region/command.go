package region

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

type Args struct {
	Code, Region     string
	Auto, Yes, Check bool
	Changes          Changes
}

type Changes struct {
	Culture, UILanguage, SystemLocale                     string
	GeoID                                                 int
	TimeZone, Keyboard, InputLanguage, DNS, NTP, Hostname string
	KeepEnUS, DisableIPv6, SkipLanguage, KeepRuPack       bool
	SkipNetwork, SkipPrivacy, Physical, Reboot            bool
}

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:        "Регион и отпечаток Windows",
			Description:  "Смена региона, настройка сети и отпечатка Windows по SSH или WinRM",
			Aliases:      []string{"region", "set-region"},
			Order:        57,
			Servers:      []cli.ServerOS{cli.WindowsServer},
			Usage:        "[РЕГИОН] [параметры]",
			BareSwitches: true,
			Details:      "Без аргументов открывается мастер выбора региона.",
			ExtraHelp:    regionHelp,
		},
		Bind: func(f *cli.Flags, o *Args) {
			f.Argument(&o.Code, "РЕГИОН")
			f.Bool(&o.Auto, cli.Switch{Name: "--auto", Aliases: []string{"--auto-geo", "--geo"}, Description: "Определить страну и часовой пояс по GeoIP удалённого ПК"})
			f.Bool(&o.Check, cli.Switch{Name: "--check", Aliases: []string{"--checkonly"}, Description: "Выполнить только аудит, без изменений"})
			f.String(&o.Region, cli.Value{Name: "--region", Metavar: "код", Description: "Выбрать пресет или CUSTOM (можно первым аргументом)"})
			f.String(&o.Changes.Culture, cli.Value{Name: "--culture", Metavar: "тег", Description: "Региональные форматы, например en-US или de-DE"})
			f.String(&o.Changes.UILanguage, cli.Value{Name: "--ui-lang", Aliases: []string{"--ui", "--uilanguage"}, Metavar: "тег", Description: "Язык интерфейса Windows"})
			f.String(&o.Changes.SystemLocale, cli.Value{Name: "--system-locale", Aliases: []string{"--systemlocale"}, Metavar: "тег", Description: "Локаль программ без Юникода"})
			cli.BindValue(f, &o.Changes.GeoID, cli.Value{Name: "--geoid", Metavar: "число", Description: "Windows GeoID, например 244 для US"}, parseGeoID)
			f.String(&o.Changes.TimeZone, cli.Value{Name: "--timezone", Aliases: []string{"--tz"}, Metavar: "id", Description: "Часовой пояс Windows, например Georgian Standard Time"})
			f.String(&o.Changes.Keyboard, cli.Value{Name: "--keyboard", Metavar: "LCID:KLID", Description: "Раскладка, например 0409:00000409"})
			f.String(&o.Changes.InputLanguage, cli.Value{Name: "--input-lang", Metavar: "тег", Description: "Язык ввода"})
			f.String(&o.Changes.DNS, cli.Value{Name: "--dns", Metavar: "имя|IP,...", Description: "Cloudflare, Quad9, Google, OpenDNS или список IPv4",
				More: func(first, next string) bool {
					v := strings.TrimSpace(first)
					return v != "" && v[0] >= '0' && v[0] <= '9' && ipv4(strings.TrimSpace(next))
				}})
			f.String(&o.Changes.NTP, cli.Value{Name: "--ntp", Metavar: "серверы", Description: "NTP-серверы через пробел"})
			f.String(&o.Changes.Hostname, cli.Value{Name: "--hostname", Aliases: []string{"--computer-name", "--computername"}, Metavar: "имя", Description: "Изменить имя компьютера (до 15 символов ASCII)"})
			f.Bool(&o.Changes.KeepEnUS, cli.Switch{Name: "--keep-en-us", Aliases: []string{"--keepenus"}, Description: "Оставить en-US второй раскладкой"})
			f.Bool(&o.Changes.DisableIPv6, cli.Switch{Name: "--disable-ipv6", Aliases: []string{"--disableipv6"}, Description: "Отключить IPv6 на физических адаптерах"})
			f.Bool(&o.Changes.SkipLanguage, cli.Switch{Name: "--skip-lang", Aliases: []string{"--skiplang", "--skip-language-install"}, Description: "Пропустить установку языка и компонента ввода"})
			f.Bool(&o.Changes.KeepRuPack, cli.Switch{Name: "--keep-ru-pack", Description: "Сохранить языковой пакет ru-RU"})
			f.Bool(&o.Changes.SkipNetwork, cli.Switch{Name: "--skip-network", Description: "Сохранить настройки сети и DNS"})
			f.Bool(&o.Changes.SkipPrivacy, cli.Switch{Name: "--skip-privacy", Description: "Сохранить настройки геолокации и телеметрии"})
			f.Bool(&o.Changes.Physical, cli.Switch{Name: "--physical", Aliases: []string{"--in-region"}, Description: "Включить --skip-network и --skip-privacy"})
			f.Bool(&o.Changes.Reboot, cli.Switch{Name: "--reboot", Description: "Перезагрузить Windows после настройки"})
			f.Bool(&o.Yes, cli.Switch{Name: "--yes", Aliases: []string{"-y"}, Description: "Применить настройки без подтверждения"})
		},
		Validate: func(o Args) error {
			if o.Code != "" && o.Region != "" {
				return errors.New("укажите регион один раз, позиционным аргументом или через --region")
			}
			return nil
		},
		Run: Index,
	}
}

func regionHelp(out io.Writer) error {
	c, err := loadCatalog()
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "\nДоступные пресеты")
	for _, p := range c.Regions {
		fmt.Fprintf(out, "  %-6s %s\n", p.Code, p.Label)
	}
	fmt.Fprintln(out, "\nПримеры запуска\n  srvx region --check\n  srvx region --auto\n  srvx region GE --yes\n  srvx region DE --dns Quad9 --hostname WS-DE-01")
	return nil
}
