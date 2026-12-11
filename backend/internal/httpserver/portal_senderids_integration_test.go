//go:build integration

package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Sender ID requests in the client portal (Phase 4 Group 8, pull request 8.5a; G8-63, G8-65, G8-70): every role
// reads the organization's sender IDs and requests, only owners request and withdraw, the refusals and conflicts,
// the cursor, the operator's reason for the customer, and the audit log entries.
func TestIntegrationPortalSenderIDs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	db, err := database.Open(ctx, roles.App, "sms-senderids-http-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	msgs := messaging.NewService(db, simulator.New(simulator.Config{}).Capabilities())
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	deps, _ := testDeps(true)
	deps.Portal = &PortalDeps{Billing: billing.NewService(db), Messages: msgs, Blasts: msgs, Auth: accounts, APIKeys: apikey.NewService(db),
		Audit: audit.NewService(db), SignInLimiter: testSignInLimiter(t, db), RateLimiter: ratelimit.New(db), Usage: usage.NewService(db),
		SenderIDs: senderid.NewService(db)}
	h := NewRouter(deps)

	tenants := tenancy.NewRepository(db.Pool())
	platform := senderidtest.AdminDB(t, ctx, roles)
	newTenant := func(name string) tenancy.ID {
		tn, err := tenants.Create(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tenants.Activate(ctx, tn.ID); err != nil {
			t.Fatal(err)
		}
		return tn.ID
	}
	tenantA, tenantB := newTenant("Sender ID Tenant A"), newTenant("Sender ID Tenant B")
	senderidtest.ApproveWith(t, ctx, platform, tenantA, "HELD")
	signedIn := func(tenantID tenancy.ID, email string, role portal.Role) *portalClient {
		t.Helper()
		if _, err := accounts.CreateUser(ctx, tenantID, email, role, portalTestPassword); err != nil {
			t.Fatal(err)
		}
		c := &portalClient{t: t, h: h}
		if code, b := c.signIn(email, portalTestPassword); code != http.StatusOK {
			t.Fatalf("sign-in %s: %d %s", email, code, b)
		}
		return c
	}
	owner := signedIn(tenantA, "owner@senderids.example.invalid", portal.RoleOwner)
	sender := signedIn(tenantA, "sender@senderids.example.invalid", portal.RoleSender)
	viewer := signedIn(tenantA, "viewer@senderids.example.invalid", portal.RoleViewer)
	ownerB := signedIn(tenantB, "owner@senderids-b.example.invalid", portal.RoleOwner)

	// The session lists the new permissions by role (G8-65).
	for c, want := range map[*portalClient]string{owner: `"sender_ids:request"`, sender: `"sender_ids:read"`, viewer: `"sender_ids:read"`} {
		_, _, b := c.do(http.MethodGet, "/portal/v1/session", "", nil)
		if !strings.Contains(string(b), want) {
			t.Errorf("session %s lacks %s", b, want)
		}
	}
	if _, _, b := sender.do(http.MethodGet, "/portal/v1/session", "", nil); strings.Contains(string(b), `"sender_ids:request"`) {
		t.Errorf("a sender may not request: %s", b)
	}

	// Only owners request; the refusal is audited.
	body := `{"sender_id":"BRAND","purpose":"Order and delivery notifications"}`
	for _, c := range []*portalClient{sender, viewer} {
		if code, _, b := c.send(http.MethodPost, "/portal/v1/sender-id-requests", body, nil); code != http.StatusForbidden {
			t.Errorf("non-owner request: %d %s", code, b)
		}
	}
	// Validation.
	for _, bad := range []string{
		`{"sender_id":"TWELVECHARSX","purpose":"Order and delivery notifications"}`,
		`{"sender_id":"BRAND","purpose":"short"}`,
		`{"sender_id":" BRAND","purpose":"Order and delivery notifications"}`,
		`{"sender_id":"BRAND","purpose":"Order and delivery notifications","extra":"x"}`,
		`{"purpose":"Order and delivery notifications"}`,
	} {
		if code, _, b := owner.send(http.MethodPost, "/portal/v1/sender-id-requests", bad, nil); code != http.StatusBadRequest {
			t.Errorf("request %s: %d %s", bad, code, b)
		}
	}
	// A request, then the conflicts.
	code, _, b := owner.send(http.MethodPost, "/portal/v1/sender-id-requests",
		`{"sender_id":"BRAND","purpose":"Order and delivery notifications","customer_reference":"REF-1"}`, nil)
	var created portalapi.SenderIdRequest
	if err := json.Unmarshal(b, &created); err != nil || code != http.StatusCreated || created.Status != portalapi.SenderIdRequestStatusPending ||
		created.SenderId != "BRAND" || created.CustomerReference == nil || *created.CustomerReference != "REF-1" {
		t.Fatalf("request: %d %s", code, b)
	}
	for bad, problem := range map[string]string{
		`{"sender_id":"brand","purpose":"Order and delivery notifications"}`: "sender-id-request-pending",
		`{"sender_id":"held","purpose":"Order and delivery notifications"}`:  "sender-id-already-held",
	} {
		if code, _, b := owner.send(http.MethodPost, "/portal/v1/sender-id-requests", bad, nil); code != http.StatusConflict ||
			!strings.Contains(string(b), "/"+problem) {
			t.Errorf("request %s: %d %s, want %s", bad, code, b, problem)
		}
	}
	// Another organization may request the same sender ID; review decides (G8-69).
	if code, _, b := ownerB.send(http.MethodPost, "/portal/v1/sender-id-requests", body, nil); code != http.StatusCreated {
		t.Fatalf("tenant B request: %d %s", code, b)
	}
	code, _, b = owner.send(http.MethodPost, "/portal/v1/sender-id-requests", `{"sender_id":"OTHER","purpose":"One-time passwords for sign-in"}`, nil)
	var other portalapi.SenderIdRequest
	if err := json.Unmarshal(b, &other); err != nil || code != http.StatusCreated {
		t.Fatalf("second request: %d %s", code, b)
	}

	// Every role lists the requests, newest first, with a cursor; another organization sees none of them.
	code, _, b = viewer.do(http.MethodGet, "/portal/v1/sender-id-requests?limit=1", "", nil)
	var page portalapi.SenderIdRequestList
	if err := json.Unmarshal(b, &page); err != nil || code != http.StatusOK || len(page.Data) != 1 || page.Data[0].Id != other.Id ||
		page.NextCursor == nil {
		t.Fatalf("page 1: %d %s", code, b)
	}
	code, _, b = viewer.do(http.MethodGet, "/portal/v1/sender-id-requests?limit=1&cursor="+*page.NextCursor, "", nil)
	page = portalapi.SenderIdRequestList{}
	if err := json.Unmarshal(b, &page); err != nil || code != http.StatusOK || len(page.Data) != 1 || page.Data[0].Id != created.Id ||
		page.NextCursor == nil {
		t.Fatalf("page 2: %d %s", code, b)
	}
	// The last page: the development fixture's approval of HELD, recorded as an approved request (DG-10.6).
	code, _, b = viewer.do(http.MethodGet, "/portal/v1/sender-id-requests?limit=1&cursor="+*page.NextCursor, "", nil)
	page = portalapi.SenderIdRequestList{}
	if err := json.Unmarshal(b, &page); err != nil || code != http.StatusOK || len(page.Data) != 1 || page.Data[0].SenderId != "HELD" ||
		page.Data[0].Status != portalapi.SenderIdRequestStatusApproved || page.NextCursor != nil {
		t.Fatalf("page 3: %d %s", code, b)
	}
	for _, q := range []string{"?limit=0", "?limit=101", "?cursor=zz"} {
		if code, _, b := viewer.do(http.MethodGet, "/portal/v1/sender-id-requests"+q, "", nil); code != http.StatusBadRequest {
			t.Errorf("list%s: %d %s", q, code, b)
		}
	}
	if _, _, b := ownerB.do(http.MethodGet, "/portal/v1/sender-id-requests", "", nil); strings.Contains(string(b), created.Id.String()) {
		t.Errorf("tenant B sees tenant A's request: %s", b)
	}

	// Withdrawal: owners only, the organization's own pending requests only.
	target := "/portal/v1/sender-id-requests/" + other.Id.String() + "/withdrawals"
	if code, _, b := sender.send(http.MethodPost, target, "", nil); code != http.StatusForbidden {
		t.Errorf("sender withdrawing: %d %s", code, b)
	}
	if code, _, b := ownerB.send(http.MethodPost, target, "", nil); code != http.StatusNotFound {
		t.Errorf("tenant B withdrawing: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodPost, target, "", nil); code != http.StatusNoContent {
		t.Fatalf("withdraw: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodPost, target, "", nil); code != http.StatusConflict || !strings.Contains(string(b), "/request-not-pending") {
		t.Errorf("withdraw again: %d %s", code, b)
	}

	// A platform operator suspends HELD: every role sees the status and the reason written for the customer, and
	// compose no longer offers it.
	const customerReason = "Suspended while the brand evidence is checked."
	if err := platform.InTenantTx(ctx, tenantA, func(tx pgx.Tx) error {
		_, err := senderid.Suspend(ctx, tx, tenantA, "HELD", senderid.Operator, senderid.Decision{CustomerReason: customerReason})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	code, _, b = viewer.do(http.MethodGet, "/portal/v1/sender-id-statuses", "", nil)
	var statuses portalapi.SenderIdStatusList
	if err := json.Unmarshal(b, &statuses); err != nil || code != http.StatusOK || len(statuses.Data) != 1 ||
		statuses.Data[0].Status != portalapi.SenderIdStatusValueSuspended || statuses.Data[0].Dispatchable ||
		statuses.Data[0].CustomerReason == nil || *statuses.Data[0].CustomerReason != customerReason {
		t.Fatalf("statuses: %d %s", code, b)
	}
	if code, _, b := viewer.do(http.MethodGet, "/portal/v1/sender-ids", "", nil); code != http.StatusOK || strings.Contains(string(b), "HELD") {
		t.Errorf("compose list offers a suspended sender ID: %d %s", code, b)
	}

	// The audit log (owners): the request and the withdrawal by the owner, the operator's suspension without an
	// identity, and the refused requests.
	_, _, b = owner.do(http.MethodGet, "/portal/v1/audit-events?limit=100", "", nil)
	var events portalapi.AuditEventList
	if err := json.Unmarshal(b, &events); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range events.Data {
		if !strings.HasPrefix(string(e.Action), "sender_id.") {
			continue
		}
		seen[string(e.Action)+" "+string(e.Outcome)]++
		if e.Action == "sender_id.suspend" && (e.Actor.Type != "platform_operator" || e.Actor.Id != nil ||
			e.Details.CustomerReason == nil || *e.Details.CustomerReason != customerReason) {
			t.Errorf("suspension event %+v", e)
		}
		if e.Action == "sender_id.request" && e.Outcome == "success" && (e.Target == nil || e.Target.Type != "sender_id_request") {
			t.Errorf("request event %+v", e)
		}
	}
	for _, want := range []string{"sender_id.request success", "sender_id.request_withdraw success", "sender_id.suspend success",
		"sender_id.request denied", "sender_id.request_withdraw denied"} {
		if seen[want] == 0 {
			t.Errorf("audit log lacks %q: %v", want, seen)
		}
	}
	if seen["sender_id.request success"] != 2 {
		t.Errorf("request events = %v", seen)
	}
}
