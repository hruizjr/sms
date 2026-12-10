package billing

import (
	"errors"
	"math"
	"testing"
)

func TestParseAmount(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want Amount
	}{
		{"0", 0}, {"12", 120000}, {"0.35", 3500}, {"0.3575", 3575}, {"0.0001", 1}, {"-5.25", -52500},
		{"-0.0001", -1}, {"100", 1000000}, {"000.5", 5000}, {"999999999999.9999", 9999999999999999},
	} {
		got, err := ParseAmount(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "-", ".", "1.", ".5", "0.12345", "1e2", "1,000", "+1", " 1", "1 ", "--1", "1.2.3",
		"0x10", "NaN", "Inf", "１", "1000000000000", "١"} {
		if got, err := ParseAmount(bad); !errors.Is(err, ErrInvalidAmount) {
			t.Errorf("ParseAmount(%q) = %d, %v; want ErrInvalidAmount", bad, got, err)
		}
	}
}

func TestAmountString(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   Amount
		want string
	}{
		{0, "0.0000"}, {1, "0.0001"}, {3500, "0.3500"}, {123550, "12.3550"}, {-5000, "-0.5000"}, {-1, "-0.0001"},
		{10000, "1.0000"}, {math.MaxInt64, "922337203685477.5807"}, {math.MinInt64, "-922337203685477.5808"},
	} {
		if got := tc.in.String(); got != tc.want {
			t.Errorf("Amount(%d).String() = %q, want %q", int64(tc.in), got, tc.want)
		}
	}
	// Every written amount reads back unchanged.
	for _, a := range []Amount{0, 1, 9999, 10000, 3575, -52500, 9999999999999999} {
		if got, err := ParseAmount(a.String()); err != nil || got != a {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", a.String(), got, err, a)
		}
	}
}

func TestPrice(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		rate  Amount
		count int64
		want  Amount
	}{
		{3500, 1, 3500}, {3575, 3, 10725}, {3575, 0, 0}, {1, 100_000 * 10, 1_000_000},
		{MaxRate, 100_000 * 10, 1_000_000_000_000}, // the largest blast at the highest rate: ₱100,000,000
	} {
		got, err := Price(tc.rate, tc.count)
		if err != nil || got != tc.want {
			t.Errorf("Price(%d, %d) = %d, %v; want %d", tc.rate, tc.count, got, err, tc.want)
		}
	}
	if _, err := Price(math.MaxInt64/2+1, 2); !errors.Is(err, ErrAmountTooLarge) {
		t.Errorf("Price overflowing = %v, want ErrAmountTooLarge", err)
	}
	if _, err := Price(-1, 2); err == nil {
		t.Error("Price with a negative rate succeeded")
	}
	if _, err := Price(1, -2); err == nil {
		t.Error("Price with a negative count succeeded")
	}
}
