//go:build integration

package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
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
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// End-to-end tests of the request-rate limits, quotas and the usage page through the HTTP API, with the
// real services on a throwaway database as sms_app (row-level security in force). Two routers on two pools
// stand for two API instances. Verified against the simulator only.
func TestIntegrationLimitsEndToEnd(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	open := func() *database.DB {
		db, err := database.Open(ctx, roles.App, "sms-limits-test", database.RequireApplicationRole())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		return db
	}
	admin, err := database.Open(ctx, roles.Admin, "sms-limits-test-admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	sim := simulator.New(simulator.Config{})
	// The limiters' clock is frozen, so no bucket refills while the test runs (sign-in hashing alone can
	// take longer than a refill interval).
	frozen := time.Now()
	clock := ratelimit.WithClock(func() time.Time { return frozen })
	router := func(db *database.DB) http.Handler {
		msgs := messaging.NewService(db, sim.Capabilities())
		keys := apikey.NewService(db)
		accounts, err := portal.NewService(db)
		if err != nil {
			t.Fatal(err)
		}
		rates := ratelimit.New(db, clock)
		deps, _ := testDeps(true)
		deps.PublicAPI = &PublicAPIDeps{Messages: msgs, Blasts: msgs, Auth: keys, RateLimiter: rates}
		deps.Portal = &PortalDeps{Billing: billing.NewService(db), Messages: msgs, Blasts: msgs, Auth: accounts, APIKeys: keys, Audit: audit.NewService(db),
			SignInLimiter: testSignInLimiter(t, db), RateLimiter: rates, Usage: usage.NewService(db)}
		return NewRouter(deps)
	}
	db := open()
	instances := []http.Handler{router(db), router(open())}
	keys := apikey.NewService(db)
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	rates := ratelimit.New(db, clock)
	meter := usage.NewService(db)

	tenants := tenancy.NewRepository(db.Pool())
	// One organization per sender ID (G8-69): each tenant sends as its own; submit uses its key's.
	platform := senderidtest.AdminDB(t, ctx, roles)
	senderOf := map[tenancy.ID]string{}
	tokenSender := map[string]string{}
	newTenant := func(name string) tenancy.ID {
		tn, err := tenants.Create(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tenants.Activate(ctx, tn.ID); err != nil {
			t.Fatal(err)
		}
		sender := "EXAMPLECO"
		if n := len(senderOf); n > 0 {
			sender += strconv.Itoa(n + 1)
		}
		senderidtest.ApproveWith(t, ctx, platform, tn.ID, sender)
		senderOf[tn.ID] = sender
		billingtest.Fund(ctx, t, db, tn.ID)
		return tn.ID
	}
	newKey := func(tid tenancy.ID) (apikey.Key, string) {
		k, token, err := keys.Create(ctx, tid, "limits", []apikey.Scope{apikey.ScopeMessagesSend, apikey.ScopeMessagesRead}, audit.System, "test")
		if err != nil {
			t.Fatal(err)
		}
		tokenSender[token] = senderOf[tid]
		return k, token
	}
	seq := 0
	submit := func(h http.Handler, token string) (int, http.Header, []byte) {
		t.Helper()
		seq++
		sender, ok := tokenSender[token]
		if !ok {
			sender = "EXAMPLECO" // an unknown key: refused before the sender ID matters
		}
		req := newRequest(t, http.MethodPost, "/v1/messages", `{"to":"+639000000001","sender_id":"`+sender+`","body":"Limits test."}`)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", "limits-"+strconv.Itoa(seq))
		rec, b := serve(h, req)
		return rec.Code, rec.Header(), b
	}
	read := func(h http.Handler, token string) int {
		t.Helper()
		req := newRequest(t, http.MethodGet, "/v1/messages?limit=1", "")
		req.Header.Set("Authorization", "Bearer "+token)
		rec, _ := serve(h, req)
		return rec.Code
	}
	bucketRows := func(tid tenancy.ID) int {
		t.Helper()
		var n int
		if err := admin.Pool().QueryRow(ctx, `SELECT (SELECT count(*) FROM organization_rate_buckets WHERE tenant_id = $1)
			+ (SELECT count(*) FROM api_key_rate_buckets WHERE tenant_id = $1)`, tid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// 1. The organization's submit limit is shared by its keys, across instances, and with the portal.
	tid := newTenant("Limits A")
	_, tokenA1 := newKey(tid)
	_, tokenA2 := newKey(tid)
	if _, err := rates.SetPolicy(ctx, tid, nil, ratelimit.OperationSubmit, ratelimit.Policy{RequestsPerSecond: 1, Capacity: 4}, "test"); err != nil {
		t.Fatal(err)
	}
	for i, token := range []string{tokenA1, tokenA2, tokenA1} {
		if code, _, b := submit(instances[i%2], token); code != http.StatusAccepted {
			t.Fatalf("submission %d: %d %s", i+1, code, b)
		}
	}
	if _, err := accounts.CreateUser(ctx, tid, "sender@limits.example.invalid", portal.RoleSender, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.CreateUser(ctx, tid, "viewer@limits.example.invalid", portal.RoleViewer, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	sender := &portalClient{t: t, h: instances[0]}
	if code, b := sender.signIn("sender@limits.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", code, b)
	}
	portalSend := func(key string) (int, http.Header, []byte) {
		return sender.send(http.MethodPost, "/portal/v1/messages", `{"to":"+639000000001","sender_id":"EXAMPLECO","body":"Portal limits test."}`,
			map[string]string{"Idempotency-Key": key})
	}
	if code, _, b := portalSend("portal-1"); code != http.StatusAccepted {
		t.Fatalf("portal submission within the limit: %d %s", code, b)
	}
	code, hdr, b := portalSend("portal-2")
	if code != http.StatusTooManyRequests || problemType(t, b) != "rate-limited" || hdr.Get("Retry-After") != "1" {
		t.Fatalf("portal submission over the shared limit: %d %q %s", code, hdr.Get("Retry-After"), b)
	}
	code, hdr, b = submit(instances[1], tokenA2)
	if code != http.StatusTooManyRequests || problemType(t, b) != "rate-limited" || hdr.Get("Retry-After") != "1" {
		t.Fatalf("API submission over the limit: %d %q %s", code, hdr.Get("Retry-After"), b)
	}
	for _, s := range []string{"key", "organization", "account", "bucket"} {
		var p portalapi.Problem
		_ = json.Unmarshal(b, &p)
		if p.Detail != nil && strings.Contains(strings.ToLower(*p.Detail), s) {
			t.Errorf("the refusal reveals which limit refused: %q", *p.Detail)
		}
	}
	if code := read(instances[0], tokenA1); code != http.StatusOK {
		t.Errorf("a read while the submit bucket is empty: %d", code)
	}
	// The portal's usage record names the user and the portal; the API's the key.
	var portalRecords, apiRecords int
	if err := admin.Pool().QueryRow(ctx, `SELECT count(*) FILTER (WHERE channel = 'portal' AND portal_user_id IS NOT NULL),
		count(*) FILTER (WHERE channel = 'api' AND api_key_id IS NOT NULL) FROM message_usage WHERE tenant_id = $1`, tid).Scan(&portalRecords, &apiRecords); err != nil {
		t.Fatal(err)
	}
	if portalRecords != 1 || apiRecords != 3 {
		t.Errorf("usage records: %d portal, %d API; want 1 and 3", portalRecords, apiRecords)
	}

	// 2. Revoked keys, unknown keys and suspended organizations take no token.
	tidB := newTenant("Limits B")
	keyB, tokenB := newKey(tidB)
	if _, err := keys.Revoke(ctx, tidB, keyB.ID, audit.System, "test"); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := submit(instances[0], tokenB); code != http.StatusUnauthorized {
		t.Errorf("revoked key: %d", code)
	}
	if code, _, _ := submit(instances[0], "smsk_not_a_key"); code != http.StatusUnauthorized {
		t.Errorf("unknown key: %d", code)
	}
	_, tokenB2 := newKey(tidB)
	if _, err := tenants.Suspend(ctx, tidB); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := submit(instances[1], tokenB2); code != http.StatusForbidden {
		t.Errorf("suspended organization: %d", code)
	}
	if n := bucketRows(tidB); n != 0 {
		t.Errorf("refused requests created %d bucket rows", n)
	}

	// 3. Quotas: 429 quota-exceeded with Retry-After, for the API and the portal, distinct from rate-limited.
	tidC := newTenant("Limits C")
	_, tokenC := newKey(tidC)
	one := int64(1)
	if _, _, err := meter.UpdateQuota(ctx, tidC, usage.QuotaChange{DailyMessages: usage.Change{Set: true, Value: &one}}, "test"); err != nil {
		t.Fatal(err)
	}
	if code, _, b := submit(instances[0], tokenC); code != http.StatusAccepted {
		t.Fatalf("within the quota: %d %s", code, b)
	}
	code, hdr, b = submit(instances[1], tokenC)
	retry, _ := strconv.Atoi(hdr.Get("Retry-After"))
	untilMidnight := time.Until(usage.PeriodEnd(usage.PeriodDay, time.Now()))
	if code != http.StatusTooManyRequests || problemType(t, b) != "quota-exceeded" || problemReason(t, b) != "quota_exhausted" || retry < 1 ||
		time.Duration(retry)*time.Second > untilMidnight+2*time.Second {
		t.Errorf("over the quota: %d Retry-After %q (until Manila midnight %s) %s", code, hdr.Get("Retry-After"), untilMidnight, b)
	}
	if _, err := accounts.CreateUser(ctx, tidC, "sender@quota.example.invalid", portal.RoleSender, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	senderC := &portalClient{t: t, h: instances[1]}
	if code, b := senderC.signIn("sender@quota.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", code, b)
	}
	code, hdr, b = senderC.send(http.MethodPost, "/portal/v1/messages", `{"to":"+639000000001","sender_id":"`+senderOf[tidC]+`","body":"Over quota."}`,
		map[string]string{"Idempotency-Key": "portal-quota"})
	if code != http.StatusTooManyRequests || problemType(t, b) != "quota-exceeded" || problemReason(t, b) != "quota_exhausted" ||
		hdr.Get("Retry-After") == "" {
		t.Errorf("portal over the quota: %d %q %s", code, hdr.Get("Retry-After"), b)
	}

	// 3b. A message larger than a quota by itself (G7-20): message_exceeds_quota without Retry-After, in
	// both APIs, on an empty period; nothing is stored, and a message that fits is still accepted.
	tidD := newTenant("Limits D")
	_, tokenD := newKey(tidD)
	two := int64(2)
	if _, _, err := meter.UpdateQuota(ctx, tidD, usage.QuotaChange{DailySegments: usage.Change{Set: true, Value: &two}}, "test"); err != nil {
		t.Fatal(err)
	}
	threeSegments := strings.Repeat("a", 307) // GSM-7: 3 segments of 153 characters
	req := newRequest(t, http.MethodPost, "/v1/messages", `{"to":"+639000000001","sender_id":"`+senderOf[tidD]+`","body":"`+threeSegments+`"}`)
	req.Header.Set("Authorization", "Bearer "+tokenD)
	req.Header.Set("Idempotency-Key", "limits-oversized")
	rec, b := serve(instances[0], req)
	if rec.Code != http.StatusTooManyRequests || problemType(t, b) != "quota-exceeded" || problemReason(t, b) != "message_exceeds_quota" ||
		rec.Header().Get("Retry-After") != "" {
		t.Errorf("oversized message: %d Retry-After %q %s", rec.Code, rec.Header().Get("Retry-After"), b)
	}
	if _, err := accounts.CreateUser(ctx, tidD, "sender@oversized.example.invalid", portal.RoleSender, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	senderD := &portalClient{t: t, h: instances[1]}
	if code, b := senderD.signIn("sender@oversized.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", code, b)
	}
	code, hdr, b = senderD.send(http.MethodPost, "/portal/v1/messages", `{"to":"+639000000001","sender_id":"`+senderOf[tidD]+`","body":"`+threeSegments+`"}`,
		map[string]string{"Idempotency-Key": "portal-oversized"})
	if code != http.StatusTooManyRequests || problemReason(t, b) != "message_exceeds_quota" || hdr.Get("Retry-After") != "" {
		t.Errorf("portal oversized message: %d %q %s", code, hdr.Get("Retry-After"), b)
	}
	if code, _, b := submit(instances[1], tokenD); code != http.StatusAccepted {
		t.Errorf("a one-segment message within the quota: %d %s", code, b)
	}

	// 4. The usage page: every role, only its own organization.
	viewer := &portalClient{t: t, h: instances[1]}
	if code, b := viewer.signIn("viewer@limits.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("viewer sign-in: %d %s", code, b)
	}
	for name, c := range map[string]*portalClient{"viewer A": viewer, "sender A": sender, "sender C": senderC} {
		code, _, b := c.do(http.MethodGet, "/portal/v1/usage", "", nil)
		var u portalapi.UsageSummary
		if err := json.Unmarshal(b, &u); err != nil || code != http.StatusOK {
			t.Fatalf("%s usage: %d %s", name, code, b)
		}
		want, quotas := int64(4), 0
		if name == "sender C" {
			want, quotas = 1, 1
		}
		if u.Today.AcceptedMessages != want || u.ThisMonth.AcceptedMessages < want || len(u.Days) != 31 || len(u.Months) != 12 ||
			len(u.Quotas) != quotas || u.TimeZone != "Asia/Manila" {
			t.Errorf("%s usage: %s", name, b)
		}
		if quotas == 1 && (u.Quotas[0].Used != 1 || u.Quotas[0].Limit != 1 || u.Quotas[0].Metric != "messages" || u.Quotas[0].Period != "day") {
			t.Errorf("%s quota: %+v", name, u.Quotas[0])
		}
	}
	if code, _, _ := (&portalClient{t: t, h: instances[0]}).do(http.MethodGet, "/portal/v1/usage", "", nil); code != http.StatusUnauthorized {
		t.Errorf("usage without a session: %d", code)
	}
}

func problemReason(t *testing.T, b []byte) string {
	t.Helper()
	var p portalapi.Problem
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if p.Reason == nil {
		return ""
	}
	return *p.Reason
}
