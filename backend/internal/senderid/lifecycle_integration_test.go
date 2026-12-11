//go:build integration

package senderid_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Integration tests of the sender ID lifecycle (G8-62 to G8-71) against a throwaway database: requests as sms_app,
// decisions as sms_admin, inspection as the bootstrap superuser.

type env struct {
	t        *testing.T
	ctx      context.Context
	app      *database.DB // sms_app: the client portal
	platform *database.DB // sms_admin: the admin application
	super    *database.DB // bootstrap superuser: inspection only
	svc      *senderid.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	app, err := database.Open(ctx, roles.App, "sms-senderid-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	super, err := database.Open(ctx, roles.Admin, "sms-senderid-test-super")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(super.Close)
	return &env{t: t, ctx: ctx, app: app, platform: senderidtest.AdminDB(t, ctx, roles), super: super, svc: senderid.NewService(app)}
}

// org creates an active organization with an owner and returns both.
func (e *env) org(name string) (tenancy.ID, [16]byte) {
	e.t.Helper()
	repo := tenancy.NewRepository(e.app.Pool())
	tn, err := repo.Create(e.ctx, name)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := repo.Activate(e.ctx, tn.ID); err != nil {
		e.t.Fatal(err)
	}
	accounts, err := portal.NewService(e.app)
	if err != nil {
		e.t.Fatal(err)
	}
	u, err := accounts.CreateUser(e.ctx, tn.ID, strings.ToLower(strings.ReplaceAll(name, " ", ""))+"@example.invalid",
		portal.RoleOwner, "a long synthetic password")
	if err != nil {
		e.t.Fatal(err)
	}
	return tn.ID, u.ID
}

func (e *env) request(tid tenancy.ID, owner [16]byte, sender string) senderid.Request {
	e.t.Helper()
	r, err := e.svc.Submit(e.ctx, tid, owner, senderid.NewRequest{SenderID: sender, Purpose: "Order notifications for our customers"})
	if err != nil {
		e.t.Fatalf("Submit(%q): %v", sender, err)
	}
	return r
}

// decide runs one decision as sms_admin in the organization's context.
func (e *env) decide(tid tenancy.ID, f func(tx pgx.Tx) (senderid.Result, error)) (senderid.Result, error) {
	var res senderid.Result
	err := e.platform.InTenantTx(e.ctx, tid, func(tx pgx.Tx) error {
		var err error
		res, err = f(tx)
		return err
	})
	return res, err
}

var approval = senderid.Decision{ProvisioningReference: "M360-PROV-TEST-0001"}

func (e *env) approve(tid tenancy.ID, requestID [16]byte) (senderid.Result, error) {
	return e.decide(tid, func(tx pgx.Tx) (senderid.Result, error) {
		return senderid.ApproveRequest(e.ctx, tx, tid, requestID, senderid.Operator, approval)
	})
}

func (e *env) change(tid tenancy.ID, sender string, f func(context.Context, pgx.Tx, tenancy.ID, string, senderid.Actor, senderid.Decision) (senderid.Result, error)) error {
	_, err := e.decide(tid, func(tx pgx.Tx) (senderid.Result, error) {
		return f(e.ctx, tx, tid, sender, senderid.Operator, senderid.Decision{CustomerReason: "Brand owner raised a complaint."})
	})
	return err
}

func superValue[T any](e *env, sql string, args ...any) T {
	e.t.Helper()
	var v T
	if err := e.super.Pool().QueryRow(e.ctx, sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func superStrings(e *env, sql string, args ...any) []string {
	e.t.Helper()
	rows, err := e.super.Pool().Query(e.ctx, sql, args...)
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

// The Go comparison rule and the database function agree (rule version 1).
func TestIntegrationComparisonKeyAgreesWithDatabase(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, in := range []string{"EXAMPLECO", "ExampleCo", " ExampleCo  ", "\tExampleCo", "BANK-1", "Ünïcode", "ＥＸＡＭＰＬＥ",
		"EXAMPLEİ", "a b", "   ", "ABCDEFGHIJKLMNOPQRSTUVWXYZ abcdefghijklmnopqrstuvwxyz 0123456789"} {
		if got, want := superValue[string](e, "SELECT sender_id_comparison_key_v1($1)", in), senderid.ComparisonKey(in); got != want {
			t.Errorf("sender_id_comparison_key_v1(%q) = %q, ComparisonKey = %q", in, got, want)
		}
	}
}

// A request, its approval, and every record the approval writes (DG-10.9) in one transaction.
func TestIntegrationRequestAndApproval(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, owner := e.org("Approval Co")
	r := e.request(a, owner, "ACME")

	res, err := e.approve(a, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.SenderID != "ACME" || res.StatusBefore != "" || res.StatusAfter != senderid.StatusApproved || res.Generation != 1 {
		t.Errorf("result = %+v", res)
	}
	if got := superValue[string](e, `SELECT status || ' ' || coalesce(customer_reason, '-') || ' ' || (decided_at IS NOT NULL)::text
		FROM sender_id_requests WHERE id = $1`, r.ID); got != "approved - true" {
		t.Errorf("request = %s", got)
	}
	if got := superValue[string](e, `SELECT status || ' ' || approval_generation || ' ' || comparison_key || ' ' || authorized_until::text
		FROM sender_ids WHERE tenant_id = $1 AND sender_id = 'ACME'`, a); got != "approved 1 acme infinity" {
		t.Errorf("projection = %s", got)
	}
	if got := superValue[string](e, `SELECT original_value || ' ' || status || ' ' || mode || ' ' || approval_generation
		FROM sender_id_holders WHERE comparison_key = 'acme' AND target_tenant_id = $1`, a); got != "ACME approved exclusive 1" {
		t.Errorf("holder = %s", got)
	}
	if got := superStrings(e, `SELECT event || ' ' || actor_type || ' ' || source || ' ' || coalesce(status_after, '-') || ' ' ||
		coalesce(provisioning_reference, '-') FROM sender_id_lifecycle_events WHERE tenant_id = $1 ORDER BY occurred_at, id`, a); strings.Join(got, "\n") !=
		"requested portal_user portal - -\napproved platform_operator admin approved M360-PROV-TEST-0001" {
		t.Errorf("history:\n%s", strings.Join(got, "\n"))
	}
	audit := superStrings(e, `SELECT action || ' ' || actor_type || ' ' || coalesce(target_type, '-') || ' ' || details::text
		FROM security_audit_events WHERE tenant_id = $1 AND action LIKE 'sender_id.%' ORDER BY occurred_at, id`, a)
	if len(audit) != 2 || !strings.HasPrefix(audit[0], "sender_id.request portal_user sender_id_request") ||
		!strings.HasPrefix(audit[1], "sender_id.approve platform_operator sender_id_request") {
		t.Errorf("audit:\n%s", strings.Join(audit, "\n"))
	}
	// The customer-visible log never holds the provisioning reference or an administrator identity.
	for _, ev := range audit {
		if strings.Contains(ev, "M360-PROV") || strings.Contains(ev, "admin_user") {
			t.Errorf("customer audit event leaks internal data: %s", ev)
		}
	}

	// A second decision on the request finds it decided; an unknown request is not found.
	if _, err := e.approve(a, r.ID); !errors.Is(err, senderid.ErrRequestNotPending) {
		t.Errorf("second approval: %v", err)
	}
	if _, err := e.approve(a, [16]byte{1}); !errors.Is(err, senderid.ErrNotFound) {
		t.Errorf("unknown request: %v", err)
	}
	// An operator's approval needs the provisioning reference (R7).
	r2 := e.request(a, owner, "ACME2")
	if _, err := e.decide(a, func(tx pgx.Tx) (senderid.Result, error) {
		return senderid.ApproveRequest(e.ctx, tx, a, r2.ID, senderid.Operator, senderid.Decision{})
	}); !errors.Is(err, senderid.ErrInvalidProvisioningReference) {
		t.Errorf("approval without a provisioning reference: %v", err)
	}
	// The organization's list shows it dispatchable.
	list, err := e.svc.ListSenderIDs(e.ctx, a)
	if err != nil || len(list) != 1 || list[0].Value != "ACME" || !list[0].Dispatchable {
		t.Errorf("ListSenderIDs = %+v, %v", list, err)
	}
}

// Concurrent decisions on one request: exactly one succeeds (DG-10 acceptance test 1).
func TestIntegrationConcurrentDecisions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, owner := e.org("Race Co")
	r := e.request(a, owner, "RACE")
	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				_, errs[i] = e.approve(a, r.ID)
			} else {
				_, errs[i] = e.decide(a, func(tx pgx.Tx) (senderid.Result, error) {
					return senderid.RejectRequest(e.ctx, tx, a, r.ID, senderid.Operator, senderid.Decision{CustomerReason: "Not a registered brand of yours."})
				})
			}
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, senderid.ErrRequestNotPending):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("%d decisions succeeded, want 1", ok)
	}
}

// One organization per sender ID (G8-69), compared by the rule's key.
func TestIntegrationOneOrganizationPerSenderID(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, ownerA := e.org("Holder Co")
	b, ownerB := e.org("Other Co")
	ra := e.request(a, ownerA, "SHOP")
	rb := e.request(b, ownerB, "Shop") // the same sender ID by the comparison rule; pending together is allowed
	if _, err := e.approve(a, ra.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.approve(b, rb.ID); !errors.Is(err, senderid.ErrHeldByAnotherOrganization) {
		t.Errorf("approval of a sender ID another organization holds: %v", err)
	}
	if got := superValue[string](e, "SELECT status FROM sender_id_requests WHERE id = $1", rb.ID); got != "pending" {
		t.Errorf("refused approval changed the request: %s", got)
	}
	// The holder cannot request it again, in any spelling.
	if _, err := e.svc.Submit(e.ctx, a, ownerA, senderid.NewRequest{SenderID: "shop", Purpose: "Order notifications again"}); !errors.Is(err, senderid.ErrAlreadyHeld) {
		t.Errorf("request for a held sender ID: %v", err)
	}
	// After A's revocation, B can be approved.
	if err := e.change(a, "SHOP", senderid.Revoke); err != nil {
		t.Fatal(err)
	}
	if _, err := e.approve(b, rb.ID); err != nil {
		t.Errorf("approval after the holder's revocation: %v", err)
	}
}

// The state machine: suspend, reinstate, revoke; revoked is terminal for its generation; a new approval is a new
// generation (DG-10 acceptance test 1).
func TestIntegrationStateMachine(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, owner := e.org("States Co")
	r := e.request(a, owner, "STATE")
	if _, err := e.approve(a, r.ID); err != nil {
		t.Fatal(err)
	}
	status := func() string {
		return superValue[string](e, `SELECT status || ' ' || approval_generation || ' ' || coalesce(comparison_key, '-')
			FROM sender_ids WHERE tenant_id = $1 AND sender_id = 'STATE'`, a)
	}
	if err := e.change(a, "STATE", senderid.Reinstate); !errors.Is(err, senderid.ErrInvalidTransition) {
		t.Errorf("reinstate an approved sender ID: %v", err)
	}
	if err := e.change(a, "STATE", senderid.Suspend); err != nil || status() != "suspended 1 state" {
		t.Errorf("suspend: %v, %s", err, status())
	}
	if got := superValue[string](e, "SELECT status || ' ' || coalesce(dispatch_ref, '-') FROM sender_id_holders WHERE target_tenant_id = $1", a); got != "suspended -" {
		t.Errorf("suspended holder = %s", got)
	}
	if err := e.change(a, "STATE", senderid.Suspend); !errors.Is(err, senderid.ErrInvalidTransition) {
		t.Errorf("suspend twice: %v", err)
	}
	if err := e.change(a, "STATE", senderid.Reinstate); err != nil || status() != "approved 1 state" {
		t.Errorf("reinstate: %v, %s", err, status())
	}
	if err := e.change(a, "STATE", senderid.Revoke); err != nil || status() != "revoked 1 -" {
		t.Errorf("revoke: %v, %s", err, status())
	}
	if n := superValue[int](e, "SELECT count(*) FROM sender_id_holders WHERE target_tenant_id = $1", a); n != 0 {
		t.Errorf("%d holders after revocation", n)
	}
	if got := superValue[string](e, "SELECT state_ref || ' ' || (revoked_at IS NOT NULL)::text FROM sender_id_generations WHERE tenant_id = $1 AND approval_generation = 1", a); got != "revoked true" {
		t.Errorf("generation 1 = %s", got)
	}
	for name, f := range map[string]func(context.Context, pgx.Tx, tenancy.ID, string, senderid.Actor, senderid.Decision) (senderid.Result, error){
		"suspend": senderid.Suspend, "reinstate": senderid.Reinstate, "revoke": senderid.Revoke,
	} {
		if err := e.change(a, "STATE", f); err == nil {
			t.Errorf("%s a revoked sender ID succeeded", name)
		}
	}
	// Reasons for the customer are required where G8-70 says so.
	if _, err := e.decide(a, func(tx pgx.Tx) (senderid.Result, error) {
		return senderid.Suspend(e.ctx, tx, a, "STATE", senderid.Operator, senderid.Decision{})
	}); !errors.Is(err, senderid.ErrCustomerReasonRequired) {
		t.Errorf("suspension without a reason: %v", err)
	}
	// A new request and approval: generation 2.
	r2 := e.request(a, owner, "STATE")
	res, err := e.approve(a, r2.ID)
	if err != nil || res.Generation != 2 || res.StatusBefore != senderid.StatusRevoked || status() != "approved 2 state" {
		t.Errorf("re-approval: %+v, %v, %s", res, err, status())
	}
	got := superStrings(e, `SELECT event || ' ' || coalesce(status_before, '-') || '>' || coalesce(status_after, '-') || ' ' ||
		coalesce(approval_generation::text, '-') FROM sender_id_lifecycle_events WHERE tenant_id = $1 ORDER BY occurred_at, id`, a)
	want := "requested ->- -\napproved ->approved 1\nsuspended approved>suspended 1\nreinstated suspended>approved 1\n" +
		"revoked approved>revoked 1\nrequested ->- -\napproved revoked>approved 2"
	if strings.Join(got, "\n") != want {
		t.Errorf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
}

// Requests: duplicates, the pending limit, withdrawal, rejection.
func TestIntegrationRequests(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, owner := e.org("Requests Co")
	first := e.request(a, owner, "FIRST")
	// The same sender ID under the comparison rule, in any case (G8-78).
	for _, again := range []string{"FIRST", "first"} {
		if _, err := e.svc.Submit(e.ctx, a, owner, senderid.NewRequest{SenderID: again, Purpose: "The same sender ID again"}); !errors.Is(err, senderid.ErrDuplicatePending) {
			t.Errorf("duplicate pending request %q: %v", again, err)
		}
	}
	if _, err := e.svc.Submit(e.ctx, a, owner, senderid.NewRequest{SenderID: "TWELVECHARSX", Purpose: "Too long for M360"}); !errors.Is(err, senderid.ErrInvalidSenderID) {
		t.Errorf("12 characters: %v", err)
	}
	for i := range senderid.MaxPendingRequests - 1 {
		e.request(a, owner, "PEND"+string(rune('A'+i)))
	}
	if _, err := e.svc.Submit(e.ctx, a, owner, senderid.NewRequest{SenderID: "ONEMORE", Purpose: "Over the pending limit"}); !errors.Is(err, senderid.ErrTooManyPending) {
		t.Errorf("eleventh pending request: %v", err)
	}
	if err := e.svc.Withdraw(e.ctx, a, owner, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Withdraw(e.ctx, a, owner, first.ID); !errors.Is(err, senderid.ErrRequestNotWithdraw) {
		t.Errorf("withdraw twice: %v", err)
	}
	if _, err := e.approve(a, first.ID); !errors.Is(err, senderid.ErrRequestNotPending) {
		t.Errorf("approve a withdrawn request: %v", err)
	}
	e.request(a, owner, "ONEMORE") // a slot is free again
	pendA, _, err := e.svc.ListRequests(e.ctx, a, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range pendA {
		if r.SenderID == "PENDA" {
			if err := e.svc.Withdraw(e.ctx, a, owner, r.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	rejected := e.request(a, owner, "FIRST")
	if _, err := e.decide(a, func(tx pgx.Tx) (senderid.Result, error) {
		return senderid.RejectRequest(e.ctx, tx, a, rejected.ID, senderid.Operator, senderid.Decision{})
	}); !errors.Is(err, senderid.ErrCustomerReasonRequired) {
		t.Errorf("rejection without a reason: %v", err)
	}
	b, ownerB := e.org("Other Requests Co")
	if err := e.svc.Withdraw(e.ctx, b, ownerB, rejected.ID); !errors.Is(err, senderid.ErrRequestNotFound) {
		t.Errorf("another organization's request: %v", err)
	}
	list, _, err := e.svc.ListRequests(e.ctx, a, nil, 100)
	if err != nil || len(list) != 12 || list[0].SenderID != "FIRST" || list[len(list)-1].Status != senderid.RequestWithdrawn {
		t.Errorf("ListRequests: %d, %v", len(list), err)
	}
	if other, _, err := e.svc.ListRequests(e.ctx, b, nil, 100); err != nil || len(other) != 0 {
		t.Errorf("another organization sees %d requests, %v", len(other), err)
	}
}

// Each decision writes all its records or none: a failure of the history insert rolls the approval back.
func TestIntegrationDecisionIsAtomic(t *testing.T) {
	e := newEnv(t)
	a, owner := e.org("Atomic Co")
	r := e.request(a, owner, "ATOMIC")
	if _, err := e.super.Pool().Exec(e.ctx, "REVOKE INSERT ON sender_id_lifecycle_events FROM sms_admin"); err != nil {
		t.Fatal(err)
	}
	_, err := e.approve(a, r.ID)
	if _, gerr := e.super.Pool().Exec(e.ctx, `GRANT INSERT (tenant_id, sender_id, request_id, event, status_before, status_after,
		approval_generation, actor_type, source, customer_reason, provisioning_reference) ON sender_id_lifecycle_events TO sms_admin`); gerr != nil {
		t.Fatal(gerr)
	}
	if err == nil {
		t.Fatal("approval without its history succeeded")
	}
	if got := superValue[string](e, `SELECT (SELECT status FROM sender_id_requests WHERE id = $1) || ' ' ||
		(SELECT count(*) FROM sender_ids WHERE tenant_id = $2) || ' ' || (SELECT count(*) FROM sender_id_holders) || ' ' ||
		(SELECT count(*) FROM security_audit_events WHERE tenant_id = $2 AND action = 'sender_id.approve')`, r.ID, a); got != "pending 0 0 0" {
		t.Errorf("after the failed approval: %s", got)
	}
	if _, err := e.approve(a, r.ID); err != nil {
		t.Errorf("approval after the grant: %v", err)
	}
}

// A status change does not wait long behind the dispatcher: a lock not granted within LockTimeout is ErrBusy (503).
func TestIntegrationDecisionLockTimeout(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, owner := e.org("Busy Co")
	r := e.request(a, owner, "BUSY")
	if _, err := e.approve(a, r.ID); err != nil {
		t.Fatal(err)
	}
	// The dispatcher's boundary holds the projection FOR SHARE.
	tx, err := e.app.Pool().Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }() //nolint:errcheck // rolled back after the check
	if _, err := tx.Exec(e.ctx, "SELECT set_config('app.tenant_id', $1, true)", a.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(e.ctx, "SELECT 1 FROM sender_ids WHERE tenant_id = $1 AND sender_id = 'BUSY' FOR SHARE", a); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = e.change(a, "BUSY", senderid.Suspend)
	if !senderid.IsBusy(err) || time.Since(start) > senderid.LockTimeout+3*time.Second {
		t.Errorf("suspension behind a boundary lock: %v after %s", err, time.Since(start))
	}
	if err := tx.Rollback(e.ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.change(a, "BUSY", senderid.Suspend); err != nil {
		t.Errorf("suspension after the lock: %v", err)
	}
}

// The application role cannot approve, change or delete sender IDs (only sms_admin decides).
func TestIntegrationApplicationRoleCannotDecide(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, owner := e.org("Guard Co")
	r := e.request(a, owner, "GUARD")
	if _, err := e.approve(a, r.ID); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"INSERT INTO sender_ids (tenant_id, sender_id, status, dispatch_ref, comparison_key) VALUES ($1, 'NEW', 'approved', 'approved', 'new')",
		"UPDATE sender_ids SET status = 'suspended', dispatch_ref = NULL WHERE tenant_id = $1",
		"UPDATE sender_ids SET status_changed_at = now() WHERE tenant_id = $1",
		"DELETE FROM sender_ids WHERE tenant_id = $1",
		"UPDATE sender_id_requests SET status = 'approved', decided_at = now() WHERE tenant_id = $1",
		"DELETE FROM sender_id_holders WHERE target_tenant_id = $1",
	} {
		err := e.app.InTenantTx(e.ctx, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(e.ctx, stmt, a)
			return err
		})
		if err == nil {
			t.Errorf("sms_app ran: %s", stmt)
		}
	}
	if got := superValue[string](e, "SELECT status FROM sender_ids WHERE tenant_id = $1", a); got != "approved" {
		t.Errorf("sender ID changed by sms_app: %s", got)
	}
}

// The smsctl fixture (G8-67): source fixture, actor system, via smsctl, idempotent; it obeys G8-69.
func TestIntegrationFixture(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, _ := e.org("Fixture Co")
	b, _ := e.org("Fixture Other Co")
	fixture := func(tid tenancy.ID, sender string) (bool, error) {
		var approved bool
		err := e.platform.InTenantTx(e.ctx, tid, func(tx pgx.Tx) error {
			var err error
			approved, err = senderid.ApproveFixture(e.ctx, tx, tid, sender)
			return err
		})
		return approved, err
	}
	if ok, err := fixture(a, "A LONGER LEGACY SENDER ID"); err != nil || !ok {
		t.Fatalf("fixture: %v, %v", ok, err)
	}
	if ok, err := fixture(a, "A LONGER LEGACY SENDER ID"); err != nil || ok {
		t.Errorf("fixture again: %v, %v", ok, err)
	}
	if _, err := fixture(b, "a longer legacy sender id"); !errors.Is(err, senderid.ErrHeldByAnotherOrganization) {
		t.Errorf("fixture for a sender ID another organization holds: %v", err)
	}
	if got := superValue[string](e, `SELECT r.source || ' ' || r.status || ' ' || l.actor_type || ' ' || l.source || ' ' || (a.details->>'via')
		FROM sender_id_requests r JOIN sender_id_lifecycle_events l ON l.request_id = r.id
		JOIN security_audit_events a ON a.tenant_id = r.tenant_id AND a.action = 'sender_id.approve'
		WHERE r.tenant_id = $1`, a); got != "fixture approved system fixture smsctl" {
		t.Errorf("fixture records = %s", got)
	}
}
