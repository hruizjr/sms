package senderid

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Status is a sender ID's status in its organization (G8-62).
type Status string

// Statuses. Revoked is terminal for one approval generation; a later approval starts a new generation.
const (
	StatusApproved  Status = "approved"
	StatusSuspended Status = "suspended"
	StatusRevoked   Status = "revoked"
)

// Request statuses (G8-63).
const (
	RequestPending   = "pending"
	RequestApproved  = "approved"
	RequestRejected  = "rejected"
	RequestWithdrawn = "withdrawn"
)

// Errors of the decisions. ErrBusy is a lock that was not granted in time (the caller answers 503 and the
// operator retries); the others are conflicts with the current state (409) or a missing record (404).
var (
	ErrNotFound                  = errors.New("sender ID or request not found")
	ErrRequestNotPending         = errors.New("the request is no longer pending")
	ErrHeldByAnotherOrganization = errors.New("the sender ID is held by another organization")
	ErrAlreadyHeld               = errors.New("the organization already holds this sender ID")
	ErrInvalidTransition         = errors.New("the sender ID is not in a status that allows this change")
	ErrBusy                      = errors.New("the sender ID is being changed; try again")
	// ErrNotSharingMember: the sender ID is shared and the organization is not a member of its authorization's
	// current terms (pull request 8.5b).
	ErrNotSharingMember = errors.New("the organization is not a member of the sender ID's sharing authorization")
	// ErrSharingExpired: the sender ID's sharing authorization has expired; it can be approved or reinstated
	// only after a renewal (TD-3).
	ErrSharingExpired = errors.New("the sender ID's sharing authorization has expired")
	// ErrOperationInProgress: a sharing operation of the sender ID is in progress; it changes the holders one
	// organization at a time and must finish or be abandoned first.
	ErrOperationInProgress = errors.New("a sharing operation of the sender ID is in progress")
)

// LockTimeout bounds every lock a decision waits for (G8-72: status changes never wait long behind dispatch).
const LockTimeout = 2 * time.Second

// Actor is who decides: a platform operator in the admin application (G8-70), the smsctl development fixture
// (G8-67) or the platform's sharing sweep (TD-3).
type Actor struct {
	fixture bool
	sweep   bool
}

// Operator is a platform operator: shown to the organization as "platform_operator", without an identity.
var Operator = Actor{}

// Fixture is the smsctl development and test fixture (actor system, via smsctl, source fixture).
var Fixture = Actor{fixture: true}

// Sweep is the platform's sharing sweep (actor system, source sharing): it suspends holders whose sharing
// authorization has expired and reinstates them after a renewal (TD-3, closure specification §1.1).
var Sweep = Actor{sweep: true}

func (a Actor) historyActor() (actorType, source string) {
	switch {
	case a.fixture:
		return "system", "fixture"
	case a.sweep:
		return "system", "sharing"
	}
	return "platform_operator", "admin"
}

func (a Actor) auditActor() (audit.Actor, string) {
	switch {
	case a.fixture:
		return audit.System, FixtureVia
	case a.sweep:
		return audit.System, ""
	}
	return audit.PlatformOperator, ""
}

// FixtureVia names the development fixture in the organization's audit log.
const FixtureVia = "smsctl"

// Decision is what the operator enters with a decision.
type Decision struct {
	// CustomerReason is written for the customer (G8-70); required for a rejection, a suspension and a revocation.
	CustomerReason string
	// ProvisioningReference records that M360 has provisioned the sender ID (R7); required for an operator's
	// approval, not for the fixture.
	ProvisioningReference string
}

// Result describes a decision for the platform audit.
type Result struct {
	SenderID     string
	RequestID    [16]byte // zero when the decision concerns no request
	StatusBefore Status   // "" when the organization had no sender ID of this value
	StatusAfter  Status   // "" for a rejection
	Generation   int      // the approval generation concerned; 0 for a rejection
}

// ApproveRequest approves a pending request of tenantID: the organization receives the sender ID in a new approval
// generation, as its only holder. tx MUST be a transaction of database.DB.InTenantTx for tenantID on an sms_admin
// connection.
func ApproveRequest(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, requestID [16]byte, actor Actor, d Decision) (Result, error) {
	if err := ValidateCustomerReason(d.CustomerReason, false); err != nil {
		return Result{}, err
	}
	if !actor.fixture {
		if err := ValidateProvisioningReference(d.ProvisioningReference); err != nil {
			return Result{}, err
		}
	}
	if err := setLockTimeout(ctx, tx); err != nil {
		return Result{}, err
	}
	q := sqlcgen.New(tx)
	tid := pgUUID(tenantID)
	// The request first: a second decision on it waits here, then finds it decided.
	senderID, err := q.DecideSenderIDRequest(ctx, sqlcgen.DecideSenderIDRequestParams{
		Status: RequestApproved, CustomerReason: optional(d.CustomerReason), TenantID: tid, ID: pgUUID(requestID)})
	if err != nil {
		return Result{}, requestError(ctx, q, tid, requestID, err)
	}
	key := ComparisonKey(senderID)
	if err := q.EnsureSenderIDKey(ctx, sqlcgen.EnsureSenderIDKeyParams{ComparisonKey: key, ComparisonRuleVersion: RuleVersion}); err != nil {
		return Result{}, classify(err)
	}
	lock, err := q.LockSenderIDKey(ctx, key)
	if err != nil {
		return Result{}, classify(err)
	}
	holders, err := q.ListSenderIDKeyHolders(ctx, key)
	if err != nil {
		return Result{}, classify(err)
	}
	for _, h := range holders {
		if h.TargetTenantID.Bytes == tenantID {
			return Result{}, ErrAlreadyHeld // the same value, or another spelling of it, in this organization
		}
	}
	// Exclusive: the organization becomes the only holder, so no other may exist (G8-69). Shared: the organization
	// must be a member of the active authorization's current terms, and holds the sender ID until they expire.
	var share *sharedHolding
	if lock.Mode == ModeShared {
		if share, err = currentSharing(ctx, q, lock.ActiveAuthorizationID, tid); err != nil {
			return Result{}, err
		}
	} else if len(holders) > 0 {
		return Result{}, ErrHeldByAnotherOrganization
	}
	until, isShared := share.until(), share != nil

	res := Result{SenderID: senderID, RequestID: requestID, StatusAfter: StatusApproved, Generation: 1}
	projection, err := q.LockSenderIDProjection(ctx, sqlcgen.LockSenderIDProjectionParams{TenantID: tid, SenderID: senderID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if err := q.InsertSenderIDGeneration(ctx, sqlcgen.InsertSenderIDGenerationParams{
			TenantID: tid, SenderID: senderID, ApprovalGeneration: 1}); err != nil {
			return Result{}, classify(err)
		}
		if err := q.InsertApprovedSenderID(ctx, sqlcgen.InsertApprovedSenderIDParams{
			TenantID: tid, SenderID: senderID, ApprovalGeneration: 1, ComparisonKey: &key, AuthorizedUntil: until,
			IsShared: isShared}); err != nil {
			return Result{}, classify(err)
		}
	case err != nil:
		return Result{}, classify(err)
	case Status(projection.Status) != StatusRevoked:
		return Result{}, ErrAlreadyHeld
	default:
		res.StatusBefore = StatusRevoked
		res.Generation = int(projection.ApprovalGeneration) + 1
		gen := int32(res.Generation) //nolint:gosec // G115: generations are small
		if err := q.InsertSenderIDGeneration(ctx, sqlcgen.InsertSenderIDGenerationParams{
			TenantID: tid, SenderID: senderID, ApprovalGeneration: gen}); err != nil {
			return Result{}, classify(err)
		}
		n, err := q.ReapproveSenderID(ctx, sqlcgen.ReapproveSenderIDParams{
			ApprovalGeneration: gen, ComparisonKey: &key, AuthorizedUntil: until, IsShared: isShared, TenantID: tid,
			SenderID: senderID})
		if err != nil {
			return Result{}, classify(err)
		}
		if n != 1 {
			return Result{}, ErrInvalidTransition
		}
	}
	gen := int32(res.Generation) //nolint:gosec // G115: generations are small
	if share != nil {
		err = q.InsertSharedSenderIDHolder(ctx, sqlcgen.InsertSharedSenderIDHolderParams{
			ComparisonKey: key, TargetTenantID: tid, OriginalValue: senderID, ApprovalGeneration: gen,
			AuthorizationID: share.authorizationID, TermsID: share.termsID, MemberID: share.memberID, AuthorizedUntil: until})
	} else {
		err = q.InsertExclusiveSenderIDHolder(ctx, sqlcgen.InsertExclusiveSenderIDHolderParams{
			ComparisonKey: key, TargetTenantID: tid, OriginalValue: senderID, ApprovalGeneration: gen})
	}
	if err != nil {
		return Result{}, classify(err)
	}
	if err := record(ctx, q, tx, tenantID, actor, audit.ActionSenderIDApprove, "approved", res, d); err != nil {
		return Result{}, err
	}
	return res, nil
}

// FixturePurpose is the purpose recorded on the requests of the smsctl development fixture.
const FixturePurpose = "Development and test fixture (smsctl), outside the reviewed lifecycle (G8-67)."

// ApproveFixture is the smsctl development and test fixture (G8-67): it records a request with source "fixture" and
// approves it at once, as the system actor, writing the same records as an operator's approval (without a
// provisioning reference). It returns false, changing nothing, when the organization already holds the sender ID
// approved. tx MUST be a transaction of database.DB.InTenantTx for tenantID on an sms_admin connection; smsctl
// refuses to run outside development and test.
func ApproveFixture(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string) (bool, error) {
	if err := ValidateExisting(senderID); err != nil {
		return false, err
	}
	q := sqlcgen.New(tx)
	tid := pgUUID(tenantID)
	current, err := q.ListTenantSenderIDs(ctx, tid)
	if err != nil {
		return false, classify(err)
	}
	for _, s := range current {
		if s.SenderID != senderID {
			continue
		}
		switch Status(s.Status) {
		case StatusApproved:
			return false, nil
		case StatusSuspended:
			return false, ErrInvalidTransition
		}
	}
	requestID, err := q.InsertFixtureSenderIDRequest(ctx, sqlcgen.InsertFixtureSenderIDRequestParams{
		TenantID: tid, SenderID: senderID, ComparisonKey: ComparisonKey(senderID), ComparisonRuleVersion: RuleVersion,
		Purpose: FixturePurpose})
	if err != nil {
		return false, classify(err)
	}
	if _, err := ApproveRequest(ctx, tx, tenantID, requestID.Bytes, Fixture, Decision{}); err != nil {
		return false, err
	}
	return true, nil
}

// RejectRequest rejects a pending request of tenantID with a reason for the customer.
func RejectRequest(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, requestID [16]byte, actor Actor, d Decision) (Result, error) {
	if err := ValidateCustomerReason(d.CustomerReason, true); err != nil {
		return Result{}, err
	}
	if err := setLockTimeout(ctx, tx); err != nil {
		return Result{}, err
	}
	q := sqlcgen.New(tx)
	tid := pgUUID(tenantID)
	senderID, err := q.DecideSenderIDRequest(ctx, sqlcgen.DecideSenderIDRequestParams{
		Status: RequestRejected, CustomerReason: optional(d.CustomerReason), TenantID: tid, ID: pgUUID(requestID)})
	if err != nil {
		return Result{}, requestError(ctx, q, tid, requestID, err)
	}
	res := Result{SenderID: senderID, RequestID: requestID}
	if err := record(ctx, q, tx, tenantID, actor, audit.ActionSenderIDReject, "rejected", res, Decision{CustomerReason: d.CustomerReason}); err != nil {
		return Result{}, err
	}
	return res, nil
}

// Suspend suspends an approved sender ID of tenantID: acceptance refuses it and the dispatcher holds its queued
// messages until it is reinstated or they expire (G8-72, R6).
func Suspend(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string, actor Actor, d Decision) (Result, error) {
	if err := ValidateCustomerReason(d.CustomerReason, true); err != nil {
		return Result{}, err
	}
	return changeStatus(ctx, tx, tenantID, senderID, actor, d, StatusApproved, StatusSuspended)
}

// Reinstate reinstates a suspended sender ID of tenantID; the dispatcher releases its held messages.
func Reinstate(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string, actor Actor, d Decision) (Result, error) {
	if err := ValidateCustomerReason(d.CustomerReason, false); err != nil {
		return Result{}, err
	}
	return changeStatus(ctx, tx, tenantID, senderID, actor, d, StatusSuspended, StatusApproved)
}

func changeStatus(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string, actor Actor, d Decision, from, to Status) (Result, error) {
	q, key, projection, err := lockHeld(ctx, tx, tenantID, senderID)
	if err != nil {
		return Result{}, err
	}
	if Status(projection.Status) != from {
		return Result{}, ErrInvalidTransition
	}
	tid := pgUUID(tenantID)
	var ref *string
	if to == StatusApproved {
		approved := "approved"
		ref = &approved
	}
	n, err := q.SetSenderIDHolderStatus(ctx, sqlcgen.SetSenderIDHolderStatusParams{
		Status: string(to), DispatchRef: ref, ComparisonKey: key, TargetTenantID: tid})
	if err != nil {
		return Result{}, classify(err)
	}
	if n != 1 {
		return Result{}, fmt.Errorf("sender ID %q of organization %s has no holder", senderID, tenantID)
	}
	n, err = q.SetSenderIDStatus(ctx, sqlcgen.SetSenderIDStatusParams{
		ToStatus: string(to), DispatchRef: ref, TenantID: tid, SenderID: senderID, FromStatus: string(from)})
	if err != nil {
		return Result{}, classify(err)
	}
	if n != 1 {
		return Result{}, ErrInvalidTransition
	}
	res := Result{SenderID: senderID, StatusBefore: from, StatusAfter: to, Generation: int(projection.ApprovalGeneration)}
	action, event := audit.ActionSenderIDSuspend, "suspended"
	if to == StatusApproved {
		action, event = audit.ActionSenderIDReinstate, "reinstated"
	}
	if err := record(ctx, q, tx, tenantID, actor, action, event, res, d); err != nil {
		return Result{}, err
	}
	return res, nil
}

// Revoke revokes an approved or suspended sender ID of tenantID: its approval generation ends, the organization
// stops holding it, and the dispatcher rejects its queued messages (rejected / policy_violation, TD-5). A message
// whose attempt started before the revocation commits is not changed (G8-73).
//
// A shared sender ID cannot be revoked while a sharing operation of it is in progress (ErrOperationInProgress);
// revoking its last holder ends the sharing authorization (closure specification §1.1).
func Revoke(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string, actor Actor, d Decision) (Result, error) {
	return revoke(ctx, tx, tenantID, senderID, actor, d, false)
}

func revoke(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string, actor Actor, d Decision, inOperation bool) (Result, error) {
	if err := ValidateCustomerReason(d.CustomerReason, true); err != nil {
		return Result{}, err
	}
	q, key, projection, err := lockHeld(ctx, tx, tenantID, senderID)
	if err != nil {
		return Result{}, err
	}
	if !inOperation {
		busy, err := q.HasSenderIDOperationInProgress(ctx, key)
		if err != nil {
			return Result{}, classify(err)
		}
		if busy {
			return Result{}, ErrOperationInProgress
		}
	}
	before := Status(projection.Status)
	if before != StatusApproved && before != StatusSuspended {
		return Result{}, ErrInvalidTransition
	}
	tid := pgUUID(tenantID)
	n, err := q.DeleteSenderIDHolder(ctx, sqlcgen.DeleteSenderIDHolderParams{ComparisonKey: key, TargetTenantID: tid})
	if err != nil {
		return Result{}, classify(err)
	}
	if n != 1 {
		return Result{}, fmt.Errorf("sender ID %q of organization %s has no holder", senderID, tenantID)
	}
	if n, err = q.RevokeSenderIDGeneration(ctx, sqlcgen.RevokeSenderIDGenerationParams{
		TenantID: tid, SenderID: senderID, ApprovalGeneration: projection.ApprovalGeneration}); err != nil {
		return Result{}, classify(err)
	} else if n != 1 {
		return Result{}, fmt.Errorf("approval generation %d of sender ID %q is not open", projection.ApprovalGeneration, senderID)
	}
	if n, err = q.RevokeSenderIDProjection(ctx, sqlcgen.RevokeSenderIDProjectionParams{TenantID: tid, SenderID: senderID}); err != nil {
		return Result{}, classify(err)
	} else if n != 1 {
		return Result{}, ErrInvalidTransition
	}
	if err := endIfLastHolder(ctx, q, key); err != nil {
		return Result{}, err
	}
	res := Result{SenderID: senderID, StatusBefore: before, StatusAfter: StatusRevoked, Generation: int(projection.ApprovalGeneration)}
	if err := record(ctx, q, tx, tenantID, actor, audit.ActionSenderIDRevoke, "revoked", res, d); err != nil {
		return Result{}, err
	}
	return res, nil
}

// lockHeld takes the sender ID's lock row, then the organization's projection, both FOR UPDATE.
func lockHeld(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, senderID string) (*sqlcgen.Queries, string, sqlcgen.LockSenderIDProjectionRow, error) {
	if err := setLockTimeout(ctx, tx); err != nil {
		return nil, "", sqlcgen.LockSenderIDProjectionRow{}, err
	}
	q := sqlcgen.New(tx)
	key := ComparisonKey(senderID)
	if _, err := q.LockSenderIDKey(ctx, key); errors.Is(err, pgx.ErrNoRows) {
		return nil, "", sqlcgen.LockSenderIDProjectionRow{}, ErrNotFound
	} else if err != nil {
		return nil, "", sqlcgen.LockSenderIDProjectionRow{}, classify(err)
	}
	projection, err := q.LockSenderIDProjection(ctx, sqlcgen.LockSenderIDProjectionParams{TenantID: pgUUID(tenantID), SenderID: senderID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", sqlcgen.LockSenderIDProjectionRow{}, ErrNotFound
	}
	if err != nil {
		return nil, "", sqlcgen.LockSenderIDProjectionRow{}, classify(err)
	}
	if projection.ComparisonKey != nil && *projection.ComparisonKey != key {
		return nil, "", sqlcgen.LockSenderIDProjectionRow{}, fmt.Errorf("sender ID %q: stored comparison key differs from rule version %d", senderID, RuleVersion)
	}
	return q, key, projection, nil
}

// record writes the lifecycle history and the organization's audit event of a decision.
func record(ctx context.Context, q *sqlcgen.Queries, tx pgx.Tx, tenantID tenancy.ID, actor Actor, action audit.Action, event string, res Result, d Decision) error {
	actorType, source := actor.historyActor()
	params := sqlcgen.InsertSenderIDLifecycleEventParams{
		TenantID: pgUUID(tenantID), SenderID: res.SenderID, Event: event, ActorType: actorType, Source: source,
		StatusBefore: optional(string(res.StatusBefore)), StatusAfter: optional(string(res.StatusAfter)),
		CustomerReason: optional(d.CustomerReason), ProvisioningReference: optional(d.ProvisioningReference),
	}
	if res.RequestID != ([16]byte{}) {
		params.RequestID = pgUUID(res.RequestID)
	}
	if res.Generation > 0 {
		g := int32(res.Generation) //nolint:gosec // G115: small
		params.ApprovalGeneration = &g
	}
	if err := q.InsertSenderIDLifecycleEvent(ctx, params); err != nil {
		return fmt.Errorf("record sender ID history: %w", classify(err))
	}
	auditActor, via := actor.auditActor()
	ev := audit.Event{Action: action, Outcome: audit.OutcomeSuccess, Actor: auditActor,
		Details: audit.Details{SenderID: res.SenderID, CustomerReason: d.CustomerReason, Via: via}}
	if res.RequestID != ([16]byte{}) {
		ev.Target = &audit.Target{Type: audit.TargetSenderIDRequest, ID: res.RequestID}
	}
	return audit.Insert(ctx, tx, tenantID, ev)
}

// requestError explains why a request could not be decided: it does not exist (in this organization) or it is no
// longer pending.
func requestError(ctx context.Context, q *sqlcgen.Queries, tid pgtype.UUID, requestID [16]byte, err error) error {
	if !errors.Is(err, pgx.ErrNoRows) {
		return classify(err)
	}
	if _, err := q.GetSenderIDRequest(ctx, sqlcgen.GetSenderIDRequestParams{TenantID: tid, ID: pgUUID(requestID)}); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return classify(err)
	}
	return ErrRequestNotPending
}

func setLockTimeout(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT set_config('lock_timeout', $1, true)", fmt.Sprintf("%dms", LockTimeout.Milliseconds()))
	if err != nil {
		return fmt.Errorf("set lock timeout: %w", err)
	}
	return nil
}

// classify turns a lock timeout or a deadlock into ErrBusy and a unique violation of the holders into a conflict.
func classify(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "55P03", "40P01": // lock_not_available, deadlock_detected
			return fmt.Errorf("%w: %w", ErrBusy, err)
		case "23505": // unique_violation: another organization became the exclusive holder first
			if pgErr.ConstraintName == "ux_sender_id_holders__comparison_key__exclusive" ||
				pgErr.ConstraintName == "pk_sender_id_holders" {
				return ErrHeldByAnotherOrganization
			}
		case "23514": // check_violation raised by the registry trigger
			if pgErr.Message == holderPastAuthorization {
				return ErrSharingExpired
			}
		}
	}
	return err
}

// IsBusy reports a lock that was not granted in time, also from the commit.
func IsBusy(err error) bool {
	return errors.Is(err, ErrBusy) || errors.Is(classify(err), ErrBusy)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func pgUUID(b [16]byte) pgtype.UUID { return pgtype.UUID{Bytes: b, Valid: true} }
