package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// PortalSenderIDService is the client portal's side of the sender ID lifecycle (implemented by senderid.Service;
// Phase 4 Group 8, pull request 8.5a, G8-63, G8-65). Submit and Withdraw write the request, its history and the
// audit event in one transaction. Decisions are taken only in the admin application.
type PortalSenderIDService interface {
	ListSenderIDs(ctx context.Context, tenantID tenancy.ID) ([]senderid.SenderID, error)
	ListRequests(ctx context.Context, tenantID tenancy.ID, after *senderid.RequestCursor, limit int) ([]senderid.Request, *senderid.RequestCursor, error)
	Submit(ctx context.Context, tenantID tenancy.ID, userID [16]byte, req senderid.NewRequest) (senderid.Request, error)
	Withdraw(ctx context.Context, tenantID tenancy.ID, userID, requestID [16]byte) error
}

// maxSenderIDRequestBytes bounds a request body (a sender ID, a purpose of 500 characters and a reference).
const maxSenderIDRequestBytes = 8 << 10

// ListSenderIdStatuses implements GET /portal/v1/sender-id-statuses (every role).
func (a *portalAPI) ListSenderIdStatuses(w http.ResponseWriter, r *http.Request, _ portalapi.ListSenderIdStatusesParams) {
	if a.senderIDs == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionSenderIDsRead)
	if !ok {
		return
	}
	ids, err := a.senderIDs.ListSenderIDs(r.Context(), p.TenantID)
	if err != nil {
		a.serverError(w, r, "list sender ID statuses", err)
		return
	}
	out := portalapi.SenderIdStatusList{Data: make([]portalapi.SenderIdStatus, len(ids))}
	for i, s := range ids {
		out.Data[i] = portalapi.SenderIdStatus{SenderId: s.Value, Status: portalapi.SenderIdStatusValue(s.Status),
			Dispatchable: s.Dispatchable, StatusChangedAt: s.StatusChangedAt.UTC(), CustomerReason: optionalString(s.CustomerReason),
			Shared: s.Shared, AuthorizedUntil: s.AuthorizedUntil}
	}
	writeJSON(w, http.StatusOK, out)
}

// ListSenderIdRequests implements GET /portal/v1/sender-id-requests (every role), newest first.
func (a *portalAPI) ListSenderIdRequests(w http.ResponseWriter, r *http.Request, params portalapi.ListSenderIdRequestsParams) {
	if a.senderIDs == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionSenderIDsRead)
	if !ok {
		return
	}
	limit := 25
	var (
		errs  []portalapi.FieldError
		after *senderid.RequestCursor
	)
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > senderid.MaxRequestPage {
			errs = append(errs, portalParamError("limit", "out_of_range", "Must be from 1 to 100."))
		}
		limit = *params.Limit
	}
	if params.Cursor != nil {
		c, err := senderid.ParseRequestCursor(*params.Cursor)
		if err != nil {
			errs = append(errs, portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired."))
		}
		after = &c
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", errs)
		return
	}
	reqs, next, err := a.senderIDs.ListRequests(r.Context(), p.TenantID, after, limit)
	if err != nil {
		a.serverError(w, r, "list sender ID requests", err)
		return
	}
	page := portalapi.SenderIdRequestList{Data: make([]portalapi.SenderIdRequest, len(reqs))}
	for i, q := range reqs {
		page.Data[i] = toPortalSenderIDRequest(q)
	}
	if next != nil {
		c := next.String()
		page.NextCursor = &c
	}
	writeJSON(w, http.StatusOK, page)
}

// CreateSenderIdRequest implements POST /portal/v1/sender-id-requests (owners only).
func (a *portalAPI) CreateSenderIdRequest(w http.ResponseWriter, r *http.Request, _ portalapi.CreateSenderIdRequestParams) {
	if a.senderIDs == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionSenderIDsRequest, audit.ActionSenderIDRequest)
	if !ok {
		return
	}
	raw, ok := readJSONBody(w, r, maxSenderIDRequestBytes)
	if !ok {
		return
	}
	fields, errs, malformed := parseStringObject(raw, []string{"sender_id", "purpose", "customer_reference"}, []string{"sender_id", "purpose"})
	if malformed {
		malformedJSON(w, r)
		return
	}
	req := senderid.NewRequest{SenderID: fields["sender_id"], Purpose: fields["purpose"], CustomerReference: fields["customer_reference"]}
	if len(errs) == 0 {
		if err := senderid.ValidateRequested(req.SenderID); err != nil {
			errs = append(errs, portalBodyError("/sender_id", "invalid_value", "Use 1 to 11 characters, without control characters or surrounding spaces."))
		}
		if err := senderid.ValidatePurpose(req.Purpose); err != nil {
			errs = append(errs, portalBodyError("/purpose", "invalid_value", "Use 10 to 500 characters, without control characters."))
		}
		if err := senderid.ValidateCustomerReference(req.CustomerReference); err != nil {
			errs = append(errs, portalBodyError("/customer_reference", "invalid_value", "Use at most 64 characters, without control characters."))
		}
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.", errs)
		return
	}
	created, err := a.senderIDs.Submit(r.Context(), p.TenantID, p.UserID, req)
	switch {
	case errors.Is(err, senderid.ErrAlreadyHeld):
		writePortalProblem(w, r, http.StatusConflict, "sender-id-already-held", "Sender ID already held",
			"Your organization already holds this sender ID.", nil)
	case errors.Is(err, senderid.ErrDuplicatePending):
		writePortalProblem(w, r, http.StatusConflict, "sender-id-request-pending", "Request already pending",
			"A request for this sender ID is already pending.", nil)
	case errors.Is(err, senderid.ErrTooManyPending):
		writePortalProblem(w, r, http.StatusConflict, "sender-id-request-limit", "Too many pending requests",
			"Your organization has 10 pending requests. Wait for a decision or withdraw one.", nil)
	case err != nil:
		a.serverError(w, r, "submit sender ID request", err)
	default:
		a.logger.InfoContext(r.Context(), "sender ID requested",
			slog.String("request_id", middleware.RequestIDFromContext(r.Context())),
			slog.String("tenant_id", p.TenantID.String()), slog.String("user_id", userIDString(p.UserID)))
		writeJSON(w, http.StatusCreated, toPortalSenderIDRequest(created))
	}
}

// WithdrawSenderIdRequest implements POST /portal/v1/sender-id-requests/{request_id}/withdrawals (owners only).
func (a *portalAPI) WithdrawSenderIdRequest(w http.ResponseWriter, r *http.Request, requestID openapi_types.UUID, _ portalapi.WithdrawSenderIdRequestParams) {
	if a.senderIDs == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionSenderIDsRequest, audit.ActionSenderIDRequestWithdraw)
	if !ok {
		return
	}
	err := a.senderIDs.Withdraw(r.Context(), p.TenantID, p.UserID, requestID)
	switch {
	case errors.Is(err, senderid.ErrRequestNotFound):
		writePortalProblem(w, r, http.StatusNotFound, "not-found", "Not found", "No such sender ID request in this organization.", nil)
	case errors.Is(err, senderid.ErrRequestNotWithdraw):
		writePortalProblem(w, r, http.StatusConflict, "request-not-pending", "Request not pending",
			"Only a pending request can be withdrawn.", nil)
	case err != nil:
		a.serverError(w, r, "withdraw sender ID request", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func toPortalSenderIDRequest(q senderid.Request) portalapi.SenderIdRequest {
	return portalapi.SenderIdRequest{Id: openapi_types.UUID(q.ID), SenderId: q.SenderID, Purpose: q.Purpose,
		CustomerReference: optionalString(q.CustomerReference), Status: portalapi.SenderIdRequestStatus(q.Status),
		CustomerReason: optionalString(q.CustomerReason), CreatedAt: q.CreatedAt.UTC(), DecidedAt: q.DecidedAt}
}
