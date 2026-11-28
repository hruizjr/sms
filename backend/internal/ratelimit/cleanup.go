package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Cleanup bounds (G7-23). Run starts a cycle at once and then every CleanupInterval; per organization, a
// cycle deletes at most CleanupMaxBatches batches of CleanupBatchSize rows from each table, each batch its
// own transaction bounded by cleanupBatchTimeout, and the whole cycle is bounded by cleanupCycleTimeout.
const (
	CleanupInterval     = 5 * time.Minute
	CleanupBatchSize    = 1000
	CleanupMaxBatches   = 50
	cleanupBatchTimeout = 10 * time.Second
	cleanupCycleTimeout = time.Minute
)

// CleanupMetrics receives the result of every cleanup cycle (implemented by observability.Metrics).
type CleanupMetrics interface {
	ObserveAPILimitCleanup(component string, succeeded, complete bool, duration time.Duration, deleted map[string]int64)
}

// CleanupComponent is the metrics component of this cleanup.
const CleanupComponent = "rate_limit_buckets"

// CleanupResult is what one cycle deleted.
type CleanupResult struct {
	OrganizationBuckets int64
	APIKeyBuckets       int64
	// Complete is false when a table of some organization still had rows to delete when the cycle stopped
	// at its bound (or failed).
	Complete bool
}

// Cleanup runs one cleanup cycle over every organization.
func (l *Limiter) Cleanup(ctx context.Context) (CleanupResult, error) {
	now := l.now()
	res := CleanupResult{Complete: true}
	tenants := tenancy.NewRepository(l.db.Pool())
	var after tenancy.ID
	for {
		page, err := tenants.List(ctx, after, tenancy.MaxPageSize)
		if err != nil {
			res.Complete = false
			return res, fmt.Errorf("list tenants: %w", err)
		}
		for _, t := range page {
			org, keys, complete, err := l.cleanupTenant(ctx, t.ID, now)
			res.OrganizationBuckets += org
			res.APIKeyBuckets += keys
			res.Complete = res.Complete && complete
			if err != nil {
				res.Complete = false
				return res, fmt.Errorf("clean up rate-limit buckets of tenant %s: %w", t.ID, err)
			}
		}
		if len(page) < tenancy.MaxPageSize {
			return res, nil
		}
		after = page[len(page)-1].ID
	}
}

func (l *Limiter) cleanupTenant(ctx context.Context, tenantID tenancy.ID, now time.Time) (org, keys int64, complete bool, err error) {
	tid := pgtype.UUID{Bytes: tenantID, Valid: true}
	org, orgComplete, orgErr := l.deleteBatches(ctx, tenantID, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteFullOrganizationRateBuckets(ctx, sqlcgen.DeleteFullOrganizationRateBucketsParams{TenantID: tid, Now: now, BatchSize: l.batch})
	})
	keys, keysComplete, keysErr := l.deleteBatches(ctx, tenantID, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteIdleAPIKeyRateBuckets(ctx, sqlcgen.DeleteIdleAPIKeyRateBucketsParams{TenantID: tid, Now: now, BatchSize: l.batch})
	})
	return org, keys, orgComplete && keysComplete, errors.Join(orgErr, keysErr)
}

// deleteBatches runs batch (one bounded DELETE, in its own tenant transaction) until a batch deletes fewer
// rows than the batch size, or the bound is reached (complete false).
func (l *Limiter) deleteBatches(ctx context.Context, tenantID tenancy.ID, batch func(context.Context, *sqlcgen.Queries) (int64, error)) (deleted int64, complete bool, err error) {
	for range l.batches {
		var n int64
		bctx, cancel := context.WithTimeout(ctx, cleanupBatchTimeout)
		err := l.db.InTenantTx(bctx, tenantID, func(tx pgx.Tx) error {
			var err error
			n, err = batch(bctx, sqlcgen.New(tx))
			return err
		})
		cancel()
		if err != nil {
			return deleted, false, err
		}
		deleted += n
		if n < int64(l.batch) {
			return deleted, true, nil
		}
	}
	return deleted, false, nil
}

// Run deletes idle buckets at once and then every CleanupInterval until ctx ends, reporting every cycle to
// the metrics and the log. A failed cycle is retried at the next interval; correctness never depends on it.
func (l *Limiter) Run(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(CleanupInterval)
	defer ticker.Stop()
	for {
		start := time.Now()
		cctx, cancel := context.WithTimeout(ctx, cleanupCycleTimeout)
		res, err := l.Cleanup(cctx)
		cancel()
		if err != nil && ctx.Err() != nil {
			return // shutting down: not a cleanup failure
		}
		if l.metrics != nil {
			l.metrics.ObserveAPILimitCleanup(CleanupComponent, err == nil, res.Complete, time.Since(start), map[string]int64{
				"organization_rate_buckets": res.OrganizationBuckets, "api_key_rate_buckets": res.APIKeyBuckets,
			})
		}
		attrs := []any{
			slog.Int64("organization_buckets_deleted", res.OrganizationBuckets), slog.Int64("api_key_buckets_deleted", res.APIKeyBuckets),
			slog.Bool("complete", res.Complete), slog.Duration("duration", time.Since(start)),
		}
		switch {
		case err != nil:
			logger.Error("rate-limit bucket cleanup failed", append(attrs, slog.String("error", err.Error()))...)
		case !res.Complete:
			logger.Warn("rate-limit bucket cleanup stopped at its work bound; rows remain", attrs...)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
