//go:build integration

package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/billing/billingtest"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
	"github.com/hruizjr/sms/backend/internal/optout"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/publicapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// End-to-end test of opt-out lists (Phase 4 Group 11) through the public API and the client portal, with the
// real services and a throwaway database (as sms_app, row-level security in force). Synthetic numbers only
// (AGENTS.md rule 20).
func TestIntegrationOptOutsEndToEnd(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	db, err := database.Open(ctx, roles.App, "sms-optouts-http-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	sim := simulator.New(simulator.Config{})
	msgs := messaging.NewService(db, sim.Capabilities())
	keys := apikey.NewService(db)
	lists := optout.NewService(db)
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	deps, _ := testDeps(true)
	deps.PublicAPI = &PublicAPIDeps{Messages: msgs, Blasts: msgs, OptOuts: lists, Auth: keys, RateLimiter: ratelimit.New(db)}
	deps.Portal = &PortalDeps{Billing: billing.NewService(db), Messages: msgs, Blasts: msgs, OptOuts: lists, Auth: accounts, APIKeys: keys, Audit: audit.NewService(db),
		SignInLimiter: testSignInLimiter(t, db), RateLimiter: ratelimit.New(db), Usage: usage.NewService(db)}
	h := NewRouter(deps)

	tenants := tenancy.NewRepository(db.Pool())
	platform := senderidtest.AdminDB(t, ctx, roles)
	newTenant := func(name, sender string) tenancy.ID {
		tn, err := tenants.Create(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tenants.Activate(ctx, tn.ID); err != nil {
			t.Fatal(err)
		}
		senderidtest.ApproveWith(t, ctx, platform, tn.ID, sender)
		billingtest.Fund(ctx, t, db, tn.ID)
		return tn.ID
	}
	newKey := func(tid tenancy.ID, scopes ...apikey.Scope) (apikey.Key, string) {
		k, token, err := keys.Create(ctx, tid, "opt-outs", scopes, audit.System, "")
		if err != nil {
			t.Fatal(err)
		}
		return k, token
	}
	api := func(method, target, token, body string, header map[string]string) (int, []byte) {
		req := httptest.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	tenantA, tenantB := newTenant("Opt-out Tenant A", "ACOMPANY"), newTenant("Opt-out Tenant B", "BCOMPANY")
	keyA, tokenA := newKey(tenantA, apikey.ScopeMessagesSend, apikey.ScopeMessagesRead)
	_, readOnlyA := newKey(tenantA, apikey.ScopeMessagesRead)
	_, tokenB := newKey(tenantB, apikey.ScopeMessagesSend, apikey.ScopeMessagesRead)

	// 1. Public API: an API key with messages:send adds numbers; a duplicate is counted, not added twice.
	code, b := api(http.MethodPost, "/v1/opt-outs", tokenA, `{"phone_numbers":["+639000000001","+639000000002","+639000000001"]}`, nil)
	var added publicapi.OptOutAddResult
	_ = json.Unmarshal(b, &added)
	if code != http.StatusOK || added.AddedCount != 2 || added.DuplicateCount != 1 || added.AlreadyListedCount != 0 {
		t.Fatalf("POST /v1/opt-outs: %d %s", code, b)
	}
	if code, b := api(http.MethodPost, "/v1/opt-outs", readOnlyA, `{"phone_numbers":["+639000000003"]}`, nil); code != http.StatusForbidden {
		t.Errorf("read-only key adding: %d %s", code, b)
	}
	if code, b := api(http.MethodPost, "/v1/opt-outs", tokenA, `{"phone_numbers":["+639000000003","12345"]}`, nil); code != http.StatusBadRequest ||
		!strings.Contains(string(b), `"/phone_numbers/1"`) {
		t.Errorf("invalid entry: %d %s", code, b)
	}
	if code, b := api(http.MethodPost, "/v1/opt-outs", tokenA, `{"phone_numbers":[],"extra":1}`, nil); code != http.StatusBadRequest {
		t.Errorf("empty list and unknown field: %d %s", code, b)
	}

	// The list (messages:read), with the adding key's ID; another organization sees nothing of it.
	code, b = api(http.MethodGet, "/v1/opt-outs?limit=1", readOnlyA, "", nil)
	var page publicapi.OptOutList
	_ = json.Unmarshal(b, &page)
	if code != http.StatusOK || len(page.Data) != 1 || page.NextCursor == nil || page.Data[0].AddedVia != "api" ||
		page.Data[0].ApiKeyId == nil || *page.Data[0].ApiKeyId != keyA.IDString() || !strings.HasPrefix(page.Data[0].Id, "optout_") {
		t.Fatalf("GET /v1/opt-outs: %d %s", code, b)
	}
	if code, b := api(http.MethodGet, "/v1/opt-outs?phone_number=%2B639000000002", tokenA, "", nil); code != http.StatusOK ||
		strings.Count(string(b), `"id"`) != 1 || !strings.Contains(string(b), "+639000000002") {
		t.Errorf("find one number: %d %s", code, b)
	}
	if code, b := api(http.MethodGet, "/v1/opt-outs", tokenB, "", nil); code != http.StatusOK || strings.Contains(string(b), `"id"`) {
		t.Errorf("tenant B's list: %d %s", code, b)
	}

	// 2. Enforcement: a message to a listed number is refused (422, nothing stored); a blast skips it.
	msg := `{"to":"+639000000001","sender_id":"ACOMPANY","body":"Your appointment is tomorrow."}`
	if code, b := api(http.MethodPost, "/v1/messages", tokenA, msg, map[string]string{"Idempotency-Key": "m-1"}); code != http.StatusUnprocessableEntity ||
		!strings.Contains(string(b), "/recipient-opted-out") {
		t.Errorf("message to an opted-out number: %d %s", code, b)
	}
	if code, b := api(http.MethodPost, "/v1/messages", tokenB, strings.Replace(msg, "ACOMPANY", "BCOMPANY", 1), map[string]string{"Idempotency-Key": "m-1"}); code != http.StatusAccepted {
		t.Errorf("tenant B's message to the number on A's list: %d %s", code, b)
	}
	blast := `{"sender_id":"ACOMPANY","body":"Advisory: office closed tomorrow.","recipients":["+639000000001","+639000000003"]}`
	code, b = api(http.MethodPost, "/v1/blasts", tokenA, blast, map[string]string{"Idempotency-Key": "b-1"})
	var created publicapi.Blast
	_ = json.Unmarshal(b, &created)
	if code != http.StatusAccepted || created.RecipientCount != 1 || created.OptedOutCount != 1 {
		t.Fatalf("blast with an opted-out recipient: %d %s", code, b)
	}
	if code, b := api(http.MethodGet, "/v1/blasts/"+created.Id+"/recipients?status=rejected", tokenA, "", nil); code != http.StatusOK ||
		!strings.Contains(string(b), "recipient_opted_out") || !strings.Contains(string(b), `"message_id":null`) {
		t.Errorf("skipped recipient: %d %s", code, b)
	}
	allOut := `{"sender_id":"ACOMPANY","body":"Advisory.","recipients":["+639000000001","+639000000002"]}`
	if code, b := api(http.MethodPost, "/v1/blasts", tokenA, allOut, map[string]string{"Idempotency-Key": "b-2"}); code != http.StatusUnprocessableEntity ||
		!strings.Contains(string(b), "/recipient-opted-out") {
		t.Errorf("blast with every recipient opted out: %d %s", code, b)
	}

	// 3. Portal: every role reads the list; owners and senders add; only owners remove, audited.
	for email, role := range map[string]portal.Role{
		"owner@optouts.example.invalid": portal.RoleOwner, "sender@optouts.example.invalid": portal.RoleSender,
		"viewer@optouts.example.invalid": portal.RoleViewer,
	} {
		if _, err := accounts.CreateUser(ctx, tenantA, email, role, portalTestPassword); err != nil {
			t.Fatal(err)
		}
	}
	signedIn := func(email string) *portalClient {
		c := &portalClient{t: t, h: h}
		if code, b := c.signIn(email, portalTestPassword); code != http.StatusOK {
			t.Fatalf("sign-in %s: %d %s", email, code, b)
		}
		return c
	}
	owner, sender, viewer := signedIn("owner@optouts.example.invalid"), signedIn("sender@optouts.example.invalid"),
		signedIn("viewer@optouts.example.invalid")

	if code, _, b := viewer.send(http.MethodPost, "/portal/v1/opt-outs", `{"phone_numbers":["09000000004"]}`, nil); code != http.StatusForbidden {
		t.Errorf("viewer adding: %d %s", code, b)
	}
	// The portal accepts local forms and normalizes them.
	code, _, b = sender.send(http.MethodPost, "/portal/v1/opt-outs", `{"phone_numbers":["0900 000 0004","+639000000001"]}`, nil)
	var portalAdded portalapi.OptOutAddResult
	_ = json.Unmarshal(b, &portalAdded)
	if code != http.StatusOK || portalAdded.AddedCount != 1 || portalAdded.AlreadyListedCount != 1 {
		t.Fatalf("sender adding: %d %s", code, b)
	}
	code, _, b = viewer.do(http.MethodGet, "/portal/v1/opt-outs?phone_number=09000000004", "", nil)
	var found portalapi.OptOutList
	_ = json.Unmarshal(b, &found)
	if code != http.StatusOK || len(found.Data) != 1 || found.Data[0].PhoneNumber != "+639000000004" ||
		found.Data[0].AddedVia != "portal" || found.Data[0].AddedBy != "sender@optouts.example.invalid" {
		t.Fatalf("viewer finding: %d %s", code, b)
	}
	if code, _, b := viewer.do(http.MethodGet, "/portal/v1/opt-outs", "", nil); code != http.StatusOK || strings.Count(string(b), `"id"`) != 3 {
		t.Errorf("viewer listing: %d %s", code, b)
	}
	target := "/portal/v1/opt-outs/" + found.Data[0].Id
	if code, _, b := sender.send(http.MethodDelete, target, "", nil); code != http.StatusForbidden {
		t.Errorf("sender removing: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodDelete, target, "", nil); code != http.StatusNoContent {
		t.Fatalf("owner removing: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodDelete, target, "", nil); code != http.StatusNotFound {
		t.Errorf("removing again: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodDelete, "/portal/v1/opt-outs/not-an-id", "", nil); code != http.StatusNotFound {
		t.Errorf("removing an invalid ID: %d %s", code, b)
	}

	// The audit log holds the additions (by the API key and by the sender), the refused removal and the removal,
	// with masked numbers only.
	code, _, b = owner.do(http.MethodGet, "/portal/v1/audit-events?limit=100", "", nil)
	var events portalapi.AuditEventList
	_ = json.Unmarshal(b, &events)
	if code != http.StatusOK {
		t.Fatalf("audit log: %d %s", code, b)
	}
	var adds, removes, denied int
	var byKey bool
	for _, ev := range events.Data {
		switch {
		case ev.Action == "opt_out.add":
			adds++
			if ev.Actor.Type == "api_key" && ev.Actor.Id != nil && *ev.Actor.Id == keyA.IDString() {
				byKey = true
			}
		case ev.Action == "opt_out.remove" && ev.Outcome == "success":
			removes++
			if ev.Details.PhoneNumberMasked == nil || *ev.Details.PhoneNumberMasked != "+63900****004" || ev.Actor.Email == nil ||
				*ev.Actor.Email != "owner@optouts.example.invalid" {
				t.Errorf("removal event = %+v", ev)
			}
		case ev.Action == "opt_out.remove" && ev.Outcome == "denied":
			denied++
		}
	}
	if adds != 2 || !byKey || removes != 1 || denied != 1 {
		t.Errorf("audit: %d additions (by key %v), %d removals, %d denied: %s", adds, byKey, removes, denied, b)
	}
	if strings.Contains(string(b), "+639000000004") || strings.Contains(string(b), "+639000000001") {
		t.Error("the audit log shows a full phone number")
	}
}
