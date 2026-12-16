package admin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Sender ID sharing authorizations (pull request 8.5b; G8-69, G8-79; closure specification §1.1, TD-3, TD-17).
//
// Super Admins (sender_ids:authorize_sharing, fresh MFA and a reason) record, renew and end sharing authorizations
// and abandon an operation in progress; each is recorded in the platform audit in the same transaction as the
// registry change. The operation's steps (one organization's transaction each, internal/senderid) run at once,
// as far as they can within the request, and are resumed by cmd/admin's background work (RunSenderIDOperations),
// which also sweeps expired authorizations (actor system) and computes the alert gauges.

// Errors of the sharing operations (409 unless stated).
var (
	// ErrSharingConflict: the sender ID already has an open authorization, an operation is in progress, a holder
	// is not named, or the authorization's state does not allow the change.
	ErrSharingConflict = errors.New("the sender ID's sharing does not allow this change now")
	// ErrInvalidSharing: a field of the authorization is invalid (400).
	ErrInvalidSharing = senderid.ErrInvalidSharing
)

// SharingTerms are the documented terms an administrator enters (TD-3).
type SharingTerms = senderid.Terms

// SharingInput records a new authorization (share) or renews one (renew).
type SharingInput struct {
	SenderID              string // share only: the held sender ID
	OrganizationIDs       [][16]byte
	Terms                 SharingTerms
	ProvisioningReference string
	Reason                string
}

// SharingEndInput ends an authorization.
type SharingEndInput struct {
	Keep           *[16]byte
	CustomerReason string
	Reason         string
}

// SharingOperationResult describes a recorded operation and how far it ran within the request.
type SharingOperationResult struct {
	AuthorizationID [16]byte
	OperationID     *[16]byte
	Steps           int
	StepsCompleted  int
	Completed       bool
	// Abandoned: a step could no longer succeed before activation, and the system abandoned the operation and
	// its authorization.
	Abandoned bool
}

// RecordSenderIDSharing records a sharing authorization of a held sender ID (Super Admin only).
func (s *Service) RecordSenderIDSharing(ctx context.Context, p Principal, in SharingInput) (SharingOperationResult, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsAuthorizeSharing); err != nil {
		return SharingOperationResult{}, err
	}
	if err := senderid.ValidateExisting(in.SenderID); err != nil {
		return SharingOperationResult{}, err
	}
	reason, err := s.requireStepUpOn(ctx, p, ActionSenderIDSharingRecord, TargetSenderID, in.SenderID, in.Reason)
	if err != nil {
		return SharingOperationResult{}, err
	}
	return s.recordSharing(ctx, p, ActionSenderIDSharingRecord, TargetSenderID, in.SenderID, func(tx pgx.Tx, ev Event) (senderid.Recorded, error) {
		return senderid.RecordShare(ctx, tx, senderid.ShareRequest{SenderID: in.SenderID, Organizations: in.OrganizationIDs, Terms: in.Terms,
			ProvisioningReference: in.ProvisioningReference, RecordedBy: p.AdminID, Now: s.clock()},
			s.sharingAudit(ctx, tx, ev, reason, in.OrganizationIDs, &in.Terms))
	})
}

// RenewSenderIDSharing records new terms of an active authorization (Super Admin only): never shorter, every
// current holder among the members.
func (s *Service) RenewSenderIDSharing(ctx context.Context, p Principal, authorizationID [16]byte, in SharingInput) (SharingOperationResult, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsAuthorizeSharing); err != nil {
		return SharingOperationResult{}, err
	}
	target := idString(authorizationID)
	reason, err := s.requireStepUpOn(ctx, p, ActionSenderIDSharingRenew, TargetSharingAuthorization, target, in.Reason)
	if err != nil {
		return SharingOperationResult{}, err
	}
	return s.recordSharing(ctx, p, ActionSenderIDSharingRenew, TargetSharingAuthorization, target, func(tx pgx.Tx, ev Event) (senderid.Recorded, error) {
		return senderid.RecordRenewal(ctx, tx, senderid.RenewRequest{AuthorizationID: authorizationID, Organizations: in.OrganizationIDs,
			Terms: in.Terms, ProvisioningReference: in.ProvisioningReference, RecordedBy: p.AdminID, Now: s.clock()},
			s.sharingAudit(ctx, tx, ev, reason, in.OrganizationIDs, &in.Terms))
	})
}

// EndSenderIDSharing ends an active authorization (Super Admin only): every holder but the one kept is revoked
// with a reason for the customer; the kept holder becomes exclusive.
func (s *Service) EndSenderIDSharing(ctx context.Context, p Principal, authorizationID [16]byte, in SharingEndInput) (SharingOperationResult, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsAuthorizeSharing); err != nil {
		return SharingOperationResult{}, err
	}
	target := idString(authorizationID)
	reason, err := s.requireStepUpOn(ctx, p, ActionSenderIDSharingEnd, TargetSharingAuthorization, target, in.Reason)
	if err != nil {
		return SharingOperationResult{}, err
	}
	return s.recordSharing(ctx, p, ActionSenderIDSharingEnd, TargetSharingAuthorization, target, func(tx pgx.Tx, ev Event) (senderid.Recorded, error) {
		ev.Details.CustomerReason = in.CustomerReason
		if in.Keep != nil {
			ev.Details.SharingKeptOrganization = idString(*in.Keep)
		}
		return senderid.RecordEnd(ctx, tx, senderid.EndRequest{AuthorizationID: authorizationID, Keep: in.Keep,
			CustomerReason: in.CustomerReason, EndedBy: p.AdminID}, s.sharingAudit(ctx, tx, ev, reason, nil, nil))
	})
}

// AbandonSenderIDSharingOperation abandons the operation in progress of an authorization (Super Admin only).
// Before activation the authorization is abandoned with it; after it nothing is undone.
func (s *Service) AbandonSenderIDSharingOperation(ctx context.Context, p Principal, authorizationID [16]byte, reasonText string) (senderid.Abandoned, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsAuthorizeSharing); err != nil {
		return senderid.Abandoned{}, err
	}
	target := idString(authorizationID)
	reason, err := s.requireStepUpOn(ctx, p, ActionSenderIDSharingAbandon, TargetSharingAuthorization, target, reasonText)
	if err != nil {
		return senderid.Abandoned{}, err
	}
	var out senderid.Abandoned
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		ok, err := actorValid(ctx, sqlcgen.New(tx), p)
		if err != nil {
			return err
		}
		if !ok {
			return ErrSessionInvalid
		}
		if out, err = senderid.Abandon(ctx, tx, authorizationID); err != nil {
			return err
		}
		return insertEvent(ctx, tx, abandonEvent(adminActor(p), true, reason, authorizationID, out))
	})
	if err != nil {
		return senderid.Abandoned{}, s.sharingError(ctx, p, ActionSenderIDSharingAbandon, TargetSharingAuthorization, target, err)
	}
	return out, nil
}

func abandonEvent(actor Actor, freshMFA bool, reason string, authorizationID [16]byte, a senderid.Abandoned) Event {
	return Event{Action: ActionSenderIDSharingAbandon, Outcome: OutcomeSuccess, Actor: actor, FreshMFA: freshMFA, Reason: reason,
		TargetType: TargetSharingAuthorization, TargetID: idString(authorizationID),
		Details: Details{ComparisonKey: a.ComparisonKey, SharingOperationID: idString(a.OperationID), SharingOperationKind: a.Kind,
			AuthorizationAbandoned: a.AuthorizationAbandoned}}
}

// sharingAudit returns the AuditFunc of an administrator's operation: the platform audit record, written once the
// authorization is known, carrying the terms' references.
func (s *Service) sharingAudit(ctx context.Context, tx pgx.Tx, ev Event, reason string, orgs [][16]byte, terms *SharingTerms) senderid.AuditFunc {
	return func(authorizationID [16]byte) ([16]byte, error) {
		ev.Reason = reason
		if ev.TargetType != TargetSharingAuthorization {
			ev.Details.SenderID = ev.TargetID
		}
		ev.Details.Organizations = make([]string, 0, len(orgs))
		for _, o := range orgs {
			ev.Details.Organizations = append(ev.Details.Organizations, idString(o))
		}
		if terms != nil {
			ev.Details.SharingDocumentReference = terms.DocumentReference
			ev.Details.SharingApprovalParty = terms.ApprovalParty
			ev.Details.SharingApprovalReference = terms.ApprovalReference
			ev.Details.SharingExpiresAt = terms.ExpiresAt
		}
		if ev.TargetType == TargetSharingAuthorization && ev.TargetID != idString(authorizationID) {
			return [16]byte{}, fmt.Errorf("%w: audit target differs from the authorization", errInvalidEvent)
		}
		return insertEventReturningID(ctx, tx, ev)
	}
}

// recordSharing runs record in a platform transaction with the actor's session checked, then runs the
// operation's steps as far as they go within the request.
func (s *Service) recordSharing(ctx context.Context, p Principal, action Action, targetType, target string,
	record func(tx pgx.Tx, ev Event) (senderid.Recorded, error)) (SharingOperationResult, error) {
	var rec senderid.Recorded
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		ok, err := actorValid(ctx, sqlcgen.New(tx), p)
		if err != nil {
			return err
		}
		if !ok {
			return ErrSessionInvalid
		}
		ev := Event{Action: action, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			TargetType: targetType, TargetID: target}
		rec, err = record(tx, ev)
		return err
	})
	if err != nil {
		return SharingOperationResult{}, s.sharingError(ctx, p, action, targetType, target, err)
	}
	out := SharingOperationResult{AuthorizationID: rec.AuthorizationID, Steps: rec.Steps}
	if rec.OperationID == ([16]byte{}) {
		out.Completed = true
		return out, nil
	}
	opID := rec.OperationID
	out.OperationID = &opID
	progress, err := s.AdvanceSenderIDOperation(ctx, opID)
	out.StepsCompleted, out.Completed, out.Abandoned = progress.StepsRun, progress.Completed, progress.Abandoned
	if err != nil {
		// The operation is recorded and resumes in the background; the request reports its progress.
		s.logger.WarnContext(ctx, "sender ID sharing step did not complete in the request", "operation_id", idString(opID),
			"error", err.Error())
	}
	return out, nil
}

// sharingError maps an error to the service's error and records a refusal by state.
func (s *Service) sharingError(ctx context.Context, p Principal, action Action, targetType, target string, err error) error {
	var refusal string
	var mapped error
	switch {
	case errors.Is(err, ErrSessionInvalid), errors.Is(err, ErrNotFound):
		return err
	case errors.Is(err, senderid.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, senderid.ErrInvalidSharing), errors.Is(err, senderid.ErrInvalidSenderID),
		errors.Is(err, senderid.ErrInvalidCustomerReason), errors.Is(err, senderid.ErrCustomerReasonRequired),
		errors.Is(err, senderid.ErrInvalidProvisioningReference):
		return err
	case senderid.IsBusy(err):
		return ErrSenderIDBusy
	case errors.Is(err, senderid.ErrOperationInProgress):
		refusal, mapped = "operation_in_progress", fmt.Errorf("%w: %w", ErrSharingConflict, err)
	case errors.Is(err, senderid.ErrSharingExists), errors.Is(err, senderid.ErrSharingState), errors.Is(err, senderid.ErrNoHolder),
		errors.Is(err, senderid.ErrHolderNotMember), errors.Is(err, senderid.ErrSharingShortened), errors.Is(err, senderid.ErrNoOperation),
		errors.Is(err, senderid.ErrKeeperNotHolder):
		refusal, mapped = "invalid_state", fmt.Errorf("%w: %w", ErrSharingConflict, err)
	default:
		return fmt.Errorf("sender ID sharing: %w", err)
	}
	s.recordRefusal(ctx, Event{Action: action, Outcome: OutcomeDenied, Actor: adminActor(p), FreshMFA: true,
		TargetType: targetType, TargetID: target, Details: Details{FailureReason: refusal},
		DedupKey: refusalKey(refusal, p.AdminID, action, s.clock())})
	return mapped
}

// OperationProgress is how far AdvanceSenderIDOperation ran an operation.
type OperationProgress struct {
	StepsRun  int
	Completed bool
	// Abandoned: a step could no longer succeed before the authorization was activated, and the system abandoned
	// the operation and its authorization.
	Abandoned bool
	// Retry: a step met a lock or a transient error; the background work runs it again.
	Retry bool
}

// MaxStepsPerAdvance bounds the steps one call runs (one per member organization, at most three per member).
const MaxStepsPerAdvance = 3*senderid.MaxSharingMembers + 2

// AdvanceSenderIDOperation runs an operation's steps, one organization's transaction each, until it completes,
// another runner holds it or a step fails. A step that can no longer succeed abandons the operation (actor
// system) if its authorization was not yet activated, and returns no error (progress.Abandoned); otherwise the
// operation stays in progress, the failure is returned and logged, and the stalled-operation alert fires after an
// hour.
func (s *Service) AdvanceSenderIDOperation(ctx context.Context, operationID [16]byte) (OperationProgress, error) {
	var progress OperationProgress
	for range MaxStepsPerAdvance {
		tenant, ok, err := senderid.NextStep(ctx, s.db.Pool(), operationID)
		if err != nil {
			return progress, err
		}
		if !ok {
			done := false
			err := s.db.InTx(ctx, func(tx pgx.Tx) error {
				var err error
				done, err = senderid.FinishWithoutSteps(ctx, tx, operationID)
				return err
			})
			progress.Completed = done || progress.Completed
			return progress, err
		}
		var out senderid.StepOutcome
		err = s.db.InTenantTx(ctx, tenant, func(tx pgx.Tx) error {
			var err error
			out, err = senderid.RunStep(ctx, tx, tenancy.ID(tenant), operationID)
			return err
		})
		switch {
		case err == nil && out.Skipped:
			// Another runner holds the operation, or it ended: leave it.
			return progress, nil
		case err == nil:
			progress.StepsRun++
			s.stepMetric(stepCompleted)
			if out.Completed {
				progress.Completed = true
				return progress, nil
			}
			continue
		case senderid.IsBusy(err) || ctx.Err() != nil:
			progress.Retry = true
			s.stepMetric(stepRetry)
			return progress, err
		}
		s.stepMetric(stepFailed)
		abandoned, abandonErr := s.abandonBySystem(ctx, operationID)
		if abandonErr != nil {
			return progress, errors.Join(err, abandonErr)
		}
		if abandoned {
			// Resolved: the operation and its preparing authorization were abandoned (actor system, audited).
			s.logger.WarnContext(ctx, "sender ID sharing operation abandoned by the system", "operation_id", idString(operationID),
				"organization_id", idString(tenant), "error", err.Error())
			progress.Abandoned = true
			return progress, nil
		}
		// After activation nothing is undone: the operation stays in progress and the stall alert fires.
		s.logger.ErrorContext(ctx, "sender ID sharing step failed", "operation_id", idString(operationID),
			"organization_id", idString(tenant), "error", err.Error())
		return progress, err
	}
	progress.Retry = true
	return progress, nil
}

// abandonBySystem abandons an operation whose authorization is still preparing (closure §1.1: the system abandons
// when a step can no longer succeed). After activation nothing is abandoned.
func (s *Service) abandonBySystem(ctx context.Context, operationID [16]byte) (bool, error) {
	authID, _, err := senderid.OperationAuthorization(ctx, s.db.Pool(), operationID)
	if err != nil {
		return false, err
	}
	preparing, err := senderid.IsAuthorizationPreparing(ctx, s.db.Pool(), authID)
	if err != nil || !preparing {
		return false, err
	}
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		a, err := senderid.Abandon(ctx, tx, authID)
		if err != nil {
			return err
		}
		return insertEvent(ctx, tx, abandonEvent(Actor{Type: ActorSystem}, false, "", authID, a))
	})
	if errors.Is(err, senderid.ErrNoOperation) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if m, ok := s.metrics.(sharingMetrics); ok {
		m.SharingAbandonedBySystem()
	}
	return true, nil
}

// RunSenderIDOperations resumes every operation in progress (cmd/admin's background work) and returns how many
// steps ran.
func (s *Service) RunSenderIDOperations(ctx context.Context) (int, error) {
	ids, err := sqlcgen.New(s.db.Pool()).ListSenderIDOperationsInProgress(ctx, 100)
	if err != nil {
		return 0, fmt.Errorf("list sender ID sharing operations: %w", err)
	}
	steps := 0
	var errs []error
	for _, id := range ids {
		p, err := s.AdvanceSenderIDOperation(ctx, id.Bytes)
		steps += p.StepsRun
		if err != nil && !p.Retry {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return steps, errors.Join(errs...)
}

// SweepExpiredSenderIDSharing opens the system's expire operation for every sender ID whose approved shared
// holders are past their authorization, and runs it (TD-3: automatic suspension at expiry, actor system).
func (s *Service) SweepExpiredSenderIDSharing(ctx context.Context) (int, error) {
	expired, err := senderid.ListExpired(ctx, s.db.Pool(), 1000)
	if err != nil {
		return 0, err
	}
	opened := 0
	var errs []error
	for _, e := range expired {
		var rec senderid.Recorded
		err := s.db.InTx(ctx, func(tx pgx.Tx) error {
			var err error
			rec, err = senderid.RecordExpiry(ctx, tx, e, func(authorizationID [16]byte) ([16]byte, error) {
				orgs := make([]string, 0, len(e.Organizations))
				for _, o := range e.Organizations {
					orgs = append(orgs, idString(o))
				}
				return insertEventReturningID(ctx, tx, Event{Action: ActionSenderIDSharingExpire, Outcome: OutcomeSuccess,
					Actor: Actor{Type: ActorSystem}, TargetType: TargetSharingAuthorization, TargetID: idString(authorizationID),
					Details: Details{ComparisonKey: e.ComparisonKey, Organizations: orgs, SharingOperationKind: senderid.OperationExpire,
						SharingSteps: len(e.Organizations)}})
			})
			return err
		})
		if err != nil {
			if !senderid.IsBusy(err) {
				errs = append(errs, fmt.Errorf("record sharing expiry of %q: %w", e.ComparisonKey, err))
			}
			continue
		}
		if rec.OperationID == ([16]byte{}) {
			continue
		}
		opened++
		if _, err := s.AdvanceSenderIDOperation(ctx, rec.OperationID); err != nil && !senderid.IsBusy(err) {
			errs = append(errs, err)
		}
	}
	return opened, errors.Join(errs...)
}

// Sharing alert windows (closure §1.1, TD-3).
const (
	SharingStallAlert   = time.Hour
	SharingExpiryNotice = 14 * 24 * time.Hour
)

// SenderIDSharingGauges returns the operations in progress without progress for an hour and the active
// authorizations whose terms end within 14 days.
func (s *Service) SenderIDSharingGauges(ctx context.Context) (stalled, expiringSoon int64, err error) {
	q := sqlcgen.New(s.db.Pool())
	now := s.clock()
	if stalled, err = q.CountStalledSenderIDOperations(ctx, now.Add(-SharingStallAlert)); err != nil {
		return 0, 0, fmt.Errorf("count stalled sharing operations: %w", err)
	}
	if expiringSoon, err = q.CountSenderIDSharingAuthorizationsExpiringSoon(ctx, now.Add(SharingExpiryNotice)); err != nil {
		return 0, 0, fmt.Errorf("count expiring sharing authorizations: %w", err)
	}
	return stalled, expiringSoon, nil
}

// sharingMetrics is implemented by the observability recorder; the service's Metrics interface does not require it.
type sharingMetrics interface {
	SharingStep(result string)
	SharingAbandonedBySystem()
}

const (
	stepCompleted = "completed"
	stepFailed    = "failed"
	stepRetry     = "retry"
)

func (s *Service) stepMetric(result string) {
	if m, ok := s.metrics.(sharingMetrics); ok {
		m.SharingStep(result)
	}
}

// SharingAuthorization is one sender ID sharing authorization with its latest terms, members, holders and
// operations (the admin list; registry records, not tenant data).
type SharingAuthorization struct {
	ID            [16]byte
	ComparisonKey string
	State         string
	CreatedAt     time.Time
	ActivatedAt   *time.Time
	EndedAt       *time.Time
	AbandonedAt   *time.Time
	Terms         SharingTermsRecord
	Members       []SharingOrganization
	Holders       []SharingHolder
	Operations    []SharingOperation
}

// SharingTermsRecord are an authorization's latest terms.
type SharingTermsRecord struct {
	SharingTerms
	RecordedAt time.Time
}

// SharingOrganization is a member of the latest terms.
type SharingOrganization struct {
	ID   [16]byte
	Name string
}

// SharingHolder is a current holder of the sender ID.
type SharingHolder struct {
	OrganizationID   [16]byte
	OrganizationName string
	SenderID         string
	Status           string
	Mode             string
	Shared           bool // under this authorization
	AuthorizedUntil  *time.Time
}

// SharingOperation is one registry operation of the authorization.
type SharingOperation struct {
	ID             [16]byte
	Kind           string
	State          string
	ActorType      string
	CreatedAt      time.Time
	CompletedAt    *time.Time
	Steps          int
	StepsCompleted int
}

// MaxSharingAuthorizationsListed bounds the list.
const MaxSharingAuthorizationsListed = 200

// ListSenderIDSharing lists the sharing authorizations, newest first (sender_ids:read).
func (s *Service) ListSenderIDSharing(ctx context.Context, p Principal) ([]SharingAuthorization, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsRead); err != nil {
		return nil, err
	}
	q := sqlcgen.New(s.db.Pool())
	rows, err := q.ListSenderIDSharingAuthorizations(ctx, MaxSharingAuthorizationsListed)
	if err != nil {
		return nil, fmt.Errorf("list sharing authorizations: %w", err)
	}
	out := make([]SharingAuthorization, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	termsIDs := make([]pgtype.UUID, 0, len(rows))
	authIDs := make([]pgtype.UUID, 0, len(rows))
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		termsIDs = append(termsIDs, r.TermsID)
		authIDs = append(authIDs, r.ID)
		keys = append(keys, r.ComparisonKey)
		out = append(out, SharingAuthorization{ID: r.ID.Bytes, ComparisonKey: r.ComparisonKey, State: r.State, CreatedAt: r.CreatedAt.UTC(),
			ActivatedAt: utcPtr(r.ActivatedAt), EndedAt: utcPtr(r.EndedAt), AbandonedAt: utcPtr(r.AbandonedAt),
			Terms: SharingTermsRecord{SharingTerms: SharingTerms{DocumentReference: r.DocumentReference,
				DocumentDescription: r.DocumentDescription, DocumentDate: r.DocumentDate.Time, ApprovalParty: r.ApprovalParty,
				ApprovalReference: r.ApprovalReference, ApprovalDate: r.ApprovalDate.Time, CustomerNote: r.CustomerNote,
				ExpiresAt: finite(r.ExpiresAt)}, RecordedAt: r.TermsRecordedAt.UTC()},
			Members: []SharingOrganization{}, Holders: []SharingHolder{}, Operations: []SharingOperation{}})
	}
	members, err := q.ListSenderIDSharingMembers(ctx, termsIDs)
	if err != nil {
		return nil, fmt.Errorf("list sharing members: %w", err)
	}
	holders, err := q.ListSenderIDHoldersOfKeys(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("list sender ID holders: %w", err)
	}
	ops, err := q.ListSenderIDOperationsOfAuthorizations(ctx, authIDs)
	if err != nil {
		return nil, fmt.Errorf("list sharing operations: %w", err)
	}
	for i := range out {
		a := &out[i]
		for _, m := range members {
			if m.TermsID == rows[i].TermsID {
				a.Members = append(a.Members, SharingOrganization{ID: m.TargetTenantID.Bytes, Name: m.DisplayName})
			}
		}
		// Holders are shown on the sender ID's open authorization only (an ended one no longer has any).
		if a.State == senderid.AuthorizationActive || a.State == senderid.AuthorizationPreparing {
			for _, h := range holders {
				if h.ComparisonKey == a.ComparisonKey {
					a.Holders = append(a.Holders, SharingHolder{OrganizationID: h.TargetTenantID.Bytes, OrganizationName: h.DisplayName,
						SenderID: h.OriginalValue, Status: h.Status, Mode: h.Mode, Shared: h.AuthorizationID.Bytes == a.ID && h.AuthorizationID.Valid,
						AuthorizedUntil: finite(h.AuthorizedUntil)})
				}
			}
		}
		for _, o := range ops {
			if o.AuthorizationID.Bytes == a.ID {
				a.Operations = append(a.Operations, SharingOperation{ID: o.ID.Bytes, Kind: o.Kind, State: o.State,
					ActorType: o.InitiatedByActorType, CreatedAt: o.CreatedAt.UTC(), CompletedAt: utcPtr(o.CompletedAt),
					Steps: int(o.Steps), StepsCompleted: int(o.StepsCompleted)})
			}
		}
	}
	return out, nil
}

// finite returns a finite time, or nil for infinity.
func finite(t pgtype.Timestamptz) *time.Time {
	if !t.Valid || t.InfinityModifier != pgtype.Finite {
		return nil
	}
	u := t.Time.UTC()
	return &u
}
