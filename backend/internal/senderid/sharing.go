package senderid

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Sender ID sharing authorizations (pull request 8.5b; G8-69, G8-79; closure specification §1.1, TD-3, TD-17;
// design DG-10.7).
//
// One organization holds a sender ID by default. Several may hold it only under a documented sharing authorization
// recorded by a Super Admin: its terms (the authorization document, the carrier or partner approval, a note for
// the customers and an optional expiry) name the member organizations. A change involving several organizations
// runs as a durable registry operation of ordered steps; each step runs in one organization's transaction and
// changes only that organization's holder and rows, with the shared platform records of the same sender ID, so
// every commit keeps P1 (one exclusive holder, or every holder under the same active authorization) and P2 (a
// dispatchable projection equals an approved holder). cmd/admin runs and resumes the steps (internal/admin).
//
//   - share (exclusive to shared): a platform transaction records the authorization (preparing), its terms and
//     members and opens the operation. Step 1 (the current holder's transaction) activates the authorization and
//     links the holder; then each other member with a pending request of the sender ID has it approved under the
//     authorization. A member without a pending request can be approved later from the review queue.
//   - renew_terms: new terms (never shorter) and members; each holder is re-linked to them, holders the expiry
//     sweep suspended are reinstated, and new members' pending requests are approved.
//   - end_authorization: every holder but the one the administrator keeps (if any) is revoked; the kept holder
//     becomes the exclusive holder and the authorization ends. Revoking the last holder also ends it.
//   - expire: at expires_at nothing is written (the dispatcher holds and acceptance refuses); the sweep (actor
//     system) then suspends each expired holder, one organization per step.
//
// An operation can be abandoned (an administrator, or the system when a step can no longer succeed). Before its
// authorization is activated, the authorization is abandoned with it; after that nothing is undone, and recovery
// is a new operation.

// Registry modes.
const (
	ModeExclusive = "exclusive"
	ModeShared    = "shared"
)

// Operation kinds and step actions (the registry's CHECK constraints).
const (
	OperationShare  = "share"
	OperationRenew  = "renew_terms"
	OperationEnd    = "end_authorization"
	OperationExpire = "expire"

	StepLink               = "link_to_authorization"
	StepAddHolder          = "add_holder"
	StepRelink             = "relink_to_terms"
	StepReinstate          = "reinstate_holder"
	StepSuspend            = "suspend_holder"
	StepRevoke             = "revoke_holder"
	StepConvertToExclusive = "convert_to_exclusive"
)

// Sharing authorization states.
const (
	AuthorizationPreparing = "preparing"
	AuthorizationActive    = "active"
	AuthorizationEnded     = "ended"
	AuthorizationAbandoned = "abandoned"
)

// Limits of a sharing authorization.
const (
	MinSharingMembers = 2
	MaxSharingMembers = 50
)

// Customer reasons of the sweep's status changes (G8-70: shown to the organization).
const (
	ExpiredCustomerReason   = "The sharing authorization for this sender ID has expired. It can be used again once the authorization is renewed."
	RenewedCustomerReason   = "The sharing authorization for this sender ID was renewed."
	holderPastAuthorization = "a holder cannot be approved past its authorization"
)

// Errors of the sharing operations (conflicts with the current state; the caller answers 409).
var (
	ErrSharingExists     = errors.New("the sender ID already has a sharing authorization")
	ErrSharingState      = errors.New("the sharing authorization is not in a state that allows this change")
	ErrHolderNotMember   = errors.New("a current holder of the sender ID is not a member")
	ErrNoHolder          = errors.New("the sender ID has no holder to share")
	ErrSharingShortened  = errors.New("renewed terms cannot end before the current terms")
	ErrNoOperation       = errors.New("no sharing operation of this authorization is in progress")
	ErrKeeperNotHolder   = errors.New("the organization to keep the sender ID does not hold it")
	ErrInvalidSharing    = errors.New("invalid sharing authorization")
	ErrStepCannotSucceed = errors.New("the sharing operation's step can no longer succeed")
)

// Terms are an authorization's documented terms (TD-3). Dates are calendar dates (UTC midnight).
type Terms struct {
	DocumentReference   string
	DocumentDescription string
	DocumentDate        time.Time
	// ApprovalParty is the carrier or partner that approved the sharing (M360 included).
	ApprovalParty     string
	ApprovalReference string
	ApprovalDate      time.Time
	// CustomerNote is shown to the member organizations (10 to 500 characters), never other organizations' names.
	CustomerNote string
	// ExpiresAt is the expiry from the external authorization; nil when it has none (infinity).
	ExpiresAt *time.Time
}

// SharingFieldError is an invalid field of a sharing authorization; it matches ErrInvalidSharing.
type SharingFieldError struct {
	Field string // the request field, in snake_case
	Why   string
}

func (e *SharingFieldError) Error() string {
	return ErrInvalidSharing.Error() + ": " + e.Field + " " + e.Why
}

// Is makes errors.Is(err, ErrInvalidSharing) true.
func (e *SharingFieldError) Is(target error) bool { return target == ErrInvalidSharing }

func invalidSharing(field, why string) error {
	return &SharingFieldError{Field: field, Why: why}
}

// Validate checks the terms' fields; now is the current time (an expiry must be later).
func (t Terms) Validate(now time.Time) error {
	for _, f := range []struct {
		name, value string
		min, max    int
	}{
		{"document_reference", t.DocumentReference, 1, 128},
		{"document_description", t.DocumentDescription, 1, 500},
		{"approval_party", t.ApprovalParty, 1, 128},
		{"approval_reference", t.ApprovalReference, 1, 128},
		{"customer_note", t.CustomerNote, 10, 500},
	} {
		if !textOfLength(f.value, f.min, f.max) {
			return invalidSharing(f.name, fmt.Sprintf("must be %d to %d characters without control characters", f.min, f.max))
		}
	}
	if t.DocumentDate.IsZero() {
		return invalidSharing("document_date", "is required")
	}
	if t.ApprovalDate.IsZero() {
		return invalidSharing("approval_date", "is required")
	}
	if t.ExpiresAt != nil && !t.ExpiresAt.After(now) {
		return invalidSharing("expires_at", "must be in the future")
	}
	return nil
}

// AuditFunc records the platform audit event that initiates an operation and returns its identifier (the
// operation refers to it). It runs in the same transaction, after the authorization is known.
type AuditFunc func(authorizationID [16]byte) ([16]byte, error)

// Recorded describes a recorded operation.
type Recorded struct {
	AuthorizationID [16]byte
	OperationID     [16]byte // zero when no step was needed
	ComparisonKey   string
	SenderID        string // the current holder's original value, or the value given
	Steps           int
}

// ShareRequest records a new sharing authorization of a held sender ID.
type ShareRequest struct {
	SenderID      string
	Organizations [][16]byte
	Terms         Terms
	// ProvisioningReference is M360's provisioning reference recorded with each member's approval (R7).
	ProvisioningReference string
	RecordedBy            [16]byte
	Now                   time.Time
}

func validateMembers(orgs [][16]byte) error {
	if len(orgs) < MinSharingMembers || len(orgs) > MaxSharingMembers {
		return invalidSharing("organization_ids", fmt.Sprintf("must name %d to %d organizations", MinSharingMembers, MaxSharingMembers))
	}
	seen := make(map[[16]byte]bool, len(orgs))
	for _, o := range orgs {
		if o == ([16]byte{}) || seen[o] {
			return invalidSharing("organization_ids", "must name distinct organizations")
		}
		seen[o] = true
	}
	return nil
}

// RecordShare records a sharing authorization (preparing), its terms and members, and opens the share operation:
// step 1 links the current exclusive holder, then each other member's pending request is approved. tx is a
// platform transaction on an sms_admin connection (no organization context).
func RecordShare(ctx context.Context, tx pgx.Tx, in ShareRequest, auditFn AuditFunc) (Recorded, error) {
	if err := ValidateExisting(in.SenderID); err != nil {
		return Recorded{}, err
	}
	if err := validateMembers(in.Organizations); err != nil {
		return Recorded{}, err
	}
	if err := in.Terms.Validate(in.Now); err != nil {
		return Recorded{}, err
	}
	if err := ValidateProvisioningReference(in.ProvisioningReference); err != nil {
		return Recorded{}, err
	}
	if err := setLockTimeout(ctx, tx); err != nil {
		return Recorded{}, err
	}
	q := sqlcgen.New(tx)
	key := ComparisonKey(in.SenderID)
	lock, err := q.LockSenderIDKey(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Recorded{}, ErrNoHolder
	} else if err != nil {
		return Recorded{}, classify(err)
	}
	if lock.Mode != ModeExclusive {
		return Recorded{}, ErrSharingExists
	}
	if err := noOperation(ctx, q, key); err != nil {
		return Recorded{}, err
	}
	holders, err := q.ListSenderIDKeyHolders(ctx, key)
	if err != nil {
		return Recorded{}, classify(err)
	}
	if len(holders) != 1 {
		return Recorded{}, ErrNoHolder
	}
	holder := holders[0]
	if !slices.Contains(in.Organizations, holder.TargetTenantID.Bytes) {
		return Recorded{}, ErrHolderNotMember
	}
	authID, err := q.InsertSenderIDSharingAuthorization(ctx, key)
	if err != nil {
		if isUniqueViolation(err, "ux_sender_id_sharing_authorizations__comparison_key__open") {
			return Recorded{}, ErrSharingExists
		}
		return Recorded{}, classify(err)
	}
	eventID, err := auditFn(authID.Bytes)
	if err != nil {
		return Recorded{}, err
	}
	if err := insertTerms(ctx, q, authID, key, in.Terms, in.RecordedBy, in.Organizations); err != nil {
		return Recorded{}, err
	}
	steps := []step{{holder.TargetTenantID.Bytes, StepLink}}
	for _, o := range in.Organizations {
		if o != holder.TargetTenantID.Bytes {
			steps = append(steps, step{o, StepAddHolder})
		}
	}
	opID, err := openOperation(ctx, q, key, authID, OperationShare, &in.RecordedBy, eventID, "", in.ProvisioningReference, steps)
	if err != nil {
		return Recorded{}, err
	}
	return Recorded{AuthorizationID: authID.Bytes, OperationID: opID, ComparisonKey: key, SenderID: holder.OriginalValue, Steps: len(steps)}, nil
}

// RenewRequest records new terms of an active authorization.
type RenewRequest struct {
	AuthorizationID [16]byte
	Organizations   [][16]byte
	Terms           Terms
	// ProvisioningReference is required when a new member has a pending request to approve.
	ProvisioningReference string
	RecordedBy            [16]byte
	Now                   time.Time
}

// RecordRenewal records new terms of an active authorization, never ending earlier than any earlier terms, with
// their members (every current holder among them), and opens the renew_terms operation: each holder is re-linked
// to the new terms, the holders the expiry sweep suspended are reinstated, and new members' pending requests are
// approved. tx is a platform transaction on an sms_admin connection.
func RecordRenewal(ctx context.Context, tx pgx.Tx, in RenewRequest, auditFn AuditFunc) (Recorded, error) {
	if err := validateMembers(in.Organizations); err != nil {
		return Recorded{}, err
	}
	if err := in.Terms.Validate(in.Now); err != nil {
		return Recorded{}, err
	}
	q, auth, err := lockAuthorization(ctx, tx, in.AuthorizationID)
	if err != nil {
		return Recorded{}, err
	}
	if auth.State != AuthorizationActive {
		return Recorded{}, ErrSharingState
	}
	key := auth.ComparisonKey
	if err := noOperation(ctx, q, key); err != nil {
		return Recorded{}, err
	}
	current, err := q.GetCurrentSenderIDSharingTerms(ctx, auth.ID)
	if err != nil {
		return Recorded{}, classify(err)
	}
	if shortens(current.ExpiresAt, in.Terms.ExpiresAt) {
		return Recorded{}, ErrSharingShortened
	}
	holders, err := q.ListSenderIDKeyHolders(ctx, key)
	if err != nil {
		return Recorded{}, classify(err)
	}
	holding := map[[16]byte]bool{}
	for _, h := range holders {
		if !slices.Contains(in.Organizations, h.TargetTenantID.Bytes) {
			return Recorded{}, ErrHolderNotMember
		}
		holding[h.TargetTenantID.Bytes] = true
	}
	newMembers := 0
	for _, o := range in.Organizations {
		if !holding[o] {
			newMembers++
		}
	}
	if newMembers > 0 || in.ProvisioningReference != "" {
		if err := ValidateProvisioningReference(in.ProvisioningReference); err != nil {
			return Recorded{}, err
		}
	}
	eventID, err := auditFn(auth.ID.Bytes)
	if err != nil {
		return Recorded{}, err
	}
	if _, err := q.SupersedeSenderIDSharingTerms(ctx, auth.ID); err != nil {
		return Recorded{}, classify(err)
	}
	if err := insertTerms(ctx, q, auth.ID, key, in.Terms, in.RecordedBy, in.Organizations); err != nil {
		return Recorded{}, err
	}
	var steps []step
	for _, h := range holders {
		steps = append(steps, step{h.TargetTenantID.Bytes, StepRelink})
	}
	for _, h := range holders {
		steps = append(steps, step{h.TargetTenantID.Bytes, StepReinstate})
	}
	for _, o := range in.Organizations {
		if !holding[o] {
			steps = append(steps, step{o, StepAddHolder})
		}
	}
	rec := Recorded{AuthorizationID: auth.ID.Bytes, ComparisonKey: key, SenderID: senderIDOf(holders), Steps: len(steps)}
	if len(steps) == 0 {
		return rec, nil
	}
	rec.OperationID, err = openOperation(ctx, q, key, auth.ID, OperationRenew, &in.RecordedBy, eventID, "", in.ProvisioningReference, steps)
	return rec, err
}

// EndRequest ends an active authorization.
type EndRequest struct {
	AuthorizationID [16]byte
	// Keep is the organization that keeps the sender ID as its exclusive holder; nil revokes every holder.
	Keep *[16]byte
	// CustomerReason is shown to each organization whose sender ID is revoked (required when one is).
	CustomerReason string
	EndedBy        [16]byte
}

// RecordEnd opens the end_authorization operation of an active authorization: every holder but the one kept is
// revoked (one organization per step), then the kept holder becomes exclusive and the authorization ends.
// Revoking the last holder also ends it. tx is a platform transaction on an sms_admin connection.
func RecordEnd(ctx context.Context, tx pgx.Tx, in EndRequest, auditFn AuditFunc) (Recorded, error) {
	q, auth, err := lockAuthorization(ctx, tx, in.AuthorizationID)
	if err != nil {
		return Recorded{}, err
	}
	if auth.State != AuthorizationActive {
		return Recorded{}, ErrSharingState
	}
	key := auth.ComparisonKey
	if err := noOperation(ctx, q, key); err != nil {
		return Recorded{}, err
	}
	holders, err := q.ListSenderIDKeyHolders(ctx, key)
	if err != nil {
		return Recorded{}, classify(err)
	}
	var steps []step
	kept := false
	for _, h := range holders {
		if in.Keep != nil && h.TargetTenantID.Bytes == *in.Keep {
			kept = true
			continue
		}
		steps = append(steps, step{h.TargetTenantID.Bytes, StepRevoke})
	}
	if in.Keep != nil && !kept {
		return Recorded{}, ErrKeeperNotHolder
	}
	if err := ValidateCustomerReason(in.CustomerReason, len(steps) > 0); err != nil {
		return Recorded{}, err
	}
	if kept {
		steps = append(steps, step{*in.Keep, StepConvertToExclusive})
	}
	eventID, err := auditFn(auth.ID.Bytes)
	if err != nil {
		return Recorded{}, err
	}
	rec := Recorded{AuthorizationID: auth.ID.Bytes, ComparisonKey: key, SenderID: senderIDOf(holders), Steps: len(steps)}
	if len(steps) == 0 {
		// No holder is left (each was revoked on its own): the authorization ends at once.
		return rec, endAuthorization(ctx, q, key, auth.ID)
	}
	rec.OperationID, err = openOperation(ctx, q, key, auth.ID, OperationEnd, &in.EndedBy, eventID, in.CustomerReason, "", steps)
	return rec, err
}

// Abandoned describes an abandoned operation.
type Abandoned struct {
	OperationID   [16]byte
	Kind          string
	ComparisonKey string
	// AuthorizationAbandoned: the operation's authorization was not yet active and is abandoned with it.
	AuthorizationAbandoned bool
}

// Abandon abandons the operation in progress of an authorization (an administrator's decision, or the system's
// when a step can no longer succeed). Before its activation the authorization is abandoned too; after it, nothing
// is undone. tx is a platform transaction on an sms_admin connection.
func Abandon(ctx context.Context, tx pgx.Tx, authorizationID [16]byte) (Abandoned, error) {
	if err := setLockTimeout(ctx, tx); err != nil {
		return Abandoned{}, err
	}
	q := sqlcgen.New(tx)
	auth, err := q.GetSenderIDSharingAuthorization(ctx, pgUUID(authorizationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Abandoned{}, ErrNotFound
	} else if err != nil {
		return Abandoned{}, classify(err)
	}
	op, err := q.GetSenderIDOperationInProgress(ctx, auth.ComparisonKey)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && op.AuthorizationID.Bytes != authorizationID) {
		return Abandoned{}, ErrNoOperation
	} else if err != nil {
		return Abandoned{}, classify(err)
	}
	if _, err := q.FinishSenderIDOperation(ctx, sqlcgen.FinishSenderIDOperationParams{State: "abandoned", ID: op.ID}); err != nil {
		return Abandoned{}, classify(err)
	}
	n, err := q.AbandonSenderIDSharingAuthorization(ctx, auth.ID)
	if err != nil {
		return Abandoned{}, classify(err)
	}
	return Abandoned{OperationID: op.ID.Bytes, Kind: op.Kind, ComparisonKey: auth.ComparisonKey, AuthorizationAbandoned: n == 1}, nil
}

// ExpiredHolding is a sender ID whose approved shared holders have expired.
type ExpiredHolding struct {
	ComparisonKey   string
	AuthorizationID [16]byte
	Organizations   [][16]byte
}

// ListExpired lists the sender IDs with approved shared holders past their authorization and no operation in
// progress (the expiry sweep, TD-3).
func ListExpired(ctx context.Context, db sqlcgen.DBTX, limit int) ([]ExpiredHolding, error) {
	rows, err := sqlcgen.New(db).ListExpiredSharedSenderIDHolders(ctx, int32(min(limit, 10_000))) //nolint:gosec // bounded
	if err != nil {
		return nil, fmt.Errorf("list expired shared sender IDs: %w", err)
	}
	var out []ExpiredHolding
	for _, r := range rows {
		if n := len(out); n == 0 || out[n-1].ComparisonKey != r.ComparisonKey {
			out = append(out, ExpiredHolding{ComparisonKey: r.ComparisonKey, AuthorizationID: r.AuthorizationID.Bytes})
		}
		last := &out[len(out)-1]
		last.Organizations = append(last.Organizations, r.TargetTenantID.Bytes)
	}
	return out, nil
}

// RecordExpiry opens the system's expire operation of one sender ID: one suspend_holder step per expired holder.
// It returns a zero operation when another operation started meanwhile. tx is a platform transaction.
func RecordExpiry(ctx context.Context, tx pgx.Tx, e ExpiredHolding, auditFn AuditFunc) (Recorded, error) {
	if err := setLockTimeout(ctx, tx); err != nil {
		return Recorded{}, err
	}
	q := sqlcgen.New(tx)
	lock, err := q.LockSenderIDKey(ctx, e.ComparisonKey)
	if err != nil {
		return Recorded{}, classify(err)
	}
	if lock.Mode != ModeShared || lock.ActiveAuthorizationID.Bytes != e.AuthorizationID {
		return Recorded{}, nil
	}
	busy, err := q.HasSenderIDOperationInProgress(ctx, e.ComparisonKey)
	if err != nil || busy {
		return Recorded{}, classify(err)
	}
	eventID, err := auditFn(e.AuthorizationID)
	if err != nil {
		return Recorded{}, err
	}
	steps := make([]step, 0, len(e.Organizations))
	for _, o := range e.Organizations {
		steps = append(steps, step{o, StepSuspend})
	}
	opID, err := openOperation(ctx, q, e.ComparisonKey, pgUUID(e.AuthorizationID), OperationExpire, nil, eventID, "", "", steps)
	if err != nil {
		return Recorded{}, err
	}
	return Recorded{AuthorizationID: e.AuthorizationID, OperationID: opID, ComparisonKey: e.ComparisonKey, Steps: len(steps)}, nil
}

// NextStep returns the organization of an operation's next step; false when the operation is no longer in
// progress or has no step left. It reads without locking: RunStep checks again under the operation's lock.
func NextStep(ctx context.Context, db sqlcgen.DBTX, operationID [16]byte) ([16]byte, bool, error) {
	s, err := sqlcgen.New(db).NextSenderIDOperationStep(ctx, pgUUID(operationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return [16]byte{}, false, nil
	}
	if err != nil {
		return [16]byte{}, false, fmt.Errorf("read next sharing step: %w", err)
	}
	return s.TargetTenantID.Bytes, true, nil
}

// StepOutcome is what RunStep did.
type StepOutcome struct {
	// Skipped: another runner holds the operation, it is no longer in progress, or its next step concerns another
	// organization than the transaction's (the caller reads NextStep again).
	Skipped bool
	// Ran is the step that ran; Changed reports whether it changed the organization's rows (a step finds nothing to
	// do when, for example, a member has no pending request).
	Ran     string
	Changed bool
	// Completed: the operation has no step left and is completed.
	Completed bool
	Kind      string
}

// RunStep runs the next step of an operation in tenantID's transaction (database.DB.InTenantTx on an sms_admin
// connection), marks it completed and, after the last step, completes the operation. A step that can no longer
// succeed returns an error wrapping ErrStepCannotSucceed (or a lifecycle error); its transaction must be rolled
// back.
func RunStep(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, operationID [16]byte) (StepOutcome, error) {
	if err := setLockTimeout(ctx, tx); err != nil {
		return StepOutcome{}, err
	}
	q := sqlcgen.New(tx)
	op, err := q.LockSenderIDOperation(ctx, pgUUID(operationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return StepOutcome{Skipped: true}, nil
	} else if err != nil {
		return StepOutcome{}, classify(err)
	}
	if op.State != "in_progress" {
		return StepOutcome{Skipped: true}, nil
	}
	out := StepOutcome{Kind: op.Kind}
	next, err := q.NextSenderIDOperationStep(ctx, op.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return finish(ctx, q, op.ID, out)
	} else if err != nil {
		return StepOutcome{}, classify(err)
	}
	if next.TargetTenantID.Bytes != tenantID {
		return StepOutcome{Skipped: true}, nil
	}
	r := stepRun{q: q, tx: tx, tenantID: tenantID, tid: pgUUID(tenantID), op: op}
	run, ok := stepActions[next.Action]
	if !ok {
		return StepOutcome{}, fmt.Errorf("%w: unknown step action %q", ErrStepCannotSucceed, next.Action)
	}
	if out.Changed, err = run(ctx, r); err != nil {
		return StepOutcome{}, fmt.Errorf("step %d (%s): %w", next.StepNumber, next.Action, err)
	}
	out.Ran = next.Action
	if _, err := q.CompleteSenderIDOperationStep(ctx, sqlcgen.CompleteSenderIDOperationStepParams{
		OperationID: op.ID, StepNumber: next.StepNumber}); err != nil {
		return StepOutcome{}, classify(err)
	}
	if _, err := q.NextSenderIDOperationStep(ctx, op.ID); errors.Is(err, pgx.ErrNoRows) {
		return finish(ctx, q, op.ID, out)
	} else if err != nil {
		return StepOutcome{}, classify(err)
	}
	return out, nil
}

// FinishWithoutSteps completes an operation in progress that has no step left (a runner stopped between its
// last step and the completion cannot happen, as both commit together; this covers an operation recorded
// without steps). tx is a platform transaction.
func FinishWithoutSteps(ctx context.Context, tx pgx.Tx, operationID [16]byte) (bool, error) {
	q := sqlcgen.New(tx)
	op, err := q.LockSenderIDOperation(ctx, pgUUID(operationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, classify(err)
	}
	if op.State != "in_progress" {
		return false, nil
	}
	if _, err := q.NextSenderIDOperationStep(ctx, op.ID); !errors.Is(err, pgx.ErrNoRows) {
		return false, classify(err)
	}
	out, err := finish(ctx, q, op.ID, StepOutcome{})
	return out.Completed, err
}

// IsAuthorizationPreparing reports whether the authorization is still preparing (an operation of it can be
// abandoned with it).
func IsAuthorizationPreparing(ctx context.Context, db sqlcgen.DBTX, authorizationID [16]byte) (bool, error) {
	auth, err := sqlcgen.New(db).GetSenderIDSharingAuthorization(ctx, pgUUID(authorizationID))
	if err != nil {
		return false, fmt.Errorf("read sharing authorization: %w", err)
	}
	return auth.State == AuthorizationPreparing, nil
}

// OperationAuthorization returns the authorization of an operation.
func OperationAuthorization(ctx context.Context, db sqlcgen.DBTX, operationID [16]byte) ([16]byte, string, error) {
	var auth pgtype.UUID
	var kind string
	err := db.QueryRow(ctx, "SELECT authorization_id, kind FROM sender_id_registry_operations WHERE id = $1", pgUUID(operationID)).Scan(&auth, &kind)
	if err != nil {
		return [16]byte{}, "", fmt.Errorf("read sharing operation: %w", err)
	}
	return auth.Bytes, kind, nil
}

func finish(ctx context.Context, q *sqlcgen.Queries, opID pgtype.UUID, out StepOutcome) (StepOutcome, error) {
	if _, err := q.FinishSenderIDOperation(ctx, sqlcgen.FinishSenderIDOperationParams{State: "completed", ID: opID}); err != nil {
		return StepOutcome{}, classify(err)
	}
	out.Completed = true
	return out, nil
}

// stepRun is the context of one step.
type stepRun struct {
	q        *sqlcgen.Queries
	tx       pgx.Tx
	tenantID tenancy.ID
	tid      pgtype.UUID
	op       sqlcgen.LockSenderIDOperationRow
}

var stepActions = map[string]func(context.Context, stepRun) (bool, error){
	StepLink:               linkStep,
	StepRelink:             linkStep,
	StepAddHolder:          addHolderStep,
	StepReinstate:          reinstateStep,
	StepSuspend:            suspendStep,
	StepRevoke:             revokeStep,
	StepConvertToExclusive: convertStep,
}

// holderOf locks the lock row and returns the organization's holder (nil when it holds none) and the lock.
func (r stepRun) holderOf(ctx context.Context) (sqlcgen.LockSenderIDKeyRow, *sqlcgen.ListSenderIDKeyHoldersRow, []sqlcgen.ListSenderIDKeyHoldersRow, error) {
	lock, err := r.q.LockSenderIDKey(ctx, r.op.ComparisonKey)
	if err != nil {
		return lock, nil, nil, classify(err)
	}
	holders, err := r.q.ListSenderIDKeyHolders(ctx, r.op.ComparisonKey)
	if err != nil {
		return lock, nil, nil, classify(err)
	}
	for i := range holders {
		if holders[i].TargetTenantID.Bytes == r.tenantID {
			return lock, &holders[i], holders, nil
		}
	}
	return lock, nil, holders, nil
}

// linkStep links the organization's holder (and its projection) to the authorization's current terms; at the
// share operation's first step it also activates the authorization and makes the lock row shared.
func linkStep(ctx context.Context, r stepRun) (bool, error) {
	lock, holder, _, err := r.holderOf(ctx)
	if err != nil {
		return false, err
	}
	auth, err := r.q.GetSenderIDSharingAuthorization(ctx, r.op.AuthorizationID)
	if err != nil {
		return false, classify(err)
	}
	switch {
	case auth.State == AuthorizationPreparing && lock.Mode == ModeExclusive:
		if holder == nil || holder.Mode != ModeExclusive {
			return false, fmt.Errorf("%w: the holder to link no longer holds the sender ID", ErrStepCannotSucceed)
		}
		if _, err := r.q.ActivateSenderIDSharingAuthorization(ctx, auth.ID); err != nil {
			return false, classify(err)
		}
		if _, err := r.q.SetSenderIDKeyShared(ctx, sqlcgen.SetSenderIDKeySharedParams{AuthorizationID: auth.ID, ComparisonKey: r.op.ComparisonKey}); err != nil {
			return false, classify(err)
		}
	case auth.State == AuthorizationActive && lock.Mode == ModeShared && lock.ActiveAuthorizationID == auth.ID:
		if holder == nil {
			return false, nil // revoked since the operation was recorded
		}
	default:
		return false, fmt.Errorf("%w: authorization %s", ErrStepCannotSucceed, auth.State)
	}
	share, err := currentSharing(ctx, r.q, auth.ID, r.tid)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrStepCannotSucceed, err)
	}
	until := share.until()
	if _, err := r.q.LinkSenderIDHolder(ctx, sqlcgen.LinkSenderIDHolderParams{AuthorizationID: share.authorizationID,
		TermsID: share.termsID, MemberID: share.memberID, AuthorizedUntil: until, ComparisonKey: r.op.ComparisonKey,
		TargetTenantID: r.tid}); err != nil {
		return false, classify(err)
	}
	if n, err := r.q.SetSenderIDAuthorization(ctx, sqlcgen.SetSenderIDAuthorizationParams{AuthorizedUntil: until, IsShared: true,
		TenantID: r.tid, SenderID: holder.OriginalValue}); err != nil {
		return false, classify(err)
	} else if n != 1 {
		return false, fmt.Errorf("%w: the holder's projection is missing", ErrStepCannotSucceed)
	}
	return true, recordSharing(ctx, r.q, r.tx, r.tenantID, holder.OriginalValue, "shared", audit.ActionSenderIDShare, share.customerNote)
}

// addHolderStep approves the member's pending request of the sender ID under the active authorization; a
// member without one, or already holding the sender ID, is left as it is.
func addHolderStep(ctx context.Context, r stepRun) (bool, error) {
	lock, holder, _, err := r.holderOf(ctx)
	if err != nil {
		return false, err
	}
	if lock.Mode != ModeShared || lock.ActiveAuthorizationID != r.op.AuthorizationID {
		return false, fmt.Errorf("%w: the authorization is not active", ErrStepCannotSucceed)
	}
	if holder != nil {
		return false, nil
	}
	req, err := r.q.FindPendingSenderIDRequestByKey(ctx, sqlcgen.FindPendingSenderIDRequestByKeyParams{TenantID: r.tid, ComparisonKey: r.op.ComparisonKey})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, classify(err)
	}
	terms, err := r.q.GetCurrentSenderIDSharingTerms(ctx, r.op.AuthorizationID)
	if err != nil {
		return false, classify(err)
	}
	if terms.Expired {
		return false, nil // expired terms: the request stays pending for review after a renewal
	}
	_, err = ApproveRequest(ctx, r.tx, r.tenantID, req.Bytes, Operator, Decision{CustomerReason: terms.CustomerNote,
		ProvisioningReference: deref(r.op.ProvisioningReference)})
	if errors.Is(err, ErrSharingExpired) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// reinstateStep reinstates the organization's holder if the expiry sweep suspended it (a holder suspended by an
// administrator stays suspended).
func reinstateStep(ctx context.Context, r stepRun) (bool, error) {
	_, holder, _, err := r.holderOf(ctx)
	if err != nil || holder == nil || Status(holder.Status) != StatusSuspended {
		return false, err
	}
	last, err := r.q.LatestSenderIDStatusEvent(ctx, sqlcgen.LatestSenderIDStatusEventParams{TenantID: r.tid, SenderID: holder.OriginalValue})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, classify(err)
	}
	if last.Event != "suspended" || last.ActorType != "system" || last.Source != "sharing" {
		return false, nil
	}
	if _, err := changeStatus(ctx, r.tx, r.tenantID, holder.OriginalValue, Sweep, Decision{CustomerReason: RenewedCustomerReason},
		StatusSuspended, StatusApproved); err != nil {
		return false, err
	}
	return true, nil
}

// suspendStep suspends the organization's holder if it is approved and past its authorization.
func suspendStep(ctx context.Context, r stepRun) (bool, error) {
	_, holder, _, err := r.holderOf(ctx)
	if err != nil || holder == nil || Status(holder.Status) != StatusApproved || !holder.Expired {
		return false, err
	}
	if _, err := changeStatus(ctx, r.tx, r.tenantID, holder.OriginalValue, Sweep, Decision{CustomerReason: ExpiredCustomerReason},
		StatusApproved, StatusSuspended); err != nil {
		return false, err
	}
	return true, nil
}

// revokeStep revokes the organization's holding of the sender ID (the end of an authorization), with the
// operation's reason for the customer; revoking the last holder ends the authorization.
func revokeStep(ctx context.Context, r stepRun) (bool, error) {
	_, holder, _, err := r.holderOf(ctx)
	if err != nil || holder == nil {
		return false, err
	}
	if _, err := revoke(ctx, r.tx, r.tenantID, holder.OriginalValue, Operator, Decision{CustomerReason: deref(r.op.CustomerReason)}, true); err != nil {
		return false, err
	}
	return true, nil
}

// convertStep makes the organization's holder the exclusive holder and ends the authorization; it must be the last
// holder.
func convertStep(ctx context.Context, r stepRun) (bool, error) {
	lock, holder, holders, err := r.holderOf(ctx)
	if err != nil {
		return false, err
	}
	if holder == nil {
		return false, nil // revoked meanwhile; the last revocation ended the authorization
	}
	if len(holders) != 1 || lock.Mode != ModeShared || lock.ActiveAuthorizationID != r.op.AuthorizationID {
		return false, fmt.Errorf("%w: other holders remain", ErrStepCannotSucceed)
	}
	if _, err := r.q.ConvertSenderIDHolderToExclusive(ctx, sqlcgen.ConvertSenderIDHolderToExclusiveParams{
		ComparisonKey: r.op.ComparisonKey, TargetTenantID: r.tid}); err != nil {
		return false, classify(err)
	}
	if _, err := r.q.SetSenderIDAuthorization(ctx, sqlcgen.SetSenderIDAuthorizationParams{AuthorizedUntil: nil, IsShared: false,
		TenantID: r.tid, SenderID: holder.OriginalValue}); err != nil {
		return false, classify(err)
	}
	if err := endAuthorization(ctx, r.q, r.op.ComparisonKey, r.op.AuthorizationID); err != nil {
		return false, err
	}
	return true, recordSharing(ctx, r.q, r.tx, r.tenantID, holder.OriginalValue, "unshared", audit.ActionSenderIDUnshare, "")
}

// endIfLastHolder ends the active authorization of a shared sender ID that has no holder left.
func endIfLastHolder(ctx context.Context, q *sqlcgen.Queries, key string) error {
	lock, err := q.LockSenderIDKey(ctx, key)
	if err != nil {
		return classify(err)
	}
	if lock.Mode != ModeShared {
		return nil
	}
	holders, err := q.ListSenderIDKeyHolders(ctx, key)
	if err != nil {
		return classify(err)
	}
	if len(holders) > 0 {
		return nil
	}
	return endAuthorization(ctx, q, key, lock.ActiveAuthorizationID)
}

func endAuthorization(ctx context.Context, q *sqlcgen.Queries, key string, authID pgtype.UUID) error {
	if _, err := q.SetSenderIDKeyExclusive(ctx, key); err != nil {
		return classify(err)
	}
	n, err := q.EndSenderIDSharingAuthorization(ctx, authID)
	if err != nil {
		return classify(err)
	}
	if n != 1 {
		return fmt.Errorf("%w: the authorization is not active", ErrStepCannotSucceed)
	}
	return nil
}

// recordSharing writes the lifecycle history and the organization's audit event of a sharing change (no status
// change: the customer sees "Shared (authorized)" or its end, never other organizations' names, TD-17).
func recordSharing(ctx context.Context, q *sqlcgen.Queries, tx pgx.Tx, tenantID tenancy.ID, senderID, event string, action audit.Action, note string) error {
	if err := q.InsertSenderIDLifecycleEvent(ctx, sqlcgen.InsertSenderIDLifecycleEventParams{
		TenantID: pgUUID(tenantID), SenderID: senderID, Event: event, ActorType: "platform_operator", Source: "admin",
		CustomerReason: optional(note)}); err != nil {
		return fmt.Errorf("record sender ID history: %w", classify(err))
	}
	return audit.Insert(ctx, tx, tenantID, audit.Event{Action: action, Outcome: audit.OutcomeSuccess, Actor: audit.PlatformOperator,
		Details: audit.Details{SenderID: senderID, CustomerReason: note}})
}

// sharedHolding is the active authorization's current terms and the organization's membership of them.
type sharedHolding struct {
	authorizationID, termsID, memberID pgtype.UUID
	expiresAt                          pgtype.Timestamptz
	customerNote                       string
}

// until is the holder's authorized_until (nil for infinity, or for an exclusive holder).
func (s *sharedHolding) until() *time.Time {
	if s == nil || s.expiresAt.InfinityModifier != pgtype.Finite || !s.expiresAt.Valid {
		return nil
	}
	t := s.expiresAt.Time
	return &t
}

func currentSharing(ctx context.Context, q *sqlcgen.Queries, authID, tid pgtype.UUID) (*sharedHolding, error) {
	terms, err := q.GetCurrentSenderIDSharingTerms(ctx, authID)
	if err != nil {
		return nil, classify(err)
	}
	member, err := q.GetSenderIDSharingMember(ctx, sqlcgen.GetSenderIDSharingMemberParams{TermsID: terms.ID, TargetTenantID: tid})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotSharingMember
	} else if err != nil {
		return nil, classify(err)
	}
	return &sharedHolding{authorizationID: authID, termsID: terms.ID, memberID: member, expiresAt: terms.ExpiresAt,
		customerNote: terms.CustomerNote}, nil
}

type step struct {
	tenant [16]byte
	action string
}

func openOperation(ctx context.Context, q *sqlcgen.Queries, key string, authID pgtype.UUID, kind string, adminID *[16]byte,
	eventID [16]byte, customerReason, provisioningReference string, steps []step) ([16]byte, error) {
	params := sqlcgen.InsertSenderIDRegistryOperationParams{ComparisonKey: key, AuthorizationID: authID, Kind: kind,
		InitiatedByActorType: "system", InitiatingAuditEventID: pgUUID(eventID), CustomerReason: optional(customerReason),
		ProvisioningReference: optional(provisioningReference)}
	if adminID != nil {
		params.InitiatedByActorType = "admin"
		params.InitiatedByAdminID = pgUUID(*adminID)
	}
	opID, err := q.InsertSenderIDRegistryOperation(ctx, params)
	if err != nil {
		if isUniqueViolation(err, "ux_sender_id_registry_operations__comparison_key__in_progress") {
			return [16]byte{}, ErrOperationInProgress
		}
		return [16]byte{}, classify(err)
	}
	for i, s := range steps {
		if err := q.InsertSenderIDRegistryOperationStep(ctx, sqlcgen.InsertSenderIDRegistryOperationStepParams{
			OperationID: opID, StepNumber: int32(i + 1), TargetTenantID: pgUUID(s.tenant), Action: s.action, //nolint:gosec // at most MaxSharingMembers*3
		}); err != nil {
			return [16]byte{}, classify(err)
		}
	}
	return opID.Bytes, nil
}

func insertTerms(ctx context.Context, q *sqlcgen.Queries, authID pgtype.UUID, key string, t Terms, by [16]byte, orgs [][16]byte) error {
	termsID, err := q.InsertSenderIDSharingTerms(ctx, sqlcgen.InsertSenderIDSharingTermsParams{AuthorizationID: authID, ComparisonKey: key,
		DocumentReference: t.DocumentReference, DocumentDescription: t.DocumentDescription, DocumentDate: pgDate(t.DocumentDate),
		ApprovalParty: t.ApprovalParty, ApprovalReference: t.ApprovalReference, ApprovalDate: pgDate(t.ApprovalDate),
		CustomerNote: t.CustomerNote, ExpiresAt: t.ExpiresAt, RecordedByAdminID: pgUUID(by)})
	if err != nil {
		if pgMessage(err) == "renewed terms cannot shorten the authorization" {
			return ErrSharingShortened
		}
		return classify(err)
	}
	for _, o := range orgs {
		if err := q.InsertSenderIDSharingMember(ctx, sqlcgen.InsertSenderIDSharingMemberParams{TermsID: termsID, AuthorizationID: authID,
			ComparisonKey: key, TargetTenantID: pgUUID(o)}); err != nil {
			if isForeignKeyViolation(err) {
				return invalidSharing("organization_ids", "names an unknown organization")
			}
			return classify(err)
		}
	}
	return nil
}

func lockAuthorization(ctx context.Context, tx pgx.Tx, authorizationID [16]byte) (*sqlcgen.Queries, sqlcgen.GetSenderIDSharingAuthorizationRow, error) {
	if err := setLockTimeout(ctx, tx); err != nil {
		return nil, sqlcgen.GetSenderIDSharingAuthorizationRow{}, err
	}
	q := sqlcgen.New(tx)
	auth, err := q.GetSenderIDSharingAuthorization(ctx, pgUUID(authorizationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, auth, ErrNotFound
	} else if err != nil {
		return nil, auth, classify(err)
	}
	if _, err := q.LockSenderIDKey(ctx, auth.ComparisonKey); err != nil {
		return nil, auth, classify(err)
	}
	// Read again under the lock row: an operation's step may have ended it meanwhile.
	if auth, err = q.GetSenderIDSharingAuthorization(ctx, pgUUID(authorizationID)); err != nil {
		return nil, auth, classify(err)
	}
	return q, auth, nil
}

func noOperation(ctx context.Context, q *sqlcgen.Queries, key string) error {
	busy, err := q.HasSenderIDOperationInProgress(ctx, key)
	if err != nil {
		return classify(err)
	}
	if busy {
		return ErrOperationInProgress
	}
	return nil
}

// shortens reports whether next ends before current (nil: infinity).
func shortens(current pgtype.Timestamptz, next *time.Time) bool {
	if current.InfinityModifier == pgtype.Infinity {
		return next != nil
	}
	return next != nil && next.Before(current.Time)
}

func senderIDOf(holders []sqlcgen.ListSenderIDKeyHoldersRow) string {
	if len(holders) == 0 {
		return ""
	}
	return holders[0].OriginalValue
}

func pgDate(t time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func pgError(err error) *pgconn.PgError {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr
	}
	return nil
}

func pgMessage(err error) string {
	if e := pgError(err); e != nil {
		return e.Message
	}
	return ""
}

func isUniqueViolation(err error, constraint string) bool {
	e := pgError(err)
	return e != nil && e.Code == "23505" && e.ConstraintName == constraint
}

func isForeignKeyViolation(err error) bool {
	e := pgError(err)
	return e != nil && e.Code == "23503"
}

// finiteTime returns a finite timestamp in UTC, or nil for infinity or NULL.
func finiteTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid || t.InfinityModifier != pgtype.Finite {
		return nil
	}
	u := t.Time.UTC()
	return &u
}
