package config

import (
	"strings"
	"testing"
)

// The provider throughput limit (Phase 4 Group 14, decision log §32, G14-2).
func TestLoadDispatchRate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		vars      map[string]string
		rate      float64
		burst     int
		errorsKey string
	}{
		{name: "unset means no limit with the simulator", vars: map[string]string{}},
		{name: "burst defaults to one second's worth", vars: map[string]string{EnvDispatchMaxRate: "375"}, rate: 375, burst: 375},
		{name: "fractional rate rounds the default burst up", vars: map[string]string{EnvDispatchMaxRate: "0.5"}, rate: 0.5, burst: 1},
		{name: "explicit burst", vars: map[string]string{EnvDispatchMaxRate: "750", EnvDispatchRateBurst: "100"}, rate: 750, burst: 100},
		{name: "zero rate", vars: map[string]string{EnvDispatchMaxRate: "0"}, errorsKey: EnvDispatchMaxRate},
		{name: "negative rate", vars: map[string]string{EnvDispatchMaxRate: "-5"}, errorsKey: EnvDispatchMaxRate},
		{name: "not a number", vars: map[string]string{EnvDispatchMaxRate: "fast"}, errorsKey: EnvDispatchMaxRate},
		{name: "too large", vars: map[string]string{EnvDispatchMaxRate: "100001"}, errorsKey: EnvDispatchMaxRate},
		{name: "zero burst", vars: map[string]string{EnvDispatchMaxRate: "10", EnvDispatchRateBurst: "0"}, errorsKey: EnvDispatchRateBurst},
		{name: "burst without rate", vars: map[string]string{EnvDispatchRateBurst: "10"}, errorsKey: EnvDispatchRateBurst},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := Load(env(tc.vars))
			if tc.errorsKey != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorsKey) {
					t.Fatalf("Load() error = %v, want one naming %s", err, tc.errorsKey)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Dispatch.MaxRate != tc.rate || cfg.Dispatch.RateBurst != tc.burst {
				t.Errorf("rate %v burst %d, want %v and %d", cfg.Dispatch.MaxRate, cfg.Dispatch.RateBurst, tc.rate, tc.burst)
			}
		})
	}
}
