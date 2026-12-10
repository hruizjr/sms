// Package providers builds the configured provider adapter. It is the only place that knows the
// concrete adapters; the messaging engine depends on the provider interface alone, so adding a
// provider changes this package and its configuration, never the engine or the API.
package providers

import (
	"fmt"
	"log/slog"

	"github.com/hruizjr/sms/backend/internal/config"
	"github.com/hruizjr/sms/backend/internal/messaging/provider"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/m360"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
)

// New returns the adapter selected by cfg.Name. logger receives the adapter's operator warnings; nil
// discards them.
func New(cfg config.ProviderConfig, logger *slog.Logger) (provider.Provider, error) {
	switch cfg.Name {
	case config.ProviderSimulator:
		return simulator.New(simulator.Config{
			ReceiptDelay: cfg.Simulator.ReceiptDelay,
			MaxSegments:  cfg.Simulator.MaxSegments,
		}), nil
	case config.ProviderM360:
		if cfg.M360 == nil {
			return nil, fmt.Errorf("the M360 provider is selected but not configured")
		}
		return m360.New(m360.Config{
			BaseURL:           cfg.M360.BaseURL,
			AppKey:            cfg.M360.AppKey.Reveal(),
			AppSecret:         cfg.M360.AppSecret.Reveal(),
			DLRListenAddr:     cfg.M360.DLRListenAddr,
			DLRToken:          cfg.M360.DLRToken.Reveal(),
			DLRAllowedSources: cfg.M360.DLRAllowedSources,
			Logger:            logger,
		})
	case "":
		return nil, fmt.Errorf("no SMS provider is configured (%s)", config.EnvSMSProvider)
	}
	return nil, fmt.Errorf("unknown SMS provider %q", cfg.Name)
}
