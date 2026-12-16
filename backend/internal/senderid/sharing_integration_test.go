//go:build integration

package senderid_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Integration tests of sender ID sharing authorizations (pull request 8.5b; closure specification §1.1, TD-3,
// TD-17). Every commit must keep P1 (one exclusive holder, or every holder under the same active authorization)
// and P2 (an approved projection equals an approved holder); checkInvariants reads both after each step.

// sharingAdmin creates a Super Admin record (as the superuser) to record terms and initiate operations.
func (e *env) sharingAdmin() [16]byte {
	e.t.Helper()
	return superValue[[16]byte](e, `INSERT INTO admin_users (email, role, status)
		VALUES ('sharing-' || gen_random_uuid() || '@example.invalid', 'super_admin', 'invited') RETURNING id`)
}

// auditFn records an initiating platform audit event (as the superuser, outside the operation's transaction:
// the tests check the registry, internal/admin writes the real record in the same transaction).
func (e *env) auditFn() senderid.AuditFunc {
	return func([16]byte) ([16]byte, error) {
		return superValue[[16]byte](e, `INSERT INTO platform_admin_audit_events (actor_type, action, outcome)
			VALUES ('system', 'sender_id_sharing.expire', 'success') RETURNING id`), nil
	}
}

func (e *env) terms(expires *time.Time) senderid.Terms {
	return senderid.Terms{DocumentReference: "DOC-SHARE-0001", DocumentDescription: "Letter of authorization (synthetic)",
		DocumentDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), ApprovalParty: "M360", ApprovalReference: "M360-APPROVAL-0001",
		ApprovalDate: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), CustomerNote: "Shared with your group companies under an authorization.",
		ExpiresAt: expires}
}

// platformTx runs fn in a platform transaction as sms_admin.
func (e *env) platformTx(fn func(tx pgx.Tx) error) error { return e.platform.InTx(e.ctx, fn) }

// run runs an operation's steps to the end, checking the invariants after each one.
func (e *env) run(op [16]byte) {
	e.t.Helper()
	for range 200 {
		tenant, ok, err := senderid.NextStep(e.ctx, e.platform.Pool(), op)
		if err != nil {
			e.t.Fatal(err)
		}
		if !ok {
			return
		}
		var out senderid.StepOutcome
		if err := e.platform.InTenantTx(e.ctx, tenant, func(tx pgx.Tx) error {
			var err error
			out, err = senderid.RunStep(e.ctx, tx, tenancy.ID(tenant), op)
			return err
		}); err != nil {
			e.t.Fatalf("step: %v", err)
		}
		e.checkInvariants()
		if out.Completed {
			return
		}
	}
	e.t.Fatal("operation did not finish")
}

func (e *env) checkInvariants() {
	e.t.Helper()
	if n := superValue[int64](e, `SELECT count(*) FROM sender_id_keys k WHERE EXISTS (SELECT 1 FROM sender_id_holders h WHERE h.comparison_key = k.comparison_key)
		AND NOT (
		  (k.mode = 'exclusive' AND (SELECT count(*) FROM sender_id_holders h WHERE h.comparison_key = k.comparison_key) = 1
		     AND NOT EXISTS (SELECT 1 FROM sender_id_holders h WHERE h.comparison_key = k.comparison_key AND h.authorization_id IS NOT NULL))
		  OR (k.mode = 'shared' AND EXISTS (SELECT 1 FROM sender_id_sharing_authorizations a WHERE a.id = k.active_authorization_id AND a.state = 'active')
		     AND NOT EXISTS (SELECT 1 FROM sender_id_holders h WHERE h.comparison_key = k.comparison_key
		                     AND h.authorization_id IS DISTINCT FROM k.active_authorization_id)))`); n != 0 {
		e.t.Errorf("P1 violated for %d sender IDs", n)
	}
	if n := superValue[int64](e, `SELECT count(*) FROM sender_ids s WHERE s.status = 'approved' AND NOT EXISTS (
		SELECT 1 FROM sender_id_holders h WHERE h.target_tenant_id = s.tenant_id AND h.original_value = s.sender_id
		  AND h.approval_generation = s.approval_generation AND h.status = 'approved' AND h.authorized_until = s.authorized_until)`); n != 0 {
		e.t.Errorf("P2 violated for %d projections", n)
	}
	if n := superValue[int64](e, `SELECT count(*) FROM sender_ids s WHERE s.status <> 'revoked'
		AND s.is_shared <> EXISTS (SELECT 1 FROM sender_id_holders h WHERE h.target_tenant_id = s.tenant_id
		                           AND h.original_value = s.sender_id AND h.mode = 'shared')`); n != 0 {
		e.t.Errorf("is_shared differs from the holder's mode for %d projections", n)
	}
}

func (e *env) share(in senderid.ShareRequest) (senderid.Recorded, error) {
	var rec senderid.Recorded
	err := e.platformTx(func(tx pgx.Tx) error {
		var err error
		rec, err = senderid.RecordShare(e.ctx, tx, in, e.auditFn())
		return err
	})
	return rec, err
}

func (e *env) renew(in senderid.RenewRequest) (senderid.Recorded, error) {
	var rec senderid.Recorded
	err := e.platformTx(func(tx pgx.Tx) error {
		var err error
		rec, err = senderid.RecordRenewal(e.ctx, tx, in, e.auditFn())
		return err
	})
	return rec, err
}

func (e *env) end(in senderid.EndRequest) (senderid.Recorded, error) {
	var rec senderid.Recorded
	err := e.platformTx(func(tx pgx.Tx) error {
		var err error
		rec, err = senderid.RecordEnd(e.ctx, tx, in, e.auditFn())
		return err
	})
	return rec, err
}

// held returns "status shared dispatchable" of an organization's sender ID ("" when it has none).
func (e *env) held(tid tenancy.ID, sender string) string {
	e.t.Helper()
	rows, err := e.super.Pool().Query(e.ctx, `SELECT status || ' ' || is_shared || ' ' || (status = 'approved' AND authorized_until > clock_timestamp())
		FROM sender_ids WHERE tenant_id = $1 AND sender_id = $2`, tid, sender)
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	if len(out) == 0 {
		return ""
	}
	return out[0]
}

func (e *env) authState(id [16]byte) string {
	return superValue[string](e, `SELECT state FROM sender_id_sharing_authorizations WHERE id = $1`, pgtype.UUID{Bytes: id, Valid: true})
}

func ptr[T any](v T) *T { return &v }

// The full lifecycle: exclusive to shared, a later member's approval, a non-member's refusal, renewal, a refused
// shortening, and the end with one organization keeping the sender ID.
func TestIntegrationSharingLifecycle(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.sharingAdmin()
	a, aOwner := e.org("Share Alpha")
	b, bOwner := e.org("Share Beta")
	c, cOwner := e.org("Share Gamma")
	d, dOwner := e.org("Share Delta")
	if _, err := e.approve(a, e.request(a, aOwner, "BRAND").ID); err != nil {
		t.Fatal(err)
	}
	reqB := e.request(b, bOwner, "Brand")
	if _, err := e.approve(b, reqB.ID); !errors.Is(err, senderid.ErrHeldByAnotherOrganization) {
		t.Fatalf("approval while A holds it exclusively: %v", err)
	}

	// Validation and refusals.
	expires := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Microsecond)
	base := senderid.ShareRequest{SenderID: "brand", Organizations: [][16]byte{a, b, c}, Terms: e.terms(&expires),
		ProvisioningReference: "M360-PROV-SHARE-1", RecordedBy: admin, Now: time.Now()}
	for name, in := range map[string]senderid.ShareRequest{
		"one member":   func() senderid.ShareRequest { r := base; r.Organizations = [][16]byte{a}; return r }(),
		"duplicates":   func() senderid.ShareRequest { r := base; r.Organizations = [][16]byte{a, a}; return r }(),
		"short note":   func() senderid.ShareRequest { r := base; r.Terms.CustomerNote = "short"; return r }(),
		"past expiry":  func() senderid.ShareRequest { r := base; r.Terms.ExpiresAt = ptr(time.Now().Add(-time.Hour)); return r }(),
		"no reference": func() senderid.ShareRequest { r := base; r.ProvisioningReference = ""; return r }(),
	} {
		if _, err := e.share(in); err == nil {
			t.Errorf("%s: recorded", name)
		}
	}
	if _, err := e.share(func() senderid.ShareRequest { r := base; r.Organizations = [][16]byte{b, c}; return r }()); !errors.Is(err, senderid.ErrHolderNotMember) {
		t.Errorf("holder not a member: %v", err)
	}
	if _, err := e.share(func() senderid.ShareRequest { r := base; r.SenderID = "NOBODY"; return r }()); !errors.Is(err, senderid.ErrNoHolder) {
		t.Errorf("unheld sender ID: %v", err)
	}

	rec, err := e.share(base)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Steps != 3 || rec.SenderID != "BRAND" {
		t.Fatalf("recorded = %+v", rec)
	}
	e.checkInvariants()
	if _, err := e.share(base); !errors.Is(err, senderid.ErrSharingExists) && !errors.Is(err, senderid.ErrOperationInProgress) {
		t.Errorf("second share: %v", err)
	}
	if err := e.change(a, "BRAND", senderid.Revoke); !errors.Is(err, senderid.ErrOperationInProgress) {
		t.Errorf("revocation during the operation: %v", err)
	}
	e.run(rec.OperationID)
	if got := e.authState(rec.AuthorizationID); got != "active" {
		t.Errorf("authorization = %s", got)
	}
	if got := e.held(a, "BRAND"); got != "approved true true" {
		t.Errorf("A = %q", got)
	}
	if got := e.held(b, "Brand"); got != "approved true true" {
		t.Errorf("B = %q", got)
	}
	if got := e.held(c, "brand"); got != "" {
		t.Errorf("C without a request = %q", got)
	}
	if got := superValue[string](e, `SELECT status FROM sender_id_requests WHERE id = $1`, pgtype.UUID{Bytes: reqB.ID, Valid: true}); got != "approved" {
		t.Errorf("B's request = %s", got)
	}
	if got := superValue[string](e, `SELECT string_agg(action, ',' ORDER BY occurred_at) FROM security_audit_events
		WHERE tenant_id = $1 AND action LIKE 'sender_id.%'`, a); got != "sender_id.request,sender_id.approve,sender_id.share" {
		t.Errorf("A's audit = %s", got)
	}
	// Customers never see other organizations: the note is the only text.
	if got := superValue[string](e, `SELECT details->>'customer_reason' FROM security_audit_events WHERE tenant_id = $1 AND action = 'sender_id.share'`, a); got != base.Terms.CustomerNote {
		t.Errorf("A's share reason = %q", got)
	}

	// A member's later request is approved under the authorization; a non-member's is refused.
	if _, err := e.approve(c, e.request(c, cOwner, "brand").ID); err != nil {
		t.Fatalf("member approval: %v", err)
	}
	e.checkInvariants()
	if got := e.held(c, "brand"); got != "approved true true" {
		t.Errorf("C = %q", got)
	}
	reqD := e.request(d, dOwner, "BRAND")
	if _, err := e.approve(d, reqD.ID); !errors.Is(err, senderid.ErrNotSharingMember) {
		t.Errorf("non-member approval: %v", err)
	}

	// Renewal: never shorter; holders are re-linked to the new terms.
	short := expires.Add(-time.Hour)
	if _, err := e.renew(senderid.RenewRequest{AuthorizationID: rec.AuthorizationID, Organizations: [][16]byte{a, b, c},
		Terms: e.terms(&short), RecordedBy: admin, Now: time.Now()}); !errors.Is(err, senderid.ErrSharingShortened) {
		t.Errorf("shortening renewal: %v", err)
	}
	if _, err := e.renew(senderid.RenewRequest{AuthorizationID: rec.AuthorizationID, Organizations: [][16]byte{a, b},
		Terms: e.terms(nil), RecordedBy: admin, Now: time.Now()}); !errors.Is(err, senderid.ErrHolderNotMember) {
		t.Errorf("renewal dropping a holder: %v", err)
	}
	ren, err := e.renew(senderid.RenewRequest{AuthorizationID: rec.AuthorizationID, Organizations: [][16]byte{a, b, c},
		Terms: e.terms(nil), RecordedBy: admin, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	e.run(ren.OperationID)
	if n := superValue[int64](e, `SELECT count(*) FROM sender_id_holders h JOIN sender_id_sharing_terms t ON t.id = h.terms_id
		WHERE h.authorization_id = $1 AND t.superseded_at IS NULL AND h.authorized_until = 'infinity'`,
		pgtype.UUID{Bytes: rec.AuthorizationID, Valid: true}); n != 3 {
		t.Errorf("holders on the renewed terms = %d", n)
	}

	// The end: B and C are revoked with the reason, A keeps the sender ID alone.
	if _, err := e.end(senderid.EndRequest{AuthorizationID: rec.AuthorizationID, Keep: ptr([16]byte(d)), CustomerReason: "The sharing authorization ended.", EndedBy: admin}); !errors.Is(err, senderid.ErrKeeperNotHolder) {
		t.Errorf("keeping a non-holder: %v", err)
	}
	if _, err := e.end(senderid.EndRequest{AuthorizationID: rec.AuthorizationID, Keep: ptr([16]byte(a)), EndedBy: admin}); !errors.Is(err, senderid.ErrCustomerReasonRequired) {
		t.Errorf("end without a reason: %v", err)
	}
	endRec, err := e.end(senderid.EndRequest{AuthorizationID: rec.AuthorizationID, Keep: ptr([16]byte(a)), CustomerReason: "The sharing authorization ended.", EndedBy: admin})
	if err != nil {
		t.Fatal(err)
	}
	e.run(endRec.OperationID)
	if got := e.authState(rec.AuthorizationID); got != "ended" {
		t.Errorf("authorization after the end = %s", got)
	}
	if got := e.held(a, "BRAND"); got != "approved false true" {
		t.Errorf("A after the end = %q", got)
	}
	for _, o := range []struct {
		tid    tenancy.ID
		sender string
	}{{b, "Brand"}, {c, "brand"}} {
		if got := e.held(o.tid, o.sender); got != "revoked false false" {
			t.Errorf("%s after the end = %q", o.sender, got)
		}
	}
	if got := superValue[string](e, `SELECT mode FROM sender_id_keys WHERE comparison_key = 'brand'`); got != "exclusive" {
		t.Errorf("key mode = %s", got)
	}
	if got := superValue[string](e, `SELECT string_agg(event, ',' ORDER BY occurred_at) FROM sender_id_lifecycle_events WHERE tenant_id = $1`, a); got != "requested,approved,shared,shared,unshared" {
		t.Errorf("A's history = %s", got)
	}
	// D's request still cannot be approved: A now holds the sender ID exclusively.
	if _, err := e.approve(d, reqD.ID); !errors.Is(err, senderid.ErrHeldByAnotherOrganization) {
		t.Errorf("approval after the end: %v", err)
	}
}

// Expiry: at expires_at the boundary holds (nothing written); the sweep suspends each holder (actor system); a
// renewal re-links and reinstates them, except a holder an administrator suspended.
func TestIntegrationSharingExpiryAndRenewal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.sharingAdmin()
	a, aOwner := e.org("Expire Alpha")
	b, bOwner := e.org("Expire Beta")
	c, cOwner := e.org("Expire Gamma")
	if _, err := e.approve(a, e.request(a, aOwner, "SOON").ID); err != nil {
		t.Fatal(err)
	}
	e.request(b, bOwner, "SOON")
	e.request(c, cOwner, "SOON")
	expires := time.Now().Add(1500 * time.Millisecond).UTC().Truncate(time.Microsecond)
	rec, err := e.share(senderid.ShareRequest{SenderID: "SOON", Organizations: [][16]byte{a, b, c}, Terms: e.terms(&expires),
		ProvisioningReference: "M360-PROV-SHARE-2", RecordedBy: admin, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	e.run(rec.OperationID)
	if err := e.change(c, "SOON", senderid.Suspend); err != nil { // an administrator's suspension
		t.Fatal(err)
	}
	if got := e.held(b, "SOON"); got != "approved true true" {
		t.Fatalf("B before expiry = %q", got)
	}
	time.Sleep(time.Until(expires) + 200*time.Millisecond)
	if got := e.held(b, "SOON"); got != "approved true false" {
		t.Errorf("B after expiry, before the sweep = %q (approved, not dispatchable)", got)
	}
	if err := e.change(c, "SOON", senderid.Reinstate); !errors.Is(err, senderid.ErrSharingExpired) {
		t.Errorf("reinstatement past the authorization: %v", err)
	}

	expired, err := senderid.ListExpired(e.ctx, e.platform.Pool(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(expired) != 1 || len(expired[0].Organizations) != 2 {
		t.Fatalf("expired = %+v", expired)
	}
	var sweep senderid.Recorded
	if err := e.platformTx(func(tx pgx.Tx) error {
		var err error
		sweep, err = senderid.RecordExpiry(e.ctx, tx, expired[0], e.auditFn())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.run(sweep.OperationID)
	for _, tid := range []tenancy.ID{a, b} {
		if got := e.held(tid, "SOON"); got != "suspended true false" {
			t.Errorf("after the sweep = %q", got)
		}
	}
	if got := superValue[string](e, `SELECT actor_type || ' ' || source FROM sender_id_lifecycle_events
		WHERE tenant_id = $1 AND event = 'suspended'`, b); got != "system sharing" {
		t.Errorf("sweep actor = %s", got)
	}
	if again, err := senderid.ListExpired(e.ctx, e.platform.Pool(), 100); err != nil || len(again) != 0 {
		t.Errorf("expired after the sweep = %+v, %v", again, err)
	}

	later := time.Now().Add(90 * 24 * time.Hour).UTC().Truncate(time.Microsecond)
	ren, err := e.renew(senderid.RenewRequest{AuthorizationID: rec.AuthorizationID, Organizations: [][16]byte{a, b, c},
		Terms: e.terms(&later), RecordedBy: admin, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	e.run(ren.OperationID)
	for _, tid := range []tenancy.ID{a, b} {
		if got := e.held(tid, "SOON"); got != "approved true true" {
			t.Errorf("after the renewal = %q", got)
		}
	}
	if got := e.held(c, "SOON"); got != "suspended true false" {
		t.Errorf("the administrator's suspension after the renewal = %q", got)
	}
}

// Abandonment before activation leaves the exclusive holder untouched and allows a new authorization.
func TestIntegrationSharingAbandon(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.sharingAdmin()
	a, aOwner := e.org("Abandon Alpha")
	b, _ := e.org("Abandon Beta")
	if _, err := e.approve(a, e.request(a, aOwner, "QUIT").ID); err != nil {
		t.Fatal(err)
	}
	in := senderid.ShareRequest{SenderID: "QUIT", Organizations: [][16]byte{a, b}, Terms: e.terms(nil),
		ProvisioningReference: "M360-PROV-SHARE-3", RecordedBy: admin, Now: time.Now()}
	rec, err := e.share(in)
	if err != nil {
		t.Fatal(err)
	}
	var ab senderid.Abandoned
	if err := e.platformTx(func(tx pgx.Tx) error {
		var err error
		ab, err = senderid.Abandon(e.ctx, tx, rec.AuthorizationID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !ab.AuthorizationAbandoned || ab.Kind != senderid.OperationShare {
		t.Errorf("abandoned = %+v", ab)
	}
	if got := e.authState(rec.AuthorizationID); got != "abandoned" {
		t.Errorf("authorization = %s", got)
	}
	if got := e.held(a, "QUIT"); got != "approved false true" {
		t.Errorf("A = %q", got)
	}
	e.checkInvariants()
	if err := e.platformTx(func(tx pgx.Tx) error {
		_, err := senderid.Abandon(e.ctx, tx, rec.AuthorizationID)
		return err
	}); !errors.Is(err, senderid.ErrNoOperation) {
		t.Errorf("second abandonment: %v", err)
	}
	if _, err := e.share(in); err != nil {
		t.Errorf("new authorization after abandonment: %v", err)
	}
}

// Revoking the last holder of a shared sender ID ends its authorization; the key becomes exclusive again.
func TestIntegrationSharingLastRevocationEnds(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.sharingAdmin()
	a, aOwner := e.org("Last Alpha")
	b, bOwner := e.org("Last Beta")
	if _, err := e.approve(a, e.request(a, aOwner, "LAST").ID); err != nil {
		t.Fatal(err)
	}
	e.request(b, bOwner, "LAST")
	rec, err := e.share(senderid.ShareRequest{SenderID: "LAST", Organizations: [][16]byte{a, b}, Terms: e.terms(nil),
		ProvisioningReference: "M360-PROV-SHARE-4", RecordedBy: admin, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	e.run(rec.OperationID)
	if err := e.change(b, "LAST", senderid.Revoke); err != nil {
		t.Fatal(err)
	}
	e.checkInvariants()
	if got := e.authState(rec.AuthorizationID); got != "active" {
		t.Errorf("authorization with one holder left = %s", got)
	}
	if err := e.change(a, "LAST", senderid.Revoke); err != nil {
		t.Fatal(err)
	}
	e.checkInvariants()
	if got := e.authState(rec.AuthorizationID); got != "ended" {
		t.Errorf("authorization without holders = %s", got)
	}
	if got := superValue[string](e, `SELECT mode FROM sender_id_keys WHERE comparison_key = 'last'`); got != "exclusive" {
		t.Errorf("key mode = %s", got)
	}
	// A new exclusive approval is possible again.
	if _, err := e.approve(b, e.request(b, bOwner, "LAST").ID); err != nil {
		t.Errorf("exclusive approval after the end: %v", err)
	}
}

// A step that can no longer succeed fails without a partial change: here the authorization's expiry passed
// before the first step linked the holder (the database refuses an approved holder past its authorization).
func TestIntegrationSharingStepCannotSucceed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.sharingAdmin()
	a, aOwner := e.org("Fail Alpha")
	b, _ := e.org("Fail Beta")
	if _, err := e.approve(a, e.request(a, aOwner, "FAIL").ID); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(500 * time.Millisecond).UTC().Truncate(time.Microsecond)
	rec, err := e.share(senderid.ShareRequest{SenderID: "FAIL", Organizations: [][16]byte{a, b}, Terms: e.terms(&expires),
		ProvisioningReference: "M360-PROV-SHARE-5", RecordedBy: admin, Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(expires) + 100*time.Millisecond)
	err = e.platform.InTenantTx(e.ctx, a, func(tx pgx.Tx) error {
		_, err := senderid.RunStep(e.ctx, tx, a, rec.OperationID)
		return err
	})
	if err == nil {
		t.Fatal("linking past the expiry succeeded")
	}
	e.checkInvariants()
	if got := e.authState(rec.AuthorizationID); got != "preparing" {
		t.Errorf("authorization = %s", got)
	}
	if got := e.held(a, "FAIL"); got != "approved false true" {
		t.Errorf("A = %q", got)
	}
}
