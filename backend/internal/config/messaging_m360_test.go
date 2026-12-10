package config

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

// Synthetic values only.
//
//nolint:gosec // G101: deliberate synthetic credential for configuration tests.
const testM360Token = "synthetic-dlr-token-0123456789abcdef"

func m360Vars(extra map[string]string) map[string]string {
	vars := map[string]string{ //nolint:gosec // G101: synthetic test credentials
		EnvSMSProvider:   ProviderM360,
		EnvM360BaseURL:   "http://127.0.0.1:8090",
		EnvM360AppKey:    "synthetic-app-key",
		EnvM360AppSecret: "synthetic-app-secret",
		EnvM360DLRToken:  testM360Token,
		// Synthetic: M360's contracted throughput is unknown (G14-2).
		EnvDispatchMaxRate: "50",
	}
	for k, v := range extra {
		vars[k] = v
	}
	return vars
}

func TestLoadM360Settings(t *testing.T) {
	t.Parallel()
	cfg, err := Load(env(m360Vars(map[string]string{
		EnvM360DLRListenAddr:     ":8091",
		EnvM360DLRAllowedSources: "198.51.100.0/24, 192.0.2.7",
		EnvM360ReportWindow:      "30m",
	})))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	c := cfg.Provider.M360
	if cfg.Provider.Name != ProviderM360 || c == nil {
		t.Fatalf("provider %+v", cfg.Provider)
	}
	want := []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("192.0.2.7/32")}
	if c.BaseURL != "http://127.0.0.1:8090" || c.AppKey.Reveal() != "synthetic-app-key" || c.AppSecret.Reveal() != "synthetic-app-secret" ||
		c.DLRListenAddr != ":8091" || c.DLRToken.Reveal() != testM360Token || len(c.DLRAllowedSources) != 2 ||
		c.DLRAllowedSources[0] != want[0] || c.DLRAllowedSources[1] != want[1] || c.ReportWindow != 30*time.Minute {
		t.Errorf("settings %+v", c)
	}
	if cfg.Provider.ReportWindow() != 30*time.Minute {
		t.Errorf("ReportWindow() = %s", cfg.Provider.ReportWindow())
	}

	cfg, err = Load(env(m360Vars(nil)))
	if err != nil {
		t.Fatalf("Load with defaults: %v", err)
	}
	if cfg.Provider.M360.DLRListenAddr != DefaultM360DLRListenAddr || cfg.Provider.ReportWindow() != 0 {
		t.Errorf("defaults %+v", cfg.Provider.M360)
	}
}

func TestLoadRejectsInvalidM360Settings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		vars map[string]string
		key  string
	}{
		{"production", map[string]string{EnvAppEnv: "production"}, EnvSMSProvider},
		{"M360 host", map[string]string{EnvM360BaseURL: "https://api.m360.com.ph"}, EnvM360BaseURL},
		{"M360 apex", map[string]string{EnvM360BaseURL: "https://M360.COM.PH"}, EnvM360BaseURL},
		{"missing base URL", map[string]string{EnvM360BaseURL: ""}, EnvM360BaseURL},
		{"base URL with path", map[string]string{EnvM360BaseURL: "http://127.0.0.1:8090/v4"}, EnvM360BaseURL},
		{"missing key", map[string]string{EnvM360AppKey: ""}, EnvM360AppKey},
		{"missing secret", map[string]string{EnvM360AppSecret: ""}, EnvM360AppSecret},
		{"short token", map[string]string{EnvM360DLRToken: "short"}, EnvM360DLRToken},
		{"token with slash", map[string]string{EnvM360DLRToken: testM360Token + "/x"}, EnvM360DLRToken},
		{"bad listen address", map[string]string{EnvM360DLRListenAddr: "nowhere"}, EnvM360DLRListenAddr},
		{"bad source", map[string]string{EnvM360DLRAllowedSources: "10.0.0.0/8, not-an-ip"}, EnvM360DLRAllowedSources},
		{"negative window", map[string]string{EnvM360ReportWindow: "-1m"}, EnvM360ReportWindow},
		{"missing max rate", map[string]string{EnvDispatchMaxRate: ""}, EnvDispatchMaxRate},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(env(m360Vars(tc.vars)))
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("Load() error = %v, want one naming %s", err, tc.key)
			}
			if err != nil && (strings.Contains(err.Error(), "synthetic-app-secret") || strings.Contains(err.Error(), testM360Token)) {
				t.Errorf("an error message reveals a secret: %v", err)
			}
		})
	}
}
