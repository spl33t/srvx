package region

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const usage = `Использование: srvx windows-region [РЕГИОН] [параметры]
Алиасы: srvx region, srvx set-region

Без аргументов открывается мастер выбора региона.
  --auto                   Определить страну и часовой пояс по GeoIP удалённого ПК
  --check                  Выполнить только аудит, без изменений
  --region <код>           Выбрать пресет или CUSTOM (можно первым аргументом)
  --culture <тег>          Региональные форматы, например en-US или de-DE
  --ui-lang <тег>          Язык интерфейса Windows
  --system-locale <тег>    Локаль программ без Юникода
  --geoid <число>          Windows GeoID, например 244 для US
  --timezone <id>          Часовой пояс Windows, например "Georgian Standard Time"
  --keyboard <LCID:KLID>   Раскладка, например 0409:00000409
  --input-lang <тег>       Язык ввода
  --dns <имя|IP,...>       Cloudflare, Quad9, Google, OpenDNS или список IPv4
  --ntp <серверы>          NTP-серверы через пробел
  --hostname <имя>         Изменить имя компьютера (до 15 символов ASCII)
  --keep-en-us             Оставить en-US второй раскладкой
  --disable-ipv6           Отключить IPv6 на физических адаптерах
  --skip-lang              Пропустить установку языка и компонента ввода
  --keep-ru-pack           Сохранить языковой пакет ru-RU
  --skip-network           Сохранить настройки сети и DNS
  --skip-privacy           Сохранить настройки геолокации и телеметрии
  --physical               Включить --skip-network и --skip-privacy
  --reboot                 Перезагрузить Windows после настройки
  --yes, -y                Применить настройки без подтверждения
  --help, -h               Показать справку

Доступные пресеты:`

type options struct {
	code                          string
	automatic, yes, check, wizard bool
	changes                       []option
}
type option struct{ key, value string }

func parseOptions(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		raw := strings.TrimSpace(args[i])
		if raw == "" {
			continue
		}
		key := strings.ToLower(strings.TrimLeft(raw, "-"))
		switch key {
		case "auto", "auto-geo", "geo":
			o.automatic = true
		case "yes", "y":
			o.yes = true
		case "check", "checkonly":
			o.check = true
		case "keep-en-us", "keepenus", "disable-ipv6", "disableipv6", "skip-lang", "skiplang", "skip-language-install", "keep-ru-pack", "skip-network", "skip-privacy", "physical", "in-region", "reboot":
			o.changes = append(o.changes, option{key: key})
		default:
			if !strings.HasPrefix(raw, "-") {
				if o.code != "" {
					return o, errors.New("лишний аргумент региона. См. srvx region --help")
				}
				o.code = raw
				continue
			}
			switch key {
			case "region", "culture", "ui-lang", "ui", "uilanguage", "system-locale", "systemlocale", "geoid", "timezone", "tz", "keyboard", "input-lang", "ntp", "hostname", "computer-name", "computername", "dns":
			default:
				return o, fmt.Errorf("неизвестный параметр %q. См. srvx region --help", raw)
			}
			i++
			if i == len(args) || strings.TrimSpace(args[i]) == "" || strings.HasPrefix(args[i], "-") {
				return o, fmt.Errorf("параметр %s требует значение", raw)
			}
			value := strings.TrimSpace(args[i])
			if key == "region" {
				o.code = value
				continue
			}
			if key == "dns" && value[0] >= '0' && value[0] <= '9' {
				for i+1 < len(args) && ipv4(strings.TrimSpace(args[i+1])) {
					i++
					value += "," + strings.TrimSpace(args[i])
				}
			}
			o.changes = append(o.changes, option{key, value})
		}
	}
	o.wizard = o.code == "" && !o.automatic && !o.check && len(o.changes) == 0
	return o, nil
}

func (c catalog) apply(p *profile, o options) error {
	p.CheckOnly = o.check
	for _, arg := range o.changes {
		v := arg.value
		switch arg.key {
		case "culture":
			p.Culture = v
		case "ui-lang", "ui", "uilanguage":
			p.UILanguage = v
		case "system-locale", "systemlocale":
			p.SystemLocale = v
		case "geoid":
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil || n < 1 {
				return errors.New("GeoID должен быть положительным целым числом")
			}
			p.GeoId = int(n)
		case "timezone", "tz":
			p.TimeZone = v
		case "keyboard":
			p.KeyboardTip = v
		case "input-lang":
			p.InputLanguage = v
		case "ntp":
			p.NtpServers = v
		case "hostname", "computer-name", "computername":
			p.ComputerName = v
		case "dns":
			if err := c.setDNS(p, v); err != nil {
				return err
			}
		case "keep-en-us", "keepenus":
			p.KeepEnUsFallback = true
		case "disable-ipv6", "disableipv6":
			p.DisableIPv6 = true
		case "skip-lang", "skiplang", "skip-language-install":
			p.SkipLanguageInstall = true
		case "keep-ru-pack":
			p.KeepRuLanguagePack = true
		case "skip-network":
			p.SkipNetworkHygiene = true
		case "skip-privacy":
			p.SkipPrivacy = true
		case "physical", "in-region":
			p.SkipNetworkHygiene, p.SkipPrivacy = true, true
		case "reboot":
			p.Reboot = true
		}
	}
	return p.validate()
}
