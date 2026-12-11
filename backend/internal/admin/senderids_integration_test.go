//go:build integration

package admin

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbroles"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// senderIDFixture adds the reviewer pool (sms_admin_review) and the client portal's request service (sms_app) to
// the admin fixture.
type senderIDFixture struct {
	fixture
	review   *database.DB
	requests *senderid.Service
	accounts *portal.Service
}

func newSenderIDFixture(t *testing.T) senderIDFixture {
	t.Helper()
	f := newFixture(t)
	review, err := database.Open(f.ctx, dbtest.RoleConfig(t, f.roles.Admin, dbroles.AdminReview), "sms-admin-test-review",
		database.RequireReviewRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(review.Close)
	app, err := database.Open(f.ctx, f.roles.App, "sms-admin-test-app", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	accounts, err := portal.NewService(app)
	if err != nil {
		t.Fatal(err)
	}
	f.svc = f.newService(t, f.keys, WithReviewDB(review))
	return senderIDFixture{fixture: f, review: review, requests: senderid.NewService(app), accounts: accounts}
}

// organization creates and activates an organization with a portal owner, and returns both identifiers.
func (f senderIDFixture) organization(t *testing.T, p Principal, name string) ([16]byte, [16]byte) {
	t.Helper()
	org, err := f.svc.CreateOrganization(f.ctx, p, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ChangeOrganizationStatus(f.ctx, p, org.ID, ActionTenantActivate, testReason); err != nil {
		t.Fatal(err)
	}
	u, err := f.accounts.CreateUser(f.ctx, tenancy.ID(org.ID), strings.ToLower(strings.ReplaceAll(name, " ", ""))+"@example.invalid",
		portal.RoleOwner, "a long synthetic password")
	if err != nil {
		t.Fatal(err)
	}
	return org.ID, u.ID
}

func (f senderIDFixture) request(t *testing.T, org, owner [16]byte, sender string) [16]byte {
	t.Helper()
	r, err := f.requests.Submit(f.ctx, tenancy.ID(org), owner, senderid.NewRequest{SenderID: sender, Purpose: "Order and delivery notifications"})
	if err != nil {
		t.Fatalf("Submit(%q) = %v", sender, err)
	}
	return r.ID
}

func conflictsOf(e SenderIDQueueEntry) []string {
	out := []string{}
	for _, c := range e.Conflicts {
		out = append(out, c.OrganizationName+" "+c.SenderID+" "+c.Status)
	}
	slices.Sort(out)
	return out
}

func TestIntegrationSenderIDReviewAndDecisions(t *testing.T) {
	t.Parallel()
	f := newSenderIDFixture(t)
	sa := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", RoleOperations)
	fin := f.invite(t, sa, "finance@admin.example.invalid", RoleFinance)
	sp := f.stepUp(t, sa, f.signIn(t, sa))
	a, ownerA := f.organization(t, sp, "Alpha Retail")
	b, ownerB := f.organization(t, sp, "Beta Retail")
	ra := f.request(t, a, ownerA, "BRAND")
	rb := f.request(t, b, ownerB, "Brand") // the same sender ID under the comparison rule
	ro := f.request(t, a, ownerA, "OTHER")

	// Finance has no sender ID permission (G8-12).
	fg := f.signIn(t, fin)
	if _, _, err := f.svc.ListSenderIDQueue(f.ctx, fg.Principal, "", 0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("queue(finance) = %v", err)
	}
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, f.stepUp(t, fin, fg), a, ra, SenderIDDecision{Reason: testReason,
		ProvisioningReference: "PROV-1"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("approve(finance) = %v", err)
	}

	// The queue: oldest first, with the conflict indicator, through the reviewer pool; the read is audited once.
	og := f.signIn(t, ops)
	queue, next, err := f.svc.ListSenderIDQueue(f.ctx, og.Principal, "", 2)
	if err != nil || len(queue) != 2 || next == "" {
		t.Fatalf("queue = %d entries, next %q, %v", len(queue), next, err)
	}
	if queue[0].RequestID != ra || queue[0].OrganizationName != "Alpha Retail" || queue[0].Purpose != "Order and delivery notifications" ||
		strings.Join(conflictsOf(queue[0]), ",") != "Beta Retail Brand pending" || queue[0].CurrentStatus != "" {
		t.Errorf("first entry = %+v, conflicts %v", queue[0], conflictsOf(queue[0]))
	}
	if queue[1].RequestID != rb || strings.Join(conflictsOf(queue[1]), ",") != "Alpha Retail BRAND pending" {
		t.Errorf("second entry conflicts = %v", conflictsOf(queue[1]))
	}
	rest, next2, err := f.svc.ListSenderIDQueue(f.ctx, og.Principal, next, 2)
	if err != nil || len(rest) != 1 || rest[0].RequestID != ro || len(rest[0].Conflicts) != 0 || next2 != "" {
		t.Fatalf("second page = %+v, %q, %v", rest, next2, err)
	}
	if _, _, err := f.svc.ListSenderIDQueue(f.ctx, og.Principal, "not-a-cursor", 0); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("bad cursor = %v", err)
	}
	if _, _, err := f.svc.ListSenderIDQueue(f.ctx, og.Principal, "", 2); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'sender_id_requests.list'`); n != 2 {
		t.Errorf("%d queue reads recorded, want 2 (two distinct pages, the repeat deduplicated)", n)
	}

	// Decisions need fresh MFA, a reason and, for an approval, M360's provisioning reference.
	decision := SenderIDDecision{Reason: testReason, ProvisioningReference: "M360-PROV-0001"}
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, og.Principal, a, ra, decision); !errors.Is(err, ErrStepUpRequired) {
		t.Fatalf("approve(no fresh MFA) = %v", err)
	}
	op := f.stepUp(t, ops, og)
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, op, a, ra, SenderIDDecision{Reason: "short"}); !errors.Is(err, ErrInvalidReason) {
		t.Fatalf("approve(short reason) = %v", err)
	}
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, op, a, ra, SenderIDDecision{Reason: testReason}); !errors.Is(err, ErrInvalidProvisioningReference) {
		t.Fatalf("approve(no provisioning reference) = %v", err)
	}
	// A request is found only in its own organization's context.
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, op, b, ra, decision); !errors.Is(err, ErrNotFound) {
		t.Fatalf("approve(another organization's request) = %v", err)
	}
	change, err := f.svc.ApproveSenderIDRequest(f.ctx, op, a, ra, decision)
	if err != nil || change.SenderID != "BRAND" || change.StatusAfter != "approved" || change.ApprovalGeneration != 1 ||
		change.RequestID == nil || *change.RequestID != ra {
		t.Fatalf("approve = %+v, %v", change, err)
	}
	if got := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'sender_id.approve' AND outcome = 'success'
		AND target_type = 'sender_id' AND target_id = 'BRAND' AND target_tenant_id = $1 AND fresh_mfa AND reason = $2
		AND details->>'provisioning_reference' = 'M360-PROV-0001' AND details->>'request_id' = $3
		AND (details->>'approval_generation')::int = 1 AND actor_role = 'operations'`, uuid(a), testReason, idString(ra)); got != 1 {
		t.Errorf("%d platform audit approvals with every field", got)
	}
	tenantA := f.tenantEvents(t, a)
	if !slices.Contains(tenantA, "sender_id.approve success platform_operator true") {
		t.Errorf("organization audit = %v", tenantA)
	}
	if n := f.count(t, `SELECT count(*) FROM security_audit_events WHERE tenant_id = $1 AND details::text LIKE '%M360-PROV%'`, uuid(a)); n != 0 {
		t.Errorf("the organization's audit log holds the provisioning reference %d times", n)
	}

	// The second decision on a request, and an approval of a sender ID another organization holds, are refused
	// and recorded.
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, op, a, ra, decision); !errors.Is(err, ErrSenderIDState) {
		t.Errorf("approve twice = %v", err)
	}
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, op, b, rb, decision); !errors.Is(err, ErrSenderIDHeldElsewhere) {
		t.Errorf("approve a sender ID held elsewhere = %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'sender_id.approve' AND outcome = 'denied'
		AND details->>'failure_reason' IN ('invalid_state', 'sender_id_conflict')`); n != 2 {
		t.Errorf("%d recorded refusals, want 2", n)
	}
	// The queue now shows Alpha's holding as the conflict of Beta's request.
	queue, _, err = f.svc.ListSenderIDQueue(f.ctx, og.Principal, "", 0)
	if err != nil || len(queue) != 2 || queue[0].RequestID != rb || strings.Join(conflictsOf(queue[0]), ",") != "Alpha Retail BRAND approved" {
		t.Fatalf("queue after approval = %+v, %v", queue, err)
	}

	// Rejection needs a reason for the customer.
	if _, err := f.svc.RejectSenderIDRequest(f.ctx, op, b, rb, SenderIDDecision{Reason: testReason}); !errors.Is(err, ErrCustomerReasonRequired) {
		t.Errorf("reject without a customer reason = %v", err)
	}
	if _, err := f.svc.RejectSenderIDRequest(f.ctx, op, b, rb, SenderIDDecision{Reason: testReason,
		CustomerReason: "Another organization holds this sender ID."}); err != nil {
		t.Fatal(err)
	}

	// Status changes: suspend, reinstate, revoke; revoked is terminal.
	statusChange := func(action Action, sender string, d SenderIDDecision) error {
		_, err := f.svc.ChangeSenderIDStatus(f.ctx, op, a, sender, action, d)
		return err
	}
	withReason := SenderIDDecision{Reason: testReason, CustomerReason: "Brand owner raised a complaint."}
	if err := statusChange(ActionSenderIDSuspend, "BRAND", SenderIDDecision{Reason: testReason}); !errors.Is(err, ErrCustomerReasonRequired) {
		t.Errorf("suspend without a customer reason = %v", err)
	}
	if err := statusChange(ActionSenderIDSuspend, "UNKNOWN", withReason); !errors.Is(err, ErrNotFound) {
		t.Errorf("suspend an unknown sender ID = %v", err)
	}
	if err := statusChange(ActionSenderIDSuspend, "\tBAD", withReason); !errors.Is(err, ErrInvalidSenderID) {
		t.Errorf("suspend an invalid sender ID = %v", err)
	}
	for _, step := range []struct {
		action Action
		want   error
	}{
		{ActionSenderIDReinstate, ErrSenderIDState}, {ActionSenderIDSuspend, nil}, {ActionSenderIDReinstate, nil},
		{ActionSenderIDRevoke, nil}, {ActionSenderIDSuspend, ErrSenderIDState}, {ActionSenderIDRevoke, ErrSenderIDState},
	} {
		if err := statusChange(step.action, "BRAND", withReason); !errors.Is(err, step.want) {
			t.Errorf("%s = %v, want %v", step.action, err, step.want)
		}
	}
	if _, err := f.svc.ChangeSenderIDStatus(f.ctx, op, a, "BRAND", ActionSenderIDApprove, withReason); err == nil {
		t.Error("ChangeSenderIDStatus accepted an approval")
	}

	// The organization view: sender IDs, requests and history, read in its context and audited.
	view, err := f.svc.OrganizationSenderIDs(f.ctx, op, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.SenderIDs) != 1 || view.SenderIDs[0].Status != "revoked" || view.SenderIDs[0].Dispatchable || len(view.Requests) != 2 {
		t.Errorf("view = %+v", view)
	}
	var events []string
	for _, e := range view.History {
		events = append(events, e.Event)
	}
	if strings.Join(events, ",") != "revoked,reinstated,suspended,approved,requested,requested" {
		t.Errorf("history = %v", events)
	}
	if f.count(t, `SELECT count(*) FROM platform_admin_audit_events WHERE action = 'tenant_data.read' AND details->>'data_area' = 'sender_ids'
		AND target_tenant_id = $1`, uuid(a)) != 1 {
		t.Error("organization sender ID read not audited")
	}
	if _, err := f.svc.OrganizationSenderIDs(f.ctx, fg.Principal, a); !errors.Is(err, ErrForbidden) {
		t.Errorf("view(finance) = %v", err)
	}
	if _, err := f.svc.OrganizationSenderIDs(f.ctx, op, [16]byte{1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("view(unknown) = %v", err)
	}

	// After the revocation, Beta can be approved on a new request.
	rb2 := f.request(t, b, ownerB, "Brand")
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, op, b, rb2, decision); err != nil {
		t.Errorf("approve after the holder's revocation = %v", err)
	}
}

// A decision does not wait long behind a dispatcher's lock on the sender ID: it fails with ErrSenderIDBusy and
// changes nothing (G8-73 "Timeouts").
func TestIntegrationSenderIDDecisionBusy(t *testing.T) {
	t.Parallel()
	f := newSenderIDFixture(t)
	sa := f.firstSuperAdmin(t)
	sp := f.stepUp(t, sa, f.signIn(t, sa))
	a, owner := f.organization(t, sp, "Gamma Retail")
	r := f.request(t, a, owner, "GAMMA")
	if _, err := f.svc.ApproveSenderIDRequest(f.ctx, sp, a, r, SenderIDDecision{Reason: testReason, ProvisioningReference: "PROV-2"}); err != nil {
		t.Fatal(err)
	}
	tx, err := f.super.Pool().Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(f.ctx) }() //nolint:errcheck // rolled back after the check
	if _, err := tx.Exec(f.ctx, `SELECT 1 FROM sender_ids WHERE tenant_id = $1 FOR SHARE`, uuid(a)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = f.svc.ChangeSenderIDStatus(f.ctx, sp, a, "GAMMA", ActionSenderIDSuspend,
		SenderIDDecision{Reason: testReason, CustomerReason: "Brand owner raised a complaint."})
	if !errors.Is(err, ErrSenderIDBusy) || time.Since(start) > senderid.LockTimeout+3*time.Second {
		t.Fatalf("suspend behind a lock = %v after %s", err, time.Since(start))
	}
	if err := tx.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM sender_ids WHERE tenant_id = $1 AND status = 'approved'`, uuid(a)); n != 1 {
		t.Error("the refused suspension changed the sender ID")
	}
}

// The reviewer role (G8-59, DG-6 acceptance test 3): pending requests only, granted columns only, read only.
func TestIntegrationSenderIDReviewerRole(t *testing.T) {
	t.Parallel()
	f := newSenderIDFixture(t)
	sa := f.firstSuperAdmin(t)
	sp := f.stepUp(t, sa, f.signIn(t, sa))
	a, owner := f.organization(t, sp, "Delta Retail")
	decided := f.request(t, a, owner, "DECIDED")
	f.request(t, a, owner, "PENDING")
	if _, err := f.svc.RejectSenderIDRequest(f.ctx, sp, a, decided, SenderIDDecision{Reason: testReason,
		CustomerReason: "Not a registered brand of yours."}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.review.Pool().QueryRow(f.ctx, `SELECT count(*) FROM sender_id_requests`).Scan(&n); err != nil || n != 1 {
		t.Errorf("reviewer sees %d requests (%v), want only the pending one", n, err)
	}
	for _, stmt := range []string{
		`SELECT customer_reason FROM sender_id_requests`,
		`SELECT requested_by FROM sender_id_requests`,
		`SELECT authorized_until FROM sender_ids`,
		`SELECT count(*) FROM messages`,
		`SELECT count(*) FROM sender_id_lifecycle_events`,
		`SELECT count(*) FROM security_audit_events`,
		`SELECT count(*) FROM platform_admin_audit_events`,
		`UPDATE sender_id_requests SET status = 'withdrawn'`,
		`DELETE FROM sender_id_requests`,
		`INSERT INTO sender_id_keys (comparison_key, comparison_rule_version) VALUES ('x', 1)`,
	} {
		if _, err := f.review.Pool().Exec(f.ctx, stmt); err == nil {
			t.Errorf("reviewer ran: %s", stmt)
		}
	}
	// A service without the reviewer pool refuses the queue.
	plain := f.newService(t, f.keys)
	if _, _, err := plain.ListSenderIDQueue(f.ctx, sp, "", 0); !errors.Is(err, ErrNoReviewDB) {
		t.Errorf("queue without the reviewer pool = %v", err)
	}
}
