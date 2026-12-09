package providers

import (
	"testing"

	"github.com/hruizjr/sms/backend/internal/config"
)

func TestNewSelectsTheConfiguredAdapter(t *testing.T) {
	t.Parallel()
	sim, err := New(config.ProviderConfig{Name: config.ProviderSimulator}, nil)
	if err != nil || sim.ID() != "simulator" {
		t.Fatalf("simulator: %v %v", sim, err)
	}
	m, err := New(config.ProviderConfig{Name: config.ProviderM360, M360: &config.M360Config{ //nolint:gosec // G101: synthetic test credentials
		BaseURL: "http://127.0.0.1:8090", AppKey: "synthetic-app-key", AppSecret: "synthetic-app-secret",
		DLRListenAddr: "127.0.0.1:0", DLRToken: "synthetic-dlr-token-0123456789abcdef",
	}}, nil)
	if err != nil || m.ID() != "m360" || m.Capabilities().MaxSegments != 10 {
		t.Fatalf("m360: %v %v", m, err)
	}
	for _, cfg := range []config.ProviderConfig{{}, {Name: config.ProviderM360}, {Name: "acme"}} {
		if _, err := New(cfg, nil); err == nil {
			t.Errorf("%+v: no error", cfg)
		}
	}
}
