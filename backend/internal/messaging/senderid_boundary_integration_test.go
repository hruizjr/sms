//go:build integration

package messaging

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// The dispatcher's sender ID boundary (Phase 4 Group 8, pull request 8.5a; closure specification §1, §5 TD-5, §10
// R1 to R6): a suspended sender ID holds its queued messages, a reinstated one releases them, a held message past
// the maximum age expires, a revoked approval generation is rejected and finalized in batches, and the tokens of
// messages that were not handed off go back to the shared bucket. Verified against the simulator only.

// changeSenderID applies a lifecycle decision (senderid.Suspend, Reinstate or Revoke) to the tenant's sender ID as
// the platform administration role.
func (e *env) changeSenderID(tenantID tenancy.ID,
	f func(context.Context, pgx.Tx, tenancy.ID, string, senderid.Actor, senderid.Decision) (senderid.Result, error)) {
	e.t.Helper()
	err := e.platform.InTenantTx(e.ctx, tenantID, func(tx pgx.Tx) error {
		_, err := f(e.ctx, tx, tenantID, e.senderOf(tenantID), senderid.Operator,
			senderid.Decision{CustomerReason: "Brand owner raised a complaint."})
		return err
	})
	if err != nil {
		e.t.Fatalf("sender ID decision: %v", err)
	}
}

// historyRows counts the message's status history entries.
func (e *env) historyRows(tenantID tenancy.ID, id MessageID) int {
	e.t.Helper()
	return adminValue[int](e, `SELECT count(*) FROM message_status_history WHERE tenant_id = $1 AND message_id = $2`, tenantID, id[:])
}

// heldMarker describes the message's dispatch job: "-" when it is not held, else the held sender ID, its generation
// and whether the job is due no earlier than the message's maximum age.
func (e *env) heldMarker(tenantID tenancy.ID, id MessageID) string {
	e.t.Helper()
	return adminValue[string](e, `SELECT CASE WHEN j.held_at IS NULL THEN '-' ELSE
			j.held_sender_id || ' ' || j.held_sender_id_generation || ' ' || (j.available_at = m.accepted_at + interval '1 hour')::text END
		FROM dispatch_jobs j JOIN messages m ON m.tenant_id = j.tenant_id AND m.id = j.message_id
		WHERE j.tenant_id = $1 AND j.message_id = $2`, tenantID, id[:])
}

// PS-10: suspended, then reinstated within the maximum age.
func TestIntegrationSuspendedSenderIDHoldsMessages(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Held Co")
	m := e.accept(tid, "+639000000101", "h1")
	before := e.historyRows(tid, m.ID)
	e.changeSenderID(tid, senderid.Suspend)

	// Acceptance refuses the suspended sender ID exactly as an unknown one.
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000102", "h2")); !errors.Is(err, ErrSenderIDNotApproved) {
		t.Errorf("Accept with a suspended sender ID: %v", err)
	}

	stats, err := e.d.RunOnce(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Dispatched != 1 || len(e.sim.Submissions()) != 0 {
		t.Errorf("%+v, %d submissions; want one claimed, none sent", stats, len(e.sim.Submissions()))
	}
	cur, _ := e.svc.Get(e.ctx, tid, m.ID)
	if cur.State != StateQueued || e.heldMarker(tid, m.ID) != e.senderOf(tid)+" 1 true" {
		t.Errorf("held message: %s, marker %q", cur.State, e.heldMarker(tid, m.ID))
	}
	// R3 and R4: a hold keeps the reservation and is not a status change (no history, so no callback).
	if state, _ := e.chargeState(tid, m.ID); state != "reserved" {
		t.Errorf("held message's charge is %s, want reserved", state)
	}
	if n := e.historyRows(tid, m.ID); n != before {
		t.Errorf("%d history rows after the hold, want %d", n, before)
	}
	// Held jobs are not due: more cycles neither claim nor send them.
	e.cycle()
	if n := adminValue[int](e, `SELECT count(*) FROM submission_attempts`); n != 0 {
		t.Errorf("%d attempts while held", n)
	}

	e.changeSenderID(tid, senderid.Reinstate)
	e.cycle()
	cur, _ = e.svc.Get(e.ctx, tid, m.ID)
	if cur.State != StateDelivered || e.heldMarker(tid, m.ID) != "-" {
		t.Errorf("after reinstatement: %s, marker %q; want delivered, not held", cur.State, e.heldMarker(tid, m.ID))
	}
}

// PS-11: suspended beyond the maximum message age.
func TestIntegrationHeldMessageExpires(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Expiring Co")
	m := e.accept(tid, "+639000000111", "x1")
	e.changeSenderID(tid, senderid.Suspend)
	e.cycle()
	if e.heldMarker(tid, m.ID) == "-" {
		t.Fatal("message not held")
	}
	// The message reaches its maximum age while held: the expiry step releases the job and the boundary fails it.
	e.adminExec(`UPDATE messages SET accepted_at = accepted_at - interval '2 hours', status_updated_at = status_updated_at - interval '2 hours'`)
	e.adminExec(`UPDATE dispatch_jobs SET available_at = available_at - interval '2 hours'`)
	e.cycle()
	cur, _ := e.svc.Get(e.ctx, tid, m.ID)
	if cur.State != StateFailed || cur.Reason == nil || *cur.Reason != ReasonExpiredBeforeSubmission || len(e.sim.Submissions()) != 0 {
		t.Errorf("state %s %v; want failed / expired_before_submission, nothing sent", cur.State, cur.Reason)
	}
	if state, _ := e.chargeState(tid, m.ID); state != "released" {
		t.Errorf("expired message's charge is %s, want released", state)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM dispatch_jobs WHERE completed_at IS NULL`); n != 0 {
		t.Errorf("%d open dispatch jobs", n)
	}
}

// PS-8 and TD-5: revoked before the queued messages' attempts start; finalized in bounded batches.
func TestIntegrationRevokedGenerationIsFinalizedInBatches(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Revoked Co")
	var ids []MessageID
	for i := range 5 {
		ids = append(ids, e.accept(tid, fmt.Sprintf("+63900000012%d", i), fmt.Sprintf("r%d", i)).ID)
	}
	// One message is already held when the revocation comes.
	e.changeSenderID(tid, senderid.Suspend)
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.changeSenderID(tid, senderid.Revoke)
	if _, err := e.svc.Accept(e.ctx, tid, e.request(tid, "+639000000129", "r9")); !errors.Is(err, ErrSenderIDNotApproved) {
		t.Errorf("Accept with a revoked sender ID: %v", err)
	}

	e.d.sweepBatch, e.d.sweepBatches = 2, 2
	n, err := e.d.finalizeRevoked(e.ctx, tid)
	if err != nil || n != 4 {
		t.Fatalf("first finalization: %d, %v; want 4 (two batches of two)", n, err)
	}
	finalized := func() bool {
		return adminValue[bool](e, `SELECT finalized_at IS NOT NULL FROM sender_id_generations WHERE tenant_id = $1 AND approval_generation = 1`, tid)
	}
	if finalized() {
		t.Error("generation marked finalized with a queued message left")
	}
	if n, err := e.d.finalizeRevoked(e.ctx, tid); err != nil || n != 1 || !finalized() {
		t.Fatalf("second finalization: %d, %v, finalized %v; want 1, finalized", n, err, finalized())
	}
	if n, err := e.d.finalizeRevoked(e.ctx, tid); err != nil || n != 0 {
		t.Errorf("finalized generation processed again: %d, %v", n, err)
	}
	for _, id := range ids {
		cur, _ := e.svc.Get(e.ctx, tid, id)
		if cur.State != StateRejected || cur.Reason == nil || *cur.Reason != ReasonPolicyViolation {
			t.Errorf("message %v: %s %v; want rejected / policy_violation", id, cur.State, cur.Reason)
		}
		if state, _ := e.chargeState(tid, id); state != "released" {
			t.Errorf("message %v charge %s, want released", id, state)
		}
	}
	if got := adminValue[string](e, `SELECT string_agg(details->>'finalized_messages', ',' ORDER BY occurred_at, id)
		FROM security_audit_events WHERE tenant_id = $1 AND action = 'sender_id.finalize'`, tid); got != "2,2,1" {
		t.Errorf("finalize events %q, want 2,2,1", got)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM dispatch_jobs WHERE completed_at IS NULL`); n != 0 || len(e.sim.Submissions()) != 0 {
		t.Errorf("%d open jobs, %d submissions; want none", n, len(e.sim.Submissions()))
	}
}

// A message of the revoked generation is rejected at the boundary even after the sender ID is approved again (a
// new generation), while a message of the new generation is sent.
func TestIntegrationOldGenerationIsRejectedAfterReapproval(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Reapproved Co")
	old := e.accept(tid, "+639000000131", "g1")
	e.changeSenderID(tid, senderid.Revoke)
	reapprove := func() {
		t.Helper()
		if err := e.platform.InTenantTx(e.ctx, tid, func(tx pgx.Tx) error {
			_, err := senderid.ApproveFixture(e.ctx, tx, tid, e.senderOf(tid))
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	reapprove()
	fresh := e.accept(tid, "+639000000132", "g2")
	// Without the finalization step, the boundary itself must refuse the old generation.
	e.d.sweepBatches = 0
	e.cycle()
	if cur, _ := e.svc.Get(e.ctx, tid, old.ID); cur.State != StateRejected || cur.Reason == nil || *cur.Reason != ReasonPolicyViolation {
		t.Errorf("old generation: %s %v; want rejected / policy_violation", cur.State, cur.Reason)
	}
	if cur, _ := e.svc.Get(e.ctx, tid, fresh.ID); cur.State != StateDelivered {
		t.Errorf("new generation: %s, want delivered", cur.State)
	}
	if e.submissionsTo("+639000000131") != 0 {
		t.Error("old generation's message was sent")
	}
}

// A message handed to the provider before the revocation is not affected by it: its receipt still applies.
func TestIntegrationRevocationDoesNotAffectSubmittedMessages(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Submitted Co")
	m := e.accept(tid, "+639000000141", "s1")
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if cur, _ := e.svc.Get(e.ctx, tid, m.ID); cur.State == StateQueued || cur.State == StateRejected {
		t.Fatalf("message not handed off: %s", cur.State)
	}
	e.changeSenderID(tid, senderid.Revoke)
	if _, err := e.sim.DeliverPending(e.ctx, e.sink); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if cur, _ := e.svc.Get(e.ctx, tid, m.ID); cur.State != StateDelivered {
		t.Errorf("after revocation: %s, want delivered", cur.State)
	}
}

// R6 (a): the tokens of claimed messages that the boundary holds instead of handing off go back to the bucket.
func TestIntegrationHeldMessagesGiveTheirTokensBack(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *DispatcherConfig) { c.MaxRate = noRefill; c.RateBurst = 10 })
	tid := e.tenant("Gives back")
	for i, to := range numbers(7000, 3) {
		e.accept(tid, to, fmt.Sprintf("t-%d", i))
	}
	e.changeSenderID(tid, senderid.Suspend)
	var stats CycleStats
	n, err := e.d.dispatchFair(e.ctx, []tenantDemand{{id: tid, due: 3}}, &stats)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(e.sim.Submissions()) != 0 {
		t.Errorf("claimed %d, submitted %d; want 3 claimed, none sent", n, len(e.sim.Submissions()))
	}
	if tokens := e.bucketTokens(); tokens < 10 || tokens >= 10.01 {
		t.Errorf("bucket holds %v tokens, want all 10 back", tokens)
	}
	if held := adminValue[int](e, `SELECT count(*) FROM dispatch_jobs WHERE held_at IS NOT NULL`); held != 3 {
		t.Errorf("%d held jobs, want 3", held)
	}
}

// PS-9 and PS-14, first order: the revocation commits after the attempt-start transaction locked the message but
// before it locked the sender ID. A status change never waits for a message lock (G8-73 lock order), and a revocation
// batch skips the message the dispatcher holds; the boundary then rejects it, once.
func TestIntegrationRevocationBeforeTheBoundaryLock(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Order A Co")
	m := e.accept(tid, "+639000000151", "a1")
	before := e.historyRows(tid, m.ID)
	var skipped int
	e.d.beforeSenderIDLock = func() {
		e.d.beforeSenderIDLock = nil
		e.changeSenderID(tid, senderid.Revoke)
		n, err := e.d.finalizeRevoked(e.ctx, tid)
		if err != nil {
			t.Errorf("finalization during the attempt: %v", err)
		}
		skipped = n
	}
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if skipped != 0 {
		t.Errorf("the batch finalized %d messages, want 0 (the dispatcher holds the only one)", skipped)
	}
	cur, _ := e.svc.Get(e.ctx, tid, m.ID)
	if cur.State != StateRejected || cur.Reason == nil || *cur.Reason != ReasonPolicyViolation {
		t.Errorf("state %s %v, want rejected / policy_violation", cur.State, cur.Reason)
	}
	if n := e.historyRows(tid, m.ID); n != before+1 {
		t.Errorf("%d history rows, want %d (one transition)", n, before+1)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM submission_attempts`); n != 0 || len(e.sim.Submissions()) != 0 {
		t.Errorf("%d attempts, %d submissions; want none", n, len(e.sim.Submissions()))
	}
	// Later cycles change nothing more.
	e.cycle()
	if n := e.historyRows(tid, m.ID); n != before+1 {
		t.Errorf("%d history rows after more cycles, want %d", n, before+1)
	}
}

// PS-9, second order: the attempt-start transaction holds the sender ID's lock when the revocation starts. The
// revocation waits for it, so the attempt that committed first is handed off and finishes normally, and no later
// attempt is made.
func TestIntegrationRevocationWaitsForTheBoundaryLock(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Order B Co")
	m := e.accept(tid, "+639000000152", "b1")
	revoked := make(chan error, 1)
	e.d.afterSenderIDLock = func() {
		e.d.afterSenderIDLock = nil
		go func() {
			revoked <- e.platform.InTenantTx(e.ctx, tid, func(tx pgx.Tx) error {
				_, err := senderid.Revoke(e.ctx, tx, tid, e.senderOf(tid), senderid.Operator,
					senderid.Decision{CustomerReason: "Brand owner raised a complaint."})
				return err
			})
		}()
		// Return only once the revocation is waiting for this transaction's lock.
		deadline := time.Now().Add(senderid.LockTimeout / 2)
		for adminValue[int](e, `SELECT count(*) FROM pg_stat_activity
				WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
			if time.Now().After(deadline) {
				t.Error("the revocation never waited for the boundary lock")
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-revoked; err != nil {
		t.Fatalf("revocation: %v", err)
	}
	if len(e.sim.Submissions()) != 1 {
		t.Fatalf("%d submissions, want 1 (the attempt that committed first)", len(e.sim.Submissions()))
	}
	e.cycle()
	if cur, _ := e.svc.Get(e.ctx, tid, m.ID); cur.State != StateDelivered {
		t.Errorf("state %s, want delivered", cur.State)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM submission_attempts`); n != 1 || len(e.sim.Submissions()) != 1 {
		t.Errorf("%d attempts, %d submissions; want 1 each", n, len(e.sim.Submissions()))
	}
}

// PS-12: a retryable not-sent outcome, then a revocation before the retry. The retry is not attempted.
func TestIntegrationRevocationBeforeARetry(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Retry Co")
	m := e.accept(tid, "+639000000020", "p1") // the simulator's "not sent, retryable" scenario
	if _, err := e.d.RunOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if cur, _ := e.svc.Get(e.ctx, tid, m.ID); cur.State != StateQueued {
		t.Fatalf("after a retryable outcome: %s, want queued", cur.State)
	}
	e.changeSenderID(tid, senderid.Revoke)
	e.adminExec(`UPDATE dispatch_jobs SET available_at = now() WHERE completed_at IS NULL`)
	e.cycle()
	cur, _ := e.svc.Get(e.ctx, tid, m.ID)
	if cur.State != StateRejected || cur.Reason == nil || *cur.Reason != ReasonPolicyViolation {
		t.Errorf("state %s %v, want rejected / policy_violation", cur.State, cur.Reason)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM submission_attempts`); n != 1 || len(e.sim.Submissions()) != 1 {
		t.Errorf("%d attempts, %d submissions; want only the first", n, len(e.sim.Submissions()))
	}
}

// revokingProvider runs a sender ID change while the provider call is in flight, then answers as the simulator.
type revokingProvider struct {
	*simulator.Simulator
	during func()
}

func (p *revokingProvider) Submit(ctx context.Context, sub provider.Submission) provider.SubmitResult {
	if p.during != nil {
		p.during()
		p.during = nil
	}
	return p.Simulator.Submit(ctx, sub)
}

// PS-13: a revocation while an authorized attempt's provider call is in flight. The attempt finishes and its outcome
// is recorded normally; no later attempt is made.
func TestIntegrationRevocationDuringTheProviderCall(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("In flight Co")
	m := e.accept(tid, "+639000000153", "f1")
	p := &revokingProvider{Simulator: e.sim, during: func() { e.changeSenderID(tid, senderid.Revoke) }}
	e.d = e.dispatcher(p)
	e.cycle()
	e.cycle()
	if cur, _ := e.svc.Get(e.ctx, tid, m.ID); cur.State != StateDelivered {
		t.Errorf("state %s, want delivered", cur.State)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM submission_attempts`); n != 1 || len(e.sim.Submissions()) != 1 {
		t.Errorf("%d attempts, %d submissions; want 1 each", n, len(e.sim.Submissions()))
	}
}
