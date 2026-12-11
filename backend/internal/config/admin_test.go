package config

import (
	"errors"
	"strings"
	"testing"
)

// syntheticMFAKey is a synthetic test key (64 hexadecimal characters), never a real one.
var syntheticMFAKey = strings.Repeat("ab", 32)

func adminEnv(vars map[string]string) LookupFunc {
	base := map[string]string{
		EnvAdminOrigin:               "http://127.0.0.1:5174",
		EnvAdminMFAEncryptionKey:     syntheticMFAKey,
		EnvAdminMFAEncryptionVersion: "1",
		EnvAdminReviewDBPassword:     "synthetic-review",
	}
	for k, v := range vars {
		base[k] = v
	}
	return env(base)
}

func TestLoadAdminDefaults(t *testing.T) {
	t.Parallel()
	cfg, err := LoadAdmin(adminEnv(nil))
	if err != nil {
		t.Fatalf("LoadAdmin: %v", err)
	}
	if cfg.Env != EnvironmentDevelopment || cfg.HTTP.Addr != DefaultAdminHTTPAddr || cfg.Metrics.Addr != DefaultAdminMetricsAddr {
		t.Errorf("listeners = %q %q (env %q)", cfg.HTTP.Addr, cfg.Metrics.Addr, cfg.Env)
	}
	if cfg.Origin != "http://127.0.0.1:5174" || cfg.MFAKeyVersion != 1 || string(cfg.MFAKey) != syntheticMFAKey || cfg.MFAPreviousKeys != "" {
		t.Errorf("admin settings = origin %q version %d", cfg.Origin, cfg.MFAKeyVersion)
	}
	if cfg.Log.Format != LogFormatText || cfg.Database != defaultDatabase(SSLModeDisable) {
		t.Errorf("log = %+v, database = %+v", cfg.Log, cfg.Database)
	}
}

func TestLoadAdminOrigin(t *testing.T) {
	t.Parallel()
	cfg, err := LoadAdmin(adminEnv(map[string]string{EnvAppEnv: "test", EnvAdminOrigin: "https://Admin.Example.com/"}))
	if err != nil {
		t.Fatalf("LoadAdmin: %v", err)
	}
	if cfg.Origin != "https://admin.example.com" {
		t.Errorf("origin = %q", cfg.Origin)
	}
}

func TestLoadAdminRejectsInvalidValues(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"missing origin":          {map[string]string{EnvAdminOrigin: ""}, EnvAdminOrigin},
		"origin with path":        {map[string]string{EnvAdminOrigin: "https://admin.example.com/x"}, EnvAdminOrigin},
		"origin with query":       {map[string]string{EnvAdminOrigin: "https://admin.example.com?a=1"}, EnvAdminOrigin},
		"origin with user":        {map[string]string{EnvAdminOrigin: "https://u@admin.example.com"}, EnvAdminOrigin},
		"origin not http":         {map[string]string{EnvAdminOrigin: "ftp://admin.example.com"}, EnvAdminOrigin},
		"http origin outside dev": {map[string]string{EnvAppEnv: "test", EnvAdminOrigin: "http://admin.example.com"}, EnvAdminOrigin},
		"missing key":             {map[string]string{EnvAdminMFAEncryptionKey: ""}, EnvAdminMFAEncryptionKey},
		"missing version":         {map[string]string{EnvAdminMFAEncryptionVersion: ""}, EnvAdminMFAEncryptionVersion},
		"version zero":            {map[string]string{EnvAdminMFAEncryptionVersion: "0"}, EnvAdminMFAEncryptionVersion},
		"version too large":       {map[string]string{EnvAdminMFAEncryptionVersion: "2147483648"}, EnvAdminMFAEncryptionVersion},
		"version not a number":    {map[string]string{EnvAdminMFAEncryptionVersion: "one"}, EnvAdminMFAEncryptionVersion},
		"metrics not loopback":    {map[string]string{EnvAdminMetricsAddr: "0.0.0.0:9091"}, EnvAdminMetricsAddr},
		"metrics on http":         {map[string]string{EnvAdminMetricsAddr: "127.0.0.1:8081"}, EnvAdminMetricsAddr},
		"bad environment":         {map[string]string{EnvAppEnv: "staging"}, EnvAppEnv},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := LoadAdmin(adminEnv(tc.env))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("LoadAdmin error = %v, want one naming %s", err, tc.want)
			}
			if strings.Contains(err.Error(), syntheticMFAKey) {
				t.Errorf("error contains the MFA key")
			}
		})
	}
}

func TestLoadAdminRequiresTrustedProxiesInProduction(t *testing.T) {
	t.Parallel()
	prod := map[string]string{EnvAppEnv: "production", EnvAdminOrigin: "https://admin.example.com"}
	if _, err := LoadAdmin(adminEnv(prod)); !errors.Is(err, ErrAdminTrustedProxiesRequired) {
		t.Fatalf("LoadAdmin = %v, want ErrAdminTrustedProxiesRequired", err)
	}
	prod[EnvTrustedProxies] = "none"
	if _, err := LoadAdmin(adminEnv(prod)); err != nil {
		t.Fatalf("LoadAdmin with TRUSTED_PROXIES=none: %v", err)
	}
}

func TestLoadAdminBootstrap(t *testing.T) {
	t.Parallel()
	cfg, err := LoadAdminBootstrap(env(map[string]string{EnvDBUser: "sms_admin_bootstrap"}))
	if err != nil {
		t.Fatalf("LoadAdminBootstrap: %v", err)
	}
	if cfg.Origin != "" || cfg.Database.User != "sms_admin_bootstrap" || cfg.Env != EnvironmentDevelopment {
		t.Errorf("config = %+v", cfg)
	}
	cfg, err = LoadAdminBootstrap(env(map[string]string{EnvAdminOrigin: "https://admin.example.com"}))
	if err != nil || cfg.Origin != "https://admin.example.com" {
		t.Fatalf("LoadAdminBootstrap with origin = %q, %v", cfg.Origin, err)
	}
	if _, err := LoadAdminBootstrap(env(map[string]string{EnvAppEnv: "test", EnvAdminOrigin: "http://admin.example.com"})); err == nil {
		t.Fatal("http origin outside development accepted")
	}
}

func TestLoadAdminReviewDatabase(t *testing.T) {
	t.Parallel()
	cfg, err := LoadAdmin(adminEnv(map[string]string{EnvDBHost: "db.internal", EnvDBMaxConns: "8"}))
	if err != nil {
		t.Fatalf("LoadAdmin: %v", err)
	}
	r := cfg.ReviewDatabase
	if r.User != DefaultAdminReviewDBUser || r.Host != "db.internal" || r.MaxConns != AdminReviewDBMaxConns || r.MinConns != 0 ||
		r.Password.Reveal() != "synthetic-review" || cfg.Database.MaxConns != 8 {
		t.Errorf("review database = %+v", r)
	}
	for name, vars := range map[string]map[string]string{
		"no password":  {EnvAdminReviewDBPassword: ""},
		"main user":    {EnvAdminReviewDBUser: DefaultDBUser},
		"invalid user": {EnvAdminReviewDBUser: strings.Repeat("r", 64)},
	} {
		if _, err := LoadAdmin(adminEnv(vars)); err == nil {
			t.Errorf("%s: LoadAdmin succeeded", name)
		}
	}
	// The password never appears in an error.
	_, err = LoadAdmin(adminEnv(map[string]string{EnvAdminReviewDBUser: DefaultDBUser}))
	if err == nil || strings.Contains(err.Error(), "synthetic-review") {
		t.Errorf("error = %v", err)
	}
}
