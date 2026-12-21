package project

import (
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"os"
	"strings"
)

type SishAction uint8

const (
	SishTunnel SishAction = iota
	SishInstall
	SishStatus
)

// Only validated ports may override the environment. The two port roles are
// intentionally distinct, and the zero values represent omitted flags.
type SishHTTPSPort struct{ number int }
type SishLocalPort struct{ number int }

func ParseSishHTTPSPort(value string) (SishHTTPSPort, error) {
	port, err := ParsePort(value)
	if err != nil || (port != 443 && (port < 8443 || port > 8499)) {
		return SishHTTPSPort{}, errors.New("HTTPS-порт должен быть 443 или 8443..8499")
	}
	return SishHTTPSPort{port}, nil
}

type SishOverrides struct {
	LocalPort SishLocalPort
	Port      SishHTTPSPort
	IP, Email *string
}

type SishSettings struct {
	LocalPort, Port int
	IP, Email       string
	Environment     []string
}

// ResolveSish applies CLI > environment > built-in/project defaults, validating
// only settings used by the selected action. These defaults are never persisted.
func ResolveSish(action SishAction, server string, explicit SishOverrides) (SishSettings, error) {
	settings := SishSettings{Port: 443}
	if action > SishStatus {
		return settings, errors.New("неизвестное действие sish")
	}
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
	if action == SishTunnel && explicit.Port.number == 0 {
		value, source := resolve(nil, "443", "--port", "SRVX_SISH_PORT")
		port, err := ParseSishHTTPSPort(value)
		if err != nil {
			return settings, fmt.Errorf("%s: %w", source, err)
		}
		explicit.Port = port
	}
	if port := explicit.Port.number; port != 0 {
		if action != SishTunnel && port != 443 {
			return settings, errors.New("--port используется только при публикации приложения")
		}
		settings.Port = port
	}
	if action == SishTunnel {
		settings.LocalPort = explicit.LocalPort.number
		if settings.LocalPort == 0 {
			value, source := resolve(nil, "", "локальный порт", "SRVX_SISH_LOCAL_PORT", "PORT")
			if value != "" {
				port, err := ParseSishLocalPort(value)
				if err != nil {
					return settings, fmt.Errorf("%s: %w", source, err)
				}
				settings.LocalPort = port.number
			}
		}
	}
	if action == SishInstall || explicit.Email != nil {
		value, source := resolve(explicit.Email, "", "--email", "SRVX_SISH_EMAIL")
		if value != "" {
			address, err := mail.ParseAddress(value)
			if err != nil || address.Address != value || strings.ContainsAny(value, "\r\n") {
				return settings, fmt.Errorf("%s: некорректный email", source)
			}
			if action != SishInstall {
				return settings, errors.New("--email используется только с sish install")
			}
		}
		settings.Email = value
	}
	return settings, nil
}

func ParseSishLocalPort(value string) (SishLocalPort, error) {
	if strings.TrimSpace(value) == "" {
		return SishLocalPort{}, errors.New("порт не указан")
	}
	port, err := ParsePort(value)
	return SishLocalPort{port}, err
}

func (p SishLocalPort) Number() int { return p.number }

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
