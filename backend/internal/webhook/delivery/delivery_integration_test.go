//go:build integration

package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/billing/billingtest"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/dbtest"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/simulator"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

// Status callbacks (Phase 4 Group 12, decision log §30) against PostgreSQL as the application role, the simulator
// and local test receivers: events recorded with status changes, signed delivery, retries, expiry, disabled
// endpoints, test events, secret rotation, the endpoint limit, tenant isolation and the audit events. Synthetic
// numbers only (AGENTS.md rule 20).

const senderID = "SYNTHCO"

type env struct {
	t        *testing.T
	ctx      context.Context
	app      *database.DB
	admin    *database.DB
	sim      *simulator.Simulator
	msgs     *messaging.Service
	dispatch *messaging.Dispatcher
	hooks    *webhook.Service
	deliver  *Deliverer
	platform *database.DB // sms_admin: sender ID approvals
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	app, err := database.Open(ctx, roles.App, "sms-webhook-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	admin, err := database.Open(ctx, roles.Admin, "sms-webhook-test-admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sim := simulator.New(simulator.Config{})
	d, err := messaging.NewDispatcher(app, sim, messaging.DispatcherConfig{
		PollInterval: 10 * time.Millisecond, BatchSize: 50, Concurrency: 4, SubmitTimeout: 5 * time.Second, Lease: 10 * time.Second,
		MaxAttempts: 3, RetryBaseDelay: time.Nanosecond, RetryMaxDelay: time.Nanosecond, MaxMessageAge: time.Hour,
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	c := testCipher(t)
	deliverer, err := New(app, c, Config{AllowPrivateDestinations: true, Timeout: 2 * time.Second}, logger)
	if err != nil {
		t.Fatal(err)
	}
	return &env{
		t: t, ctx: ctx, app: app, admin: admin, sim: sim, msgs: messaging.NewService(app, sim.Capabilities()), dispatch: d,
		hooks: webhook.NewService(app, c, true), deliver: deliverer, platform: senderidtest.AdminDB(t, ctx, roles),
	}
}

type org struct {
	id     tenancy.ID
	owner  [16]byte
	key    [16]byte
	sender string // the organization's own sender ID (one organization per sender ID, G8-69)
}

func (e *env) org(name string) org {
	e.t.Helper()
	repo := tenancy.NewRepository(e.app.Pool())
	tn, err := repo.Create(e.ctx, name)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := repo.Activate(e.ctx, tn.ID); err != nil {
		e.t.Fatal(err)
	}
	var n int
	if err := e.admin.Pool().QueryRow(e.ctx, "SELECT count(*) FROM sender_ids").Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	sender := senderID
	if n > 0 {
		sender += strconv.Itoa(n + 1)
	}
	senderidtest.ApproveWith(e.t, e.ctx, e.platform, tn.ID, sender)
	billingtest.Fund(e.ctx, e.t, e.app, tn.ID)
	accounts, err := portal.NewService(e.app)
	if err != nil {
		e.t.Fatal(err)
	}
	email := strings.ToLower(strings.ReplaceAll(name, " ", "")) + "@example.invalid"
	user, err := accounts.CreateUser(e.ctx, tn.ID, email, portal.RoleOwner, "a long synthetic password")
	if err != nil {
		e.t.Fatal(err)
	}
	key, _, err := apikey.NewService(e.app).Create(e.ctx, tn.ID, "webhook test", []apikey.Scope{apikey.ScopeMessagesSend}, audit.System, "test")
	if err != nil {
		e.t.Fatal(err)
	}
	return org{id: tn.ID, owner: user.ID, key: key.ID, sender: sender}
}

func (e *env) accept(o org, to, idempotencyKey string) messaging.Message {
	e.t.Helper()
	res, err := e.msgs.Accept(e.ctx, o.id, messaging.AcceptRequest{
		Destination: to, SenderID: o.sender, Body: "Synthetic test message.", IdempotencyKey: idempotencyKey,
		Origin: usage.Origin{Channel: usage.ChannelAPI, APIKeyID: o.key},
	})
	if err != nil {
		e.t.Fatalf("Accept: %v", err)
	}
	return res.Message
}

// cycle hands queued messages to the simulator, delivers its receipts and applies them: a message goes
// accepted -> provider_accepted -> delivered.
func (e *env) cycle() {
	e.t.Helper()
	if _, err := e.dispatch.RunOnce(e.ctx); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.sim.DeliverPending(e.ctx, messaging.NewInboxSink(e.app)); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.dispatch.RunOnce(e.ctx); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) deliverOnce() Stats {
	e.t.Helper()
	s, err := e.deliver.RunOnce(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) adminExec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.admin.Pool().Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("admin exec: %v", err)
	}
}

func adminValue[T any](e *env, sql string, args ...any) T {
	e.t.Helper()
	var v T
	if err := e.admin.Pool().QueryRow(e.ctx, sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("admin query: %v", err)
	}
	return v
}

// receiver is a local test endpoint that records callbacks and answers with a configurable status.
type receiver struct {
	srv *httptest.Server
	mu  sync.Mutex
	got []callback
	// status is the response status (200 when 0).
	status int
}

type callback struct {
	id, timestamp, signature string
	body                     []byte
	event                    map[string]any
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		var ev map[string]any
		_ = json.Unmarshal(body, &ev)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.got = append(r.got, callback{
			id: req.Header.Get("webhook-id"), timestamp: req.Header.Get("webhook-timestamp"),
			signature: req.Header.Get("webhook-signature"), body: body, event: ev,
		})
		if r.status != 0 {
			w.WriteHeader(r.status)
		}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *receiver) setStatus(s int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = s
}

func (r *receiver) callbacks() []callback {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]callback(nil), r.got...)
}

// verify reports whether c is signed with secret (as a receiver's library would check it).
func verify(t *testing.T, secret string, c callback) bool {
	t.Helper()
	key, err := webhook.ParseSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := strconv.ParseInt(c.timestamp, 10, 64)
	if err != nil {
		return false
	}
	return webhook.Sign(key, c.id, ts, c.body) == c.signature
}

func data(c callback) map[string]any {
	d, _ := c.event["data"].(map[string]any)
	return d
}

func TestIntegrationStatusCallbacksEndToEnd(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	o := e.org("Callback Co")
	rcv := newReceiver(t)
	ep, secret, err := e.hooks.Create(e.ctx, o.id, rcv.srv.URL+"/sms-status?token=customer-own-token", "Order system", o.owner)
	if err != nil {
		t.Fatal(err)
	}
	if !ep.Enabled || ep.Description != "Order system" || !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("endpoint = %+v", ep)
	}

	m := e.accept(o, "+639000000101", "k1")
	e.cycle()
	if st := e.deliverOnce(); st.Delivered != 2 || st.Claimed != 2 {
		t.Fatalf("delivery stats = %+v, want 2 delivered", st)
	}
	got := rcv.callbacks()
	if len(got) != 2 {
		t.Fatalf("callbacks = %d, want 2 (provider_accepted, delivered)", len(got))
	}
	statuses := map[string]bool{}
	for _, c := range got {
		if !verify(t, secret, c) {
			t.Errorf("callback %s: signature does not verify", c.id)
		}
		if c.event["id"] != c.id || c.event["type"] != webhook.EventMessageStatusChanged || !strings.HasPrefix(c.id, "evt_") {
			t.Errorf("callback envelope = %s", c.body)
		}
		d := data(c)
		if d["message_id"] != m.ID.String() || d["to"] != "+639000000101" || d["sender_id"] != o.sender || d["blast_id"] != nil {
			t.Errorf("callback data = %s", c.body)
		}
		if strings.Contains(string(c.body), "Synthetic test message") {
			t.Error("the callback contains the message text")
		}
		statuses[d["status"].(string)] = true
	}
	if !statuses["provider_accepted"] || !statuses["delivered"] || got[0].id == got[1].id {
		t.Errorf("statuses = %v, ids %s %s", statuses, got[0].id, got[1].id)
	}

	// Nothing is pending: a further cycle sends nothing.
	if st := e.deliverOnce(); st.Claimed != 0 {
		t.Errorf("second cycle claimed %d", st.Claimed)
	}
	log, next, err := e.hooks.Deliveries(e.ctx, o.id, ep.ID, webhook.DeliveryFilter{Limit: 1})
	if err != nil || len(log) != 1 || next == "" {
		t.Fatalf("delivery log page 1 = %d entries, next %q, %v", len(log), next, err)
	}
	more, next2, err := e.hooks.Deliveries(e.ctx, o.id, ep.ID, webhook.DeliveryFilter{Limit: 1, Cursor: next})
	if err != nil || len(more) != 1 || next2 != "" || more[0].ID == log[0].ID {
		t.Fatalf("delivery log page 2 = %+v, next %q, %v", more, next2, err)
	}
	for _, d := range append(log, more...) {
		if d.State != webhook.StateDelivered || d.Attempts != 1 || d.LastResponseStatus == nil || *d.LastResponseStatus != 200 ||
			d.MessageID == nil || d.CompletedAt == nil || d.NextAttemptAt != nil {
			t.Errorf("delivery = %+v", d)
		}
	}

	// The audit log has the endpoint's host only, never its path or query.
	details := adminValue[string](e, `SELECT details::text FROM security_audit_events WHERE tenant_id = $1 AND action = 'webhook_endpoint.create'`, o.id)
	if !strings.Contains(details, `"webhook_host": "127.0.0.1"`) || strings.Contains(details, "token") || strings.Contains(details, "whsec_") {
		t.Errorf("audit details = %s", details)
	}
}

func TestIntegrationNoEndpointsRecordsNoEvents(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	o := e.org("Quiet Co")
	e.accept(o, "+639000000102", "k1")
	e.cycle()
	if n := adminValue[int](e, `SELECT count(*) FROM webhook_events WHERE tenant_id = $1`, o.id); n != 0 {
		t.Errorf("events without endpoints = %d, want 0", n)
	}
}

func TestIntegrationRetriesThenSucceeds(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.deliver.jitter = func() float64 { return 1 }
	o := e.org("Retry Co")
	rcv := newReceiver(t)
	rcv.setStatus(http.StatusServiceUnavailable)
	ep, _, err := e.hooks.Create(e.ctx, o.id, rcv.srv.URL, "", o.owner)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := e.hooks.SendTest(e.ctx, o.id, ep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if st := e.deliverOnce(); st.Retried != 1 {
		t.Fatalf("stats = %+v, want 1 retried", st)
	}
	log, _, err := e.hooks.Deliveries(e.ctx, o.id, ep.ID, webhook.DeliveryFilter{})
	if err != nil || len(log) != 1 {
		t.Fatal(err)
	}
	d := log[0]
	if d.State != webhook.StatePending || d.Attempts != 1 || *d.LastResponseStatus != 503 || *d.LastError != "http_status" || d.EventID != ev {
		t.Fatalf("after a 503: %+v", d)
	}
	if wait := time.Until(*d.NextAttemptAt); wait < 20*time.Second || wait > 40*time.Second {
		t.Errorf("next attempt in %s, want about 30s", wait)
	}
	// Not due yet: nothing is sent.
	if st := e.deliverOnce(); st.Claimed != 0 {
		t.Errorf("claimed %d before the retry was due", st.Claimed)
	}
	rcv.setStatus(http.StatusOK)
	e.adminExec(`UPDATE webhook_deliveries SET next_attempt_at = now() WHERE tenant_id = $1`, o.id)
	if st := e.deliverOnce(); st.Delivered != 1 {
		t.Fatalf("stats = %+v, want 1 delivered", st)
	}
	got := rcv.callbacks()
	if len(got) != 2 || got[0].id != got[1].id || got[0].event["type"] != webhook.EventTest {
		t.Errorf("callbacks: %d, ids must repeat for receivers to deduplicate", len(got))
	}
	log, _, _ = e.hooks.Deliveries(e.ctx, o.id, ep.ID, webhook.DeliveryFilter{})
	if log[0].State != webhook.StateDelivered || log[0].Attempts != 2 || log[0].LastError != nil {
		t.Errorf("after success: %+v", log[0])
	}
}

func TestIntegrationFailsAfterRetryWindow(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	o := e.org("Expired Co")
	rcv := newReceiver(t)
	rcv.setStatus(http.StatusInternalServerError)
	ep, _, err := e.hooks.Create(e.ctx, o.id, rcv.srv.URL, "", o.owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.hooks.SendTest(e.ctx, o.id, ep.ID); err != nil {
		t.Fatal(err)
	}
	// The event was recorded almost 24 hours ago: the next retry would fall after the window.
	e.adminExec(`UPDATE webhook_deliveries SET expires_at = now() + interval '5 seconds' WHERE tenant_id = $1`, o.id)
	if st := e.deliverOnce(); st.Failed != 1 {
		t.Fatalf("stats = %+v, want 1 failed", st)
	}
	log, _, _ := e.hooks.Deliveries(e.ctx, o.id, ep.ID, webhook.DeliveryFilter{})
	if log[0].State != webhook.StateFailed || log[0].CompletedAt == nil || *log[0].LastResponseStatus != 500 {
		t.Errorf("after the window: %+v", log[0])
	}
	e.adminExec(`UPDATE webhook_deliveries SET next_attempt_at = now() WHERE tenant_id = $1`, o.id)
	if st := e.deliverOnce(); st.Claimed != 0 {
		t.Errorf("a failed delivery was claimed again")
	}
}

func TestIntegrationDisabledEndpoint(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	o := e.org("Disabled Co")
	active, paused := newReceiver(t), newReceiver(t)
	paused.setStatus(http.StatusInternalServerError)
	epActive, _, err := e.hooks.Create(e.ctx, o.id, active.srv.URL, "", o.owner)
	if err != nil {
		t.Fatal(err)
	}
	epPaused, _, err := e.hooks.Create(e.ctx, o.id, paused.srv.URL, "", o.owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.hooks.SendTest(e.ctx, o.id, epPaused.ID); err != nil {
		t.Fatal(err)
	}
	e.deliverOnce() // pending after a 500
	off := false
	upd, err := e.hooks.Update(e.ctx, o.id, epPaused.ID, webhook.Patch{Enabled: &off}, o.owner)
	if err != nil || upd.Enabled {
		t.Fatalf("Update = %+v, %v", upd, err)
	}
	log, _, _ := e.hooks.Deliveries(e.ctx, o.id, epPaused.ID, webhook.DeliveryFilter{})
	if log[0].State != webhook.StateFailed || *log[0].LastError != "endpoint_disabled" {
		t.Errorf("pending delivery of a disabled endpoint: %+v", log[0])
	}
	if _, err := e.hooks.SendTest(e.ctx, o.id, epPaused.ID); !errors.Is(err, webhook.ErrEndpointDisabled) {
		t.Errorf("SendTest on a disabled endpoint = %v", err)
	}
	// New events go to enabled endpoints only.
	e.accept(o, "+639000000103", "k1")
	e.cycle()
	e.deliverOnce()
	if n := len(active.callbacks()); n != 2 {
		t.Errorf("enabled endpoint got %d callbacks, want 2", n)
	}
	if n := len(paused.callbacks()); n != 1 {
		t.Errorf("disabled endpoint got %d callbacks, want only the earlier test", n)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM webhook_deliveries WHERE tenant_id = $1 AND endpoint_id = $2`, o.id, epActive.ID[:]); n != 2 {
		t.Errorf("deliveries of the enabled endpoint = %d", n)
	}
	// A patch that changes nothing records nothing.
	before := adminValue[int](e, `SELECT count(*) FROM security_audit_events WHERE tenant_id = $1 AND action = 'webhook_endpoint.update'`, o.id)
	if _, err := e.hooks.Update(e.ctx, o.id, epPaused.ID, webhook.Patch{Enabled: &off}, o.owner); err != nil {
		t.Fatal(err)
	}
	if after := adminValue[int](e, `SELECT count(*) FROM security_audit_events WHERE tenant_id = $1 AND action = 'webhook_endpoint.update'`, o.id); after != before {
		t.Errorf("an unchanged patch was audited")
	}
	// Deleting the endpoint deletes its delivery log.
	if err := e.hooks.Delete(e.ctx, o.id, epPaused.ID, o.owner); err != nil {
		t.Fatal(err)
	}
	if n := adminValue[int](e, `SELECT count(*) FROM webhook_deliveries WHERE tenant_id = $1 AND endpoint_id = $2`, o.id, epPaused.ID[:]); n != 0 {
		t.Errorf("deliveries of a deleted endpoint = %d", n)
	}
	if _, _, err := e.hooks.Deliveries(e.ctx, o.id, epPaused.ID, webhook.DeliveryFilter{}); !errors.Is(err, webhook.ErrNotFound) {
		t.Errorf("Deliveries of a deleted endpoint = %v", err)
	}
}

func TestIntegrationRotateSecret(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	o := e.org("Rotate Co")
	rcv := newReceiver(t)
	ep, oldSecret, err := e.hooks.Create(e.ctx, o.id, rcv.srv.URL, "", o.owner)
	if err != nil {
		t.Fatal(err)
	}
	rotated, newSecret, err := e.hooks.RotateSecret(e.ctx, o.id, ep.ID, o.owner)
	if err != nil || newSecret == oldSecret || rotated.SecretRotatedAt == nil {
		t.Fatalf("RotateSecret = %+v, %v", rotated, err)
	}
	if _, err := e.hooks.SendTest(e.ctx, o.id, ep.ID); err != nil {
		t.Fatal(err)
	}
	e.deliverOnce()
	got := rcv.callbacks()
	if len(got) != 1 || !verify(t, newSecret, got[0]) || verify(t, oldSecret, got[0]) {
		t.Errorf("after rotation the callback must verify with the new secret only")
	}
	if n := adminValue[int](e, `SELECT count(*) FROM security_audit_events WHERE tenant_id = $1 AND action = 'webhook_endpoint.rotate_secret'`, o.id); n != 1 {
		t.Errorf("rotation audit events = %d", n)
	}
	stored := adminValue[[]byte](e, `SELECT secret_ciphertext FROM webhook_endpoints WHERE id = $1`, ep.ID[:])
	key, _ := webhook.ParseSecret(newSecret)
	if strings.Contains(string(stored), string(key)) {
		t.Error("the secret is stored in plain text")
	}
}

func TestIntegrationEndpointLimitAndTenantIsolation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.org("Tenant A"), e.org("Tenant B")
	var first webhook.Endpoint
	for i := range webhook.MaxEndpoints {
		ep, _, err := e.hooks.Create(e.ctx, a.id, "http://127.0.0.1:9/hook-"+strconv.Itoa(i), "", a.owner)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = ep
		}
	}
	if _, _, err := e.hooks.Create(e.ctx, a.id, "http://127.0.0.1:9/one-more", "", a.owner); !errors.Is(err, webhook.ErrLimitReached) {
		t.Errorf("sixth endpoint = %v, want ErrLimitReached", err)
	}
	list, err := e.hooks.List(e.ctx, b.id)
	if err != nil || len(list) != 0 {
		t.Errorf("tenant B sees %d endpoints, %v", len(list), err)
	}
	on := true
	if _, err := e.hooks.Update(e.ctx, b.id, first.ID, webhook.Patch{Enabled: &on}, b.owner); !errors.Is(err, webhook.ErrNotFound) {
		t.Errorf("Update across tenants = %v", err)
	}
	if err := e.hooks.Delete(e.ctx, b.id, first.ID, b.owner); !errors.Is(err, webhook.ErrNotFound) {
		t.Errorf("Delete across tenants = %v", err)
	}
	if _, _, err := e.hooks.RotateSecret(e.ctx, b.id, first.ID, b.owner); !errors.Is(err, webhook.ErrNotFound) {
		t.Errorf("RotateSecret across tenants = %v", err)
	}
	if _, err := e.hooks.SendTest(e.ctx, b.id, first.ID); !errors.Is(err, webhook.ErrNotFound) {
		t.Errorf("SendTest across tenants = %v", err)
	}
	if _, _, err := e.hooks.Deliveries(e.ctx, b.id, first.ID, webhook.DeliveryFilter{}); !errors.Is(err, webhook.ErrNotFound) {
		t.Errorf("Deliveries across tenants = %v", err)
	}
	// Tenant B's messages never produce events for tenant A's endpoints.
	e.accept(b, "+639000000104", "k1")
	e.cycle()
	if n := adminValue[int](e, `SELECT count(*) FROM webhook_events`); n != 0 {
		t.Errorf("events = %d, want 0", n)
	}
	// Invalid input never reaches the database.
	var ue *webhook.URLError
	if _, _, err := webhook.NewService(e.app, testCipher(t), false).Create(e.ctx, b.id, "http://127.0.0.1/x", "", b.owner); !errors.As(err, &ue) {
		t.Errorf("private URL without the override = %v", err)
	}
	if _, _, err := e.hooks.Create(e.ctx, b.id, "https://example.com/x", strings.Repeat("d", 101), b.owner); !errors.Is(err, webhook.ErrInvalidDescription) {
		t.Errorf("long description = %v", err)
	}
	if _, _, err := webhook.NewService(e.app, nil, true).Create(e.ctx, b.id, "https://example.com/x", "", b.owner); !errors.Is(err, webhook.ErrUnavailable) {
		t.Errorf("without a key = %v", err)
	}
}
