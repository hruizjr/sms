//go:build integration

package messaging

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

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
