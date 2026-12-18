package project

import (
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"os"
	"strings"
)

// SishOverrides contains only explicitly supplied CLI arguments. A nil field
// allows an environment default; an explicit empty value is still an override.
type SishOverrides struct {
	LocalPort, Port, IP, Email *string
}

type SishSettings struct {
	LocalPort, Port int
	IP, Email       string
	Environment     []string
}

// ResolveSish applies CLI > environment > built-in/project defaults, validating
// only settings used by the selected action. These defaults are never persisted.
func ResolveSish(action, server string, explicit SishOverrides) (SishSettings, error) {
	settings := SishSettings{Port: 443}
	resolve := func(override *string, fallback, flag string, names ...string) (string, string) {
		if override != nil {
			return *override, flag
		}
		for _, name := range names {
			if value := strings.TrimSpace(os.Getenv(name)); value != "" {
				settings.Environment = append(settings.Environment, name)
				return value, name
			}
		}
		return fallback, flag
	}
	ip, source := resolve(explicit.IP, server, "--ip", "SRVX_SISH_IP")
	settings.IP = ip
	if err := ValidateSishIP(settings.IP); err != nil {
		return settings, fmt.Errorf("%s: %w", source, err)
	}
	if action == "tunnel" || explicit.Port != nil {
		value, source := resolve(explicit.Port, "443", "--port", "SRVX_SISH_PORT")
		port, err := ParsePort(value)
		if err != nil || (port != 443 && (port < 8443 || port > 8499)) {
			return settings, fmt.Errorf("%s: HTTPS-порт должен быть 443 или 8443..8499", source)
		}
		if action != "tunnel" && port != 443 {
			return settings, errors.New("--port используется только при публикации приложения")
		}
		settings.Port = port
	}
	if action == "tunnel" {
		value, source := resolve(explicit.LocalPort, "", "локальный порт", "SRVX_SISH_LOCAL_PORT", "PORT")
		if value != "" || explicit.LocalPort != nil {
			port, err := ParseSishLocalPort(value)
			if err != nil {
				return settings, fmt.Errorf("%s: %w", source, err)
			}
			settings.LocalPort = port
		}
	}
	if action == "install" || explicit.Email != nil {
		value, source := resolve(explicit.Email, "", "--email", "SRVX_SISH_EMAIL")
		if value != "" {
			address, err := mail.ParseAddress(value)
			if err != nil || address.Address != value || strings.ContainsAny(value, "\r\n") {
				return settings, fmt.Errorf("%s: некорректный email", source)
			}
			if action != "install" {
				return settings, errors.New("--email используется только с sish install")
			}
		}
		settings.Email = value
	}
	return settings, nil
}

func ParseSishLocalPort(value string) (int, error) {
	if strings.TrimSpace(value) == "" {
		return 0, errors.New("порт не указан")
	}
	return ParsePort(value)
}

func ValidateSishIP(value string) error {
	ip, err := netip.ParseAddr(value)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return errors.New("sish требует публичный IPv4; укажите --ip или SRVX_SISH_IP")
	}
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(cidr).Contains(ip) {
			return errors.New("для sish нужен публичный IPv4, а не служебный адрес")
		}
	}
	return nil
}
