package messaging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/messaging/provider"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

// DispatcherConfig configures the Dispatcher. The defaults (config package) are engineering values
// for local development, not telco terms: real limits come from provider agreements (AGENTS.md
// §11.4).
type DispatcherConfig struct {
	// PollInterval is the pause between dispatch cycles.
	PollInterval time.Duration
	// BatchSize is the maximum number of jobs, receipts or sweeps handled per tenant and cycle.
	BatchSize int
	// Concurrency bounds the submissions in flight in this process.
	Concurrency int
	// SubmitTimeout bounds one provider hand-off.
	SubmitTimeout time.Duration
	// Lease is how long a claimed job is reserved for this dispatcher. It must exceed
	// SubmitTimeout. An attempt still in progress after Lease is considered abandoned (a crashed
	// dispatcher) and becomes uncertain.
	Lease time.Duration
	// MaxAttempts bounds the hand-off attempts after definite "not sent" outcomes.
	MaxAttempts int
	// RetryBaseDelay and RetryMaxDelay shape the exponential backoff (with jitter) between attempts.
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
	// MaxMessageAge: a message not yet handed to the provider this long after acceptance fails
	// with expired_before_submission instead of being sent late.
	MaxMessageAge time.Duration
	// ReportWindow is the configured provider's reporting window: a submitted message without a
	// final report after it becomes unknown. Zero disables the transition (there is no universal
	// default; messaging reliability §5.3).
	ReportWindow time.Duration
	// MaxRate is the most hand-offs to the provider per second, shared by every dispatcher (decision log §32,
	// G14-2); 0 means no limit. RateBurst is the bucket's capacity (0 means one second's worth).
	MaxRate   float64
	RateBurst int
}

// Dispatcher hands queued messages to the provider and applies submission results and receipts.
// Several dispatchers may run against one database: jobs are claimed with SKIP LOCKED and a lease.
type Dispatcher struct {
	db       *database.DB
	provider provider.Provider
	cfg      DispatcherConfig
	logger   *slog.Logger
	// jitter returns a factor in [0.5, 1) applied to backoff delays; replaceable in tests.
	jitter func() float64
	// blastChunk and blastChunks bound blast expansion (BlastChunkSize, BlastChunksPerCycle); replaceable in
	// tests.
	blastChunk, blastChunks int
	// sweepBatch and sweepBatches bound the sender ID steps (SenderIDSweepBatch, SenderIDSweepBatches); replaceable
	// in tests.
	sweepBatch, sweepBatches int
	// beforeSenderIDLock and afterSenderIDLock run inside the attempt-start transaction just before and just after
	// the sender ID is locked. They are nil except in tests that interleave a sender ID change with the boundary
	// deterministically (messaging reliability PS-9, PS-14).
	beforeSenderIDLock, afterSenderIDLock func()
	// rate is the provider's shared throughput limit (G14-2); turn rotates fair-share remainders (G14-3). Both
	// are used only by the goroutine that runs the cycles.
	rate *throughput
	turn int
}

// NewDispatcher returns a Dispatcher.
func NewDispatcher(db *database.DB, p provider.Provider, cfg DispatcherConfig, logger *slog.Logger) (*Dispatcher, error) {
	if cfg.Lease <= cfg.SubmitTimeout {
		return nil, fmt.Errorf("dispatcher lease (%s) must exceed the submission timeout (%s)", cfg.Lease, cfg.SubmitTimeout)
	}
	if cfg.BatchSize < 1 || cfg.Concurrency < 1 || cfg.MaxAttempts < 1 {
		return nil, errors.New("dispatcher batch size, concurrency and max attempts must be positive")
	}
	if cfg.MaxRate < 0 || math.IsNaN(cfg.MaxRate) || math.IsInf(cfg.MaxRate, 0) || cfg.RateBurst < 0 {
		return nil, errors.New("dispatcher max rate and rate burst must not be negative")
	}
	capacity := float64(cfg.RateBurst)
	if cfg.MaxRate > 0 && cfg.RateBurst == 0 {
		capacity = max(1, math.Ceil(cfg.MaxRate))
	}
	return &Dispatcher{db: db, provider: p, cfg: cfg, logger: logger, jitter: func() float64 {
		return 0.5 + rand.Float64()/2 //nolint:gosec // G404: backoff jitter, not security
	}, blastChunk: BlastChunkSize, blastChunks: BlastChunksPerCycle, sweepBatch: SenderIDSweepBatch, sweepBatches: SenderIDSweepBatches,
		rate: &throughput{db: db, provider: p.ID(), rate: cfg.MaxRate, capacity: capacity}}, nil
}

// Run receives the provider's receipts and runs dispatch cycles until ctx is done. It owns the
// receipt goroutine and waits for it before returning.
func (d *Dispatcher) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	receiptErr := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				receiptErr <- fmt.Errorf("provider receipt loop panicked: %v", r)
			}
		}()
		receiptErr <- d.provider.Run(ctx, &InboxSink{db: d.db})
	}()
	defer func() {
		cancel()
		wg.Wait()
	}()

	ticker := time.NewTicker(d.cfg.PollInterval)
	defer ticker.Stop()
	for {
		if _, err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
			d.logger.ErrorContext(ctx, "dispatch cycle failed", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-receiptErr:
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("provider receipts: %w", err)
		case <-ticker.C:
		}
	}
}

// CycleStats counts what one cycle did. Held counts due messages that the throughput limit left waiting;
// Released counts held jobs whose sender ID hold ended or whose message expired (R6); Finalized counts queued
// messages of revoked sender IDs that were rejected (TD-5).
type CycleStats struct {
	Recovered, Expanded, Dispatched, Receipts, Overdue, Held, Released, Finalized int
}

// RunOnce runs one cycle over every tenant (decision log §32, G14-4):
//
//  1. per tenant: recover abandoned attempts, create the messages of accepted blasts (a bounded number of
//     chunks), reject the queued messages of revoked sender IDs and release held jobs (bounded batches), and, for
//     active tenants, count the due jobs (at most BatchSize);
//  2. take up to the total demand from the provider's throughput bucket and divide it fairly (fairShares);
//  3. per tenant: claim its share of due jobs, singles first, and return unused tokens;
//  4. hand the claimed messages of all tenants to the provider interleaved, through one pool of Concurrency
//     workers;
//  5. per tenant: apply correlated receipts and move overdue submitted messages to unknown.
//
// Each tenant is processed in its own transaction-local context; nothing crosses tenants.
func (d *Dispatcher) RunOnce(ctx context.Context) (CycleStats, error) {
	var stats CycleStats
	tenants, err := d.allTenants(ctx)
	if err != nil {
		return stats, err
	}
	var waiting []tenantDemand
	for _, t := range tenants {
		due, err := d.prepareTenant(ctx, t, &stats)
		if err != nil {
			return stats, fmt.Errorf("tenant %s: %w", t.ID, err)
		}
		if due > 0 {
			waiting = append(waiting, tenantDemand{id: t.ID, due: due})
		}
	}
	if len(waiting) > 0 {
		n, err := d.dispatchFair(ctx, waiting, &stats)
		stats.Dispatched += n
		if err != nil {
			return stats, fmt.Errorf("dispatch: %w", err)
		}
	}
	for _, t := range tenants {
		if err := d.finishTenant(ctx, t, &stats); err != nil {
			return stats, fmt.Errorf("tenant %s: %w", t.ID, err)
		}
	}
	return stats, nil
}

func (d *Dispatcher) allTenants(ctx context.Context) ([]tenancy.Tenant, error) {
	repo := tenancy.NewRepository(d.db.Pool())
	var all []tenancy.Tenant
	var after tenancy.ID
	for {
		page, err := repo.List(ctx, after, tenancy.MaxPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < tenancy.MaxPageSize {
			return all, nil
		}
		after = page[len(page)-1].ID
	}
}

// tenantDemand is an active tenant's number of due jobs in this cycle (at most BatchSize).
type tenantDemand struct {
	id  tenancy.ID
	due int
}

// prepareTenant runs phase 1 for one tenant and returns its demand (0 for a tenant that is not active).
func (d *Dispatcher) prepareTenant(ctx context.Context, t tenancy.Tenant, stats *CycleStats) (int, error) {
	n, err := d.recoverAbandoned(ctx, t.ID)
	stats.Recovered += n
	if err != nil {
		return 0, fmt.Errorf("recover abandoned attempts: %w", err)
	}
	// A blast's messages are created whatever the tenant's status: they then wait in the queue like any other.
	// An expansion failure is logged and does not stop this tenant's dispatch: messages already created keep
	// moving, and the next cycle retries the chunk.
	n, err = d.expandBlasts(ctx, t.ID)
	stats.Expanded += n
	if err != nil && ctx.Err() == nil {
		d.logger.ErrorContext(ctx, "blast expansion failed", slog.String("tenant_id", t.ID.String()), slog.String("error", err.Error()))
	}
	// The sender ID steps: a revocation's queued messages are rejected and held jobs whose hold ended are
	// released, before the due count, so released jobs compete in this cycle.
	n, err = d.finalizeRevoked(ctx, t.ID)
	stats.Finalized += n
	if err != nil {
		return 0, fmt.Errorf("finalize revoked sender IDs: %w", err)
	}
	n, err = d.releaseHeld(ctx, t.ID)
	stats.Released += n
	if err != nil {
		return 0, fmt.Errorf("release held jobs: %w", err)
	}
	// Messages of a pending or suspended tenant stay queued; they are not failed.
	if t.Status != tenancy.StatusActive {
		return 0, nil
	}
	var due int32
	err = d.db.InTenantTx(ctx, t.ID, func(tx pgx.Tx) error {
		var err error
		due, err = sqlcgen.New(tx).CountDueDispatchJobs(ctx, sqlcgen.CountDueDispatchJobsParams{
			TenantID: pgUUID(t.ID), UpTo: int32(d.cfg.BatchSize), //nolint:gosec // G115: small configured value
		})
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("count due jobs: %w", err)
	}
	return int(due), nil
}

// finishTenant runs phase 5 for one tenant.
func (d *Dispatcher) finishTenant(ctx context.Context, t tenancy.Tenant, stats *CycleStats) error {
	n, err := d.applyReceipts(ctx, t.ID)
	stats.Receipts += n
	if err != nil {
		return fmt.Errorf("apply receipts: %w", err)
	}
	n, err = d.markOverdue(ctx, t.ID)
	stats.Overdue += n
	if err != nil {
		return fmt.Errorf("mark overdue: %w", err)
	}
	return nil
}

// dispatchFair runs phases 2 to 4: it takes tokens for the total demand, divides them fairly, claims each
// tenant's share and hands the claimed messages off interleaved. It returns the number of jobs claimed.
func (d *Dispatcher) dispatchFair(ctx context.Context, waiting []tenantDemand, stats *CycleStats) (int, error) {
	demands := make([]int, len(waiting))
	total := 0
	for i, w := range waiting {
		demands[i] = w.due
		total += w.due
	}
	tokens, err := d.rate.take(ctx, total)
	if errors.Is(err, errThroughputBusy) {
		// Another dispatcher holds the bucket; nothing is sent this cycle (the messages wait).
		d.logger.WarnContext(ctx, "provider throughput bucket busy; skipping dispatch this cycle")
		stats.Held += total
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	stats.Held += total - tokens
	shares := fairShares(demands, tokens, d.turn)
	d.turn++

	claimed := make([][]pgtype.UUID, len(waiting))
	used := 0
	var claimErr error
	for i, w := range waiting {
		if shares[i] == 0 {
			continue
		}
		ids, err := d.claim(ctx, w.id, shares[i])
		if err != nil {
			claimErr = fmt.Errorf("claim jobs of tenant %s: %w", w.id, err)
			break
		}
		claimed[i] = ids
		used += len(ids)
	}
	// Tokens for jobs that another dispatcher claimed first (or that were not claimed after an error) are
	// returned before the hand-off, and the tokens of claimed jobs that started no attempt (held, rejected,
	// expired or opted out at the boundary) after it: tokens are counted per hand-off (R6). A failure to return
	// them only under-uses the rate.
	d.giveBack(ctx, tokens-used)
	started, dispatchErr := d.handOff(ctx, interleave(waiting, claimed))
	d.giveBack(ctx, used-started)
	return used, errors.Join(claimErr, dispatchErr)
}

func (d *Dispatcher) giveBack(ctx context.Context, unused int) {
	if unused <= 0 {
		return
	}
	if err := d.rate.giveBack(ctx, unused); err != nil && ctx.Err() == nil {
		d.logger.WarnContext(ctx, "could not return unused throughput tokens", slog.Int("tokens", unused), slog.String("error", err.Error()))
	}
}

// claim claims up to limit due jobs of the tenant with a lease, single messages first.
func (d *Dispatcher) claim(ctx context.Context, tenantID tenancy.ID, limit int) ([]pgtype.UUID, error) {
	var ids []pgtype.UUID
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		ids, err = sqlcgen.New(tx).ClaimDispatchJobs(ctx, sqlcgen.ClaimDispatchJobsParams{
			TenantID: pgUUID(tenantID), BatchSize: int32(limit), LeaseSeconds: d.cfg.Lease.Seconds(), //nolint:gosec // G115: at most BatchSize
		})
		return err
	})
	return ids, err
}

// handOffJob is one claimed message to hand to the provider.
type handOffJob struct {
	tenantID tenancy.ID
	id       MessageID
}

// interleave orders the claimed jobs one from each tenant in turn, so no tenant's batch waits behind another's.
func interleave(waiting []tenantDemand, claimed [][]pgtype.UUID) []handOffJob {
	var jobs []handOffJob
	for k := 0; ; k++ {
		added := false
		for i, ids := range claimed {
			if k < len(ids) {
				jobs = append(jobs, handOffJob{tenantID: waiting[i].id, id: MessageID(ids[k].Bytes)})
				added = true
			}
		}
		if !added {
			return jobs
		}
	}
}

// handOff hands the jobs to the provider in order with at most Concurrency in flight, waits for all of them, and
// returns how many started an attempt (the hand-offs that used a throughput token, R6).
func (d *Dispatcher) handOff(ctx context.Context, jobs []handOffJob) (int, error) {
	sem := make(chan struct{}, d.cfg.Concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	started := 0
	for _, j := range jobs {
		sem <- struct{}{}
		wg.Add(1)
		go func(j handOffJob) {
			defer wg.Done()
			defer func() { <-sem }()
			ok, err := d.dispatchOne(ctx, j.tenantID, j.id)
			mu.Lock()
			defer mu.Unlock()
			if ok {
				started++
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}(j)
	}
	wg.Wait()
	return started, firstErr
}

// attemptStart is what the first transaction of a dispatch hands to the provider call.
type attemptStart struct {
	attemptID pgtype.UUID
	number    int
	sub       provider.Submission
}

// dispatchOne hands one message to the provider:
//
//  1. transaction: lock the message; if it is still queued, record a new attempt (in_progress) and
//     move it to submitting. A message in any other state is not submitted again.
//  2. call the provider (outside any transaction) with SubmitTimeout;
//  3. transaction: record the classified outcome on the attempt, transition the message, and
//     complete or reschedule the job.
//
// A crash between 1 and 3 leaves the attempt in progress; recoverAbandoned then marks it uncertain. It reports
// whether an attempt started.
func (d *Dispatcher) dispatchOne(ctx context.Context, tenantID tenancy.ID, id MessageID) (bool, error) {
	start, err := d.startAttempt(ctx, tenantID, id)
	if err != nil || start == nil {
		return false, err
	}
	submitCtx, cancel := context.WithTimeout(ctx, d.cfg.SubmitTimeout)
	result := d.safeSubmit(submitCtx, start.sub)
	cancel()
	return true, d.finishAttempt(ctx, tenantID, id, start, result)
}

func (d *Dispatcher) safeSubmit(ctx context.Context, sub provider.Submission) (result provider.SubmitResult) {
	defer func() {
		if r := recover(); r != nil {
			// The adapter may have transmitted the message before it failed.
			result = provider.SubmitResult{Outcome: provider.OutcomeUncertain}
		}
	}()
	return d.provider.Submit(ctx, sub)
}

func (d *Dispatcher) startAttempt(ctx context.Context, tenantID tenancy.ID, id MessageID) (*attemptStart, error) {
	var start *attemptStart
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid, mid := pgUUID(tenantID), pgUUID(id)
		m, err := q.LockMessageForDispatch(ctx, sqlcgen.LockMessageForDispatchParams{TenantID: tid, ID: mid})
		if err != nil {
			return err
		}
		switch State(m.Status) {
		case StateQueued:
		case StateSubmitting:
			// Another dispatcher is handing it over, or crashed doing so (recoverAbandoned handles
			// that). Leave the job to the lease.
			return nil
		default:
			// Already handed over or final: nothing left to do for this job.
			return q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: mid})
		}
		// The sender ID boundary (closure specification §1, G8-73, R2): the projection is locked after the message,
		// then one database-clock instant T decides, in a later statement.
		if d.beforeSenderIDLock != nil {
			d.beforeSenderIDLock()
		}
		sender, err := q.LockSenderIDForDispatch(ctx, sqlcgen.LockSenderIDForDispatchParams{TenantID: tid, SenderID: m.SenderID})
		missing := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !missing {
			return err
		}
		if d.afterSenderIDLock != nil {
			d.afterSenderIDLock()
		}
		instant, err := q.SenderIDBoundaryInstant(ctx, sqlcgen.SenderIDBoundaryInstantParams{TenantID: tid, SenderID: m.SenderID})
		if err != nil {
			return err
		}
		expired := d.cfg.MaxMessageAge > 0 && instant.Now.Sub(m.AcceptedAt) > d.cfg.MaxMessageAge
		switch {
		case missing || sender.Status == "revoked" || sender.ApprovalGeneration != m.SenderIDGeneration:
			// The approval the message was accepted under has ended (TD-5): rejected, its reservation released and
			// its status callback sent through transition (R3, R4).
			if err := transition(ctx, q, tid, mid, StateQueued, StateRejected, reasonPtr(ReasonPolicyViolation), "dispatcher", pgtype.UUID{}, pgtype.UUID{}, nil); err != nil {
				return err
			}
			return q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: mid})
		case sender.Status == "suspended" || instant.PastAuthorization:
			if expired {
				break // fails below
			}
			// Held (R6): no status change, no callback, the reservation kept (R3, R4); released when the sender ID is
			// approved and authorized again, or when the message expires.
			var expiresAt *time.Time
			if d.cfg.MaxMessageAge > 0 {
				at := m.AcceptedAt.Add(d.cfg.MaxMessageAge)
				expiresAt = &at
			}
			return q.HoldDispatchJob(ctx, sqlcgen.HoldDispatchJobParams{
				SenderID: m.SenderID, SenderIDGeneration: m.SenderIDGeneration, ExpiresAt: expiresAt, TenantID: tid, MessageID: mid,
			})
		}
		if expired {
			if err := transition(ctx, q, tid, mid, StateQueued, StateFailed, reasonPtr(ReasonExpiredBeforeSubmission), "dispatcher", pgtype.UUID{}, pgtype.UUID{}, nil); err != nil {
				return err
			}
			return q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: mid})
		}
		// The opt-out lists, again just before the hand-off (G11-1): a number opted out after acceptance (for
		// example during a long blast, or before a retry) is not sent.
		optedOut, err := q.IsOptedOut(ctx, sqlcgen.IsOptedOutParams{TenantID: tid, PhoneNumber: m.Destination})
		if err != nil {
			return err
		}
		if optedOut {
			if err := transition(ctx, q, tid, mid, StateQueued, StateRejected, reasonPtr(ReasonRecipientOptedOut), "dispatcher", pgtype.UUID{}, pgtype.UUID{}, nil); err != nil {
				return err
			}
			d.logger.InfoContext(ctx, "recipient opted out; message not sent",
				slog.String("tenant_id", tenantID.String()), slog.String("message_id", id.String()))
			return q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: mid})
		}
		number := int(m.Attempts) + 1
		attemptID, err := q.StartSubmissionAttempt(ctx, sqlcgen.StartSubmissionAttemptParams{
			TenantID: tid, MessageID: mid, AttemptNumber: int32(number), ProviderID: d.provider.ID(), //nolint:gosec // G115: bounded by MaxAttempts
		})
		if err != nil {
			return err
		}
		providerID := d.provider.ID()
		if err := transition(ctx, q, tid, mid, StateQueued, StateSubmitting, nil, "dispatcher", attemptID, pgtype.UUID{}, &providerID); err != nil {
			return err
		}
		start = &attemptStart{attemptID: attemptID, number: number, sub: provider.Submission{
			AttemptID: attemptID.String(), Destination: m.Destination, SenderID: m.SenderID, Body: m.Body,
			Encoding: m.Encoding, SegmentCount: int(m.SegmentCount),
		}}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("start attempt for %s: %w", id, err)
	}
	return start, nil
}

func (d *Dispatcher) finishAttempt(ctx context.Context, tenantID tenancy.ID, id MessageID, start *attemptStart, result provider.SubmitResult) error {
	attemptState, to, reason := "uncertain", StateSubmitUncertain, reasonPtr(ReasonSubmissionOutcomeUnknown)
	var ref *string
	reschedule := false
	switch result.Outcome {
	case provider.OutcomeAccepted:
		if result.ProviderMessageRef != "" {
			r := result.ProviderMessageRef
			attemptState, to, reason, ref = "accepted", StateSubmitted, nil, &r
		}
		// An acceptance without a reference cannot be correlated: treat it as uncertain.
	case provider.OutcomeRejected:
		attemptState, to, reason = "rejected", StateRejected, reasonPtr(ReasonProviderRejected)
	case provider.OutcomeNotSent:
		switch {
		case !result.Retryable:
			attemptState, to, reason = "not_sent_permanent", StateFailed, reasonPtr(ReasonPermanentSubmissionError)
		case start.number >= d.cfg.MaxAttempts:
			attemptState, to, reason = "not_sent_retryable", StateFailed, reasonPtr(ReasonRetriesExhausted)
		default:
			attemptState, to, reason, reschedule = "not_sent_retryable", StateQueued, nil, true
		}
	}
	var code *string
	if result.ProviderCode != "" {
		code = &result.ProviderCode
	}

	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid, mid := pgUUID(tenantID), pgUUID(id)
		n, err := q.FinishSubmissionAttempt(ctx, sqlcgen.FinishSubmissionAttemptParams{
			TenantID: tid, ID: start.attemptID, State: attemptState, ProviderMessageRef: ref, ProviderResultCode: code,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			// Recovery already marked this attempt uncertain (the result came after the lease).
			// The message stays uncertain; it is not changed here.
			d.logger.WarnContext(ctx, "submission result arrived after the attempt was recovered as uncertain",
				slog.String("tenant_id", tenantID.String()), slog.String("message_id", id.String()),
				slog.String("outcome", result.Outcome.String()))
			return nil
		}
		if err := transition(ctx, q, tid, mid, StateSubmitting, to, reason, "dispatcher", start.attemptID, pgtype.UUID{}, nil); err != nil {
			return err
		}
		if reschedule {
			return q.RescheduleDispatchJob(ctx, sqlcgen.RescheduleDispatchJobParams{
				TenantID: tid, MessageID: mid, DelaySeconds: d.backoff(start.number).Seconds(),
			})
		}
		return q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: mid})
	})
	if err != nil {
		// The attempt stays in progress and becomes uncertain after the lease: it is never resent.
		return fmt.Errorf("record outcome for %s: %w", id, err)
	}
	d.logger.InfoContext(ctx, "submission attempt finished",
		slog.String("tenant_id", tenantID.String()), slog.String("message_id", id.String()),
		slog.Int("attempt", start.number), slog.String("provider", d.provider.ID()),
		slog.String("outcome", result.Outcome.String()), slog.String("state", string(to)))
	return nil
}

// backoff returns the delay before attempt number+1.
func (d *Dispatcher) backoff(number int) time.Duration {
	delay := d.cfg.RetryBaseDelay
	for i := 1; i < number && delay < d.cfg.RetryMaxDelay; i++ {
		delay *= 2
	}
	delay = min(delay, d.cfg.RetryMaxDelay)
	return time.Duration(float64(delay) * d.jitter())
}

// recoverAbandoned marks attempts that are still in progress after the lease as uncertain, and
// their messages submit_uncertain (messaging reliability §4, requirement 2). They are never
// resubmitted.
func (d *Dispatcher) recoverAbandoned(ctx context.Context, tenantID tenancy.ID) (int, error) {
	count := 0
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		rows, err := q.ClaimStaleAttempts(ctx, sqlcgen.ClaimStaleAttemptsParams{
			TenantID: tid, StaleAfterSeconds: d.cfg.Lease.Seconds(), BatchSize: int32(d.cfg.BatchSize), //nolint:gosec // G115: small configured value
		})
		if err != nil {
			return err
		}
		for _, a := range rows {
			if _, err := q.FinishSubmissionAttempt(ctx, sqlcgen.FinishSubmissionAttemptParams{TenantID: tid, ID: a.ID, State: "uncertain"}); err != nil {
				return err
			}
			if err := transition(ctx, q, tid, a.MessageID, StateSubmitting, StateSubmitUncertain, reasonPtr(ReasonSubmissionOutcomeUnknown), "recovery", a.ID, pgtype.UUID{}, nil); err != nil {
				return err
			}
			if err := q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: a.MessageID}); err != nil {
				return err
			}
			d.logger.WarnContext(ctx, "abandoned submission attempt marked uncertain; it will not be resent",
				slog.String("tenant_id", tenantID.String()), slog.String("message_id", MessageID(a.MessageID.Bytes).String()))
			count++
		}
		return nil
	})
	return count, err
}

// markOverdue moves submitted messages without a final report within the reporting window to
// unknown (not proof of non-delivery; a late report can still change it).
func (d *Dispatcher) markOverdue(ctx context.Context, tenantID tenancy.ID) (int, error) {
	if d.cfg.ReportWindow <= 0 {
		return 0, nil
	}
	count := 0
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		providerID := d.provider.ID()
		ids, err := q.ClaimOverdueSubmitted(ctx, sqlcgen.ClaimOverdueSubmittedParams{
			TenantID: tid, ProviderID: &providerID, WindowSeconds: d.cfg.ReportWindow.Seconds(), BatchSize: int32(d.cfg.BatchSize), //nolint:gosec // G115: small configured value
		})
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := transition(ctx, q, tid, id, StateSubmitted, StateUnknown, reasonPtr(ReasonNoFinalReportReceived), "sweeper", pgtype.UUID{}, pgtype.UUID{}, nil); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}

// errStateChanged means the message was no longer in the expected state.
var errStateChanged = errors.New("message state changed concurrently")

// transition validates and applies one state change and records it in the status history.
func transition(ctx context.Context, q *sqlcgen.Queries, tid, mid pgtype.UUID, from, to State, reason *Reason,
	source string, attemptID, receiptID pgtype.UUID, providerID *string,
) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("transition %s -> %s is not allowed", from, to)
	}
	var reasonText *string
	if reason != nil {
		s := string(*reason)
		reasonText = &s
	}
	n, err := q.TransitionMessage(ctx, sqlcgen.TransitionMessageParams{
		TenantID: tid, ID: mid, FromStatus: string(from), ToStatus: string(to), StatusReason: reasonText, ProviderID: providerID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return errStateChanged
	}
	fromText := string(from)
	if err := q.InsertStatusHistory(ctx, sqlcgen.InsertStatusHistoryParams{
		TenantID: tid, MessageID: mid, FromStatus: &fromText, ToStatus: string(to), StatusReason: reasonText,
		Source: source, AttemptID: attemptID, ReceiptID: receiptID,
	}); err != nil {
		return err
	}
	// The message's reservation is charged once the provider has accepted it and released when it ends before
	// that (G13-4), in this transaction; a message still uncertain stays reserved. Settle changes nothing for a
	// message already settled or without a reservation.
	if outcome, ok := settlement(to); ok {
		if err := billing.Settle(ctx, q, tid.Bytes, mid.Bytes, outcome); err != nil {
			return err
		}
	}
	// A change the customer can see is announced to the organization's callback endpoints, in this transaction
	// (G12-2). Internal changes that keep the customer-visible status (queued <-> submitting) are not.
	if from.Status() == to.Status() {
		return nil
	}
	return webhook.RecordStatusChange(ctx, q, tid, mid, string(to.Status()), reasonText)
}

// settlement is what reaching state to means for the message's reservation (G13-4): submitted, or a final outcome
// that the provider reported, means the provider accepted the message (charged); rejected or failed, which only
// happen before provider acceptance, release it. Other states leave it reserved.
func settlement(to State) (billing.Outcome, bool) {
	switch to {
	case StateSubmitted, StateDelivered, StateUndelivered, StateUnknown:
		return billing.Charged, true
	case StateRejected, StateFailed:
		return billing.Released, true
	default:
		return "", false
	}
}

func reasonPtr(r Reason) *Reason { return &r }
