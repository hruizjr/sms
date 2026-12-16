package admin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Sender ID review and decisions (pull request 8.5a; G8-25, G8-59, G8-62 to G8-71, G8-73; design DG-6.3, DG-10;
// closure specification §1).
//
// The review queue and its conflict indicator are the only cross-organization reads: they run on the
// sms_admin_review pool (WithReviewDB), whose column-limited grants and two read-only policies show pending
// requests, the projection's status and the registry's holders, and nothing else. Everything else concerns one
// organization and runs on the sms_admin pool in that organization's context (G8-19), through internal/senderid,
// which writes the change, the lifecycle history and the organization's audit record (actor "platform operator",
// G8-70); this service adds the platform audit record (administrator, role, session, fresh MFA, internal reason and
// the customer reason) in the same transaction (DG-10.9).

// Errors of the sender ID operations.
var (
	// ErrSenderIDState: the request is no longer pending, or the sender ID's status does not allow the change.
	ErrSenderIDState = errors.New("not allowed in the sender ID's current status")
	// ErrSenderIDHeldElsewhere: another organization holds the sender ID (G8-69); approving it needs a sharing
	// authorization, which pull request 8.5b adds.
	ErrSenderIDHeldElsewhere = errors.New("the sender ID is held by another organization")
	// ErrSenderIDBusy: the sender ID's rows stayed locked longer than senderid.LockTimeout (a dispatcher or
	// another decision); nothing changed (G8-73 "Timeouts").
	ErrSenderIDBusy = errors.New("the sender ID is being changed; try again")
	// ErrNoReviewDB: the service was built without the reviewer pool.
	ErrNoReviewDB = errors.New("admin: the sender ID review pool is not configured")
)

// Field validation errors of the sender ID decisions (400 with the field).
var (
	ErrInvalidSenderID              = senderid.ErrInvalidSenderID
	ErrInvalidCustomerReason        = senderid.ErrInvalidCustomerReason
	ErrCustomerReasonRequired       = senderid.ErrCustomerReasonRequired
	ErrInvalidProvisioningReference = senderid.ErrInvalidProvisioningReference
)

// WithReviewDB sets the sms_admin_review pool of the review queue (G8-59). cmd/admin opens it with the reviewer
// role guard; only ListSenderIDQueue uses it.
func WithReviewDB(db *database.DB) Option { return func(s *Service) { s.review = db } }

// DataAreaSenderIDs is the data area of an audited read of one organization's sender IDs.
const DataAreaSenderIDs = "sender_ids"

// Review queue page sizes; the organization view's request and history limits.
const (
	DefaultSenderIDQueuePageSize = 50
	MaxSenderIDQueuePageSize     = 100
	OrganizationSenderIDRequests = 100
	OrganizationSenderIDHistory  = 200
)

// SenderIDConflict is another organization's holding or pending request of the same sender ID under the
// comparison rule (the conflict indicator, DG-10.7).
type SenderIDConflict struct {
	OrganizationID   [16]byte
	OrganizationName string
	SenderID         string // the original value
	Status           string // approved, suspended or pending (a request)
}

// SenderIDQueueEntry is one pending request of the review queue.
type SenderIDQueueEntry struct {
	RequestID          [16]byte
	OrganizationID     [16]byte
	OrganizationName   string
	OrganizationStatus string
	SenderID           string
	Purpose            string
	CustomerReference  *string
	RequestedAt        time.Time
	// CurrentStatus is the organization's own status of this sender ID ("" when it has none; revoked after an
	// earlier approval).
	CurrentStatus string
	Conflicts     []SenderIDConflict
}

// ListSenderIDQueue lists the pending sender ID requests of every organization, oldest first, with the conflict
// indicator (sender_ids:read). The read is recorded first, once per administrator and page per five minutes, and
// refused if it cannot be recorded (G8-56); it then runs on the reviewer pool only.
func (s *Service) ListSenderIDQueue(ctx context.Context, p Principal, cursor string, limit int) ([]SenderIDQueueEntry, string, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsRead); err != nil {
		return nil, "", err
	}
	if s.review == nil {
		return nil, "", ErrNoReviewDB
	}
	if limit <= 0 {
		limit = DefaultSenderIDQueuePageSize
	}
	limit = min(limit, MaxSenderIDQueuePageSize)
	params := sqlcgen.ListPendingSenderIDRequestsForReviewParams{PageLimit: int32(limit + 1)} //nolint:gosec // at most MaxSenderIDQueuePageSize+1
	filters := map[string]string{"status": "pending"}
	if cursor != "" {
		at, id, err := parseAuditCursor(cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		params.CursorCreatedAt, params.CursorID = &at, uuid(id)
		filters["cursor"] = cursor
	}
	if err := insertEvent(ctx, s.db.Pool(), Event{Action: ActionSenderIDRequestsList, Outcome: OutcomeSuccess,
		Actor: adminActor(p), Details: Details{Filters: filters, DedupIntervalSeconds: int64(RefusalInterval / time.Second)},
		DedupKey: readKey(p.AdminID, ActionSenderIDRequestsList, filters, s.clock())}); err != nil {
		s.metrics.AdminAuditWriteFailure()
		return nil, "", fmt.Errorf("sender ID queue read not recorded: %w", err)
	}
	q := sqlcgen.New(s.review.Pool())
	rows, err := q.ListPendingSenderIDRequestsForReview(ctx, params)
	if err != nil {
		return nil, "", fmt.Errorf("list sender ID queue: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = auditCursor(last.CreatedAt, last.ID.Bytes)
	}
	out := make([]SenderIDQueueEntry, 0, len(rows))
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, SenderIDQueueEntry{RequestID: r.ID.Bytes, OrganizationID: r.TenantID.Bytes, OrganizationName: r.DisplayName,
			OrganizationStatus: r.OrganizationStatus, SenderID: r.SenderID, Purpose: r.Purpose, CustomerReference: r.CustomerReference,
			RequestedAt: r.CreatedAt.UTC(), CurrentStatus: r.CurrentStatus, Conflicts: []SenderIDConflict{}})
		keys = append(keys, r.ComparisonKey)
	}
	if len(keys) == 0 {
		return out, next, nil
	}
	conflicts, err := q.ListSenderIDConflictsForReview(ctx, keys)
	if err != nil {
		return nil, "", fmt.Errorf("list sender ID conflicts: %w", err)
	}
	for i, r := range rows {
		for _, c := range conflicts {
			// Other organizations only: an organization's own pending request or holding is not a conflict.
			if c.ComparisonKey != r.ComparisonKey || c.TenantID.Bytes == r.TenantID.Bytes {
				continue
			}
			out[i].Conflicts = append(out[i].Conflicts, SenderIDConflict{OrganizationID: c.TenantID.Bytes,
				OrganizationName: c.DisplayName, SenderID: c.SenderID, Status: c.Status})
		}
	}
	return out, next, nil
}

// OrganizationSenderID is one of an organization's sender IDs.
type OrganizationSenderID struct {
	SenderID           string
	Status             string // approved, suspended or revoked
	ApprovalGeneration int
	StatusChangedAt    time.Time
	Dispatchable       bool // approved and within its authorization: messages can be sent with it now
	Shared             bool // held under a sharing authorization (TD-17)
	AuthorizedUntil    *time.Time
}

// OrganizationSenderIDRequest is one of an organization's requests.
type OrganizationSenderIDRequest struct {
	ID                [16]byte
	SenderID          string
	Purpose           string
	CustomerReference *string
	Status            string // pending, approved, rejected or withdrawn
	Source            string // portal or fixture
	CustomerReason    *string
	CreatedAt         time.Time
	DecidedAt         *time.Time
}

// SenderIDLifecycleEvent is one entry of an organization's sender ID history (G8-71). It names no administrator:
// the platform audit holds who decided.
type SenderIDLifecycleEvent struct {
	ID                    [16]byte
	SenderID              string
	RequestID             *[16]byte
	Event                 string
	StatusBefore          *string
	StatusAfter           *string
	ApprovalGeneration    *int
	ActorType             string // portal_user, platform_operator or system
	Source                string // portal, admin or fixture
	CustomerReason        *string
	ProvisioningReference *string
	OccurredAt            time.Time
}

// OrganizationSenderIDs are an organization's sender IDs, its latest requests and its latest history.
type OrganizationSenderIDs struct {
	SenderIDs []OrganizationSenderID
	Requests  []OrganizationSenderIDRequest
	History   []SenderIDLifecycleEvent
}

// OrganizationSenderIDs returns one organization's sender IDs, its OrganizationSenderIDRequests latest requests and
// its OrganizationSenderIDHistory latest lifecycle events (sender_ids:read), read in its context. The read is
// audited.
func (s *Service) OrganizationSenderIDs(ctx context.Context, p Principal, id [16]byte) (OrganizationSenderIDs, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsRead); err != nil {
		return OrganizationSenderIDs{}, err
	}
	var out OrganizationSenderIDs
	err := s.organizationTx(ctx, p, id, func(tx pgx.Tx, _ sqlcgen.Tenant) error {
		if err := s.recordRead(ctx, tx, p, id, DataAreaSenderIDs); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		ids, err := q.ListTenantSenderIDs(ctx, uuid(id))
		if err != nil {
			return err
		}
		out.SenderIDs = make([]OrganizationSenderID, 0, len(ids))
		for _, r := range ids {
			out.SenderIDs = append(out.SenderIDs, OrganizationSenderID{SenderID: r.SenderID, Status: r.Status,
				ApprovalGeneration: int(r.ApprovalGeneration), StatusChangedAt: r.StatusChangedAt.UTC(), Dispatchable: r.Dispatchable,
				Shared: r.IsShared, AuthorizedUntil: finite(r.AuthorizedUntil)})
		}
		requests, err := q.ListSenderIDRequests(ctx, sqlcgen.ListSenderIDRequestsParams{TenantID: uuid(id), PageLimit: OrganizationSenderIDRequests})
		if err != nil {
			return err
		}
		out.Requests = make([]OrganizationSenderIDRequest, 0, len(requests))
		for _, r := range requests {
			out.Requests = append(out.Requests, OrganizationSenderIDRequest{ID: r.ID.Bytes, SenderID: r.SenderID, Purpose: r.Purpose,
				CustomerReference: r.CustomerReference, Status: r.Status, Source: r.Source, CustomerReason: r.CustomerReason,
				CreatedAt: r.CreatedAt.UTC(), DecidedAt: utcPtr(r.DecidedAt)})
		}
		events, err := q.ListSenderIDLifecycleEvents(ctx, sqlcgen.ListSenderIDLifecycleEventsParams{TenantID: uuid(id), PageLimit: OrganizationSenderIDHistory})
		if err != nil {
			return err
		}
		out.History = make([]SenderIDLifecycleEvent, 0, len(events))
		for _, e := range events {
			ev := SenderIDLifecycleEvent{ID: e.ID.Bytes, SenderID: e.SenderID, Event: e.Event, StatusBefore: e.StatusBefore,
				StatusAfter: e.StatusAfter, ActorType: e.ActorType, Source: e.Source, CustomerReason: e.CustomerReason,
				ProvisioningReference: e.ProvisioningReference, OccurredAt: e.OccurredAt.UTC()}
			if e.RequestID.Valid {
				rid := e.RequestID.Bytes
				ev.RequestID = &rid
			}
			if e.ApprovalGeneration != nil {
				g := int(*e.ApprovalGeneration)
				ev.ApprovalGeneration = &g
			}
			out.History = append(out.History, ev)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrSessionInvalid) {
			return OrganizationSenderIDs{}, err
		}
		return OrganizationSenderIDs{}, fmt.Errorf("read organization sender IDs: %w", err)
	}
	return out, nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// SenderIDDecision is what an administrator gives with a decision: the internal reason (platform audit only), the
// reason shown to the customer (G8-70) and, for an approval, M360's provisioning reference (R7).
type SenderIDDecision struct {
	Reason                string
	CustomerReason        string
	ProvisioningReference string
}

// SenderIDChange is the result of a decision.
type SenderIDChange struct {
	SenderID           string
	RequestID          *[16]byte
	StatusBefore       string // "" when the organization had no sender ID of this value
	StatusAfter        string // "" for a rejection
	ApprovalGeneration int    // 0 for a rejection
}

// senderIDActions maps each decision to its lifecycle function.
var senderIDActions = map[Action]func(context.Context, pgx.Tx, tenancy.ID, string, senderid.Actor, senderid.Decision) (senderid.Result, error){
	ActionSenderIDSuspend:   senderid.Suspend,
	ActionSenderIDReinstate: senderid.Reinstate,
	ActionSenderIDRevoke:    senderid.Revoke,
}

// ApproveSenderIDRequest approves a pending request of the organization (sender_ids:approve, fresh MFA, a reason
// and M360's provisioning reference; G8-62, R7). The organization becomes the sender ID's only holder (G8-69); if
// another organization holds it, the approval is refused with ErrSenderIDHeldElsewhere.
func (s *Service) ApproveSenderIDRequest(ctx context.Context, p Principal, orgID, requestID [16]byte, d SenderIDDecision) (SenderIDChange, error) {
	return s.decideRequest(ctx, p, orgID, requestID, ActionSenderIDApprove, d, senderid.ApproveRequest)
}

// RejectSenderIDRequest rejects a pending request of the organization (sender_ids:approve, fresh MFA, a reason and
// a reason for the customer).
func (s *Service) RejectSenderIDRequest(ctx context.Context, p Principal, orgID, requestID [16]byte, d SenderIDDecision) (SenderIDChange, error) {
	return s.decideRequest(ctx, p, orgID, requestID, ActionSenderIDReject, d, senderid.RejectRequest)
}

func (s *Service) decideRequest(ctx context.Context, p Principal, orgID, requestID [16]byte, action Action, d SenderIDDecision,
	decide func(context.Context, pgx.Tx, tenancy.ID, [16]byte, senderid.Actor, senderid.Decision) (senderid.Result, error)) (SenderIDChange, error) {
	if err := s.Authorize(ctx, p, PermSenderIDsApprove); err != nil {
		return SenderIDChange{}, err
	}
	return s.decide(ctx, p, orgID, action, TargetSenderIDRequest, idString(requestID), d, func(tx pgx.Tx) (senderid.Result, error) {
		return decide(ctx, tx, tenancy.ID(orgID), requestID, senderid.Operator,
			senderid.Decision{CustomerReason: d.CustomerReason, ProvisioningReference: d.ProvisioningReference})
	})
}

// ChangeSenderIDStatus suspends, reinstates or revokes one of the organization's sender IDs (sender_ids:approve,
// fresh MFA, a reason, and a reason for the customer for a suspension or a revocation; G8-62). A suspension holds
// the organization's queued messages with it; a reinstatement releases them; a revocation ends the approval
// generation, and the dispatcher rejects its queued messages (G8-73, TD-5).
func (s *Service) ChangeSenderIDStatus(ctx context.Context, p Principal, orgID [16]byte, senderID string, action Action, d SenderIDDecision) (SenderIDChange, error) {
	change, ok := senderIDActions[action]
	if !ok {
		return SenderIDChange{}, fmt.Errorf("%w: %q is not a sender ID status action", errInvalidEvent, action)
	}
	if err := s.Authorize(ctx, p, PermSenderIDsApprove); err != nil {
		return SenderIDChange{}, err
	}
	if err := senderid.ValidateExisting(senderID); err != nil {
		return SenderIDChange{}, err
	}
	return s.decide(ctx, p, orgID, action, TargetSenderID, senderID, d, func(tx pgx.Tx) (senderid.Result, error) {
		return change(ctx, tx, tenancy.ID(orgID), senderID, senderid.Operator, senderid.Decision{CustomerReason: d.CustomerReason})
	})
}

// decide checks fresh MFA and the reason, then runs the decision in the organization's context with its platform
// audit record in the same transaction (DG-10.9). A refusal by state is recorded, deduplicated.
func (s *Service) decide(ctx context.Context, p Principal, orgID [16]byte, action Action, targetType, target string, d SenderIDDecision,
	run func(tx pgx.Tx) (senderid.Result, error)) (SenderIDChange, error) {
	reason, err := s.requireStepUpOn(ctx, p, action, targetType, target, d.Reason)
	if err != nil {
		return SenderIDChange{}, err
	}
	var res senderid.Result
	err = s.organizationTx(ctx, p, orgID, func(tx pgx.Tx, _ sqlcgen.Tenant) error {
		var err error
		if res, err = run(tx); err != nil {
			return err
		}
		details := Details{SenderID: res.SenderID, PreviousStatus: string(res.StatusBefore), NewStatus: string(res.StatusAfter),
			CustomerReason: d.CustomerReason, ProvisioningReference: d.ProvisioningReference}
		if res.RequestID != [16]byte{} {
			details.RequestID = idString(res.RequestID)
		}
		if res.Generation > 0 {
			details.ApprovalGeneration = res.Generation
		}
		return insertEvent(ctx, tx, Event{Action: action, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: reason, TargetType: TargetSenderID, TargetID: res.SenderID, TargetTenantID: &orgID, Details: details})
	})
	if err != nil {
		refusal, mapped := senderIDError(err)
		if refusal != "" {
			s.recordRefusal(ctx, Event{Action: action, Outcome: OutcomeDenied, Actor: adminActor(p), FreshMFA: true,
				TargetType: targetType, TargetID: target, TargetTenantID: &orgID, Details: Details{FailureReason: refusal},
				DedupKey: refusalKey(refusal, p.AdminID, action, s.clock())})
		}
		return SenderIDChange{}, mapped
	}
	out := SenderIDChange{SenderID: res.SenderID, StatusBefore: string(res.StatusBefore), StatusAfter: string(res.StatusAfter),
		ApprovalGeneration: res.Generation}
	if res.RequestID != [16]byte{} {
		rid := res.RequestID
		out.RequestID = &rid
	}
	return out, nil
}

// senderIDError maps a lifecycle error to, for a refusal by state, its audit failure reason and to the
// service's error.
func senderIDError(err error) (string, error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrSessionInvalid):
		return "", err
	case errors.Is(err, senderid.ErrNotFound):
		return "", ErrNotFound
	case errors.Is(err, senderid.ErrRequestNotPending), errors.Is(err, senderid.ErrInvalidTransition):
		return "invalid_state", ErrSenderIDState
	case errors.Is(err, senderid.ErrHeldByAnotherOrganization):
		return "sender_id_conflict", ErrSenderIDHeldElsewhere
	case senderid.IsBusy(err):
		return "", ErrSenderIDBusy
	case errors.Is(err, senderid.ErrInvalidSenderID), errors.Is(err, senderid.ErrInvalidCustomerReason),
		errors.Is(err, senderid.ErrCustomerReasonRequired), errors.Is(err, senderid.ErrInvalidProvisioningReference):
		return "", err
	default:
		return "", fmt.Errorf("sender ID decision: %w", err)
	}
}
