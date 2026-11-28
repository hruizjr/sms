package usage

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Counter retention (G7-22): the current day and the DayCountersKept-1 days before it, and the current
// month and the MonthCountersKept-1 months before it. Usage records are not deleted (G7-13): any counter can
// be recomputed from them.
const (
	DayCountersKept   = 92
	MonthCountersKept = 13
)

// Cleanup bounds, as for the rate-limit buckets (G7-23).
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
const CleanupComponent = "usage_counters"

// CleanupResult is what one cycle deleted.
type CleanupResult struct {
	Counters int64
	Complete bool
}

// RetainedFrom returns the first day and the first month whose counters are kept at now.
func RetainedFrom(now time.Time) (day, month time.Time) {
	return Day(now).AddDate(0, 0, -(DayCountersKept - 1)), Month(now).AddDate(0, -(MonthCountersKept - 1), 0)
}

// Cleanup deletes the counters of periods that are no longer retained, for every organization.
func (s *Service) Cleanup(ctx context.Context) (CleanupResult, error) {
	dayFrom, monthFrom := RetainedFrom(s.now())
	res := CleanupResult{Complete: true}
	tenants := tenancy.NewRepository(s.db.Pool())
	var after tenancy.ID
	for {
		page, err := tenants.List(ctx, after, tenancy.MaxPageSize)
		if err != nil {
			res.Complete = false
			return res, fmt.Errorf("list tenants: %w", err)
		}
		for _, t := range page {
			n, complete, err := s.cleanupTenant(ctx, t.ID, dayFrom, monthFrom)
			res.Counters += n
			res.Complete = res.Complete && complete
			if err != nil {
				res.Complete = false
				return res, fmt.Errorf("clean up usage counters of tenant %s: %w", t.ID, err)
			}
		}
		if len(page) < tenancy.MaxPageSize {
			return res, nil
		}
		after = page[len(page)-1].ID
	}
}

func (s *Service) cleanupTenant(ctx context.Context, tenantID tenancy.ID, dayFrom, monthFrom time.Time) (deleted int64, complete bool, err error) {
	for range s.batches {
		var n int64
		bctx, cancel := context.WithTimeout(ctx, cleanupBatchTimeout)
		err := s.db.InTenantTx(bctx, tenantID, func(tx pgx.Tx) error {
			var err error
			n, err = sqlcgen.New(tx).DeleteExpiredUsageCounters(bctx, sqlcgen.DeleteExpiredUsageCountersParams{
				TenantID: pgtype.UUID{Bytes: tenantID, Valid: true}, DayBefore: pgDate(dayFrom), MonthBefore: pgDate(monthFrom), BatchSize: s.batch,
			})
			return err
		})
		cancel()
		if err != nil {
			return deleted, false, err
		}
		deleted += n
		if n < int64(s.batch) {
			return deleted, true, nil
		}
	}
	return deleted, false, nil
}

// Run deletes expired counters at once and then every CleanupInterval until ctx ends, reporting every cycle
// to the metrics and the log. A failed cycle is retried at the next interval; enforcement never depends on
// it (an acceptance only uses the current day and month).
func (s *Service) Run(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(CleanupInterval)
	defer ticker.Stop()
	for {
		start := time.Now()
		cctx, cancel := context.WithTimeout(ctx, cleanupCycleTimeout)
		res, err := s.Cleanup(cctx)
		cancel()
		if err != nil && ctx.Err() != nil {
			return // shutting down: not a cleanup failure
		}
		if s.metrics != nil {
			s.metrics.ObserveAPILimitCleanup(CleanupComponent, err == nil, res.Complete, time.Since(start), map[string]int64{"usage_counters": res.Counters})
		}
		attrs := []any{slog.Int64("counters_deleted", res.Counters), slog.Bool("complete", res.Complete), slog.Duration("duration", time.Since(start))}
		switch {
		case err != nil:
			logger.Error("usage counter cleanup failed", append(attrs, slog.String("error", err.Error()))...)
		case !res.Complete:
			logger.Warn("usage counter cleanup stopped at its work bound; rows remain", attrs...)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
