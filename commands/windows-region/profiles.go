package region

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

//go:embed files/profiles.json
var profileData []byte

type catalog struct {
	Regions []profile
	DNS     []struct {
		Name         string
		DnsV4, DnsV6 []string
	}
	Zones map[string]string
}

// The JSON field names are the Windows executor's input protocol.
type profile struct {
	Code, Label                                          string
	Culture, UILanguage, SystemLocale                    string
	GeoId                                                int
	DialCode, TimeZone, InputLanguage                    string
	KeyboardTip, KeyboardKlid                            string
	KeepEnUsFallback                                     bool
	NtpServers, DnsProvider                              string
	DnsV4, DnsV6                                         []string
	ComputerName                                         string
	DisableIPv6, SkipLanguageInstall, KeepRuLanguagePack bool
	SkipNetworkHygiene, SkipPrivacy, Reboot, CheckOnly   bool
}

func loadCatalog() (catalog, error) {
	var c catalog
	if err := json.Unmarshal(profileData, &c); err != nil {
		return c, fmt.Errorf("прочитать пресеты региона: %w", err)
	}
	for i := range c.Regions {
		p := &c.Regions[i]
		if err := c.setDNS(p, p.DnsProvider); err != nil {
			return c, err
		}
		if err := p.validate(); err != nil {
			return c, fmt.Errorf("пресет %s: %w", p.Code, err)
		}
	}
	return c, nil
}

func (c catalog) find(code string) (profile, bool) {
	for _, p := range c.Regions {
		if strings.EqualFold(p.Code, code) {
			return p, true
		}
	}
	return profile{}, false
}

func (c catalog) preset(code string) (profile, error) {
	if code == "" || strings.EqualFold(code, "CUSTOM") {
		p, ok := c.find("US")
		if !ok {
			return profile{}, errors.New("нет базового профиля US")
		}
		p.Code, p.Label = "CUSTOM", "Custom Region"
		p.NtpServers = "0.pool.ntp.org,0x8 1.pool.ntp.org,0x8 time.cloudflare.com,0x8"
		return p, nil
	}
	if p, ok := c.find(code); ok {
		return p, nil
	}
	return profile{}, errors.New("неизвестный код региона. Выберите пресет из srvx region --help или CUSTOM")
}

func ipv4(value string) bool {
	addr, err := netip.ParseAddr(value)
	return err == nil && addr.Is4()
}

func (c catalog) setDNS(p *profile, value string) error {
	for _, provider := range c.DNS {
		if strings.EqualFold(value, provider.Name) {
			p.DnsProvider, p.DnsV4, p.DnsV6 = provider.Name, provider.DnsV4, provider.DnsV6
			return nil
		}
	}
	ips := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })
	if len(ips) == 0 || slices.ContainsFunc(ips, func(ip string) bool { return !ipv4(ip) }) {
		return errors.New("укажите DNS-провайдера из справки или список адресов IPv4")
	}
	p.DnsProvider, p.DnsV4, p.DnsV6 = "Custom", ips, []string{}
	return nil
}

var (
	cultureTag   = regexp.MustCompile("^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})+$")
	computerName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9-]{0,14}$")
	keyboardTip  = regexp.MustCompile("^[[:xdigit:]]{4}:[[:xdigit:]]{8}$")
)

func (p *profile) validate() error {
	for _, tag := range []string{p.Culture, p.UILanguage, p.SystemLocale, p.InputLanguage} {
		if !cultureTag.MatchString(tag) {
			return errors.New("некорректный языковой тег. Пример допустимого значения — en-US")
		}
	}
	for _, tag := range []string{p.Culture, p.UILanguage, p.SystemLocale} {
		if strings.HasPrefix(strings.ToLower(tag), "ru-") {
			return errors.New("целевой профиль не должен содержать локали ru-*")
		}
	}
	if p.GeoId <= 0 {
		return errors.New("GeoID должен быть положительным целым числом")
	}
	if !keyboardTip.MatchString(p.KeyboardTip) {
		return errors.New("неверный формат клавиатуры. Укажите LCID:KLID, например 0409:00000409")
	}
	p.KeyboardKlid = strings.ToLower(p.KeyboardTip[5:])
	if p.ComputerName != "" && (!computerName.MatchString(p.ComputerName) || strings.HasSuffix(p.ComputerName, "-")) {
		return errors.New("имя компьютера допускает до 15 латинских букв, цифр и дефисов, без дефиса по краям")
	}
	if p.TimeZone == "" || p.NtpServers == "" || strings.ContainsFunc(p.TimeZone+p.NtpServers, unicode.IsControl) {
		return errors.New("проверьте часовой пояс Windows и список серверов NTP")
	}
	return nil
}
