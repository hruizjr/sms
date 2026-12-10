package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Environment variables of the admin process (cmd/admin, Phase 4 Group 8). The database, log, HTTP
// timeout, trusted-proxy and password-hashing variables are the same as the API's; the admin process
// reads its own values from its own environment (G8-18, G8-19).
//
//nolint:gosec // G101 false positive: these are environment variable names, not credentials.
const (
	EnvAdminHTTPAddr              = "ADMIN_HTTP_ADDR"
	EnvAdminMetricsAddr           = "ADMIN_METRICS_ADDR"
	EnvAdminOrigin                = "ADMIN_ORIGIN"
	EnvAdminMFAEncryptionKey      = "ADMIN_MFA_ENCRYPTION_KEY"
	EnvAdminMFAEncryptionVersion  = "ADMIN_MFA_ENCRYPTION_KEY_VERSION"
	EnvAdminMFAEncryptionPrevious = "ADMIN_MFA_ENCRYPTION_PREVIOUS_KEYS"
)

// Admin process defaults: loopback listeners on ports distinct from the API's.
const (
	DefaultAdminHTTPAddr    = "127.0.0.1:8081"
	DefaultAdminMetricsAddr = "127.0.0.1:9091"
)

// AdminConfig is the configuration of cmd/admin.
type AdminConfig struct {
	Env             Environment
	HTTP            HTTPConfig
	Metrics         MetricsConfig
	Log             LogConfig
	Database        DatabaseConfig
	ShutdownTimeout time.Duration
	PasswordHash    PasswordHashConfig
	// Origin is the admin application's origin (scheme://host[:port]); state-changing requests must
	// carry exactly this Origin (G8-35). https is required outside development.
	Origin string
	// MFAKey, MFAKeyVersion and MFAPreviousKeys are the TOTP secret encryption keys (TD-8). They are
	// validated by admin.ParseMFAKeyRing; errors never contain key material.
	MFAKey          Secret
	MFAKeyVersion   int64
	MFAPreviousKeys Secret
}

// ErrAdminTrustedProxiesRequired: in production the admin origin is behind the trusted access layer
// (G8-21), so TRUSTED_PROXIES must be set explicitly.
var ErrAdminTrustedProxiesRequired = errors.New("invalid configuration: " + EnvTrustedProxies +
	" is required when " + EnvAppEnv + "=production (the admin origin is behind a trusted access layer, G8-21)")

// LoadAdmin reads and validates the admin process configuration. The returned error lists every
// invalid variable.
func LoadAdmin(lookup LookupFunc) (AdminConfig, error) {
	r := reader{lookup: lookup}
	cfg := AdminConfig{
		Env: Environment(strings.ToLower(r.str(EnvAppEnv, string(EnvironmentDevelopment)))),
		HTTP: HTTPConfig{
			Addr:              r.str(EnvAdminHTTPAddr, DefaultAdminHTTPAddr),
			ReadTimeout:       r.duration(EnvHTTPReadTimeout, DefaultHTTPReadTimeout),
			ReadHeaderTimeout: r.duration(EnvHTTPReadHeaderTimeout, DefaultHTTPReadHeaderTimeout),
			WriteTimeout:      r.duration(EnvHTTPWriteTimeout, DefaultHTTPWriteTimeout),
			IdleTimeout:       r.duration(EnvHTTPIdleTimeout, DefaultHTTPIdleTimeout),
		},
		Metrics:         MetricsConfig{Addr: r.str(EnvAdminMetricsAddr, DefaultAdminMetricsAddr)},
		ShutdownTimeout: r.duration(EnvShutdownTimeout, DefaultShutdownTimeout),
	}
	switch cfg.Env {
	case EnvironmentDevelopment, EnvironmentTest, EnvironmentProduction:
	default:
		r.fail(EnvAppEnv, "must be one of development, test, production; got %q", cfg.Env)
	}
	defaultFormat := LogFormatJSON
	if cfg.Env == EnvironmentDevelopment {
		defaultFormat = LogFormatText
	}
	cfg.Log.Format = LogFormat(strings.ToLower(r.str(EnvLogFormat, string(defaultFormat))))
	if cfg.Log.Format != LogFormatText && cfg.Log.Format != LogFormatJSON {
		r.fail(EnvLogFormat, "must be text or json; got %q", cfg.Log.Format)
	}
	cfg.Log.Level = r.logLevel(EnvLogLevel, slog.LevelInfo)
	cfg.Database = r.database(cfg.Env)
	cfg.HTTP.Proxies = r.trustedProxies()
	cfg.PasswordHash = r.passwordHash()
	cfg.Origin = r.adminOrigin(cfg.Env)

	if v, ok := lookup(EnvAdminMFAEncryptionKey); ok && v != "" {
		cfg.MFAKey = Secret(v)
	} else {
		r.fail(EnvAdminMFAEncryptionKey, "is required (64 lowercase hexadecimal characters; secrets have no default)")
	}
	if raw := r.str(EnvAdminMFAEncryptionVersion, ""); raw == "" {
		r.fail(EnvAdminMFAEncryptionVersion, "is required (1 to 2147483647)")
	} else if v, err := strconv.ParseInt(raw, 10, 64); err != nil || v < 1 || v > 2147483647 {
		r.fail(EnvAdminMFAEncryptionVersion, "must be an integer from 1 to 2147483647")
	} else {
		cfg.MFAKeyVersion = v
	}
	if v, ok := lookup(EnvAdminMFAEncryptionPrevious); ok {
		cfg.MFAPreviousKeys = Secret(strings.TrimSpace(v))
	}

	httpHost, httpPort, httpOK := r.address(EnvAdminHTTPAddr, cfg.HTTP.Addr)
	metricsHost, metricsPort, metricsOK := r.address(EnvAdminMetricsAddr, cfg.Metrics.Addr)
	if metricsOK && !IsLoopbackIP(metricsHost) {
		r.fail(EnvAdminMetricsAddr, "must be a loopback IP address; got %q", cfg.Metrics.Addr)
	}
	if httpOK && metricsOK && httpPort == metricsPort && (httpHost == metricsHost || httpHost == "" || metricsHost == "") {
		r.fail(EnvAdminMetricsAddr, "must not use the same listener as %s (%q)", EnvAdminHTTPAddr, cfg.HTTP.Addr)
	}
	if len(r.errs) > 0 {
		return AdminConfig{}, fmt.Errorf("invalid configuration: %w", errors.Join(r.errs...))
	}
	if cfg.Env == EnvironmentProduction && !cfg.HTTP.Proxies.Set {
		return AdminConfig{}, ErrAdminTrustedProxiesRequired
	}
	return cfg, nil
}

// adminOrigin reads ADMIN_ORIGIN: scheme://host[:port] with no path, query or fragment; https outside
// development.
func (r *reader) adminOrigin(env Environment) string {
	raw := r.str(EnvAdminOrigin, "")
	if raw == "" {
		r.fail(EnvAdminOrigin, "is required (the admin application's origin, for example https://admin.example.com)")
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http") {
		r.fail(EnvAdminOrigin, "must be an origin such as https://admin.example.com; got %q", raw)
		return ""
	}
	if u.Scheme != "https" && env != EnvironmentDevelopment {
		r.fail(EnvAdminOrigin, "must use https when %s=%s", EnvAppEnv, env)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// AdminBootstrapConfig is the configuration of `cmd/admin bootstrap` (G8-42, G8-48). It connects with the
// bootstrap role's own credentials (DB_USER=sms_admin_bootstrap) and needs no TOTP key. ADMIN_ORIGIN is
// optional: when set, the setup link is printed as a URL of the admin application.
type AdminBootstrapConfig struct {
	Env      Environment
	Log      LogConfig
	Database DatabaseConfig
	Origin   string
}

// LoadAdminBootstrap reads and validates the bootstrap configuration.
func LoadAdminBootstrap(lookup LookupFunc) (AdminBootstrapConfig, error) {
	r := reader{lookup: lookup}
	cfg := AdminBootstrapConfig{Env: Environment(strings.ToLower(r.str(EnvAppEnv, string(EnvironmentDevelopment))))}
	switch cfg.Env {
	case EnvironmentDevelopment, EnvironmentTest, EnvironmentProduction:
	default:
		r.fail(EnvAppEnv, "must be one of development, test, production; got %q", cfg.Env)
	}
	defaultFormat := LogFormatJSON
	if cfg.Env == EnvironmentDevelopment {
		defaultFormat = LogFormatText
	}
	cfg.Log.Format = LogFormat(strings.ToLower(r.str(EnvLogFormat, string(defaultFormat))))
	if cfg.Log.Format != LogFormatText && cfg.Log.Format != LogFormatJSON {
		r.fail(EnvLogFormat, "must be text or json; got %q", cfg.Log.Format)
	}
	cfg.Log.Level = r.logLevel(EnvLogLevel, slog.LevelInfo)
	cfg.Database = r.database(cfg.Env)
	if r.str(EnvAdminOrigin, "") != "" {
		cfg.Origin = r.adminOrigin(cfg.Env)
	}
	if len(r.errs) > 0 {
		return AdminBootstrapConfig{}, fmt.Errorf("invalid configuration: %w", errors.Join(r.errs...))
	}
	return cfg, nil
}
