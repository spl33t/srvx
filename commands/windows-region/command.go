package region

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Command() cli.Command {
	return cli.Command{
		Label:           "Регион и отпечаток Windows",
		Description:     "Смена региона, настройка сети и отпечатка Windows по SSH или WinRM",
		Aliases:         []string{"region", "set-region"},
		Order:           57,
		ServerPlatforms: []string{"windows"},
		Run:             Index,
		Usage:           "[РЕГИОН] [параметры]",
		Positionals:     []string{"РЕГИОН"},
		BareSwitches:    true,
		Details:         "Без аргументов открывается мастер выбора региона.",
		ExtraHelp:       regionHelp,
		Validate: func(o cli.Options) error {
			if o.Has("--region") && len(o.Args) > 0 {
				return errors.New("укажите регион один раз, позиционным аргументом или через --region")
			}
			return nil
		},
		Flags: []cli.Flag{
			{Name: "--auto", Aliases: []string{"--auto-geo", "--geo"}, Description: "Определить страну и часовой пояс по GeoIP удалённого ПК"},
			{Name: "--check", Aliases: []string{"--checkonly"}, Description: "Выполнить только аудит, без изменений"},
			{Name: "--region", Value: "код", Description: "Выбрать пресет или CUSTOM (можно первым аргументом)"},
			{Name: "--culture", Value: "тег", Description: "Региональные форматы, например en-US или de-DE"},
			{Name: "--ui-lang", Aliases: []string{"--ui", "--uilanguage"}, Value: "тег", Description: "Язык интерфейса Windows"},
			{Name: "--system-locale", Aliases: []string{"--systemlocale"}, Value: "тег", Description: "Локаль программ без Юникода"},
			{Name: "--geoid", Value: "число", Description: "Windows GeoID, например 244 для US"},
			{Name: "--timezone", Aliases: []string{"--tz"}, Value: "id", Description: "Часовой пояс Windows, например Georgian Standard Time"},
			{Name: "--keyboard", Value: "LCID:KLID", Description: "Раскладка, например 0409:00000409"},
			{Name: "--input-lang", Value: "тег", Description: "Язык ввода"},
			{Name: "--dns", Value: "имя|IP,...", Description: "Cloudflare, Quad9, Google, OpenDNS или список IPv4",
				More: func(first, next string) bool {
					v := strings.TrimSpace(first)
					return v != "" && v[0] >= '0' && v[0] <= '9' && ipv4(strings.TrimSpace(next))
				}},
			{Name: "--ntp", Value: "серверы", Description: "NTP-серверы через пробел"},
			{Name: "--hostname", Aliases: []string{"--computer-name", "--computername"}, Value: "имя", Description: "Изменить имя компьютера (до 15 символов ASCII)"},
			{Name: "--keep-en-us", Aliases: []string{"--keepenus"}, Description: "Оставить en-US второй раскладкой"},
			{Name: "--disable-ipv6", Aliases: []string{"--disableipv6"}, Description: "Отключить IPv6 на физических адаптерах"},
			{Name: "--skip-lang", Aliases: []string{"--skiplang", "--skip-language-install"}, Description: "Пропустить установку языка и компонента ввода"},
			{Name: "--keep-ru-pack", Description: "Сохранить языковой пакет ru-RU"},
			{Name: "--skip-network", Description: "Сохранить настройки сети и DNS"},
			{Name: "--skip-privacy", Description: "Сохранить настройки геолокации и телеметрии"},
			{Name: "--physical", Aliases: []string{"--in-region"}, Description: "Включить --skip-network и --skip-privacy"},
			{Name: "--reboot", Description: "Перезагрузить Windows после настройки"},
			{Name: "--yes", Aliases: []string{"-y"}, Description: "Применить настройки без подтверждения"},
		},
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
