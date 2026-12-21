package region

import (
	"cmp"
	"errors"
	"strconv"
	"strings"
)

type options struct {
	code                          string
	automatic, yes, check, wizard bool
	changes                       Changes
}

func parseGeoID(value string) (int, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32)
	if err != nil || n < 1 {
		return 0, errors.New("GeoID должен быть положительным целым числом")
	}
	return int(n), nil
}

func regionOptions(input Args) options {
	code := strings.TrimSpace(cmp.Or(input.Region, input.Code))
	return options{
		code: code, automatic: input.Auto, yes: input.Yes, check: input.Check, changes: input.Changes,
		wizard: code == "" && !input.Auto && !input.Check && input.Changes == (Changes{}),
	}
}

func (c catalog) apply(p *profile, o options) error {
	v := o.changes
	p.CheckOnly = o.check
	p.Culture = cmp.Or(strings.TrimSpace(v.Culture), p.Culture)
	p.UILanguage = cmp.Or(strings.TrimSpace(v.UILanguage), p.UILanguage)
	p.SystemLocale = cmp.Or(strings.TrimSpace(v.SystemLocale), p.SystemLocale)
	p.GeoId = cmp.Or(v.GeoID, p.GeoId)
	p.TimeZone = cmp.Or(strings.TrimSpace(v.TimeZone), p.TimeZone)
	p.KeyboardTip = cmp.Or(strings.TrimSpace(v.Keyboard), p.KeyboardTip)
	p.InputLanguage = cmp.Or(strings.TrimSpace(v.InputLanguage), p.InputLanguage)
	p.NtpServers = cmp.Or(strings.TrimSpace(v.NTP), p.NtpServers)
	p.ComputerName = cmp.Or(strings.TrimSpace(v.Hostname), p.ComputerName)
	if v.DNS != "" {
		if err := c.setDNS(p, strings.TrimSpace(v.DNS)); err != nil {
			return err
		}
	}
	p.KeepEnUsFallback = p.KeepEnUsFallback || v.KeepEnUS
	p.DisableIPv6 = p.DisableIPv6 || v.DisableIPv6
	p.SkipLanguageInstall = p.SkipLanguageInstall || v.SkipLanguage
	p.KeepRuLanguagePack = p.KeepRuLanguagePack || v.KeepRuPack
	p.SkipNetworkHygiene = p.SkipNetworkHygiene || v.SkipNetwork || v.Physical
	p.SkipPrivacy = p.SkipPrivacy || v.SkipPrivacy || v.Physical
	p.Reboot = p.Reboot || v.Reboot
	return p.validate()
}
