package messaging

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/tenancy"
)

func TestFairShares(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		demands []int
		tokens  int
		start   int
		want    []int
	}{
		{"no demands", nil, 10, 0, []int{}},
		{"no tokens", []int{5, 5}, 0, 0, []int{0, 0}},
		{"enough for everyone", []int{3, 7, 1}, 100, 0, []int{3, 7, 1}},
		{"equal split", []int{50, 50, 50}, 30, 0, []int{10, 10, 10}},
		{"small demand gets what it needs, the rest is shared", []int{2, 100, 100}, 30, 0, []int{2, 14, 14}},
		{"two rounds of redistribution", []int{1, 4, 100, 100}, 25, 0, []int{1, 4, 10, 10}},
		{"remainder goes in turn from start 0", []int{10, 10, 10}, 7, 0, []int{3, 2, 2}},
		{"remainder goes in turn from start 1", []int{10, 10, 10}, 7, 1, []int{2, 3, 2}},
		{"remainder goes in turn from start 2", []int{10, 10, 10}, 7, 2, []int{2, 2, 3}},
		{"fewer tokens than organizations", []int{5, 5, 5, 5}, 2, 3, []int{1, 0, 0, 1}},
		{"start wraps", []int{5, 5}, 1, 7, []int{0, 1}},
		{"zero demand gets nothing", []int{0, 9}, 4, 0, []int{0, 4}},
		{"one large blast cannot starve a small organization", []int{500, 1}, 2, 0, []int{1, 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := fairShares(tc.demands, tc.tokens, tc.start)
			if !slices.Equal(got, tc.want) {
				t.Errorf("fairShares(%v, %d, %d) = %v, want %v", tc.demands, tc.tokens, tc.start, got, tc.want)
			}
		})
	}
}

// Over many cycles with fewer tokens than organizations, every organization gets the same number of turns.
func TestFairSharesTakeTurns(t *testing.T) {
	t.Parallel()
	demands := []int{9, 9, 9, 9, 9}
	totals := make([]int, len(demands))
	for turn := range 50 {
		for i, s := range fairShares(demands, 2, turn) {
			totals[i] += s
		}
	}
	for i, n := range totals {
		if n != 20 {
			t.Errorf("organization %d got %d tokens over 50 cycles, want 20 (totals %v)", i, n, totals)
		}
	}
}

// The invariants hold for every combination: no share above its demand, never more than the tokens, and all
// tokens used when the demand allows.
func TestFairSharesInvariants(t *testing.T) {
	t.Parallel()
	demandSets := [][]int{{0}, {1, 2, 3}, {7, 0, 7, 500}, {20, 20, 20, 20, 20, 20, 20}, {1, 1, 1, 1000}}
	for _, demands := range demandSets {
		total := 0
		for _, d := range demands {
			total += d
		}
		for tokens := 0; tokens <= total+3; tokens++ {
			for start := range len(demands) + 1 {
				shares := fairShares(demands, tokens, start)
				sum, minUnmet, maxShare := 0, -1, 0
				for i, s := range shares {
					if s < 0 || s > demands[i] {
						t.Fatalf("fairShares(%v, %d, %d) = %v: share %d out of range", demands, tokens, start, shares, i)
					}
					sum += s
					if s < demands[i] && (minUnmet < 0 || s < minUnmet) {
						minUnmet = s
					}
					maxShare = max(maxShare, s)
				}
				if sum != min(tokens, total) {
					t.Fatalf("fairShares(%v, %d, %d) = %v: uses %d tokens, want %d", demands, tokens, start, shares, sum, min(tokens, total))
				}
				// Max-min: an unmet organization never has more than one token less than any other's share.
				if minUnmet >= 0 && maxShare-minUnmet > 1 {
					t.Fatalf("fairShares(%v, %d, %d) = %v: not max-min fair", demands, tokens, start, shares)
				}
			}
		}
	}
}

func TestRefillBucket(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name                 string
		tokens               float64
		elapsed              time.Duration
		rate, capacity, want float64
	}{
		{"no time passed", 3, 0, 10, 20, 3},
		{"refills at the rate", 0, 500 * time.Millisecond, 10, 20, 5},
		{"capped at capacity", 15, 2 * time.Second, 10, 20, 20},
		{"fractional rate", 0, 3 * time.Second, 0.5, 5, 1.5},
		{"clock went backwards", 4, -time.Second, 10, 20, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := refillBucket(tc.tokens, base, base.Add(tc.elapsed), tc.rate, tc.capacity); got != tc.want {
				t.Errorf("refillBucket = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInterleave(t *testing.T) {
	t.Parallel()
	a, b, c := tenancy.ID{1}, tenancy.ID{2}, tenancy.ID{3}
	ids := func(bs ...byte) []pgtype.UUID {
		out := make([]pgtype.UUID, len(bs))
		for i, x := range bs {
			out[i] = pgtype.UUID{Bytes: [16]byte{x}, Valid: true}
		}
		return out
	}
	waiting := []tenantDemand{{id: a}, {id: b}, {id: c}}
	jobs := interleave(waiting, [][]pgtype.UUID{ids(10, 11, 12), nil, ids(30)})
	want := []handOffJob{{a, MessageID{10}}, {c, MessageID{30}}, {a, MessageID{11}}, {a, MessageID{12}}}
	if !slices.Equal(jobs, want) {
		t.Errorf("interleave = %v, want %v", jobs, want)
	}
}
