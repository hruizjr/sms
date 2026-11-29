package ratelimit

import (
	"errors"
	"testing"
	"time"
)

func TestPolicyValidate(t *testing.T) {
	t.Parallel()
	for _, p := range []Policy{{0, 1}, {-1, 10}, {1, 0}, {1, -5}, {MaxRequestsPerSecond + 1, 10}, {1, MaxCapacity + 1}} {
		if !errors.Is(p.Validate(), ErrInvalidPolicy) {
			t.Errorf("%+v accepted", p)
		}
	}
	for _, p := range []Policy{DefaultOrganization, DefaultAPIKey, {1, 1}, {MaxRequestsPerSecond, MaxCapacity}} {
		if err := p.Validate(); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
}

func TestApprovedDefaults(t *testing.T) {
	t.Parallel()
	if DefaultOrganization != (Policy{20, 100}) || DefaultAPIKey != (Policy{10, 50}) {
		t.Errorf("defaults changed: organization %+v, api key %+v (owner decision G7-1)", DefaultOrganization, DefaultAPIKey)
	}
}

func TestRetryAfterRounding(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tokens float64
		rate   int32
		want   time.Duration
	}{
		{0, 10, time.Second},       // 0.1 s, rounded up to the minimum of 1 s
		{0, 1, time.Second},        // exactly 1 s
		{0.5, 1, time.Second},      // 0.5 s
		{0, 0, time.Second},        // a rate below 1 never happens; treated as 1 s
		{-2, 1, 3 * time.Second},   // tokens never go below 0; a deficit of 3 still rounds correctly
		{0.999999, 1, time.Second}, // a tiny wait is still at least 1 s
	} {
		if got := wholeSeconds(refill(tc.tokens, tc.rate)); got != tc.want {
			t.Errorf("tokens %v rate %d: %s, want %s", tc.tokens, tc.rate, got, tc.want)
		}
	}
}
