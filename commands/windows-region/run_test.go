package region

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestCatalogAndHelp(t *testing.T) {
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Regions) != 29 || len(c.DNS) != 4 || len(c.Zones) != 88 {
		t.Fatal("missing regional data")
	}
	a, out, feedback := testutil.Terminal(t, "")
	if err := Command().Register().WriteHelp(a.Out); err != nil || feedback.Len() != 0 || !strings.Contains(out.String(), "Доступные пресеты") {
		t.Fatal("missing help", err)
	}
	seen := map[string]bool{}
	for _, p := range c.Regions {
		if seen[p.Code] || !strings.Contains(out.String(), p.Label) || len(p.DnsV4) == 0 || len(p.DnsV6) == 0 || p.KeyboardKlid == "" {
			t.Fatal("bad profile", p.Code)
		}
		seen[p.Code] = true
	}
}

func TestRegionOptions(t *testing.T) {
	args := []string{"--region", "de", "--culture", "fr-CA", "--ui-lang", "en-GB", "--system-locale", "en-US", "--geoid", "244", "--tz", "UTC", "--input-lang", "fr-FR", "--keyboard", "040C:0000040C", "--dns", "1.1.1.1;8.8.8.8", "9.9.9.9", "--ntp", "time.example.org,0x8", "--hostname", "WS-DE-01", "--keep-en-us", "--disable-ipv6", "--skip-lang", "--keep-ru-pack", "--physical", "--reboot", "-y"}
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	o := regionOptions(testutil.Options(t, Command(), args...))
	p, err := c.preset(o.code)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.apply(&p, o); err != nil {
		t.Fatal(err)
	}
	if p.Code != "DE" || p.Culture != "fr-CA" || p.UILanguage != "en-GB" || p.SystemLocale != "en-US" || p.GeoId != 244 || p.TimeZone != "UTC" || p.InputLanguage != "fr-FR" || p.KeyboardKlid != "0000040c" || p.DnsProvider != "Custom" || len(p.DnsV4) != 3 || len(p.DnsV6) != 0 || p.NtpServers != "time.example.org,0x8" || p.ComputerName != "WS-DE-01" || !p.KeepEnUsFallback || !p.DisableIPv6 || !p.SkipLanguageInstall || !p.KeepRuLanguagePack || !p.SkipNetworkHygiene || !p.SkipPrivacy || !p.Reboot || !o.yes {
		t.Fatalf("%+v", p)
	}
}

func TestRegionDialogAndActions(t *testing.T) {
	for _, tc := range []struct {
		name, args, input, steps, code string
	}{
		{"exit", "", "0\n", "", ""},
		{"decline", "DE --hostname WS-DE-01", "n\n", "", ""},
		{"audit", "--check", "", "a", ""},
		{"audit wizard", "", "a\n", "a", ""},
		{"audit profile", "DE --check --reboot", "", "ia", "DE"},
		{"accept", "DE --hostname WS-DE-01", "да\n", "ip", "DE"},
		{"number", "", "3\ny\nWS-DE-01\nn\ny\ny\n", "ip", "DE"},
		{"language", "", "GE\nn\n2\nquad9\ny\n\n\n\ny\n", "ip", "GE"},
		{"custom", "", "CUSTOM\n" + strings.Repeat("\n", 8) + "y\n\n\n\ny\n", "ip", "CUSTOM"},
		{"auto", "--auto --yes", "", "ip", "US"},
		{"auto override", "--geo --timezone UTC --yes", "", "ip", "US"},
		{"auto choice", "", "G\nDE\ny\n\n\n\ny\n", "ip", "DE"},
		{"decline auto", "", "G\n\ny\n\n\n\nn\n", "i", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, feedback := testutil.Terminal(t, tc.input)
			call := cli.Invocation{Config: project.Config{ServerOS: "windows", Server: "server"}, Terminal: a}
			options := testutil.Options(t, Command(), strings.Fields(tc.args)...)
			var steps string
			var sent profile
			connections := 0
			err := runRegion(t.Context(), call, options, func(fn func(remote) error) error {
				connections++
				return fn(func(script string, params any, w io.Writer) error {
					switch script {
					case inspectScript:
						steps += "i"
						info := systemInfo{Cultures: []culture{{"de-DE", 1031}, {"en-US", 1033}, {"ka-GE", 1079}}, Zones: []zone{{ID: "Eastern Standard Time"}, {ID: "Pacific Standard Time"}, {ID: "W. Europe Standard Time"}, {ID: "Georgian Standard Time"}, {ID: "UTC"}}}
						if params.(struct{ Geo bool }).Geo {
							info.Observations = []geoInfo{{CountryCode: "US", TimeZone: "America/Los_Angeles"}}
						}
						data, err := json.Marshal(info)
						if err != nil {
							t.Fatal(err)
						}
						fmt.Fprintln(w, "SRVX_REGION_INFO="+base64.StdEncoding.EncodeToString(data))
					case configureScript:
						sent = params.(profile)
						if sent.CheckOnly {
							steps += "a"
						} else {
							steps += "p"
						}
						fmt.Fprint(w, "result")
					default:
						t.Fatal("unexpected script")
					}
					return nil
				})
			})
			if err != nil || steps != tc.steps || sent.Code != tc.code || connections > 1 || (tc.steps == "" && connections != 0) {
				t.Fatalf("%v steps=%q code=%q input=%q status=%s", err, steps, sent.Code, tc.input, feedback)
			}
			if strings.ContainsAny(steps, "ap") && out.String() != "result" {
				t.Fatal("output mixed with status")
			}
			switch tc.name {
			case "decline":
				if !strings.Contains(feedback.String(), "WS-DE-01") {
					t.Fatal("missing plan")
				}
			case "language":
				if sent.UILanguage != "ka-GE" || sent.DnsProvider != "Quad9" || !sent.DisableIPv6 {
					t.Fatalf("%+v", sent)
				}
			case "number":
				if !sent.SkipNetworkHygiene || !sent.SkipPrivacy || !sent.SkipLanguageInstall || !sent.Reboot || sent.ComputerName != "WS-DE-01" {
					t.Fatalf("%+v", sent)
				}
			case "auto":
				if sent.TimeZone != "Pacific Standard Time" {
					t.Fatal(sent.TimeZone)
				}
			case "auto override":
				if sent.TimeZone != "UTC" {
					t.Fatal(sent.TimeZone)
				}
			}
		})
	}
}

func TestInvalidOrIncompleteRegionNeverConnects(t *testing.T) {
	for _, args := range []string{"", "DE", "BAD", "DE extra", "DE --unknown", "--region", "--geoid -1", "--geoid 2147483648", "--keyboard bad", "--dns bad", "--dns ::1", "--dns ;", "--ui ru-RU", "--input-lang bad", "--hostname bad-", "--computername too-long-hostname", "--culture --yes"} {
		a, _, _ := testutil.Terminal(t, "")
		options, parseErr := Command().Parse(strings.Fields(args))
		if parseErr != nil {
			continue
		}
		call := cli.Invocation{Terminal: a, Config: project.Config{ServerOS: "windows"}}
		err := runRegion(t.Context(), call, options, func(func(remote) error) error { t.Fatalf("unexpected connection for %q", args); return nil })
		if err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
}

func TestGeoSelectionAndServerValidation(t *testing.T) {
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	offset := 3600
	s := systemInfo{Geo: &geoInfo{CountryCode: "IE", OffsetSeconds: &offset, RegionName: "Ireland", GeoId: 68},
		Cultures: []culture{{"ga-IE", 2108}, {"en-IE", 6153}, {"en-US", 1033}},
		Zones:    []zone{{"Base", 0, 3600}, {"Current", 3600, 0}}}
	p, err := c.automatic(s)
	if err != nil || p.Culture != "en-IE" || p.SystemLocale != "en-IE" || p.TimeZone != "Current" || p.GeoId != 68 || s.supports(p) != nil {
		t.Fatalf("%+v %v", p, err)
	}
	s.Cultures[1].LCID = 4096
	if s.supports(p) == nil {
		t.Fatal("accepted transient system locale")
	}
	s.Cultures[1].LCID = 6153
	s.Zones = nil
	if s.supports(p) == nil {
		t.Fatal("accepted unavailable timezone")
	}
	for _, code := range []string{"RU", "?", ""} {
		s.Geo.CountryCode = code
		if _, err := c.automatic(s); err == nil {
			t.Fatalf("accepted %q", code)
		}
	}
}

func TestInspectionFailureStopsConfiguration(t *testing.T) {
	for _, reply := range []string{"", "SRVX_REGION_INFO=?", "SRVX_REGION_INFO=e30=", "failure"} {
		a, _, _ := testutil.Terminal(t, "")
		call := cli.Invocation{Terminal: a, Config: project.Config{ServerOS: "windows"}}
		options := testutil.Options(t, Command(), "DE", "--yes")
		err := runRegion(t.Context(), call, options, func(fn func(remote) error) error {
			return fn(func(script string, params any, w io.Writer) error {
				if script != inspectScript {
					t.Fatal("unexpected apply")
				}
				if reply == "failure" {
					return errors.New("transport")
				}
				fmt.Fprint(w, reply)
				return nil
			})
		})
		if err == nil {
			t.Fatal("ignored inspection failure")
		}
	}
}

func TestGeoProviderAgreement(t *testing.T) {
	results := []geoInfo{{CountryCode: "US", Source: "a"}, {CountryCode: "DE", Source: "b"}, {CountryCode: "de", Source: "c"}}
	if g := chooseGeo(results); g == nil || g.Source != "b" {
		t.Fatal("wrong majority")
	}
	if g := chooseGeo(results[:2]); g == nil || g.Source != "a" {
		t.Fatal("unstable tie")
	}
	if chooseGeo([]geoInfo{{CountryCode: "?"}}) != nil {
		t.Fatal("invalid geo accepted")
	}
}
