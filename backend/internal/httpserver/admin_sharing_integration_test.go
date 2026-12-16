//go:build integration

package httpserver

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/adminapi"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Sender ID sharing authorizations through HTTP (Phase 4 Group 8, pull request 8.5b): Super Admin only, fresh
// MFA, validation, the share operation run within the request, the list, the client portal's view, the
// sharing-conflict refusals, renewal, ending with one holder kept, and the platform audit records.
func TestIntegrationAdminSenderIDSharingHTTP(t *testing.T) {
	f := newAdminHTTPFixture(t)
	sa, _ := f.firstSuperAdmin(t)
	ops := f.invite(t, sa, "ops-share@admin.example.invalid", adminapi.Operations)
	ops.signInFully("ops-share@admin.example.invalid")
	const reason = "ticket OPS-9: synthetic sharing authorization"
	const customerReason = "The shared use of this sender ID has ended."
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
		r, err := requests.Submit(f.ctx, tenancy.ID(org.Id), owner, senderid.NewRequest{SenderID: value, Purpose: "Group order notifications"})
		if err != nil {
			t.Fatalf("Submit(%q) = %v", value, err)
		}
		return tenancy.ID(r.ID).String()
	}
	a, ownerA := organization("Alpha Group Retail", "owner@alpha-share.example.invalid")
	b, ownerB := organization("Beta Group Foods", "owner@beta-share.example.invalid")
	c, _ := organization("Gamma Unrelated", "owner@gamma-share.example.invalid")
	ra := request(a, ownerA, "GROUP")
	request(b, ownerB, "Group")
	ops.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/organizations/"+a.Id.String()+"/sender-id-requests/"+ra+"/approve",
		adminapi.SenderIdApprovalRequest{Reason: reason, ProvisioningReference: "PROV-A"})

	expires := f.clock.Now().Add(90 * 24 * time.Hour).UTC().Truncate(time.Second)
	terms := adminapi.SenderIdSharingTerms{DocumentReference: "DOC-7", DocumentDescription: "Group brand letter",
		DocumentDate: openapi_types.Date{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}, ApprovalParty: "Example Partner",
		ApprovalReference: "APR-7", ApprovalDate: openapi_types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
		CustomerNote: "Shared within the synthetic group.", ExpiresAt: &expires}
	share := adminapi.SenderIdSharingRecordRequest{SenderId: "GROUP", OrganizationIds: adminapi.SharingOrganizationIds{a.Id, b.Id},
		Terms: terms, ProvisioningReference: "PROV-SHARE", Reason: reason}

	// Operations cannot record a sharing authorization (Super Admin only, G8-69, TD-3), but can read the list.
	if code, body := ops.do(http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", share); code != http.StatusForbidden {
		t.Fatalf("record(operations) = %d %s", code, body)
	}
	ops.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/sender-id-sharing-authorizations", nil)

	// Validation: one member, an empty note, a past expiry.
	bad := share
	bad.OrganizationIds = adminapi.SharingOrganizationIds{a.Id}
	if code, body := sa.do(http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", bad); code != http.StatusBadRequest {
		t.Fatalf("record(one member) = %d %s", code, body)
	}
	bad = share
	bad.Terms.CustomerNote = "short"
	if code, body := sa.do(http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", bad); code != http.StatusBadRequest {
		t.Fatalf("record(short note) = %d %s", code, body)
	}
	// A member that does not hold it is fine; a holder that is not a member is refused.
	bad = share
	bad.OrganizationIds = adminapi.SharingOrganizationIds{b.Id, c.Id}
	if code, body := sa.do(http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", bad); code != http.StatusConflict || problemType(t, body) != "sharing-conflict" {
		t.Fatalf("record(holder not a member) = %d %s", code, body)
	}

	// Fresh MFA once the window has passed, then the share runs within the request.
	f.clock.Advance(6 * time.Minute)
	if code, body := sa.do(http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", share); code != http.StatusForbidden || problemType(t, body) != "step-up-required" {
		t.Fatalf("record(stale MFA) = %d %s", code, body)
	}
	sa.mustDo(http.StatusOK, http.MethodPost, "/admin/v1/session/step-up", adminapi.TotpCodeRequest{TotpCode: sa.code()})
	var result adminapi.SenderIdSharingOperationResult
	if err := json.Unmarshal(sa.mustDo(http.StatusCreated, http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", share), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Completed || result.Steps != 2 || result.StepsCompleted != 2 || result.OperationId == nil {
		t.Fatalf("record = %+v", result)
	}
	if code, body := sa.do(http.MethodPost, "/admin/v1/sender-id-sharing-authorizations", share); code != http.StatusConflict || problemType(t, body) != "sharing-conflict" {
		t.Fatalf("record(again) = %d %s", code, body)
	}

	var list adminapi.SenderIdSharingList
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/sender-id-sharing-authorizations", nil), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Data) != 1 || list.Data[0].State != adminapi.SenderIdSharingAuthorizationStateActive || len(list.Data[0].Members) != 2 ||
		len(list.Data[0].Holders) != 2 || len(list.Data[0].Operations) != 1 || list.Data[0].Terms.ExpiresAt == nil ||
		!list.Data[0].Terms.ExpiresAt.Equal(expires) {
		t.Fatalf("list = %+v", list)
	}
	for _, h := range list.Data[0].Holders {
		if !h.Shared || h.Status != adminapi.SenderIdSharingHolderStatusApproved || h.AuthorizedUntil == nil {
			t.Fatalf("holder = %+v", h)
		}
	}
	authPath := "/admin/v1/sender-id-sharing-authorizations/" + list.Data[0].Id.String()

	// Both organizations see it shared, without the other's name; the admin organization view shows it too.
	for _, org := range []adminapi.Organization{a, b} {
		ids, err := requests.ListSenderIDs(f.ctx, tenancy.ID(org.Id))
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) != 1 || !ids[0].Shared || ids[0].AuthorizedUntil == nil || !ids[0].Dispatchable {
			t.Fatalf("%s sender IDs = %+v", org.DisplayName, ids)
		}
	}
	var view adminapi.OrganizationSenderIds
	if err := json.Unmarshal(ops.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/organizations/"+b.Id.String()+"/sender-ids", nil), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.SenderIds) != 1 || !view.SenderIds[0].Shared || view.SenderIds[0].AuthorizedUntil == nil {
		t.Fatalf("view = %+v", view)
	}

	// Renewal: shortening is refused; a later expiry is accepted.
	renew := adminapi.SenderIdSharingRenewRequest{OrganizationIds: share.OrganizationIds, Terms: terms, Reason: reason}
	shorter := expires.Add(-24 * time.Hour)
	renew.Terms.ExpiresAt = &shorter
	if code, body := sa.do(http.MethodPost, authPath+"/renew", renew); code != http.StatusConflict || problemType(t, body) != "sharing-conflict" {
		t.Fatalf("renew(shorter) = %d %s", code, body)
	}
	later := expires.Add(30 * 24 * time.Hour)
	renew.Terms.ExpiresAt = &later
	result = adminapi.SenderIdSharingOperationResult{}
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodPost, authPath+"/renew", renew), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Completed {
		t.Fatalf("renew = %+v", result)
	}

	// Abandon needs an operation in progress.
	if code, body := sa.do(http.MethodPost, authPath+"/abandon", adminapi.ReasonRequest{Reason: reason}); code != http.StatusConflict || problemType(t, body) != "sharing-conflict" {
		t.Fatalf("abandon(none) = %d %s", code, body)
	}

	// End, keeping Alpha: Beta's sender ID is revoked with the customer reason (required).
	keep := a.Id
	if code, body := sa.do(http.MethodPost, authPath+"/end", adminapi.SenderIdSharingEndRequest{KeepOrganizationId: &keep, Reason: reason}); code != http.StatusBadRequest {
		t.Fatalf("end(no customer reason) = %d %s", code, body)
	}
	if code, body := sa.do(http.MethodPost, authPath+"/end", adminapi.SenderIdSharingEndRequest{KeepOrganizationId: &c.Id,
		CustomerReason: &cr, Reason: reason}); code != http.StatusConflict || problemType(t, body) != "sharing-conflict" {
		t.Fatalf("end(keeper not a holder) = %d %s", code, body)
	}
	result = adminapi.SenderIdSharingOperationResult{}
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodPost, authPath+"/end",
		adminapi.SenderIdSharingEndRequest{KeepOrganizationId: &keep, CustomerReason: &cr, Reason: reason}), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Completed || result.Steps != 2 {
		t.Fatalf("end = %+v", result)
	}
	idsA, _ := requests.ListSenderIDs(f.ctx, tenancy.ID(a.Id))
	idsB, _ := requests.ListSenderIDs(f.ctx, tenancy.ID(b.Id))
	if len(idsA) != 1 || idsA[0].Shared || idsA[0].AuthorizedUntil != nil || idsA[0].Status != senderid.StatusApproved ||
		len(idsB) != 1 || idsB[0].Status != senderid.StatusRevoked || idsB[0].CustomerReason != customerReason {
		t.Fatalf("after end: alpha %+v, beta %+v", idsA, idsB)
	}
	list = adminapi.SenderIdSharingList{}
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/sender-id-sharing-authorizations", nil), &list); err != nil {
		t.Fatal(err)
	}
	if list.Data[0].State != adminapi.SenderIdSharingAuthorizationStateEnded || len(list.Data[0].Holders) != 0 || len(list.Data[0].Operations) != 3 {
		t.Fatalf("list after end = %+v", list.Data[0])
	}

	// The platform audit records each change, with fresh MFA and the Super Admin as actor.
	var audit adminapi.AuditEventList
	if err := json.Unmarshal(sa.mustDo(http.StatusOK, http.MethodGet, "/admin/v1/platform-audit-events?limit=100", nil), &audit); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range audit.Data {
		if e.Outcome == adminapi.AuditOutcomeSuccess && e.FreshMfa && e.ActorType == "admin" {
			seen[e.Action]++
		}
	}
	for _, action := range []string{"sender_id_sharing.record", "sender_id_sharing.renew", "sender_id_sharing.end"} {
		if seen[action] != 1 {
			t.Errorf("audit %s = %d, want 1 (%v)", action, seen[action], seen)
		}
	}
}
