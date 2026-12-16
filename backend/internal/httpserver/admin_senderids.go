package httpserver

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
)

// Sender ID review and decisions of the admin API (Phase 4 Group 8, pull request 8.5a; G8-25, G8-62 to G8-71,
// DG-10). Every handler starts with begin (permission, session stage); the service checks the permission again,
// the step-up and the reasons, and writes the change with its lifecycle history and both audit records in one
// transaction. The queue is read through the reviewer pool only (G8-59).

// ListSenderIdQueue implements GET /admin/v1/sender-id-requests.
func (a *adminAPI) ListSenderIdQueue(w http.ResponseWriter, r *http.Request, params adminapi.ListSenderIdQueueParams) {
	const op = "listSenderIdQueue"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	limit := 0
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > admin.MaxSenderIDQueuePageSize {
			writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "The request has invalid parameters.",
				[]adminapi.FieldError{adminParamError("limit", "out_of_range", "Use 1 to 100.")})
			return
		}
		limit = *params.Limit
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	entries, next, err := a.svc.ListSenderIDQueue(r.Context(), p, cursor, limit)
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	out := adminapi.SenderIdQueue{Data: make([]adminapi.SenderIdQueueEntry, 0, len(entries)), NextCursor: optionalString(next)}
	for _, e := range entries {
		entry := adminapi.SenderIdQueueEntry{RequestId: openapi_types.UUID(e.RequestID), OrganizationId: openapi_types.UUID(e.OrganizationID),
			OrganizationName: e.OrganizationName, OrganizationStatus: adminapi.OrganizationStatus(e.OrganizationStatus), SenderId: e.SenderID,
			Purpose: e.Purpose, CustomerReference: e.CustomerReference, RequestedAt: e.RequestedAt,
			Conflicts: make([]adminapi.SenderIdConflict, 0, len(e.Conflicts))}
		if e.CurrentStatus != "" {
			st := adminapi.SenderIdStatus(e.CurrentStatus)
			entry.CurrentStatus = &st
		}
		for _, c := range e.Conflicts {
			entry.Conflicts = append(entry.Conflicts, adminapi.SenderIdConflict{OrganizationId: openapi_types.UUID(c.OrganizationID),
				OrganizationName: c.OrganizationName, SenderId: c.SenderID, Status: adminapi.SenderIdConflictStatus(c.Status)})
		}
		out.Data = append(out.Data, entry)
	}
	writeJSON(w, http.StatusOK, out)
}

// GetOrganizationSenderIds implements GET /admin/v1/organizations/{organization_id}/sender-ids.
func (a *adminAPI) GetOrganizationSenderIds(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.GetOrganizationSenderIdsParams) {
	const op = "getOrganizationSenderIds"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	v, err := a.svc.OrganizationSenderIDs(r.Context(), p, id)
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	out := adminapi.OrganizationSenderIds{SenderIds: make([]adminapi.OrganizationSenderId, 0, len(v.SenderIDs)),
		Requests: make([]adminapi.OrganizationSenderIdRequest, 0, len(v.Requests)), History: make([]adminapi.SenderIdLifecycleEvent, 0, len(v.History))}
	for _, s := range v.SenderIDs {
		out.SenderIds = append(out.SenderIds, adminapi.OrganizationSenderId{SenderId: s.SenderID, Status: adminapi.SenderIdStatus(s.Status),
			ApprovalGeneration: s.ApprovalGeneration, StatusChangedAt: s.StatusChangedAt, Dispatchable: s.Dispatchable,
			Shared: s.Shared, AuthorizedUntil: s.AuthorizedUntil})
	}
	for _, q := range v.Requests {
		out.Requests = append(out.Requests, adminapi.OrganizationSenderIdRequest{Id: openapi_types.UUID(q.ID), SenderId: q.SenderID,
			Purpose: q.Purpose, CustomerReference: q.CustomerReference, Status: adminapi.SenderIdRequestStatus(q.Status),
			Source: adminapi.OrganizationSenderIdRequestSource(q.Source), CustomerReason: q.CustomerReason, CreatedAt: q.CreatedAt,
			DecidedAt: q.DecidedAt})
	}
	for _, e := range v.History {
		ev := adminapi.SenderIdLifecycleEvent{Id: openapi_types.UUID(e.ID), SenderId: e.SenderID, Event: e.Event,
			ActorType: adminapi.SenderIdLifecycleEventActorType(e.ActorType), Source: adminapi.SenderIdLifecycleEventSource(e.Source),
			CustomerReason: e.CustomerReason, ProvisioningReference: e.ProvisioningReference, ApprovalGeneration: e.ApprovalGeneration,
			OccurredAt: e.OccurredAt, StatusBefore: senderIDStatus(e.StatusBefore), StatusAfter: senderIDStatus(e.StatusAfter)}
		if e.RequestID != nil {
			rid := openapi_types.UUID(*e.RequestID)
			ev.RequestId = &rid
		}
		out.History = append(out.History, ev)
	}
	writeJSON(w, http.StatusOK, out)
}

func senderIDStatus(s *string) *adminapi.SenderIdStatus {
	if s == nil {
		return nil
	}
	st := adminapi.SenderIdStatus(*s)
	return &st
}

// ApproveSenderIdRequest implements POST /admin/v1/organizations/{organization_id}/sender-id-requests/{request_id}/approve.
func (a *adminAPI) ApproveSenderIdRequest(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath,
	requestID adminapi.SenderIdRequestIdPath, _ adminapi.ApproveSenderIdRequestParams) {
	const op = "approveSenderIdRequest"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.SenderIdApprovalRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason, "provisioning_reference": &req.ProvisioningReference}) {
		return
	}
	change, err := a.svc.ApproveSenderIDRequest(r.Context(), p, id, requestID, admin.SenderIDDecision{Reason: req.Reason,
		ProvisioningReference: req.ProvisioningReference, CustomerReason: valueOf(req.CustomerReason)})
	a.writeSenderIDChange(w, r, op, change, err)
}

// RejectSenderIdRequest implements POST /admin/v1/organizations/{organization_id}/sender-id-requests/{request_id}/reject.
func (a *adminAPI) RejectSenderIdRequest(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath,
	requestID adminapi.SenderIdRequestIdPath, _ adminapi.RejectSenderIdRequestParams) {
	const op = "rejectSenderIdRequest"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.SenderIdRejectionRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason, "customer_reason": &req.CustomerReason}) {
		return
	}
	change, err := a.svc.RejectSenderIDRequest(r.Context(), p, id, requestID, admin.SenderIDDecision{Reason: req.Reason,
		CustomerReason: req.CustomerReason})
	a.writeSenderIDChange(w, r, op, change, err)
}

// SuspendSenderId implements POST /admin/v1/organizations/{organization_id}/sender-ids/suspend.
func (a *adminAPI) SuspendSenderId(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.SuspendSenderIdParams) {
	a.changeSenderIDStatus(w, r, "suspendSenderId", id, admin.ActionSenderIDSuspend)
}

// ReinstateSenderId implements POST /admin/v1/organizations/{organization_id}/sender-ids/reinstate.
func (a *adminAPI) ReinstateSenderId(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.ReinstateSenderIdParams) {
	a.changeSenderIDStatus(w, r, "reinstateSenderId", id, admin.ActionSenderIDReinstate)
}

// RevokeSenderId implements POST /admin/v1/organizations/{organization_id}/sender-ids/revoke.
func (a *adminAPI) RevokeSenderId(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.RevokeSenderIdParams) {
	a.changeSenderIDStatus(w, r, "revokeSenderId", id, admin.ActionSenderIDRevoke)
}

func (a *adminAPI) changeSenderIDStatus(w http.ResponseWriter, r *http.Request, op string, id adminapi.OrganizationIdPath, action admin.Action) {
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.SenderIdStatusChangeRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"sender_id": &req.SenderId, "reason": &req.Reason}) {
		return
	}
	change, err := a.svc.ChangeSenderIDStatus(r.Context(), p, id, req.SenderId, action, admin.SenderIDDecision{Reason: req.Reason,
		CustomerReason: valueOf(req.CustomerReason)})
	a.writeSenderIDChange(w, r, op, change, err)
}

func (a *adminAPI) writeSenderIDChange(w http.ResponseWriter, r *http.Request, op string, c admin.SenderIDChange, err error) {
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	out := adminapi.SenderIdChange{SenderId: c.SenderID}
	if c.RequestID != nil {
		rid := openapi_types.UUID(*c.RequestID)
		out.RequestId = &rid
	}
	if c.StatusBefore != "" {
		st := adminapi.SenderIdStatus(c.StatusBefore)
		out.StatusBefore = &st
	}
	if c.StatusAfter != "" {
		st := adminapi.SenderIdStatus(c.StatusAfter)
		out.StatusAfter = &st
	}
	if c.ApprovalGeneration > 0 {
		g := c.ApprovalGeneration
		out.ApprovalGeneration = &g
	}
	writeJSON(w, http.StatusOK, out)
}

func valueOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
