package region

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func (c catalog) selectRegion(a *cli.IO, server string, o *options) (bool, error) {
	fmt.Fprintf(a.Err, "\nРегион Windows на %s\n  [ G] Определить по GeoIP удалённого компьютера\n", server)
	for i, p := range c.Regions {
		fmt.Fprintf(a.Err, "  [%2d] %-4s %-32s (%s, Geo=%d, %s)\n", i+1, p.Code, p.Label, p.Culture, p.GeoId, p.TimeZone)
	}
	fmt.Fprintf(a.Err, "  [%2d] CUSTOM — ввести параметры вручную\n  [ A] Только аудит\n  [ 0] Выход\n", len(c.Regions)+1)
	value, err := a.Prompt("Выбор", "0")
	if err != nil {
		return false, err
	}
	switch strings.ToLower(value) {
	case "0":
		return false, nil
	case "a", "check", "audit":
		o.check = true
	case "g", "auto", "geo":
		o.automatic = true
	default:
		if i, err := strconv.Atoi(value); err == nil {
			switch {
			case i == len(c.Regions)+1:
				o.code = "CUSTOM"
			case i > 0 && i <= len(c.Regions):
				o.code = c.Regions[i-1].Code
			default:
				return false, errors.New("нет такого пункта выбора региона")
			}
		} else {
			o.code = strings.ToUpper(value)
		}
	}
	return true, nil
}

func (c catalog) askSettings(a *cli.IO, p *profile) error {
	if p.Code == "CUSTOM" {
		geoID := strconv.Itoa(p.GeoId)
		for _, field := range []struct {
			label string
			dst   *string
		}{
			{"Региональные форматы", &p.Culture},
			{"Язык интерфейса", &p.UILanguage},
			{"Системная локаль", &p.SystemLocale},
			{"GeoID", &geoID},
			{"Часовой пояс Windows", &p.TimeZone},
			{"Язык ввода", &p.InputLanguage},
			{"Раскладка LCID:KLID", &p.KeyboardTip},
			{"Серверы NTP", &p.NtpServers},
		} {
			value, err := a.Prompt(field.label, *field.dst)
			if err != nil {
				return err
			}
			*field.dst = value
			if field.dst == &geoID {
				p.GeoId, err = parseGeoID(value)
				if err != nil {
					return err
				}
			}
			if err := p.validate(); err != nil {
				return err
			}
		}
	}
	fmt.Fprintln(a.Err, "[*] Если компьютер в выбранном регионе, можно сохранить настройки сети, DNS и приватности.")
	physical, err := a.Confirm("Компьютер физически в выбранном регионе?", false)
	if err != nil {
		return err
	}
	p.SkipNetworkHygiene, p.SkipPrivacy = physical, physical
	if p.Code != "CUSTOM" && !strings.EqualFold(p.Culture, p.UILanguage) {
		value, err := a.Prompt("Язык интерфейса Windows (2 для "+p.Culture+")", p.UILanguage)
		if err != nil {
			return err
		}
		if value == "2" {
			p.UILanguage = p.Culture
		}
	}
	if !physical {
		dns, err := a.Prompt("DNS (Cloudflare / Quad9 / Google / OpenDNS или IPv4 через запятую)", p.DnsProvider)
		if err != nil {
			return err
		}
		if err := c.setDNS(p, dns); err != nil {
			return err
		}
		p.DisableIPv6, err = a.Confirm("Отключить IPv6 на физических адаптерах? Это может нарушить работу сети.", false)
		if err != nil {
			return err
		}
	}
	p.ComputerName, err = a.Prompt("Новое имя компьютера (Enter — оставить прежнее)", "")
	if err != nil {
		return err
	}
	install, err := a.Confirm("При необходимости установить язык интерфейса и компонент ввода?", true)
	if err != nil {
		return err
	}
	p.SkipLanguageInstall = !install
	p.Reboot, err = a.Confirm("Перезагрузить удалённый компьютер после настройки?", false)
	if err != nil {
		return err
	}
	return p.validate()
}

func confirm(a *cli.IO, server string, p profile, yes bool) (bool, error) {
	if p.CheckOnly {
		return true, nil
	}
	w := a.Err
	fmt.Fprintf(w, "\nПлан настройки Windows на %s\n", server)
	fmt.Fprintf(w, "  Регион %s (%s), GeoID %d\n  Форматы %s, интерфейс %s, системная локаль %s\n", p.Code, p.Label, p.GeoId, p.Culture, p.UILanguage, p.SystemLocale)
	fmt.Fprintf(w, "  Часовой пояс %s, NTP %s\n  Язык ввода %s, раскладка %s\n", p.TimeZone, p.NtpServers, p.InputLanguage, p.KeyboardTip)
	if p.KeepEnUsFallback {
		fmt.Fprintln(w, "  Сохранить дополнительную раскладку en-US")
	}
	if p.SkipNetworkHygiene {
		fmt.Fprintln(w, "  Сеть и DNS оставим без изменений")
	} else {
		fmt.Fprintf(w, "  Настроить сеть и DNS %s (%s)\n", p.DnsProvider, strings.Join(p.DnsV4, ", "))
		if p.DisableIPv6 {
			fmt.Fprintln(w, "  Отключить IPv6 на физических адаптерах")
		}
	}
	if p.SkipPrivacy {
		fmt.Fprintln(w, "  Сохранить параметры приватности")
	} else {
		fmt.Fprintln(w, "  Отключить геолокацию, телеметрию, рекламный ID и синхронизацию параметров")
	}
	fmt.Fprintln(w, "  Имя компьютера —", cmp.Or(p.ComputerName, "оставить прежнее"))
	if p.SkipLanguageInstall {
		fmt.Fprintln(w, "  Пропустить установку языковых компонентов")
	} else {
		fmt.Fprintln(w, "  При необходимости установить языковые компоненты")
	}
	if p.KeepRuLanguagePack {
		fmt.Fprintln(w, "  Сохранить языковой пакет ru-RU")
	} else {
		fmt.Fprintln(w, "  По возможности удалить языковой пакет ru-RU")
	}
	if p.Reboot {
		fmt.Fprintln(w, "  Перезагрузить компьютер после настройки")
	} else {
		fmt.Fprintln(w, "  Без автоматической перезагрузки")
	}
	if yes {
		fmt.Fprintln(w, "[*] Подтверждение пропущено по параметру --yes.")
		return true, nil
	}
	return a.Confirm("Применить эти настройки на удалённом Windows?", false)
}
