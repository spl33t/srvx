package project

import (
	"strings"
	"testing"
)

func clearSishEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{"PORT", "SRVX_SISH_LOCAL_PORT", "SRVX_SISH_PORT", "SRVX_SISH_IP", "SRVX_SISH_EMAIL"} {
		t.Setenv(name, "")
	}
}

func TestSishEnvironmentDefaultsAndActionScope(t *testing.T) {
	clearSishEnvironment(t)
	t.Setenv("PORT", "3000")
	t.Setenv("SRVX_SISH_LOCAL_PORT", "5173")
	t.Setenv("SRVX_SISH_PORT", "8443")
	t.Setenv("SRVX_SISH_IP", "8.8.8.8")
	t.Setenv("SRVX_SISH_EMAIL", "admin@example.com")
	settings, err := ResolveSish(SishTunnel, "private.example.com", SishOverrides{})
	if err != nil || settings.LocalPort != 5173 || settings.Port != 8443 || settings.IP != "8.8.8.8" || settings.Email != "" {
		t.Fatalf("environment defaults: %+v, %v", settings, err)
	}
	t.Setenv("PORT", "invalid")
	t.Setenv("SRVX_SISH_LOCAL_PORT", "invalid")
	t.Setenv("SRVX_SISH_PORT", "invalid")
	settings, err = ResolveSish(SishInstall, "private.example.com", SishOverrides{})
	if err != nil || settings.Email != "admin@example.com" || settings.Port != 443 || settings.LocalPort != 0 {
		t.Fatalf("install consumed tunnel-only defaults: %+v, %v", settings, err)
	}
	t.Setenv("SRVX_SISH_EMAIL", "invalid")
	settings, err = ResolveSish(SishStatus, "private.example.com", SishOverrides{})
	if err != nil || settings.Email != "" || len(settings.Environment) != 1 {
		t.Fatalf("status consumed irrelevant defaults: %+v, %v", settings, err)
	}
}

func TestSishInvalidEnvironmentReportsNameWithoutValue(t *testing.T) {
	for _, test := range []struct {
		name, value string
		action      SishAction
	}{
		{"PORT", "secret-invalid-port", SishTunnel},
		{"SRVX_SISH_LOCAL_PORT", "0", SishTunnel},
		{"SRVX_SISH_LOCAL_PORT", "65536", SishTunnel},
		{"SRVX_SISH_PORT", "8500", SishTunnel},
		{"SRVX_SISH_PORT", "secret-invalid-port", SishTunnel},
		{"SRVX_SISH_IP", "secret-invalid-address", SishTunnel},
		{"SRVX_SISH_EMAIL", "secret-invalid-email", SishInstall},
	} {
		t.Run(test.name+"/"+test.value, func(t *testing.T) {
			clearSishEnvironment(t)
			t.Setenv(test.name, test.value)
			_, err := ResolveSish(test.action, "8.8.8.8", SishOverrides{})
			if err == nil || !strings.Contains(err.Error(), test.name) || strings.Contains(err.Error(), "secret-invalid") {
				t.Fatalf("expected error naming %s without its value, got %v", test.name, err)
			}
		})
	}
}

func TestSishMissingAndEmptyEnvironmentUsesDefaults(t *testing.T) {
	clearSishEnvironment(t)
	t.Setenv("SRVX_SISH_LOCAL_PORT", "  ")
	t.Setenv("SRVX_SISH_PORT", "  ")
	t.Setenv("SRVX_SISH_IP", "  ")
	settings, err := ResolveSish(SishTunnel, "8.8.8.8", SishOverrides{})
	if err != nil || settings.LocalPort != 0 || settings.Port != 443 || settings.IP != "8.8.8.8" || len(settings.Environment) != 0 {
		t.Fatalf("empty defaults: %+v, %v", settings, err)
	}
	t.Setenv("PORT", "3001")
	settings, err = ResolveSish(SishTunnel, "8.8.8.8", SishOverrides{})
	if err != nil || settings.LocalPort != 3001 {
		t.Fatalf("PORT fallback: %+v, %v", settings, err)
	}
}
