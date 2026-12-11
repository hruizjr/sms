//go:build integration

package messaging

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// SMS blasts (Phase 4 Group 10): whole-blast acceptance and quota reservation, idempotency, expansion into
// ordinary messages in chunks, statuses and tenant isolation. Verified against the simulator only; synthetic
// numbers only.

// numbers returns n distinct synthetic Philippine mobile numbers starting at +639000000000+from.
func numbers(from, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("+6390%08d", from+i)
	}
	return out
}

func (e *env) blastRequest(tenantID tenancy.ID, key string, recipients []string) BlastRequest {
	e.t.Helper()
	ref := "campaign-1"
	return BlastRequest{SenderID: e.senderOf(tenantID), Body: "Store sale this weekend.", ClientReference: &ref, Recipients: recipients,
		IdempotencyKey: key, Origin: usage.Origin{Channel: usage.ChannelAPI, APIKeyID: e.keys[tenantID], RequestID: "req-blast-1"}}
}

// blastCounts returns, as the superuser: the tenant's blasts, blast recipients, messages, usage records, blast
// idempotency records, and its day counter (messages, segments).
func (e *env) blastCounts(tenantID tenancy.ID) (blasts, recipients, messages, records, keys int, dayMsgs, daySegs int64) {
	e.t.Helper()
	if err := e.admin.Pool().QueryRow(e.ctx, `SELECT
			(SELECT count(*) FROM blasts WHERE tenant_id = $1), (SELECT count(*) FROM blast_recipients WHERE tenant_id = $1),
			(SELECT count(*) FROM messages WHERE tenant_id = $1), (SELECT count(*) FROM message_usage WHERE tenant_id = $1),
			(SELECT count(*) FROM idempotency_keys WHERE tenant_id = $1 AND operation = 'create_blast'),
			coalesce((SELECT sum(message_count) FROM usage_counters WHERE tenant_id = $1 AND period = 'day'), 0),
			coalesce((SELECT sum(segment_count) FROM usage_counters WHERE tenant_id = $1 AND period = 'day'), 0)`, tenantID).
		Scan(&blasts, &recipients, &messages, &records, &keys, &dayMsgs, &daySegs); err != nil {
		e.t.Fatal(err)
	}
	return
}

func TestIntegrationBlastAcceptedWholeAndExpandedInChunks(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.d.blastChunk, e.d.blastChunks = 1000, 1
	tid := e.tenant("Blaster")

	// 2,500 distinct numbers, plus 3 repeated entries.
	recipients := append(numbers(0, 2500), "+639000000000", "+639000000001", "+639000000000")
	res, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "blast-1", recipients))
	if err != nil {
		t.Fatal(err)
	}
	b := res.Blast
	if res.Replayed || b.RecipientCount != 2500 || b.DuplicateCount != 3 || b.Status != BlastProcessing ||
		b.StatusCounts[StatusAccepted] != 2500 || b.SegmentCount != 1 || b.Encoding != EncodingGSM7 {
		t.Fatalf("accepted blast = %+v", b)
	}

	// At acceptance: the blast and its distinct recipients, the whole blast in the counters, no message yet.
	blasts, recs, msgs, records, keys, dayMsgs, daySegs := e.blastCounts(tid)
	if blasts != 1 || recs != 2500 || msgs != 0 || records != 0 || keys != 1 || dayMsgs != 2500 || daySegs != 2500 {
		t.Fatalf("after acceptance: blasts %d, recipients %d, messages %d, records %d, keys %d, day %d/%d",
			blasts, recs, msgs, records, keys, dayMsgs, daySegs)
	}

	// One chunk per cycle: 1,000, then 2,000, then all 2,500 messages.
	for _, want := range []int{1000, 2000, 2500} {
		stats, err := e.d.RunOnce(e.ctx)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.svc.GetBlast(e.ctx, tid, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.MessagesCreated != want {
			t.Fatalf("messages created %d (cycle expanded %d), want %d", got.MessagesCreated, stats.Expanded, want)
		}
		var sum int64
		for _, n := range got.StatusCounts {
			sum += n
		}
		if sum != 2500 {
			t.Fatalf("status counts %v add up to %d, want 2500", got.StatusCounts, sum)
		}
	}

	// Every message is an ordinary message of the blast, with the blast's acceptance time and usage date, and a
	// usage record that did not count it again.
	_, _, msgs, records, _, dayMsgs, daySegs = e.blastCounts(tid)
	if msgs != 2500 || records != 2500 || dayMsgs != 2500 || daySegs != 2500 {
		t.Fatalf("after expansion: messages %d, records %d, day %d/%d", msgs, records, dayMsgs, daySegs)
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM messages m JOIN blasts b ON b.tenant_id = m.tenant_id AND b.id = m.blast_id
			JOIN message_usage u ON u.tenant_id = m.tenant_id AND u.message_id = m.id
			JOIN blast_recipients r ON r.tenant_id = m.tenant_id AND r.message_id = m.id AND r.destination = m.destination
			WHERE m.tenant_id = $1 AND m.accepted_at = b.accepted_at AND u.accepted_at = b.accepted_at
			  AND u.idempotency_reference = b.idempotency_reference AND u.request_id = 'req-blast-1' AND u.channel = 'api'`, tid); n != 2500 {
		t.Fatalf("%d of 2500 messages are consistent with their blast", n)
	}

	// Dispatch and receipts until every message has left accepted.
	for i := 0; i < 200; i++ {
		got, err := e.svc.GetBlast(e.ctx, tid, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == BlastCompleted {
			if got.StatusCounts[StatusAccepted] != 0 {
				t.Fatalf("completed with %v", got.StatusCounts)
			}
			return
		}
		e.cycle()
	}
	t.Fatal("the blast did not complete")
}

func TestIntegrationBlastIdempotency(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Blaster")
	req := e.blastRequest(tid, "same-key", numbers(0, 10))
	first, err := e.svc.AcceptBlast(e.ctx, tid, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.AcceptBlast(e.ctx, tid, req)
	if err != nil || !again.Replayed || again.Blast.ID != first.Blast.ID || again.Blast.MessagesCreated != 0 ||
		again.Blast.StatusCounts[StatusAccepted] != 10 {
		t.Fatalf("replay = %+v, %v; want the acceptance of %s", again, err, first.Blast.ID)
	}
	other := e.blastRequest(tid, "same-key", numbers(0, 11))
	if _, err := e.svc.AcceptBlast(e.ctx, tid, other); !errors.Is(err, ErrIdempotencyKeyReused) {
		t.Fatalf("other request with the same key: %v", err)
	}
	// The key of a message and the key of a blast are separate scopes.
	e.accept(tid, "+639000009999", "same-key")
	blasts, _, _, _, keys, dayMsgs, _ := e.blastCounts(tid)
	if blasts != 1 || keys != 1 || dayMsgs != 11 {
		t.Fatalf("blasts %d, blast keys %d, day messages %d", blasts, keys, dayMsgs)
	}
}

func TestIntegrationBlastRefusedWholeByQuota(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Limited")
	e.setQuota(tid, usage.QuotaChange{DailyMessages: limit(100)})

	// Larger than the quota on its own: refused, nothing stored, waiting cannot help.
	_, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "too-big", numbers(0, 101)))
	var qe *usage.QuotaExceededError
	if !errors.As(err, &qe) || qe.Reason != usage.ReasonBlastExceedsQuota || qe.RetryAfter != 0 {
		t.Fatalf("blast of 101 under a quota of 100: %v", err)
	}
	if blasts, recs, msgs, _, keys, dayMsgs, _ := e.blastCounts(tid); blasts+recs+msgs+keys != 0 || dayMsgs != 0 {
		t.Fatalf("refused blast left rows: blasts %d, recipients %d, messages %d, keys %d, day %d", blasts, recs, msgs, keys, dayMsgs)
	}

	// 60 fit; another 60 do not fit next to them: refused whole (not 40 of them).
	if _, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "first-60", numbers(0, 60))); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "second-60", numbers(100, 60)))
	if !errors.As(err, &qe) || qe.Reason != usage.ReasonQuotaExhausted || qe.RetryAfter <= 0 {
		t.Fatalf("second blast: %v", err)
	}
	if blasts, recs, _, _, keys, dayMsgs, _ := e.blastCounts(tid); blasts != 1 || recs != 60 || keys != 1 || dayMsgs != 60 {
		t.Fatalf("after the refusal: blasts %d, recipients %d, keys %d, day %d", blasts, recs, keys, dayMsgs)
	}
	// The counters already hold the accepted blast: a single message beyond the quota is refused too.
	if _, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "last-40", numbers(200, 40))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000009999", "one-more")); !errors.Is(err, usage.ErrQuotaExceeded) {
		t.Fatalf("message beyond the quota: %v", err)
	}
}

func TestIntegrationBlastValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Strict")
	recipients := numbers(0, 5)
	recipients[1], recipients[3] = "09171234567", "+14155550100"
	_, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "invalid", recipients))
	var ie *InvalidRecipientsError
	if !errors.As(err, &ie) || ie.Total != 2 || len(ie.Problems) != 2 ||
		ie.Problems[0] != (RecipientProblem{1, RecipientInvalidPhoneNumber}) || ie.Problems[1] != (RecipientProblem{3, RecipientDestinationNotSupported}) {
		t.Fatalf("invalid recipients: %+v", err)
	}
	req := e.blastRequest(tid, "unapproved", numbers(0, 5))
	req.SenderID = "NOTAPPROVED"
	if _, err := e.svc.AcceptBlast(e.ctx, tid, req); !errors.Is(err, ErrSenderIDNotApproved) {
		t.Fatalf("unapproved sender ID: %v", err)
	}
	if _, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "empty", nil)); !errors.Is(err, ErrNoRecipients) {
		t.Fatalf("no recipients: %v", err)
	}
	if _, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "huge", numbers(0, MaxBlastRecipients+1))); !errors.Is(err, ErrTooManyRecipients) {
		t.Fatalf("too many recipients: %v", err)
	}
	if blasts, _, _, _, keys, dayMsgs, _ := e.blastCounts(tid); blasts != 0 || keys != 0 || dayMsgs != 0 {
		t.Fatalf("refusals left rows: blasts %d, keys %d, day %d", blasts, keys, dayMsgs)
	}
}

func TestIntegrationBlastRecipientsAndTenantIsolation(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.d.blastChunk, e.d.blastChunks = 4, 1
	a, b := e.tenant("Tenant A"), e.tenant("Tenant B")
	res, err := e.svc.AcceptBlast(e.ctx, a, e.blastRequest(a, "a-1", numbers(0, 10)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.expandBlasts(e.ctx, a); err != nil { // creates positions 1 to 4 only (not dispatched)
		t.Fatal(err)
	}

	// Pages of 3 in request order; positions 5 to 10 have no message yet and show as accepted.
	var all []BlastRecipient
	cursor := ""
	for {
		page, next, err := e.svc.ListBlastRecipients(e.ctx, a, res.Blast.ID, BlastRecipientFilter{Limit: 3, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page...)
		if next == "" {
			break
		}
		cursor = next
	}
	if len(all) != 10 {
		t.Fatalf("%d recipients, want 10", len(all))
	}
	for i, r := range all {
		created := i < 4
		if r.Position != i+1 || r.Destination != numbers(i, 1)[0] || (r.MessageID != nil) != created || r.Status != StatusAccepted {
			t.Fatalf("recipient %d = %+v", i, r)
		}
	}
	accepted := StatusAccepted
	page, _, err := e.svc.ListBlastRecipients(e.ctx, a, res.Blast.ID, BlastRecipientFilter{Status: &accepted, Limit: 100})
	if err != nil || len(page) != 10 {
		t.Fatalf("accepted filter: %d recipients, %v", len(page), err)
	}
	failed := StatusFailed
	page, _, err = e.svc.ListBlastRecipients(e.ctx, a, res.Blast.ID, BlastRecipientFilter{Status: &failed, Limit: 100})
	if err != nil || len(page) != 0 {
		t.Fatalf("failed filter: %d recipients, %v", len(page), err)
	}
	if _, _, err := e.svc.ListBlastRecipients(e.ctx, a, res.Blast.ID, BlastRecipientFilter{Status: &failed, Limit: 3, Cursor: cursor}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("cursor of other filters: %v", err)
	}

	// Tenant B sees nothing of tenant A's blast.
	if _, err := e.svc.GetBlast(e.ctx, b, res.Blast.ID); !errors.Is(err, ErrBlastNotFound) {
		t.Fatalf("GetBlast across tenants: %v", err)
	}
	if _, _, err := e.svc.ListBlastRecipients(e.ctx, b, res.Blast.ID, BlastRecipientFilter{Limit: 10}); !errors.Is(err, ErrBlastNotFound) {
		t.Fatalf("ListBlastRecipients across tenants: %v", err)
	}
	if list, _, err := e.svc.ListBlasts(e.ctx, b, 10, ""); err != nil || len(list) != 0 {
		t.Fatalf("ListBlasts of tenant B: %d, %v", len(list), err)
	}
	if list, _, err := e.svc.ListBlasts(e.ctx, a, 10, ""); err != nil || len(list) != 1 || list[0].Status != BlastProcessing {
		t.Fatalf("ListBlasts of tenant A: %+v, %v", list, err)
	}
}

// Several dispatchers expanding the same blasts at once never create a message twice (the blast row is locked
// per chunk and skipped by the others) and never lose one.
func TestIntegrationBlastConcurrentExpansion(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Busy")
	var ids []BlastID
	for i := range 3 {
		res, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, fmt.Sprintf("blast-%d", i), numbers(i*1000, 700)))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, res.Blast.ID)
	}
	dispatchers := make([]*Dispatcher, 4)
	for i := range dispatchers {
		dispatchers[i] = e.dispatcher(e.sim)
		dispatchers[i].blastChunk, dispatchers[i].blastChunks = 50, 100
	}
	deadline := time.Now().Add(time.Minute)
	for {
		var wg sync.WaitGroup
		for _, d := range dispatchers {
			wg.Go(func() {
				if _, err := d.expandBlasts(e.ctx, tid); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if adminValue[int64](e, `SELECT count(*) FROM blasts WHERE tenant_id = $1 AND expanded_at IS NULL`, tid) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("expansion did not finish")
		}
	}
	for _, id := range ids {
		b, err := e.svc.GetBlast(e.ctx, tid, id)
		if err != nil || b.MessagesCreated != 700 {
			t.Fatalf("blast %s: %+v, %v", id, b, err)
		}
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM messages WHERE tenant_id = $1`, tid); n != 2100 {
		t.Fatalf("%d messages, want 2100", n)
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM blast_recipients WHERE tenant_id = $1 AND message_id IS NULL`, tid); n != 0 {
		t.Fatalf("%d recipients without a message", n)
	}
}
