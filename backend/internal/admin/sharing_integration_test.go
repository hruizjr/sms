//go:build integration

package admin

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

func sharingTermsUntil(expires *time.Time) SharingTerms {
	return SharingTerms{DocumentReference: "DOC-ADMIN-1", DocumentDescription: "Synthetic group authorization letter",
		DocumentDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), ApprovalParty: "Example Partner", ApprovalReference: "APR-ADMIN-1",
		ApprovalDate: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), CustomerNote: "Shared within the synthetic group.", ExpiresAt: expires}
}

// Sharing through the admin service (Phase 4 Group 8, pull request 8.5b): Super Admin only with fresh MFA, the
// expiry sweep as the system actor and the gauges, the operation runner, and the system's abandonment of an
// operation that can no longer succeed before its authorization was activated.
func TestIntegrationSenderIDSharingService(t *testing.T) {
	t.Parallel()
	f := newSenderIDFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops-sharing@admin.example.invalid", RoleOperations)
	sp := f.stepUp(t, sa, f.signIn(t, sa))
	a, ownerA := f.organization(t, sp, "Sweep Alpha")
	b, ownerB := f.organization(t, sp, "Sweep Beta")
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, sp, a, f.request(t, a, ownerA, "SWEEP"), SenderIDDecision{Reason: testReason,
		ProvisioningReference: "PROV-A"}); err != nil {
		t.Fatal(err)
	}
	f.request(t, b, ownerB, "SWEEP")

	// Operations, even with fresh MFA, cannot record a sharing authorization; a Super Admin without fresh MFA is
	// asked for it.
	expires := time.Now().Add(1500 * time.Millisecond).UTC().Truncate(time.Microsecond)
	in := SharingInput{SenderID: "SWEEP", OrganizationIDs: [][16]byte{a, b}, Terms: sharingTermsUntil(&expires),
		ProvisioningReference: "PROV-SHARE", Reason: testReason}
	if _, err := f.svc.RecordSenderIDSharing(f.ctx, f.stepUp(t, ops, f.signIn(t, ops)), in); !errors.Is(err, ErrForbidden) {
		t.Fatalf("record(operations) = %v", err)
	}
	if _, err := f.svc.RecordSenderIDSharing(f.ctx, f.signIn(t, sa).Principal, in); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("record(no fresh MFA) = %v", err)
	}
	res, err := f.svc.RecordSenderIDSharing(f.ctx, sp, in)
	if err != nil || !res.Completed || res.Steps != 2 {
		t.Fatalf("record = %+v, %v", res, err)
	}
	if _, expiring, err := f.svc.SenderIDSharingGauges(f.ctx); err != nil || expiring != 1 {
		t.Errorf("expiring soon = %d, %v", expiring, err)
	}

	// Past the expiry the sweep suspends both holders as the system actor, one organization per step.
	time.Sleep(time.Until(expires) + 200*time.Millisecond)
	opened, err := f.svc.SweepExpiredSenderIDSharing(f.ctx)
	if err != nil || opened != 1 {
		t.Fatalf("sweep = %d, %v", opened, err)
	}
	for _, org := range [][16]byte{a, b} {
		ids, err := f.requests.ListSenderIDs(f.ctx, tenancy.ID(org))
		if err != nil || len(ids) != 1 || ids[0].Status != senderid.StatusSuspended || !ids[0].Shared || ids[0].CustomerReason != senderid.ExpiredCustomerReason {
			t.Fatalf("after the sweep: %+v, %v", ids, err)
		}
	}
	if again, err := f.svc.SweepExpiredSenderIDSharing(f.ctx); err != nil || again != 0 {
		t.Errorf("second sweep = %d, %v", again, err)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'sender_id_sharing.expire'
		AND actor_type = 'system' AND actor_admin_id IS NULL AND outcome = 'success'`); n != 1 {
		t.Errorf("expire audit events = %d", n)
	}
	if n, err := f.svc.RunSenderIDOperations(f.ctx); err != nil || n != 0 {
		t.Errorf("run with nothing in progress = %d, %v", n, err)
	}

	// An operation whose first step can no longer succeed (its terms expired before the link) is abandoned by the
	// system with its preparing authorization.
	c, ownerC := f.organization(t, sp, "Abandon Gamma")
	d, _ := f.organization(t, sp, "Abandon Delta")
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, sp, c, f.request(t, c, ownerC, "LAPSE"), SenderIDDecision{Reason: testReason,
		ProvisioningReference: "PROV-C"}); err != nil {
		t.Fatal(err)
	}
	soon := time.Now().Add(300 * time.Millisecond).UTC().Truncate(time.Microsecond)
	var rec senderid.Recorded
	if err := f.db.InTx(f.ctx, func(tx pgx.Tx) error {
		var err error
		rec, err = senderid.RecordShare(f.ctx, tx, senderid.ShareRequest{SenderID: "LAPSE", Organizations: [][16]byte{c, d},
			Terms: sharingTermsUntil(&soon), ProvisioningReference: "PROV-LAPSE", RecordedBy: sp.AdminID, Now: f.clock.Now()},
			func(authorizationID [16]byte) ([16]byte, error) {
				return insertEventReturningID(f.ctx, tx, Event{Action: ActionSenderIDSharingRecord, Outcome: OutcomeSuccess,
					Actor: adminActor(sp), FreshMFA: true, Reason: testReason, TargetType: TargetSenderID, TargetID: "LAPSE"})
			})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(soon) + 100*time.Millisecond)
	progress, err := f.svc.AdvanceSenderIDOperation(f.ctx, rec.OperationID)
	if err != nil || !progress.Abandoned || progress.Completed {
		t.Fatalf("advance = %+v, %v", progress, err)
	}
	if n := f.count(t, `SELECT count(*) FROM sender_id_sharing_authorizations WHERE id = $1 AND state = 'abandoned'`, rec.AuthorizationID); n != 1 {
		t.Errorf("authorization not abandoned")
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'sender_id_sharing.abandon'
		AND actor_type = 'system' AND outcome = 'success'`); n != 1 {
		t.Errorf("system abandon audit events = %d", n)
	}
	ids, err := f.requests.ListSenderIDs(f.ctx, tenancy.ID(c))
	if err != nil || len(ids) != 1 || ids[0].Shared || ids[0].Status != senderid.StatusApproved {
		t.Errorf("C after abandonment = %+v, %v", ids, err)
	}
}
