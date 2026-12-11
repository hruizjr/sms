//go:build integration

package httpserver

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/adminapi"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Sender ID review and decisions through HTTP (Phase 4 Group 8, pull request 8.5a): the queue with its
// conflicts, the organization view, approval, rejection and the status changes with fresh MFA and the
// reasons, validation errors, the 409 refusals and the Finance refusal.
func TestIntegrationAdminSenderIDsHTTP(t *testing.T) {
	f := newAdminHTTPFixture(t)
	sa, _ := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops@admin.example.invalid", adminapi.Operations)
	ops.signInFully("ops@admin.example.invalid")
	fin := f.invite(t, sa, "finance@admin.example.invalid", adminapi.Finance)
	fin.signInFully("finance@admin.example.invalid")
	const reason = "ticket OPS-3: synthetic sender ID review"
	const customerReason = "The brand evidence did not match the organization."
	cr := adminapi.CustomerReason(customerReason)

	accounts, err := portal.NewService(f.app)
	if err != nil {
		t.Fatal(err)
	}
	requests := senderid.NewService(f.app)
	organization := func(name, email string) (adminapi.Organization, [16]byte) {
		t.Helper()
		var org adminapi.Organization
		if err := json.Unmarshal(ops.mustDo(http.StatusCreated, http.MethodPost, "/admin/v1/organizations",
			adminapi.CreateOrganizationRequest{DisplayName: name}), &org); err != nil {
			t.Fatal(err)
		}
		ops.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/organizations/"+org.Id.String()+"/activate", adminapi.ReasonRequest{Reason: reason})
		u, err := accounts.CreateUser(f.ctx, tenancy.ID(org.Id), email, portal.RoleOwner, "a long synthetic password")
		if err != nil {
			t.Fatal(err)
		}
		return org, u.ID
	}
	request := func(org adminapi.Organization, owner [16]byte, value string) string {
		t.Helper()
		r, err := requests.Submit(f.ctx, tenancy.ID(org.Id), owner, senderid.NewRequest{SenderID: value, Purpose: "Order and delivery notifications"})
		if err != nil {
			t.Fatalf("Submit(%q) = %v", value, err)
		}
		return tenancy.ID(r.ID).String()
	}
	a, ownerA := organization("Alpha Retail", "owner@alpha.example.invalid")
	b, ownerB := organization("Beta Retail", "owner@beta.example.invalid")
	ra := request(a, ownerA, "BRAND")
	rb := request(b, ownerB, "Brand")
	baseA := "/admin/v1/organizations/" + a.Id.String()
	baseB := "/admin/v1/organizations/" + b.Id.String()

	// Finance has no sender ID permission (G8-12).
	if code, b := fin.do(http.MethodGet, "/admin/v1/sender-id-requests", nil); code != http.StatusForbidden {
		t.Fatalf("queue(finance) = %d %s", code, b)
	}
	if code, b := fin.do(http.MethodPost, baseA+"/sender-id-requests/"+ra+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "PROV-1"}); code != http.StatusForbidden {
		t.Fatalf("approve(finance) = %d %s", code, b)
	}

	// The queue: parameters, then both requests with each other as conflicts.
	for _, q := range []string{"?limit=0", "?limit=101", "?cursor=zz"} {
		if code, b := ops.do(http.MethodGet, "/admin/v1/sender-id-requests"+q, nil); code != http.StatusBadRequest {
			t.Errorf("queue%s = %d %s, want 400", q, code, b)
		}
	}
	var queue adminapi.SenderIdQueue
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/sender-id-requests?limit=1", nil), &queue); err != nil {
		t.Fatal(err)
	}
	if len(queue.Data) != 1 || queue.Data[0].RequestId.String() != ra || queue.NextCursor == nil ||
		len(queue.Data[0].Conflicts) != 1 || queue.Data[0].Conflicts[0].OrganizationName != "Beta Retail" ||
		queue.Data[0].Conflicts[0].Status != adminapi.SenderIdConflictStatusPending || queue.Data[0].CurrentStatus != nil {
		t.Fatalf("queue page 1 = %+v", queue)
	}
	page1 := *queue.NextCursor
	queue = adminapi.SenderIdQueue{} // json.Unmarshal keeps fields that the next page leaves out
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/sender-id-requests?limit=1&cursor="+page1, nil), &queue); err != nil {
		t.Fatal(err)
	}
	if len(queue.Data) != 1 || queue.Data[0].RequestId.String() != rb || queue.NextCursor != nil {
		t.Fatalf("queue page 2 = %+v", queue)
	}

	// Approval: validation, the request of another organization, then success.
	if code, b := ops.do(http.MethodPost, baseA+"/sender-id-requests/"+ra+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "bad\x07ref"}); code != http.StatusBadRequest {
		t.Fatalf("approve(control character) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPost, baseA+"/sender-id-requests/"+ra+"/approve",
		map[string]string{"reason": reason}); code != http.StatusBadRequest {
		t.Fatalf("approve(no provisioning reference) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPost, baseB+"/sender-id-requests/"+ra+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "PROV-1"}); code != http.StatusNotFound {
		t.Fatalf("approve(other organization) = %d %s", code, b)
	}
	var change adminapi.SenderIdChange
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPost, baseA+"/sender-id-requests/"+ra+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "PROV-1"}), &change); err != nil {
		t.Fatal(err)
	}
	if change.SenderId != "BRAND" || change.StatusAfter == nil || *change.StatusAfter != adminapi.SenderIdStatusApproved ||
		change.ApprovalGeneration == nil || *change.ApprovalGeneration != 1 {
		t.Fatalf("approved %+v", change)
	}
	if code, b := ops.do(http.MethodPost, baseA+"/sender-id-requests/"+ra+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "PROV-1"}); code != http.StatusConflict || problemType(t, b) != "invalid-state" {
		t.Fatalf("approve(again) = %d %s", code, b)
	}
	// One organization per sender ID: Beta's request for the same sender ID is refused while Alpha holds it.
	if code, b := ops.do(http.MethodPost, baseB+"/sender-id-requests/"+rb+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "PROV-2"}); code != http.StatusConflict || problemType(t, b) != "sender-id-conflict" {
		t.Fatalf("approve(held elsewhere) = %d %s", code, b)
	}

	// Rejection needs a reason for the customer.
	if code, b := ops.do(http.MethodPost, baseB+"/sender-id-requests/"+rb+"/reject", map[string]string{"reason": reason}); code != http.StatusBadRequest {
		t.Fatalf("reject(no customer reason) = %d %s", code, b)
	}
	change = adminapi.SenderIdChange{}
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPost, baseB+"/sender-id-requests/"+rb+"/reject",
		adminapi.SenderIdRejectionRequest{Reason: reason, CustomerReason: customerReason}), &change); err != nil {
		t.Fatal(err)
	}
	if change.SenderId != "Brand" || change.StatusAfter != nil {
		t.Fatalf("rejected %+v", change)
	}

	// Status changes: the state machine, validation, then fresh MFA once the window has passed.
	if code, b := ops.do(http.MethodPost, baseA+"/sender-ids/reinstate", adminapi.SenderIdStatusChangeRequest{SenderId: "BRAND", Reason: reason}); code != http.StatusConflict || problemType(t, b) != "invalid-state" {
		t.Fatalf("reinstate(approved) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPost, baseA+"/sender-ids/suspend", adminapi.SenderIdStatusChangeRequest{SenderId: "", Reason: reason}); code != http.StatusBadRequest {
		t.Fatalf("suspend(empty sender ID) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPost, baseA+"/sender-ids/suspend", adminapi.SenderIdStatusChangeRequest{SenderId: "BRAND", Reason: reason}); code != http.StatusBadRequest {
		t.Fatalf("suspend(no customer reason) = %d %s", code, b)
	}
	if code, b := ops.do(http.MethodPost, baseA+"/sender-ids/suspend", adminapi.SenderIdStatusChangeRequest{SenderId: "NONE", Reason: reason, CustomerReason: &cr}); code != http.StatusNotFound {
		t.Fatalf("suspend(unknown) = %d %s", code, b)
	}
	f.clock.Advance(6 * time.Minute)
	if code, b := ops.do(http.MethodPost, baseA+"/sender-ids/suspend", adminapi.SenderIdStatusChangeRequest{SenderId: "BRAND", Reason: reason, CustomerReason: &cr}); code != http.StatusForbidden || problemType(t, b) != "step-up-required" {
		t.Fatalf("suspend(stale MFA) = %d %s", code, b)
	}
	ops.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: ops.code()})
	for _, step := range []struct{ action, want string }{{"suspend", "suspended"}, {"reinstate", "approved"}, {"revoke", "revoked"}} {
		change = adminapi.SenderIdChange{}
		if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodPost, baseA+"/sender-ids/"+step.action,
			adminapi.SenderIdStatusChangeRequest{SenderId: "BRAND", Reason: reason, CustomerReason: &cr}), &change); err != nil {
			t.Fatal(err)
		}
		if change.SenderId != "BRAND" || change.StatusAfter == nil || string(*change.StatusAfter) != step.want {
			t.Fatalf("%s = %+v", step.action, change)
		}
	}

	// The organization view: the sender ID, the requests and the history, newest first.
	var view adminapi.OrganizationSenderIds
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, baseA+"/sender-ids", nil), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.SenderIds) != 1 || view.SenderIds[0].Status != adminapi.SenderIdStatusRevoked || view.SenderIds[0].Dispatchable ||
		len(view.Requests) != 1 || len(view.History) != 5 || view.History[0].Event != "revoked" || view.History[4].Event != "requested" {
		t.Fatalf("view = %+v", view)
	}
	ops.mustDo(http.StatusNotFound, http.MethodGet, "/admin/v1/organizations/0190f7e2-0000-7000-8000-000000000001/sender-ids", nil)
	if code, b := fin.do(http.MethodGet, baseA+"/sender-ids", nil); code != http.StatusForbidden {
		t.Fatalf("view(finance) = %d %s", code, b)
	}
}
