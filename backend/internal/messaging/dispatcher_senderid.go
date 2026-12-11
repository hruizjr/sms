package messaging

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// The dispatcher's sender ID steps (Phase 4 Group 8, pull request 8.5a; closure specification §1, §5 TD-5, §10 R6):
// the release and expiry of held jobs, and the finalization of revoked approval generations. Each runs in batches
// of SenderIDSweepBatch, at most SenderIDSweepBatches per step, tenant and cycle, with FOR UPDATE SKIP LOCKED so
// that several dispatchers can run them at once.
const (
	SenderIDSweepBatch   = 1000
	SenderIDSweepBatches = 10
)

// releaseHeld runs the release step and the expiry step for one tenant (R6) and returns how many held jobs it
// released. A released job is due at once (or, for an expired one, at its expiry, which has passed), and the
// boundary decides its message again.
func (d *Dispatcher) releaseHeld(ctx context.Context, tenantID tenancy.ID) (int, error) {
	total := 0
	for _, step := range []func(*sqlcgen.Queries, pgtype.UUID, int32) (int64, error){
		func(q *sqlcgen.Queries, tid pgtype.UUID, n int32) (int64, error) {
			return q.ReleaseHeldDispatchJobs(ctx, sqlcgen.ReleaseHeldDispatchJobsParams{TenantID: tid, BatchSize: n})
		},
		func(q *sqlcgen.Queries, tid pgtype.UUID, n int32) (int64, error) {
			return q.ReleaseExpiredHeldDispatchJobs(ctx, sqlcgen.ReleaseExpiredHeldDispatchJobsParams{TenantID: tid, BatchSize: n})
		},
	} {
		for range d.sweepBatches {
			var released int64
			err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
				var err error
				released, err = step(sqlcgen.New(tx), pgUUID(tenantID), int32(d.sweepBatch)) //nolint:gosec // G115: small configured value
				return err
			})
			if err != nil {
				return total, err
			}
			total += int(released)
			if released < int64(d.sweepBatch) {
				break
			}
		}
	}
	return total, nil
}

// finalizeRevoked rejects the queued messages of the tenant's revoked approval generations (TD-5): queued →
// rejected / policy_violation, with history, the reservation released and the status callback recorded through
// transition (R3, R4), and the job completed. Each batch is one transaction with a sender_id.finalize event in the
// organization's audit log that counts the messages (G8-71 as amended). When a generation has no queued messages
// left, finalized_at records it; that is a progress marker only: messages of the generation created later (a blast
// expanded after the revocation) are rejected at the boundary.
func (d *Dispatcher) finalizeRevoked(ctx context.Context, tenantID tenancy.ID) (int, error) {
	var generations []sqlcgen.ListUnfinalizedRevokedGenerationsRow
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		generations, err = sqlcgen.New(tx).ListUnfinalizedRevokedGenerations(ctx, pgUUID(tenantID))
		return err
	})
	if err != nil || len(generations) == 0 {
		return 0, err
	}
	total, batches := 0, 0
	for _, g := range generations {
		for batches < d.sweepBatches {
			batches++
			n, done, err := d.finalizeBatch(ctx, tenantID, g.SenderID, g.ApprovalGeneration)
			total += n
			if err != nil {
				return total, fmt.Errorf("finalize sender ID %q generation %d: %w", g.SenderID, g.ApprovalGeneration, err)
			}
			if n > 0 {
				d.logger.InfoContext(ctx, "revoked sender ID: queued messages rejected",
					slog.String("tenant_id", tenantID.String()), slog.Int("approval_generation", int(g.ApprovalGeneration)),
					slog.Int("messages", n))
			}
			if done || n < d.sweepBatch {
				break // finished, or the rest is locked by another dispatcher's boundary (a later cycle checks again)
			}
		}
		if batches >= d.sweepBatches {
			break
		}
	}
	return total, nil
}

// finalizeBatch rejects one batch and reports whether the generation is finished (and then marks it).
func (d *Dispatcher) finalizeBatch(ctx context.Context, tenantID tenancy.ID, senderID string, generation int32) (int, bool, error) {
	n, done := 0, false
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		n, done = 0, false
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		ids, err := q.LockQueuedMessagesOfGeneration(ctx, sqlcgen.LockQueuedMessagesOfGenerationParams{
			TenantID: tid, SenderID: senderID, SenderIDGeneration: generation, BatchSize: int32(d.sweepBatch), //nolint:gosec // G115: small configured value
		})
		if err != nil {
			return err
		}
		for _, mid := range ids {
			if err := transition(ctx, q, tid, mid, StateQueued, StateRejected, reasonPtr(ReasonPolicyViolation), "dispatcher",
				pgtype.UUID{}, pgtype.UUID{}, nil); err != nil {
				return err
			}
			if err := q.CompleteDispatchJob(ctx, sqlcgen.CompleteDispatchJobParams{TenantID: tid, MessageID: mid}); err != nil {
				return err
			}
		}
		n = len(ids)
		if n > 0 {
			if err := audit.Insert(ctx, tx, tenantID, audit.Event{Action: audit.ActionSenderIDFinalize, Outcome: audit.OutcomeSuccess,
				Actor: audit.System, Details: audit.Details{SenderID: senderID, FinalizedMessages: n}}); err != nil {
				return err
			}
		}
		if n == d.sweepBatch {
			return nil
		}
		// Fewer than a full batch: finished unless queued messages remain that another transaction holds (the
		// boundary rejects those itself; a later cycle checks again).
		remaining, err := q.HasQueuedMessagesOfGeneration(ctx, sqlcgen.HasQueuedMessagesOfGenerationParams{
			TenantID: tid, SenderID: senderID, SenderIDGeneration: generation})
		if err != nil || remaining {
			return err
		}
		if _, err := q.MarkGenerationFinalized(ctx, sqlcgen.MarkGenerationFinalizedParams{
			TenantID: tid, SenderID: senderID, ApprovalGeneration: generation}); err != nil {
			return err
		}
		done = true
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return n, done, nil
}
