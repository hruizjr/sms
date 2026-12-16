package httpserver

import (
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
)

// Sender ID sharing authorizations of the admin API (Phase 4 Group 8, pull request 8.5b; G8-69, G8-79, TD-3,
// TD-17, closure specification §1.1). Recording, renewing, ending and abandoning need the Super Admin permission
// sender_ids:authorize_sharing, fresh MFA and a reason; the service checks them again and records the platform
// audit event in the transaction that opens the registry operation. The operation's steps run within the
// request as far as they can; cmd/admin continues the rest in the background.

// ListSenderIdSharing implements GET /admin/v1/sender-id-sharing-authorizations.
func (a *adminAPI) ListSenderIdSharing(w http.ResponseWriter, r *http.Request, _ adminapi.ListSenderIdSharingParams) {
	const op = "listSenderIdSharing"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	list, err := a.svc.ListSenderIDSharing(r.Context(), p)
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	out := adminapi.SenderIdSharingList{Data: make([]adminapi.SenderIdSharingAuthorization, 0, len(list))}
	for _, s := range list {
		t := s.Terms
		item := adminapi.SenderIdSharingAuthorization{Id: openapi_types.UUID(s.ID), ComparisonKey: s.ComparisonKey,
			State: adminapi.SenderIdSharingAuthorizationState(s.State), CreatedAt: s.CreatedAt, ActivatedAt: s.ActivatedAt,
			EndedAt: s.EndedAt, AbandonedAt: s.AbandonedAt,
			Terms: adminapi.SenderIdSharingTermsRecord{DocumentReference: t.DocumentReference, DocumentDescription: t.DocumentDescription,
				DocumentDate: openapi_types.Date{Time: t.DocumentDate}, ApprovalParty: t.ApprovalParty, ApprovalReference: t.ApprovalReference,
				ApprovalDate: openapi_types.Date{Time: t.ApprovalDate}, CustomerNote: t.CustomerNote, ExpiresAt: t.ExpiresAt,
				RecordedAt: t.RecordedAt},
			Members:    make([]adminapi.SenderIdSharingMember, 0, len(s.Members)),
			Holders:    make([]adminapi.SenderIdSharingHolder, 0, len(s.Holders)),
			Operations: make([]adminapi.SenderIdSharingOperation, 0, len(s.Operations))}
		for _, m := range s.Members {
			item.Members = append(item.Members, adminapi.SenderIdSharingMember{OrganizationId: openapi_types.UUID(m.ID), OrganizationName: m.Name})
		}
		for _, h := range s.Holders {
			item.Holders = append(item.Holders, adminapi.SenderIdSharingHolder{OrganizationId: openapi_types.UUID(h.OrganizationID),
				OrganizationName: h.OrganizationName, SenderId: h.SenderID, Status: adminapi.SenderIdSharingHolderStatus(h.Status),
				Shared: h.Shared, AuthorizedUntil: h.AuthorizedUntil})
		}
		for _, o := range s.Operations {
			item.Operations = append(item.Operations, adminapi.SenderIdSharingOperation{Id: openapi_types.UUID(o.ID),
				Kind: adminapi.SenderIdSharingOperationKind(o.Kind), State: adminapi.SenderIdSharingOperationState(o.State),
				ActorType: adminapi.SenderIdSharingOperationActorType(o.ActorType), CreatedAt: o.CreatedAt, CompletedAt: o.CompletedAt,
				Steps: o.Steps, StepsCompleted: o.StepsCompleted})
		}
		out.Data = append(out.Data, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// RecordSenderIdSharing implements POST /admin/v1/sender-id-sharing-authorizations.
func (a *adminAPI) RecordSenderIdSharing(w http.ResponseWriter, r *http.Request, _ adminapi.RecordSenderIdSharingParams) {
	const op = "recordSenderIdSharing"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.SenderIdSharingRecordRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"sender_id": &req.SenderId, "reason": &req.Reason,
		"provisioning_reference": &req.ProvisioningReference}) {
		return
	}
	res, err := a.svc.RecordSenderIDSharing(r.Context(), p, admin.SharingInput{SenderID: req.SenderId,
		OrganizationIDs: organizationIDs(req.OrganizationIds), Terms: sharingTerms(req.Terms),
		ProvisioningReference: req.ProvisioningReference, Reason: req.Reason})
	a.writeSharingResult(w, r, op, http.StatusCreated, res, err)
}

// RenewSenderIdSharing implements POST /admin/v1/sender-id-sharing-authorizations/{authorization_id}/renew.
func (a *adminAPI) RenewSenderIdSharing(w http.ResponseWriter, r *http.Request, id adminapi.SharingAuthorizationIdPath,
	_ adminapi.RenewSenderIdSharingParams) {
	const op = "renewSenderIdSharing"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.SenderIdSharingRenewRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	res, err := a.svc.RenewSenderIDSharing(r.Context(), p, id, admin.SharingInput{OrganizationIDs: organizationIDs(req.OrganizationIds),
		Terms: sharingTerms(req.Terms), ProvisioningReference: valueOf(req.ProvisioningReference), Reason: req.Reason})
	a.writeSharingResult(w, r, op, http.StatusOK, res, err)
}

// EndSenderIdSharing implements POST /admin/v1/sender-id-sharing-authorizations/{authorization_id}/end.
func (a *adminAPI) EndSenderIdSharing(w http.ResponseWriter, r *http.Request, id adminapi.SharingAuthorizationIdPath,
	_ adminapi.EndSenderIdSharingParams) {
	const op = "endSenderIdSharing"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.SenderIdSharingEndRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	in := admin.SharingEndInput{CustomerReason: valueOf(req.CustomerReason), Reason: req.Reason}
	if req.KeepOrganizationId != nil {
		keep := [16]byte(*req.KeepOrganizationId)
		in.Keep = &keep
	}
	res, err := a.svc.EndSenderIDSharing(r.Context(), p, id, in)
	a.writeSharingResult(w, r, op, http.StatusOK, res, err)
}

// AbandonSenderIdSharing implements POST /admin/v1/sender-id-sharing-authorizations/{authorization_id}/abandon.
func (a *adminAPI) AbandonSenderIdSharing(w http.ResponseWriter, r *http.Request, id adminapi.SharingAuthorizationIdPath,
	_ adminapi.AbandonSenderIdSharingParams) {
	const op = "abandonSenderIdSharing"
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	res, err := a.svc.AbandonSenderIDSharingOperation(r.Context(), p, id, req.Reason)
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.SenderIdSharingAbandonResult{OperationId: openapi_types.UUID(res.OperationID),
		Kind: adminapi.SenderIdSharingOperationKind(res.Kind), AuthorizationAbandoned: res.AuthorizationAbandoned})
}

func (a *adminAPI) writeSharingResult(w http.ResponseWriter, r *http.Request, op string, status int, res admin.SharingOperationResult, err error) {
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	out := adminapi.SenderIdSharingOperationResult{AuthorizationId: openapi_types.UUID(res.AuthorizationID), Steps: res.Steps,
		StepsCompleted: res.StepsCompleted, Completed: res.Completed, Abandoned: res.Abandoned}
	if res.OperationID != nil {
		id := openapi_types.UUID(*res.OperationID)
		out.OperationId = &id
	}
	writeJSON(w, status, out)
}

func organizationIDs(ids adminapi.SharingOrganizationIds) [][16]byte {
	out := make([][16]byte, 0, len(ids))
	for _, id := range ids {
		out = append(out, [16]byte(id))
	}
	return out
}

func sharingTerms(t adminapi.SenderIdSharingTerms) admin.SharingTerms {
	out := admin.SharingTerms{DocumentReference: t.DocumentReference, DocumentDescription: t.DocumentDescription,
		DocumentDate: t.DocumentDate.Time, ApprovalParty: t.ApprovalParty, ApprovalReference: t.ApprovalReference,
		ApprovalDate: t.ApprovalDate.Time, CustomerNote: t.CustomerNote}
	if t.ExpiresAt != nil {
		e := t.ExpiresAt.UTC().Truncate(time.Microsecond)
		out.ExpiresAt = &e
	}
	return out
}
