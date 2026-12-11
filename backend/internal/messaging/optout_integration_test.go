//go:build integration

package messaging

import (
	"errors"
	"testing"

	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Opt-out lists (Phase 4 Group 11, decision log §29): numbers on the organization's list or on the platform-wide
// list are refused at acceptance, skipped in blasts and not handed to the provider when they were added after
// acceptance (G11-1, G11-2). The lists are maintained by package optout (which imports this package); here they
// are filled directly as the superuser. Verified against the simulator only; synthetic numbers only.

// optOut puts number on tenantID's own list, as added by the tenant's API key.
func (e *env) optOut(tenantID tenancy.ID, number string) {
	e.t.Helper()
	key := e.keys[tenantID]
	e.adminExec(`INSERT INTO opt_outs (tenant_id, phone_number, channel, api_key_id) VALUES ($1, $2, 'api', $3)`,
		tenantID, number, pgUUID(key))
}

func (e *env) platformOptOut(number string) {
	e.t.Helper()
	e.adminExec(`INSERT INTO platform_opt_outs (phone_number) VALUES ($1)`, number)
}

func TestIntegrationOptedOutRecipientRefusedAtAcceptance(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	a, b := e.tenant("Tenant A"), e.tenant("Tenant B")
	e.optOut(a, "+639000000001")
	e.platformOptOut("+639000000002")

	for _, tc := range []struct {
		tenant tenancy.ID
		to     string
		want   error
	}{
		{a, "+639000000001", ErrRecipientOptedOut}, // the organization's own list
		{a, "+639000000002", ErrRecipientOptedOut}, // the platform-wide list
		{b, "+639000000002", ErrRecipientOptedOut}, // the platform list applies to every organization
		{b, "+639000000001", nil},                  // another organization's list does not apply
		{a, "+639000000003", nil},
	} {
		_, err := e.svc.Accept(e.ctx, tc.tenant, e.request(tc.tenant, tc.to, "key-"+tc.to))
		if !errors.Is(err, tc.want) {
			t.Errorf("Accept(%s) = %v, want %v", tc.to, err, tc.want)
		}
	}

	// A refusal stores nothing: no message, no idempotency record, no usage (the key can be reused once the number
	// has been removed).
	if n := adminValue[int64](e, `SELECT count(*) FROM messages WHERE tenant_id = $1`, a); n != 1 {
		t.Errorf("tenant A has %d messages, want 1", n)
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM idempotency_keys WHERE tenant_id = $1`, a); n != 1 {
		t.Errorf("tenant A has %d idempotency records, want 1", n)
	}
	if n := adminValue[int64](e, `SELECT coalesce(sum(message_count), 0) FROM usage_counters WHERE tenant_id = $1 AND period = 'day'`, a); n != 1 {
		t.Errorf("tenant A's day counter is %d, want 1", n)
	}
	e.adminExec(`DELETE FROM opt_outs WHERE tenant_id = $1`, a)
	if _, err := e.svc.Accept(e.ctx, a, e.request(a, "+639000000001", "key-+639000000001")); err != nil {
		t.Errorf("Accept after removal: %v", err)
	}
}

func TestIntegrationOptedOutAfterAcceptanceIsNotSent(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Tenant A")
	own := e.accept(tid, "+639000000011", "k-own")
	platform := e.accept(tid, "+639000000012", "k-platform")
	other := e.accept(tid, "+639000000013", "k-other")
	e.optOut(tid, "+639000000011")
	e.platformOptOut("+639000000012")

	e.cycle()

	for _, m := range []Message{own, platform} {
		tr := e.trace(tid, m.ID)
		if tr.Message.State != StateRejected || tr.Message.Reason == nil || *tr.Message.Reason != ReasonRecipientOptedOut {
			t.Errorf("%s: state %s reason %v, want rejected recipient_opted_out", m.Destination, tr.Message.State, tr.Message.Reason)
		}
		if len(tr.Attempts) != 0 || e.submissionsTo(m.Destination) != 0 {
			t.Errorf("%s was handed to the provider (%d attempts)", m.Destination, len(tr.Attempts))
		}
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM message_status_history
			WHERE message_id = $1 AND from_status = 'queued' AND to_status = 'rejected' AND status_reason = 'recipient_opted_out'
			  AND source = 'dispatcher'`, own.ID[:]); n != 1 {
		t.Errorf("%d status history rows for the rejection, want 1", n)
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM dispatch_jobs WHERE message_id = $1 AND completed_at IS NULL`, own.ID[:]); n != 0 {
		t.Errorf("the rejected message's dispatch job is still open (%d)", n)
	}
	if e.submissionsTo(other.Destination) != 1 {
		t.Errorf("the other message was not sent")
	}

	// The rejection is final: later cycles change nothing.
	e.cycle()
	if tr := e.trace(tid, own.ID); tr.Message.State != StateRejected || len(tr.Attempts) != 0 {
		t.Errorf("after another cycle: %s, %d attempts", tr.Message.State, len(tr.Attempts))
	}
}

func TestIntegrationBlastSkipsOptedOutRecipients(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	tid := e.tenant("Blaster")
	recipients := numbers(0, 5) // +639000000000 to +639000000004
	e.optOut(tid, recipients[1])
	e.platformOptOut(recipients[3])

	pv, err := e.svc.PreviewBlast(e.ctx, tid, e.senderOf(tid), "Store sale this weekend.", recipients)
	if err != nil || pv.OptedOut != 2 || len(pv.Plan.Recipients) != 5 {
		t.Fatalf("preview: opted out %d of %d, %v", pv.OptedOut, len(pv.Plan.Recipients), err)
	}

	res, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "blast-1", recipients))
	if err != nil {
		t.Fatal(err)
	}
	b := res.Blast
	if b.RecipientCount != 3 || b.OptedOutCount != 2 || b.StatusCounts[StatusAccepted] != 3 {
		t.Fatalf("accepted blast = %+v", b)
	}
	// Only the recipients that are sent count against quotas.
	_, recs, _, _, _, dayMsgs, _ := e.blastCounts(tid)
	if recs != 5 || dayMsgs != 3 {
		t.Fatalf("recipients stored %d (want 5, skipped included), day counter %d (want 3)", recs, dayMsgs)
	}

	if _, err := e.d.expandBlasts(e.ctx, tid); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.GetBlast(e.ctx, tid, b.ID)
	if err != nil || got.MessagesCreated != 3 {
		t.Fatalf("after expansion: %d messages, %v", got.MessagesCreated, err)
	}
	if n := adminValue[int64](e, `SELECT count(*) FROM messages WHERE tenant_id = $1 AND destination = ANY($2)`,
		tid, []string{recipients[1], recipients[3]}); n != 0 {
		t.Fatalf("%d messages to opted-out numbers", n)
	}

	// The recipient list holds every entry: the skipped ones after the others, as rejected without a message.
	all, _, err := e.svc.ListBlastRecipients(e.ctx, tid, b.ID, BlastRecipientFilter{Limit: 100})
	if err != nil || len(all) != 5 {
		t.Fatalf("recipients: %d, %v", len(all), err)
	}
	for i, r := range all {
		skipped := i >= 3
		if r.Position != i+1 || skipped != (r.MessageID == nil) {
			t.Errorf("recipient %d = %+v", i, r)
		}
		if skipped && (r.Status != StatusRejected || r.Reason == nil || *r.Reason != ReasonRecipientOptedOut) {
			t.Errorf("skipped recipient %d = %+v", i, r)
		}
	}
	if all[3].Destination != recipients[1] || all[4].Destination != recipients[3] {
		t.Errorf("skipped recipients %s, %s", all[3].Destination, all[4].Destination)
	}
	rejected := StatusRejected
	page, _, err := e.svc.ListBlastRecipients(e.ctx, tid, b.ID, BlastRecipientFilter{Status: &rejected, Limit: 100})
	if err != nil || len(page) != 2 {
		t.Fatalf("rejected filter: %d recipients, %v", len(page), err)
	}

	// A blast whose every recipient has opted out is refused whole and stores nothing.
	if _, err := e.svc.AcceptBlast(e.ctx, tid, e.blastRequest(tid, "blast-2", []string{recipients[1], recipients[3]})); !errors.Is(err, ErrRecipientOptedOut) {
		t.Fatalf("all opted out: %v, want ErrRecipientOptedOut", err)
	}
	if blasts, _, _, _, keys, dayMsgs, _ := e.blastCounts(tid); blasts != 1 || keys != 1 || dayMsgs != 3 {
		t.Fatalf("after the refusal: %d blasts, %d keys, day counter %d", blasts, keys, dayMsgs)
	}
}
