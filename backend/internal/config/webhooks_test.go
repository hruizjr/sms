package config

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func defaultWebhooks() WebhookConfig {
	return WebhookConfig{Concurrency: DefaultWebhookConcurrency, Timeout: DefaultWebhookTimeout}
}

func TestLoadWebhooks(t *testing.T) {
	t.Parallel()
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))) // synthetic test key
	cfg, err := Load(env(map[string]string{
		EnvWebhookSecretKey:                key,
		EnvWebhookConcurrency:              "3",
		EnvWebhookTimeout:                  "4s",
		EnvWebhookAllowPrivateDestinations: "true",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	w := cfg.Webhooks
	if !w.Enabled() || len(w.SecretKey) != 32 || w.Concurrency != 3 || w.Timeout != 4*time.Second || !w.AllowPrivateDestinations {
		t.Errorf("webhooks = %+v", w)
	}
}

func TestLoadWebhooksRejectsInvalidValues(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"short key":           {map[string]string{EnvWebhookSecretKey: base64.StdEncoding.EncodeToString([]byte("short"))}, EnvWebhookSecretKey},
		"key not base64":      {map[string]string{EnvWebhookSecretKey: "not base64!"}, EnvWebhookSecretKey},
		"timeout too long":    {map[string]string{EnvWebhookTimeout: "11s"}, EnvWebhookTimeout},
		"concurrency zero":    {map[string]string{EnvWebhookConcurrency: "0"}, EnvWebhookConcurrency},
		"private in prod":     {map[string]string{EnvAppEnv: "production", EnvWebhookAllowPrivateDestinations: "true"}, EnvWebhookAllowPrivateDestinations},
		"private not boolean": {map[string]string{EnvWebhookAllowPrivateDestinations: "yes"}, EnvWebhookAllowPrivateDestinations},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(env(tc.env))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want one naming %s", err, tc.want)
			}
			if k := tc.env[EnvWebhookSecretKey]; k != "" && strings.Contains(err.Error(), k) {
				t.Error("the error reveals the key")
			}
		})
	}
}
