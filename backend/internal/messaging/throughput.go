package messaging

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
)

// Fair sending (Phase 4 Group 14, decision log §32).
//
// # The provider's throughput limit (G14-2)
//
// Every hand-off to the provider (every submission attempt, retries included) takes one token from the
// provider's bucket in provider_rate_buckets. The bucket is shared by every dispatcher: it refills at MaxRate
// tokens per second, measured with the database clock, up to RateBurst tokens. A dispatcher takes the tokens for
// a whole cycle at once, in one short transaction that locks the bucket's row, and returns those it could not use
// (another dispatcher claimed the jobs first). A token is spent before the provider call, so a crash can only
// leave the rate under-used, never exceeded.
//
// # Fair sharing (G14-3)
//
// The tokens of a cycle are divided between the active organizations with due messages by max-min fairness
// (fairShares): an organization that needs less than an equal share gets what it needs and the rest is shared
// among the others. When there are fewer tokens than organizations, the organizations take turns from cycle to
// cycle. Within an organization, single messages go before blast messages (ClaimDispatchJobs).

// throughputLockTimeout bounds the wait for the bucket's row lock. A dispatcher that times out sends nothing this
// cycle and tries again in the next one.
const throughputLockTimeout = 2 * time.Second

// errThroughputBusy means the bucket's row lock was not obtained within throughputLockTimeout.
var errThroughputBusy = errors.New("provider throughput bucket busy")

// throughput is one provider's token bucket. With rate 0 it grants everything (no limit).
type throughput struct {
	db       *database.DB
	provider string
	rate     float64
	capacity float64
	// ensured records that the bucket's row exists (created once per process).
	ensured bool
}

// limited reports whether a limit is configured.
func (t *throughput) limited() bool { return t.rate > 0 }

// take takes up to want tokens and returns how many it took (possibly 0).
func (t *throughput) take(ctx context.Context, want int) (int, error) {
	if want <= 0 {
		return 0, nil
	}
	if !t.limited() {
		return want, nil
	}
	got := 0
	err := t.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.SetProviderBucketTxSettings(ctx, fmt.Sprintf("%dms", throughputLockTimeout.Milliseconds())); err != nil {
			return err
		}
		if !t.ensured {
			// A new bucket starts full, like an idle one.
			if err := q.EnsureProviderBucket(ctx, sqlcgen.EnsureProviderBucketParams{Provider: t.provider, Capacity: t.capacity}); err != nil {
				return err
			}
		}
		row, err := q.LockProviderBucket(ctx, t.provider)
		if err != nil {
			return err
		}
		tokens := refillBucket(row.Tokens, row.RefilledAt, row.Now, t.rate, t.capacity)
		got = min(want, int(math.Floor(tokens)))
		return q.SetProviderBucket(ctx, sqlcgen.SetProviderBucketParams{
			Provider: t.provider, Tokens: tokens - float64(got), RefilledAt: row.Now,
		})
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "55P03": // lock_not_available
		return 0, errThroughputBusy
	case err != nil:
		return 0, fmt.Errorf("take provider throughput tokens: %w", err)
	}
	t.ensured = true
	return got, nil
}

// giveBack returns n unused tokens to the bucket (never above its capacity).
func (t *throughput) giveBack(ctx context.Context, n int) error {
	if n <= 0 || !t.limited() {
		return nil
	}
	err := t.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.SetProviderBucketTxSettings(ctx, fmt.Sprintf("%dms", throughputLockTimeout.Milliseconds())); err != nil {
			return err
		}
		return q.ReturnProviderTokens(ctx, sqlcgen.ReturnProviderTokensParams{
			Provider: t.provider, Capacity: t.capacity, Returned: float64(n),
		})
	})
	if err != nil {
		return fmt.Errorf("return provider throughput tokens: %w", err)
	}
	return nil
}

// refillBucket returns the tokens of a bucket that held tokens at last, refilled at rate per second until now and
// capped at capacity. A clock that went backwards adds nothing.
func refillBucket(tokens float64, last, now time.Time, rate, capacity float64) float64 {
	elapsed := max(now.Sub(last).Seconds(), 0)
	return min(capacity, max(tokens, 0)+elapsed*rate)
}

// fairShares divides tokens between demands by max-min fairness: every demand gets an equal share of what is
// left, a demand smaller than its share gets only what it asks for, and the rest is shared among the others.
// Tokens that cannot be divided equally go one each to the demands still unmet, in order starting at index start
// (the dispatcher moves start every cycle, so organizations take turns). The shares never exceed the demands or,
// together, the tokens.
func fairShares(demands []int, tokens, start int) []int {
	shares := make([]int, len(demands))
	n := len(demands)
	if n == 0 || tokens <= 0 {
		return shares
	}
	start = ((start % n) + n) % n
	for tokens > 0 {
		unmet := 0
		for i, d := range demands {
			if shares[i] < d {
				unmet++
			}
		}
		if unmet == 0 {
			return shares
		}
		each := tokens / unmet
		if each == 0 {
			// Fewer tokens than unmet demands: one each, in turn.
			for k := 0; k < n && tokens > 0; k++ {
				i := (start + k) % n
				if shares[i] < demands[i] {
					shares[i]++
					tokens--
				}
			}
			return shares
		}
		for i, d := range demands {
			if give := min(each, d-shares[i]); give > 0 {
				shares[i] += give
				tokens -= give
			}
		}
	}
	return shares
}
