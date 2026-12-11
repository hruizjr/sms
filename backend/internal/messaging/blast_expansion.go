package messaging

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Blast expansion bounds (engineering values, G10-8): a chunk creates at most BlastChunkSize messages in one
// transaction, and one dispatch cycle creates at most BlastChunksPerCycle chunks per organization, so a large
// blast never holds a transaction for long and other organizations keep their turn.
const (
	BlastChunkSize      = 1000
	BlastChunksPerCycle = 10
)

// errBlastExpansionStalled reports a chunk that created no message although recipients remained: the blast's
// progress and its recipients disagree (a programmer or data error), so its expansion stops here.
var errBlastExpansionStalled = errors.New("blast expansion created no message")

// expandBlasts creates the messages of tenantID's accepted blasts, one chunk per transaction, oldest blast
// first. Each chunk locks its blast (SKIP LOCKED: a blast another dispatcher is expanding is left to it),
// reads the blast's progress under the lock, creates the messages of the next positions with their bodies,
// dispatch jobs, status history and usage records, links the recipients and advances the progress, all or
// nothing. A crash between chunks loses nothing and creates nothing twice: the next cycle continues after the
// last committed chunk. It returns the number of messages created.
func (d *Dispatcher) expandBlasts(ctx context.Context, tenantID tenancy.ID) (int, error) {
	total := 0
	for range d.blastChunks {
		created, err := d.expandBlastChunk(ctx, tenantID)
		total += created
		if err != nil || created == 0 {
			return total, err
		}
	}
	return total, nil
}

func (d *Dispatcher) expandBlastChunk(ctx context.Context, tenantID tenancy.ID) (int, error) {
	created := 0
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		b, err := q.ClaimExpandingBlast(ctx, tid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // nothing to expand, or every expanding blast is locked by another dispatcher
		}
		if err != nil {
			return err
		}
		first := b.MessagesCreated + 1
		last := min(b.MessagesCreated+int32(d.blastChunk), b.RecipientCount) //nolint:gosec // G115: small configured value
		n, err := q.ExpandBlastChunk(ctx, sqlcgen.ExpandBlastChunkParams{
			TenantID: tid, BlastID: b.ID, FirstPosition: first, LastPosition: last,
			SenderID: b.SenderID, SenderIDGeneration: b.SenderIDGeneration, Encoding: b.Encoding, SegmentCount: b.SegmentCount, AcceptedAt: b.AcceptedAt,
			Body: b.Body, Channel: b.Channel, ApiKeyID: b.ApiKeyID, PortalUserID: b.PortalUserID,
			UsageDate: pgtype.Date{Time: usage.Day(b.AcceptedAt), Valid: true}, IdempotencyReference: b.IdempotencyReference,
			RequestID: b.RequestID,
		})
		if err != nil {
			return err
		}
		if n != last-first+1 {
			return fmt.Errorf("%w: blast %s, positions %d to %d, %d created", errBlastExpansionStalled, BlastID(b.ID.Bytes), first, last, n)
		}
		// The new messages' reservations, from the blast's reservation (G13-4); none for a blast accepted before
		// prepaid credits.
		if _, err := billing.ReserveBlastMessages(ctx, q, tenantID, b.ID.Bytes, first, last); err != nil {
			return err
		}
		if err := q.AdvanceBlastExpansion(ctx, sqlcgen.AdvanceBlastExpansionParams{TenantID: tid, ID: b.ID, Created: n}); err != nil {
			return err
		}
		created = int(n)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("expand blast: %w", err)
	}
	return created, nil
}
