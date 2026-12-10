//go:build integration

package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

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
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

// Status callback endpoints through the portal (Phase 4 Group 12), end to end with the real services and a
// throwaway database (as sms_app, row-level security in force): owners add endpoints (after re-entering their
// password), list, change, test, rotate and delete them and read the delivery log; the secret appears only in
// the create and rotate responses; private destinations, other roles, other tenants and requests without the
// CSRF token are refused; without an encryption key the platform answers 503; changes are in the audit log with
// the host only.
func TestIntegrationPortalWebhooks(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	db, err := database.Open(ctx, roles.App, "sms-portal-webhooks-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	key := make([]byte, webhook.KeySize)
	_, _ = rand.Read(key) // crypto/rand.Read never fails
	cipher, err := webhook.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	sim := simulator.New(simulator.Config{})
	msgs := messaging.NewService(db, sim.Capabilities())
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	auditLog := audit.NewService(db)
	router := func(hooks *webhook.Service) http.Handler {
		deps, _ := testDeps(true)
		deps.Portal = &PortalDeps{Billing: billing.NewService(db), Messages: msgs, Blasts: msgs, Auth: accounts, APIKeys: apikey.NewService(db), Audit: auditLog,
			SignInLimiter: testSignInLimiter(t, db), RateLimiter: ratelimit.New(db), Usage: usage.NewService(db), Webhooks: hooks}
		return NewRouter(deps)
	}
	h := router(webhook.NewService(db, cipher, false))
	unconfigured := router(webhook.NewService(db, nil, false))

	tenants := tenancy.NewRepository(db.Pool())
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
	signedIn := func(handler http.Handler, tenantID tenancy.ID, email string, role portal.Role, create bool) *portalClient {
		if create {
			if _, err := accounts.CreateUser(ctx, tenantID, email, role, portalTestPassword); err != nil {
				t.Fatal(err)
			}
		}
		c := &portalClient{t: t, h: handler}
		if code, b := c.signIn(email, portalTestPassword); code != http.StatusOK {
			t.Fatalf("sign-in %s: %d %s", email, code, b)
		}
		return c
	}
	tenantA, tenantB := newTenant("Hook Tenant A"), newTenant("Hook Tenant B")
	owner := signedIn(h, tenantA, "owner@a.example.invalid", portal.RoleOwner, true)
	sender := signedIn(h, tenantA, "sender@a.example.invalid", portal.RoleSender, true)
	ownerB := signedIn(h, tenantB, "owner@b.example.invalid", portal.RoleOwner, true)
	withPassword := func(fields string) string {
		if fields == "" {
			return `{"current_password":"` + portalTestPassword + `"}`
		}
		return `{` + fields + `,"current_password":"` + portalTestPassword + `"}`
	}
	const base = "/portal/v1/webhook-endpoints"

	// 1. Senders may not manage endpoints; the permission is checked before anything else.
	if code, _, b := sender.do(http.MethodGet, base, "", nil); code != http.StatusForbidden || problemType(t, b) != "forbidden" {
		t.Errorf("sender lists endpoints: %d %s", code, b)
	}
	if code, _, b := sender.send(http.MethodPost, base, withPassword(`"url":"https://hooks.example.com/a"`), nil); code != http.StatusForbidden || strings.Contains(string(b), "whsec_") {
		t.Errorf("sender creates an endpoint: %d %s", code, b)
	}
	if code, _, b := owner.do(http.MethodPost, base, withPassword(`"url":"https://hooks.example.com/a"`), nil); code != http.StatusForbidden || problemType(t, b) != "csrf-token-invalid" {
		t.Errorf("create without CSRF token: %d %s", code, b)
	}

	// 2. Validation: https only, public hosts only, no credentials; a wrong password is refused.
	for name, body := range map[string]string{ //nolint:gosec // G101: synthetic test URLs and the test account's password
		"missing url":      withPassword(`"description":"x"`),
		"http":             withPassword(`"url":"http://hooks.example.com/a"`),
		"loopback":         withPassword(`"url":"https://127.0.0.1/a"`),
		"localhost":        withPassword(`"url":"https://localhost/a"`),
		"private":          withPassword(`"url":"https://10.1.2.3/a"`),
		"metadata":         withPassword(`"url":"https://169.254.169.254/latest"`),
		"user info":        withPassword(`"url":"https://user:pw@hooks.example.com/a"`),
		"long description": withPassword(`"url":"https://hooks.example.com/a","description":"` + strings.Repeat("d", 101) + `"`),
		"unknown field":    withPassword(`"url":"https://hooks.example.com/a","events":["x"]`),
		"missing password": `{"url":"https://hooks.example.com/a"}`,
	} {
		if code, _, b := owner.send(http.MethodPost, base, body, nil); code != http.StatusBadRequest || problemType(t, b) != problemValidationError {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	if code, _, b := owner.send(http.MethodPost, base, `{"url":"https://hooks.example.com/a","current_password":"wrong password 123"}`, nil); code != http.StatusForbidden || problemType(t, b) != "reauthentication-failed" {
		t.Errorf("wrong password: %d %s", code, b)
	}

	// 3. Create: the secret is returned once, uncached.
	code, hdr, b := owner.send(http.MethodPost, base, withPassword(`"url":"https://hooks.example.com/sms?token=abc","description":"  Orders  "`), nil)
	var created portalapi.WebhookEndpointWithSecret
	_ = json.Unmarshal(b, &created)
	if code != http.StatusCreated || !strings.HasPrefix(created.Secret, "whsec_") || hdr.Get("Cache-Control") != "no-store" ||
		created.WebhookEndpoint.Description == nil || *created.WebhookEndpoint.Description != "Orders" || !created.WebhookEndpoint.Enabled {
		t.Fatalf("create: %d %s", code, b)
	}
	path := base + "/" + created.WebhookEndpoint.Id
	code, _, b = owner.do(http.MethodGet, base, "", nil)
	var list portalapi.WebhookEndpointList
	_ = json.Unmarshal(b, &list)
	if code != http.StatusOK || len(list.Data) != 1 || !list.CallbacksAvailable || strings.Contains(string(b), "whsec_") {
		t.Errorf("list: %d %s", code, b)
	}

	// 4. Test event, delivery log, disable (test refused), description removal.
	code, _, b = owner.send(http.MethodPost, path+"/test-events", "", nil)
	var queued portalapi.WebhookTestEventQueued
	_ = json.Unmarshal(b, &queued)
	if code != http.StatusAccepted || !strings.HasPrefix(queued.EventId, "evt_") {
		t.Fatalf("test event: %d %s", code, b)
	}
	code, _, b = owner.do(http.MethodGet, path+"/deliveries?limit=10", "", nil)
	var log portalapi.WebhookDeliveryList
	_ = json.Unmarshal(b, &log)
	if code != http.StatusOK || len(log.Data) != 1 || log.Data[0].EventId != queued.EventId || log.Data[0].State != "pending" ||
		log.Data[0].EventType != "webhook.test" || log.Data[0].MessageId != nil || log.NextCursor != nil {
		t.Errorf("delivery log: %d %s", code, b)
	}
	if code, _, b := owner.do(http.MethodGet, path+"/deliveries?cursor=bogus", "", nil); code != http.StatusBadRequest {
		t.Errorf("bad cursor: %d %s", code, b)
	}
	code, _, b = owner.send(http.MethodPatch, path, `{"enabled":false,"description":null}`, nil)
	var updated portalapi.WebhookEndpoint
	_ = json.Unmarshal(b, &updated)
	if code != http.StatusOK || updated.Enabled || updated.Description != nil {
		t.Fatalf("disable: %d %s", code, b)
	}
	code, _, b = owner.do(http.MethodGet, path+"/deliveries", "", nil)
	log = portalapi.WebhookDeliveryList{}
	_ = json.Unmarshal(b, &log)
	if code != http.StatusOK || len(log.Data) != 1 || log.Data[0].State != "failed" || log.Data[0].LastError == nil || *log.Data[0].LastError != "endpoint_disabled" {
		t.Errorf("delivery log after disabling: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodPost, path+"/test-events", "", nil); code != http.StatusConflict || problemType(t, b) != "endpoint-disabled" {
		t.Errorf("test a disabled endpoint: %d %s", code, b)
	}
	for name, body := range map[string]string{"empty": `{}`, "enabled not bool": `{"enabled":"yes"}`, "unknown": `{"url":"https://x.example.com"}`} {
		if code, _, b := owner.send(http.MethodPatch, path, body, nil); code != http.StatusBadRequest {
			t.Errorf("patch %s: %d %s", name, code, b)
		}
	}

	// 5. Rotate: a new secret, once.
	code, hdr, b = owner.send(http.MethodPost, path+"/secret-rotations", withPassword(""), nil)
	var rotated portalapi.WebhookEndpointWithSecret
	_ = json.Unmarshal(b, &rotated)
	if code != http.StatusOK || !strings.HasPrefix(rotated.Secret, "whsec_") || rotated.Secret == created.Secret ||
		rotated.WebhookEndpoint.SecretRotatedAt == nil || hdr.Get("Cache-Control") != "no-store" {
		t.Errorf("rotate: %d %s", code, b)
	}

	// 6. Tenant isolation: tenant B sees nothing and reaches nothing of tenant A.
	if code, _, b := ownerB.do(http.MethodGet, base, "", nil); code != http.StatusOK || strings.Contains(string(b), created.WebhookEndpoint.Id) {
		t.Errorf("tenant B lists: %d %s", code, b)
	}
	for _, c := range []struct{ method, target, body string }{
		{http.MethodPatch, path, `{"enabled":true}`},
		{http.MethodDelete, path, ""},
		{http.MethodPost, path + "/test-events", ""},
		{http.MethodPost, path + "/secret-rotations", withPassword("")},
		{http.MethodGet, path + "/deliveries", ""},
	} {
		send := ownerB.send
		if c.method == http.MethodGet {
			send = ownerB.do
		}
		if code, _, b := send(c.method, c.target, c.body, nil); code != http.StatusNotFound {
			t.Errorf("tenant B %s %s: %d %s", c.method, c.target, code, b)
		}
	}

	// 7. Without an encryption key: listed, but not created, rotated or tested (503).
	owner503 := signedIn(unconfigured, tenantA, "owner@a.example.invalid", portal.RoleOwner, false)
	code, _, b = owner503.do(http.MethodGet, base, "", nil)
	list = portalapi.WebhookEndpointList{}
	_ = json.Unmarshal(b, &list)
	if code != http.StatusOK || list.CallbacksAvailable || len(list.Data) != 1 {
		t.Errorf("list without a key: %d %s", code, b)
	}
	if code, _, b := owner503.send(http.MethodPost, base, withPassword(`"url":"https://hooks.example.com/b"`), nil); code != http.StatusServiceUnavailable || problemType(t, b) != "webhooks-unavailable" {
		t.Errorf("create without a key: %d %s", code, b)
	}
	if code, _, b := owner503.send(http.MethodPost, path+"/secret-rotations", withPassword(""), nil); code != http.StatusServiceUnavailable {
		t.Errorf("rotate without a key: %d %s", code, b)
	}

	// 8. The limit: at most 5 endpoints.
	for i := range 4 {
		if code, _, b := owner.send(http.MethodPost, base, withPassword(`"url":"https://hooks.example.com/`+string(rune('b'+i))+`"`), nil); code != http.StatusCreated {
			t.Fatalf("endpoint %d: %d %s", i+2, code, b)
		}
	}
	if code, _, b := owner.send(http.MethodPost, base, withPassword(`"url":"https://hooks.example.com/z"`), nil); code != http.StatusConflict || problemType(t, b) != "endpoint-limit-reached" {
		t.Errorf("sixth endpoint: %d %s", code, b)
	}

	// 9. Delete: gone, with its delivery log.
	if code, _, b := owner.send(http.MethodDelete, path, "", nil); code != http.StatusNoContent {
		t.Errorf("delete: %d %s", code, b)
	}
	if code, _, b := owner.do(http.MethodGet, path+"/deliveries", "", nil); code != http.StatusNotFound {
		t.Errorf("deliveries of a deleted endpoint: %d %s", code, b)
	}
	if code, _, b := owner.send(http.MethodDelete, path, "", nil); code != http.StatusNotFound {
		t.Errorf("delete again: %d %s", code, b)
	}

	// 10. The audit log records each change with the host only, never the path, query or secret.
	code, _, b = owner.do(http.MethodGet, "/portal/v1/audit-events?limit=100", "", nil)
	if code != http.StatusOK {
		t.Fatalf("audit log: %d %s", code, b)
	}
	text := string(b)
	for _, action := range []string{"webhook_endpoint.create", "webhook_endpoint.update", "webhook_endpoint.rotate_secret", "webhook_endpoint.delete"} {
		if !strings.Contains(text, `"action":"`+action+`"`) {
			t.Errorf("audit log lacks %s", action)
		}
	}
	for _, leak := range []string{"token=abc", "/sms", "whsec_", created.Secret, rotated.Secret} {
		if strings.Contains(text, leak) {
			t.Errorf("audit log contains %q", leak)
		}
	}
	if !strings.Contains(text, `"webhook_host":"hooks.example.com"`) || !strings.Contains(text, `"id":"`+created.WebhookEndpoint.Id+`"`) || !strings.Contains(text, `"type":"webhook_endpoint"`) {
		t.Errorf("audit log lacks the host or the endpoint target: %s", text)
	}
}
