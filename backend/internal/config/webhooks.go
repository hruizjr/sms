package config

import (
	"encoding/base64"
	"time"
)

// Status callback environment variables (Phase 4 Group 12, decision log §30). Documented in backend/README.md and
// backend/.env.example.
//
//nolint:gosec // G101 false positive: these are environment variable names, not credentials.
const (
	// EnvWebhookSecretKey is the Base64 of the 32-byte key that encrypts callback signing secrets at rest (G12-7).
	// The API and the dispatcher need the same key. Unset: status callbacks are unavailable.
	EnvWebhookSecretKey = "WEBHOOK_SECRET_KEY"
	// EnvWebhookConcurrency bounds the callbacks the dispatcher sends at once (G12-8).
	EnvWebhookConcurrency = "WEBHOOK_CONCURRENCY"
	// EnvWebhookTimeout bounds one callback attempt (at most 10s, G12-3).
	EnvWebhookTimeout = "WEBHOOK_TIMEOUT"
	// EnvWebhookAllowPrivateDestinations ("true") permits http and private, loopback and link-local destinations,
	// for local development and tests only; refused in production (G12-6).
	EnvWebhookAllowPrivateDestinations = "WEBHOOK_ALLOW_PRIVATE_DESTINATIONS"
)

// Webhook defaults (G12-8).
const (
	DefaultWebhookConcurrency = 8
	DefaultWebhookTimeout     = 10 * time.Second
	MaxWebhookConcurrency     = 64
	MaxWebhookTimeout         = 10 * time.Second
	webhookSecretKeySize      = 32
)

// WebhookConfig configures status callbacks.
type WebhookConfig struct {
	// SecretKey encrypts signing secrets; nil when WEBHOOK_SECRET_KEY is unset (callbacks unavailable).
	SecretKey                []byte
	Concurrency              int
	Timeout                  time.Duration
	AllowPrivateDestinations bool
}

// Enabled reports whether status callbacks are configured.
func (c WebhookConfig) Enabled() bool { return c.SecretKey != nil }

// webhooks reads and validates the status callback settings. The key is never included in an error message.
func (r *reader) webhooks(env Environment) WebhookConfig {
	cfg := WebhookConfig{
		Concurrency:              r.integer(EnvWebhookConcurrency, DefaultWebhookConcurrency, 1, MaxWebhookConcurrency),
		Timeout:                  r.duration(EnvWebhookTimeout, DefaultWebhookTimeout),
		AllowPrivateDestinations: r.boolean(EnvWebhookAllowPrivateDestinations),
	}
	if cfg.Timeout > MaxWebhookTimeout {
		r.fail(EnvWebhookTimeout, "must be at most %s; got %s", MaxWebhookTimeout, cfg.Timeout)
	}
	if cfg.AllowPrivateDestinations && env == EnvironmentProduction {
		r.fail(EnvWebhookAllowPrivateDestinations, "must not be true in production")
	}
	if raw := r.str(EnvWebhookSecretKey, ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != webhookSecretKeySize {
			r.fail(EnvWebhookSecretKey, "must be the Base64 encoding of exactly %d random bytes", webhookSecretKeySize)
		} else {
			cfg.SecretKey = key
		}
	}
	return cfg
}
