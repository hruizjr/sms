package senderid

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Errors of the customer's requests (G8-63). All are conflicts (409).
var (
	ErrDuplicatePending   = errors.New("a request for this sender ID is already pending")
	ErrTooManyPending     = fmt.Errorf("at most %d requests can be pending", MaxPendingRequests)
	ErrRequestNotFound    = errors.New("request not found")
	ErrRequestNotWithdraw = errors.New("only a pending request can be withdrawn")
)

// Service is the client portal's side of the lifecycle: an organization's sender IDs and requests (sms_app).
type Service struct {
	db *database.DB
}

// NewService returns a Service on the application's database (sms_app).
func NewService(db *database.DB) *Service { return &Service{db: db} }

// SenderID is one of the organization's sender IDs.
type SenderID struct {
	Value           string
	Status          Status
	StatusChangedAt time.Time
	// Dispatchable reports whether messages can be sent with it now: approved and within its authorization.
	Dispatchable bool
	// CustomerReason is the operator's reason for the customer of its latest status change, if any (G8-70).
	CustomerReason string
	// Shared: held under a sharing authorization (TD-17). Customers are told it is shared under an authorization,
	// never who else holds it.
	Shared bool
	// AuthorizedUntil is the end of the sharing authorization; nil when the holding has no expiry.
	AuthorizedUntil *time.Time
}

// Request is a sender ID request as its organization sees it.
type Request struct {
	ID                [16]byte
	SenderID          string
	Purpose           string
	CustomerReference string
	Status            string
	CustomerReason    string // the operator's reason for the customer, if any
	CreatedAt         time.Time
	DecidedAt         *time.Time
}

// NewRequest is what an owner submits.
type NewRequest struct {
	SenderID          string
	Purpose           string
	CustomerReference string
}

// ListSenderIDs returns the organization's sender IDs (every status) in order.
func (s *Service) ListSenderIDs(ctx context.Context, tenantID tenancy.ID) ([]SenderID, error) {
	var out []SenderID
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = ListSenderIDs(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list sender IDs: %w", err)
	}
	return out, nil
}

// ListSenderIDs reads the organization's sender IDs through tx (a transaction in tenantID's context, on sms_app or
// sms_admin).
func ListSenderIDs(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID) ([]SenderID, error) {
	rows, err := sqlcgen.New(tx).ListTenantSenderIDs(ctx, pgUUID(tenantID))
	if err != nil {
		return nil, err
	}
	out := make([]SenderID, 0, len(rows))
	for _, r := range rows {
		st := Status(r.Status)
		out = append(out, SenderID{Value: r.SenderID, Status: st, StatusChangedAt: r.StatusChangedAt.UTC(),
			Dispatchable: r.Dispatchable, CustomerReason: r.CustomerReason, Shared: r.IsShared, AuthorizedUntil: finiteTime(r.AuthorizedUntil)})
	}
	return out, nil
}

// MaxRequestPage is the largest page of requests.
const MaxRequestPage = 100

// RequestCursor is the position after the last request of a page (newest first).
type RequestCursor struct {
	CreatedAt time.Time
	ID        [16]byte
}

// String encodes the cursor for an API response (opaque to clients).
func (c RequestCursor) String() string {
	b := make([]byte, 0, 8+16)
	b = binary.BigEndian.AppendUint64(b, uint64(c.CreatedAt.UnixMicro())) //nolint:gosec // G115: a time after 1970
	b = append(b, c.ID[:]...)
	return base64.RawURLEncoding.EncodeToString(b)
}

// ErrInvalidCursor: a request cursor that RequestCursor.String did not write.
var ErrInvalidCursor = errors.New("invalid cursor")

// ParseRequestCursor reads a cursor written by RequestCursor.String.
func ParseRequestCursor(s string) (RequestCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) != 8+16 {
		return RequestCursor{}, ErrInvalidCursor
	}
	micros := int64(binary.BigEndian.Uint64(b[:8])) //nolint:gosec // G115: written by String
	if micros <= 0 {
		return RequestCursor{}, ErrInvalidCursor
	}
	return RequestCursor{CreatedAt: time.UnixMicro(micros).UTC(), ID: [16]byte(b[8:])}, nil
}

// ListRequests returns up to limit of the organization's requests, newest first, after cursor (nil: the first
// page), and the cursor of the next page (nil on the last page).
func (s *Service) ListRequests(ctx context.Context, tenantID tenancy.ID, after *RequestCursor, limit int) ([]Request, *RequestCursor, error) {
	if limit < 1 || limit > MaxRequestPage {
		return nil, nil, fmt.Errorf("page size must be 1 to %d", MaxRequestPage)
	}
	params := sqlcgen.ListSenderIDRequestsParams{TenantID: pgUUID(tenantID), PageLimit: int32(limit + 1)} //nolint:gosec // G115: bounded
	if after != nil {
		at := after.CreatedAt
		params.CursorCreatedAt = &at
		params.CursorID = pgUUID(after.ID)
	}
	var out []Request
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := sqlcgen.New(tx).ListSenderIDRequests(ctx, params)
		if err != nil {
			return err
		}
		out = make([]Request, 0, len(rows))
		for _, r := range rows {
			out = append(out, Request{ID: r.ID.Bytes, SenderID: r.SenderID, Purpose: r.Purpose,
				CustomerReference: deref(r.CustomerReference), Status: r.Status, CustomerReason: deref(r.CustomerReason),
				CreatedAt: r.CreatedAt.UTC(), DecidedAt: utc(r.DecidedAt)})
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list sender ID requests: %w", err)
	}
	if len(out) <= limit {
		return out, nil, nil
	}
	out = out[:limit]
	last := out[limit-1]
	return out, &RequestCursor{CreatedAt: last.CreatedAt, ID: last.ID}, nil
}

// Submit records an owner's request (G8-63): one pending request per sender ID, none for a sender ID the
// organization already holds, at most MaxPendingRequests pending. The request, its history and the audit event are
// written together.
func (s *Service) Submit(ctx context.Context, tenantID tenancy.ID, userID [16]byte, req NewRequest) (Request, error) {
	if err := ValidateRequested(req.SenderID); err != nil {
		return Request{}, err
	}
	if err := ValidatePurpose(req.Purpose); err != nil {
		return Request{}, err
	}
	if err := ValidateCustomerReference(req.CustomerReference); err != nil {
		return Request{}, err
	}
	key := ComparisonKey(req.SenderID)
	var out Request
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		if err := q.LockSenderIDRequestsOfTenant(ctx, tenantID.String()); err != nil {
			return err
		}
		held, err := q.HoldsSenderIDComparisonKey(ctx, sqlcgen.HoldsSenderIDComparisonKeyParams{TenantID: tid, ComparisonKey: &key})
		if err != nil {
			return err
		}
		if held {
			return ErrAlreadyHeld
		}
		pending, err := q.CountPendingSenderIDRequests(ctx, tid)
		if err != nil {
			return err
		}
		if pending >= MaxPendingRequests {
			return ErrTooManyPending
		}
		row, err := q.InsertSenderIDRequest(ctx, sqlcgen.InsertSenderIDRequestParams{
			TenantID: tid, SenderID: req.SenderID, ComparisonKey: key, ComparisonRuleVersion: RuleVersion,
			Purpose: req.Purpose, CustomerReference: optional(req.CustomerReference), RequestedBy: pgUUID(userID)})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicatePending
		}
		if err != nil {
			return err
		}
		if err := q.InsertCustomerSenderIDLifecycleEvent(ctx, sqlcgen.InsertCustomerSenderIDLifecycleEventParams{
			TenantID: tid, SenderID: req.SenderID, RequestID: row.ID, Event: "requested", ActorID: pgUUID(userID)}); err != nil {
			return err
		}
		out = Request{ID: row.ID.Bytes, SenderID: req.SenderID, Purpose: req.Purpose, CustomerReference: req.CustomerReference,
			Status: RequestPending, CreatedAt: row.CreatedAt.UTC()}
		return audit.Insert(ctx, tx, tenantID, audit.Event{Action: audit.ActionSenderIDRequest, Outcome: audit.OutcomeSuccess,
			Actor: audit.PortalUser(userID), Target: &audit.Target{Type: audit.TargetSenderIDRequest, ID: row.ID.Bytes},
			Details: audit.Details{SenderID: req.SenderID}})
	})
	if err != nil {
		return Request{}, fmt.Errorf("submit sender ID request: %w", err)
	}
	return out, nil
}

// Withdraw withdraws a pending request of the organization.
func (s *Service) Withdraw(ctx context.Context, tenantID tenancy.ID, userID, requestID [16]byte) error {
	err := s.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgUUID(tenantID)
		senderID, err := q.WithdrawSenderIDRequest(ctx, sqlcgen.WithdrawSenderIDRequestParams{TenantID: tid, ID: pgUUID(requestID)})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := q.GetSenderIDRequest(ctx, sqlcgen.GetSenderIDRequestParams{TenantID: tid, ID: pgUUID(requestID)}); errors.Is(err, pgx.ErrNoRows) {
				return ErrRequestNotFound
			} else if err != nil {
				return err
			}
			return ErrRequestNotWithdraw
		}
		if err != nil {
			return err
		}
		if err := q.InsertCustomerSenderIDLifecycleEvent(ctx, sqlcgen.InsertCustomerSenderIDLifecycleEventParams{
			TenantID: tid, SenderID: senderID, RequestID: pgUUID(requestID), Event: "request_withdrawn", ActorID: pgUUID(userID)}); err != nil {
			return err
		}
		return audit.Insert(ctx, tx, tenantID, audit.Event{Action: audit.ActionSenderIDRequestWithdraw, Outcome: audit.OutcomeSuccess,
			Actor: audit.PortalUser(userID), Target: &audit.Target{Type: audit.TargetSenderIDRequest, ID: requestID},
			Details: audit.Details{SenderID: senderID}})
	})
	if err != nil {
		return fmt.Errorf("withdraw sender ID request: %w", err)
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
