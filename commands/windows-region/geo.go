package region

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type geoInfo struct {
	Source, RegionName                                        string
	GeoId                                                     int
	Query, Country, CountryCode, City, TimeZone, Isp, Sources string
	OffsetSeconds                                             *int
}

type culture struct {
	Name string
	LCID int
}
type zone struct {
	ID                 string
	Offset, BaseOffset int
}

type systemInfo struct {
	Geo          *geoInfo `json:"-"`
	Observations []geoInfo
	Cultures     []culture
	Zones        []zone
}

func (s systemInfo) hasZone(id string) bool {
	return slices.ContainsFunc(s.Zones, func(z zone) bool { return strings.EqualFold(z.ID, id) })
}

func (s systemInfo) supports(p profile) error {
	for _, tag := range []string{p.Culture, p.UILanguage, p.SystemLocale, p.InputLanguage} {
		i := slices.IndexFunc(s.Cultures, func(c culture) bool { return strings.EqualFold(c.Name, tag) })
		if i < 0 {
			return fmt.Errorf("Windows на сервере не поддерживает локаль %s", tag)
		}
		if strings.EqualFold(tag, p.SystemLocale) && s.Cultures[i].LCID == 4096 {
			return fmt.Errorf("для системной локали %s требуется фиксированный LCID", tag)
		}
	}
	if !s.hasZone(p.TimeZone) {
		return fmt.Errorf("Windows на сервере не поддерживает часовой пояс %q", p.TimeZone)
	}
	return nil
}

var countryCode = regexp.MustCompile("^[A-Z]{2}$")
var excludedZone = regexp.MustCompile("(?i)Russian|Ekaterinburg|Kaliningrad|Samara|Omsk|Novosibirsk|Krasnoyarsk|Irkutsk|Yakutsk|Vladivostok|Magadan|Kamchatka|Sakhalin|Saratov|Astrakhan|Volgograd|Tomsk")

func (c catalog) windowsZone(s systemInfo) string {
	for iana, win := range c.Zones {
		if strings.EqualFold(iana, strings.TrimSpace(s.Geo.TimeZone)) && s.hasZone(win) {
			return win
		}
	}
	if s.Geo.OffsetSeconds == nil {
		return ""
	}
	// Prefer a match that includes today's daylight-saving offset.
	var base string
	for _, z := range s.Zones {
		if excludedZone.MatchString(z.ID) {
			continue
		}
		if z.Offset == *s.Geo.OffsetSeconds {
			return z.ID
		}
		if z.BaseOffset == *s.Geo.OffsetSeconds && base == "" {
			base = z.ID
		}
	}
	return base
}

func (c catalog) automatic(s systemInfo) (profile, error) {
	if s.Geo == nil {
		return profile{}, errors.New("сервер не вернул GeoIP")
	}
	code := strings.ToUpper(strings.TrimSpace(s.Geo.CountryCode))
	if !countryCode.MatchString(code) {
		return profile{}, errors.New("GeoIP не вернул двухбуквенный код страны")
	}
	if code == "RU" {
		return profile{}, errors.New("GeoIP определил регион RU. Выберите регион вручную")
	}
	tz := c.windowsZone(s)
	if p, ok := c.find(code); ok {
		p.TimeZone = cmp.Or(tz, p.TimeZone)
		return p, nil
	}
	if s.Geo.GeoId <= 0 || s.Geo.RegionName == "" {
		return profile{}, errors.New("регион GeoIP не распознан Windows. Выберите регион вручную")
	}
	p, err := c.preset("CUSTOM")
	if err != nil {
		return profile{}, err
	}
	p.Code, p.Label, p.GeoId = code, s.Geo.RegionName+" (GeoIP)", s.Geo.GeoId
	p.TimeZone = cmp.Or(tz, "UTC")
	var primary culture
	for _, v := range s.Cultures {
		if !strings.HasSuffix(strings.ToUpper(v.Name), "-"+code) || strings.HasPrefix(strings.ToLower(v.Name), "ru-") {
			continue
		}
		if primary.Name == "" {
			primary = v
		}
		if strings.EqualFold(v.Name, "en-"+code) {
			primary = v
			break
		}
	}
	if primary.Name != "" {
		p.Culture = primary.Name
		if primary.LCID != 4096 {
			p.SystemLocale = primary.Name
		}
	}
	p.NtpServers = fmt.Sprintf("0.%[1]s.pool.ntp.org,0x8 1.%[1]s.pool.ntp.org,0x8 time.cloudflare.com,0x8", strings.ToLower(code))
	return p, nil
}

func chooseGeo(results []geoInfo) *geoInfo {
	counts := make(map[string]int)
	var sources []string
	for _, g := range results {
		code := strings.ToUpper(g.CountryCode)
		if !countryCode.MatchString(code) {
			continue
		}
		counts[code]++
		sources = append(sources, fmt.Sprintf("%s:%s(%s)", g.Source, code, g.Query))
	}
	// The first provider wins a tie, including when every source disagrees.
	var best *geoInfo
	votes := 0
	for _, g := range results {
		n := counts[strings.ToUpper(g.CountryCode)]
		if n > votes {
			best, votes = &g, n
		}
	}
	if best != nil {
		best.Sources = strings.Join(sources, ", ")
	}
	return best
}
