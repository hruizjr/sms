package config

import (
	"math"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Messaging environment variables (Phase 4 Group 2). Documented in backend/README.md and
// backend/.env.example.
//
//nolint:gosec // G101 false positive: these are environment variable names, not credentials.
const (
	EnvSMSProvider = "SMS_PROVIDER"

	EnvSimulatorReceiptDelay = "SIMULATOR_RECEIPT_DELAY"
	EnvSimulatorMaxSegments  = "SIMULATOR_MAX_SEGMENTS"
	EnvSimulatorReportWindow = "SIMULATOR_REPORT_WINDOW"

	// M360 adapter (Phase 4 Group 9, decision log §27). Used only against the M360-compatible
	// simulator until the owner approves production use.
	EnvM360BaseURL           = "M360_BASE_URL"
	EnvM360AppKey            = "M360_APP_KEY"
	EnvM360AppSecret         = "M360_APP_SECRET"
	EnvM360DLRListenAddr     = "M360_DLR_LISTEN_ADDR"
	EnvM360DLRToken          = "M360_DLR_TOKEN"
	EnvM360DLRAllowedSources = "M360_DLR_ALLOWED_SOURCES"
	EnvM360ReportWindow      = "M360_REPORT_WINDOW"

	EnvDispatchPollInterval   = "DISPATCH_POLL_INTERVAL"
	EnvDispatchBatchSize      = "DISPATCH_BATCH_SIZE"
	EnvDispatchConcurrency    = "DISPATCH_CONCURRENCY"
	EnvDispatchSubmitTimeout  = "DISPATCH_SUBMIT_TIMEOUT"
	EnvDispatchLease          = "DISPATCH_LEASE"
	EnvDispatchMaxAttempts    = "DISPATCH_MAX_ATTEMPTS"
	EnvDispatchRetryBaseDelay = "DISPATCH_RETRY_BASE_DELAY"
	EnvDispatchRetryMaxDelay  = "DISPATCH_RETRY_MAX_DELAY"
	EnvDispatchMaxMessageAge  = "DISPATCH_MAX_MESSAGE_AGE"

	// Provider throughput limit (Phase 4 Group 14, decision log §32, G14-2).
	EnvDispatchMaxRate   = "DISPATCH_MAX_RATE"
	EnvDispatchRateBurst = "DISPATCH_RATE_BURST"
)

// ProviderSimulator is the in-process simulator (simulator-only development, decision log §15).
const ProviderSimulator = "simulator"

// ProviderM360 is the M360 adapter (decision log §27). Until the owner approves production use it is
// refused in production and may not point at M360's own hosts (G9-5): it runs against the
// M360-compatible simulator.
const ProviderM360 = "m360"

// DefaultM360DLRListenAddr is the delivery-report webhook's default listen address (loopback).
const DefaultM360DLRListenAddr = "127.0.0.1:8091"

// m360MinTokenLength mirrors m360.MinDLRTokenLength (config does not import adapters).
const m360MinTokenLength = 32

// Defaults. The simulator values are synthetic. The dispatch values are engineering defaults for
// local development, not telco terms (real limits come from provider agreements, AGENTS.md §11.4).
const (
	DefaultSimulatorReceiptDelay  = time.Second
	DefaultDispatchPollInterval   = 500 * time.Millisecond
	DefaultDispatchBatchSize      = 20
	DefaultDispatchConcurrency    = 4
	DefaultDispatchSubmitTimeout  = 10 * time.Second
	DefaultDispatchLease          = time.Minute
	DefaultDispatchMaxAttempts    = 5
	DefaultDispatchRetryBaseDelay = 2 * time.Second
	DefaultDispatchRetryMaxDelay  = 5 * time.Minute
	DefaultDispatchMaxMessageAge  = 24 * time.Hour

	// MaxDispatchRate bounds DISPATCH_MAX_RATE (hand-offs per second) to catch typing mistakes; it is not a
	// capacity claim.
	MaxDispatchRate = 100000
)

// ProviderConfig selects and configures the SMS provider. It is read by the API (for the
// provider's capabilities) and by the dispatcher.
type ProviderConfig struct {
	// Name is the provider adapter: "simulator", or "" when none is configured (production, until a
	// real adapter is approved).
	Name      string
	Simulator SimulatorConfig
	// M360 is set only when Name is ProviderM360.
	M360 *M360Config
}

// M360Config configures the M360 adapter. The app key, app secret and webhook token are secrets.
type M360Config struct {
	BaseURL   string
	AppKey    Secret
	AppSecret Secret
	// DLRListenAddr is the delivery-report webhook's listen address; DLRToken its secret path token.
	DLRListenAddr string
	DLRToken      Secret
	// DLRAllowedSources optionally restricts the webhook to these source address ranges.
	DLRAllowedSources []netip.Prefix
	// ReportWindow is the reporting window after which a submitted message without a final report
	// becomes unknown; 0 disables it. M360 documents none (TODO(telco-confirm)).
	ReportWindow time.Duration
}

// SimulatorConfig configures the simulated provider. Every value is synthetic.
type SimulatorConfig struct {
	ReceiptDelay time.Duration
	// MaxSegments is a synthetic segment limit; 0 declares it unknown (not enforced).
	MaxSegments int
	// ReportWindow is the synthetic reporting window after which a submitted message without a
	// final report becomes unknown; 0 disables it (there is no universal default).
	ReportWindow time.Duration
}

// DispatchConfig configures the dispatcher.
type DispatchConfig struct {
	PollInterval   time.Duration
	BatchSize      int
	Concurrency    int
	SubmitTimeout  time.Duration
	Lease          time.Duration
	MaxAttempts    int
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
	MaxMessageAge  time.Duration
	// MaxRate is the most hand-offs to the provider per second across all dispatchers (G14-2); 0 means no
	// limit (simulator only). RateBurst is how many may happen at once after an idle period (at least 1).
	MaxRate   float64
	RateBurst int
}

// ReportWindow returns the reporting window of the configured provider.
func (c ProviderConfig) ReportWindow() time.Duration {
	switch {
	case c.Name == ProviderSimulator:
		return c.Simulator.ReportWindow
	case c.Name == ProviderM360 && c.M360 != nil:
		return c.M360.ReportWindow
	}
	return 0
}

func (r *reader) provider(env Environment) ProviderConfig {
	// The simulator is the default outside production. Production has no default: no production
	// provider exists yet, so Name stays empty and the dispatcher refuses to start.
	def := ProviderSimulator
	if env == EnvironmentProduction {
		def = ""
	}
	cfg := ProviderConfig{Name: strings.ToLower(r.str(EnvSMSProvider, def))}
	switch cfg.Name {
	case "":
	case ProviderSimulator:
		// The simulator never routes to a real network and must never serve production traffic
		// (decision S6, gate PG-6).
		if env == EnvironmentProduction {
			r.fail(EnvSMSProvider, "the simulator cannot be used in production")
		}
	case ProviderM360:
		// No production use until the owner approves it (decision log §27, G9-5; gates PG-1, PG-9).
		if env == EnvironmentProduction {
			r.fail(EnvSMSProvider, "M360 cannot be used in production until the owner approves production use (decision log §27)")
		}
		cfg.M360 = r.m360()
	default:
		r.fail(EnvSMSProvider, "must be %q or %q; got %q", ProviderSimulator, ProviderM360, cfg.Name)
	}
	cfg.Simulator = SimulatorConfig{
		ReceiptDelay: r.optionalDuration(EnvSimulatorReceiptDelay, DefaultSimulatorReceiptDelay),
		MaxSegments:  r.integer(EnvSimulatorMaxSegments, 0, 0, 1000),
		ReportWindow: r.optionalDuration(EnvSimulatorReportWindow, 0),
	}
	return cfg
}

func (r *reader) dispatch(providerName string) DispatchConfig {
	cfg := DispatchConfig{
		PollInterval:   r.duration(EnvDispatchPollInterval, DefaultDispatchPollInterval),
		BatchSize:      r.integer(EnvDispatchBatchSize, DefaultDispatchBatchSize, 1, 500),
		Concurrency:    r.integer(EnvDispatchConcurrency, DefaultDispatchConcurrency, 1, 64),
		SubmitTimeout:  r.duration(EnvDispatchSubmitTimeout, DefaultDispatchSubmitTimeout),
		Lease:          r.duration(EnvDispatchLease, DefaultDispatchLease),
		MaxAttempts:    r.integer(EnvDispatchMaxAttempts, DefaultDispatchMaxAttempts, 1, 100),
		RetryBaseDelay: r.duration(EnvDispatchRetryBaseDelay, DefaultDispatchRetryBaseDelay),
		RetryMaxDelay:  r.duration(EnvDispatchRetryMaxDelay, DefaultDispatchRetryMaxDelay),
		MaxMessageAge:  r.duration(EnvDispatchMaxMessageAge, DefaultDispatchMaxMessageAge),
		MaxRate:        r.positiveFloat(EnvDispatchMaxRate, 0, MaxDispatchRate),
		RateBurst:      r.integer(EnvDispatchRateBurst, 0, 1, MaxDispatchRate),
	}
	switch {
	case cfg.MaxRate == 0 && cfg.RateBurst > 0:
		r.fail(EnvDispatchRateBurst, "needs %s", EnvDispatchMaxRate)
	case cfg.MaxRate > 0 && cfg.RateBurst == 0:
		// One second's worth by default (G14-2).
		cfg.RateBurst = max(1, int(math.Ceil(cfg.MaxRate)))
	}
	// M360's throughput must come from the M360 agreement, never from a default (AGENTS.md §11.4, G14-2;
	// TODO(telco-confirm): M360's contracted throughput and how M360 measures it).
	if providerName == ProviderM360 && cfg.MaxRate == 0 {
		r.fail(EnvDispatchMaxRate, "is required with %s=%s (hand-offs per second, from the M360 agreement)", EnvSMSProvider, ProviderM360)
	}
	if cfg.Lease > 0 && cfg.SubmitTimeout > 0 && cfg.Lease <= cfg.SubmitTimeout {
		r.fail(EnvDispatchLease, "must exceed %s (%s); got %s", EnvDispatchSubmitTimeout, cfg.SubmitTimeout, cfg.Lease)
	}
	if cfg.RetryBaseDelay > 0 && cfg.RetryMaxDelay > 0 && cfg.RetryBaseDelay > cfg.RetryMaxDelay {
		r.fail(EnvDispatchRetryMaxDelay, "must not be less than %s (%s); got %s", EnvDispatchRetryBaseDelay, cfg.RetryBaseDelay, cfg.RetryMaxDelay)
	}
	return cfg
}

// optionalDuration is like duration but accepts "0" (meaning "disabled") as well.
func (r *reader) optionalDuration(key string, def time.Duration) time.Duration {
	raw := r.str(key, "")
	if raw == "" {
		return def
	}
	if raw == "0" {
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		r.fail(key, "must be a duration such as 2s or 5m, or 0; got %q", raw)
		return def
	}
	return d
}

// m360 reads the M360 adapter settings. Secrets have no defaults (AGENTS.md §7.7) and never appear in
// error messages.
func (r *reader) m360() *M360Config {
	c := &M360Config{
		BaseURL:       r.str(EnvM360BaseURL, ""),
		AppKey:        Secret(r.str(EnvM360AppKey, "")),
		AppSecret:     Secret(r.str(EnvM360AppSecret, "")),
		DLRListenAddr: r.str(EnvM360DLRListenAddr, DefaultM360DLRListenAddr),
		DLRToken:      Secret(r.str(EnvM360DLRToken, "")),
		ReportWindow:  r.optionalDuration(EnvM360ReportWindow, 0),
	}
	if c.BaseURL == "" {
		r.fail(EnvM360BaseURL, "is required with %s=%s", EnvSMSProvider, ProviderM360)
	} else if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		r.fail(EnvM360BaseURL, "must be an http or https URL with a host and no path, such as http://127.0.0.1:8090; got %q", c.BaseURL)
	} else if host := strings.ToLower(u.Hostname()); host == "m360.com.ph" || strings.HasSuffix(host, ".m360.com.ph") {
		// No connection to M360 itself until production use is approved (S6, G9-5).
		r.fail(EnvM360BaseURL, "must not point at M360 (%s) until the owner approves production use; use the M360-compatible simulator", host)
	}
	if c.AppKey == "" {
		r.fail(EnvM360AppKey, "is required with %s=%s", EnvSMSProvider, ProviderM360)
	}
	if c.AppSecret == "" {
		r.fail(EnvM360AppSecret, "is required with %s=%s", EnvSMSProvider, ProviderM360)
	}
	if c.DLRListenAddr != "" {
		r.address(EnvM360DLRListenAddr, c.DLRListenAddr)
		if len(c.DLRToken) < m360MinTokenLength || strings.ContainsAny(string(c.DLRToken), "/?#% ") {
			r.fail(EnvM360DLRToken, "must have at least %d characters and no '/', '?', '#', '%%' or spaces", m360MinTokenLength)
		}
	}
	for _, raw := range strings.Split(r.str(EnvM360DLRAllowedSources, ""), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			addr, aerr := netip.ParseAddr(raw)
			if aerr != nil {
				r.fail(EnvM360DLRAllowedSources, "must be a comma-separated list of IP addresses or CIDR ranges; got %q", raw)
				continue
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		c.DLRAllowedSources = append(c.DLRAllowedSources, p.Masked())
	}
	return c
}
