package region

import (
	"errors"
	"strconv"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

type options struct {
	code                          string
	automatic, yes, check, wizard bool
	changes                       []option
}
type option struct{ key, value string }

func regionOptions(input cli.Options) options {
	o := options{automatic: input.Has("--auto"), yes: input.Has("--yes"), check: input.Has("--check")}
	if len(input.Args) > 0 {
		o.code = strings.TrimSpace(input.Args[0])
	}
	for _, flag := range input.Flags {
		switch flag.Name {
		case "--auto", "--yes", "--check":
		case "--region":
			o.code = strings.TrimSpace(flag.Value)
		default:
			o.changes = append(o.changes, option{strings.TrimPrefix(flag.Name, "--"), strings.TrimSpace(flag.Value)})
		}
	}
	o.wizard = o.code == "" && !o.automatic && !o.check && len(o.changes) == 0
	return o
}

func (c catalog) apply(p *profile, o options) error {
	p.CheckOnly = o.check
	for _, arg := range o.changes {
		v := arg.value
		switch arg.key {
		case "culture":
			p.Culture = v
		case "ui-lang":
			p.UILanguage = v
		case "system-locale":
			p.SystemLocale = v
		case "geoid":
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil || n < 1 {
				return errors.New("GeoID должен быть положительным целым числом")
			}
			p.GeoId = int(n)
		case "timezone":
			p.TimeZone = v
		case "keyboard":
			p.KeyboardTip = v
		case "input-lang":
			p.InputLanguage = v
		case "ntp":
			p.NtpServers = v
		case "hostname":
			p.ComputerName = v
		case "dns":
			if err := c.setDNS(p, v); err != nil {
				return err
			}
		case "keep-en-us":
			p.KeepEnUsFallback = true
		case "disable-ipv6":
			p.DisableIPv6 = true
		case "skip-lang":
			p.SkipLanguageInstall = true
		case "keep-ru-pack":
			p.KeepRuLanguagePack = true
		case "skip-network":
			p.SkipNetworkHygiene = true
		case "skip-privacy":
			p.SkipPrivacy = true
		case "physical":
			p.SkipNetworkHygiene, p.SkipPrivacy = true, true
		case "reboot":
			p.Reboot = true
		}
	}
	return p.validate()
}
