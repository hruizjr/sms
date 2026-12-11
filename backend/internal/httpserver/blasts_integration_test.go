//go:build integration

package httpserver

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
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
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/publicapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/senderid/senderidtest"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// End-to-end test of SMS blasts (Phase 4 Group 10) through the public API and the client portal, with the
// real services, a throwaway database (as sms_app, row-level security in force), the dispatcher and the
// simulator. Verified against the simulator only. Synthetic numbers only (AGENTS.md rule 20).
func TestIntegrationBlastsEndToEnd(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	db, err := database.Open(ctx, roles.App, "sms-blasts-http-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	sim := simulator.New(simulator.Config{})
	msgs := messaging.NewService(db, sim.Capabilities())
	keys := apikey.NewService(db)
	meter := usage.NewService(db)
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	dispatcher, err := messaging.NewDispatcher(db, sim, messaging.DispatcherConfig{
		PollInterval: time.Millisecond, BatchSize: 50, Concurrency: 2, SubmitTimeout: time.Second, Lease: 5 * time.Second,
		MaxAttempts: 2, RetryBaseDelay: time.Nanosecond, RetryMaxDelay: time.Nanosecond, MaxMessageAge: time.Hour,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	deps, _ := testDeps(true)
	deps.PublicAPI = &PublicAPIDeps{Messages: msgs, Blasts: msgs, Auth: keys, RateLimiter: ratelimit.New(db)}
	deps.Portal = &PortalDeps{Billing: billing.NewService(db), Messages: msgs, Blasts: msgs, Auth: accounts, APIKeys: keys, Audit: audit.NewService(db),
		SignInLimiter: testSignInLimiter(t, db), RateLimiter: ratelimit.New(db), Usage: meter}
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
	newKey := func(tid tenancy.ID) string {
		_, token, err := keys.Create(ctx, tid, "blasts", []apikey.Scope{apikey.ScopeMessagesSend, apikey.ScopeMessagesRead}, audit.System, "")
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	api := func(method, target, token, body string, header map[string]string) (int, http.Header, []byte) {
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
		return rec.Code, rec.Header(), rec.Body.Bytes()
	}
	drain := func() {
		for range 10 {
			if _, err := dispatcher.RunOnce(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}

	tenantA := newTenant("Blasts Tenant A", "ACOMPANY")
	tenantB := newTenant("Blasts Tenant B", "BCOMPANY")
	tokenA, tokenB := newKey(tenantA), newKey(tenantB)

	// 1. Public API: a blast with a duplicate is accepted; the duplicate is counted, not sent twice.
	body := `{"sender_id":"ACOMPANY","body":"Advisory: office closed tomorrow.","client_reference":"run-1",` +
		`"recipients":["+639000000001","+639000000002","+639000000003","+639000000002"]}`
	code, hdr, b := api(http.MethodPost, "/v1/blasts", tokenA, body, map[string]string{"Idempotency-Key": "blast-1"})
	var created publicapi.Blast
	_ = json.Unmarshal(b, &created)
	if code != http.StatusAccepted || created.RecipientCount != 3 || created.DuplicateCount != 1 || created.Status != "processing" ||
		created.MessagesCreated != 0 || hdr.Get("Location") != "/v1/blasts/"+created.Id {
		t.Fatalf("create blast: %d %s", code, b)
	}
	// The same key and body replay the acceptance; another body with the key is refused.
	if code, hdr, b := api(http.MethodPost, "/v1/blasts", tokenA, body, map[string]string{"Idempotency-Key": "blast-1"}); code != http.StatusAccepted ||
		hdr.Get("Idempotent-Replayed") != "true" || !strings.Contains(string(b), created.Id) {
		t.Errorf("replay: %d %s", code, b)
	}
	if code, _, b := api(http.MethodPost, "/v1/blasts", tokenA, strings.Replace(body, "tomorrow", "today", 1),
		map[string]string{"Idempotency-Key": "blast-1"}); code != http.StatusUnprocessableEntity || problemType(t, b) != "idempotency-key-reused" {
		t.Errorf("key reused: %d %s", code, b)
	}
	// Invalid recipients refuse the whole blast.
	if code, _, b := api(http.MethodPost, "/v1/blasts", tokenA, `{"sender_id":"ACOMPANY","body":"x","recipients":["+639000000001","09000000002"]}`,
		map[string]string{"Idempotency-Key": "blast-bad"}); code != http.StatusBadRequest || !strings.Contains(string(b), `"/recipients/1"`) {
		t.Errorf("invalid recipient: %d %s", code, b)
	}

	// 2. The dispatcher creates and sends the messages; the blast completes with every status counted.
	drain()
	code, _, b = api(http.MethodGet, "/v1/blasts/"+created.Id, tokenA, "", nil)
	var got publicapi.Blast
	_ = json.Unmarshal(b, &got)
	total := 0
	for _, c := range got.StatusCounts {
		total += c.Count
	}
	if code != http.StatusOK || got.Status != "completed" || got.MessagesCreated != 3 || total != 3 {
		t.Fatalf("blast after dispatch: %d %s", code, b)
	}
	code, _, b = api(http.MethodGet, "/v1/blasts/"+created.Id+"/recipients?limit=2", tokenA, "", nil)
	var page publicapi.BlastRecipientList
	_ = json.Unmarshal(b, &page)
	if code != http.StatusOK || len(page.Data) != 2 || page.Data[0].To != "+639000000001" || page.Data[0].MessageId == nil || page.NextCursor == nil {
		t.Fatalf("recipients: %d %s", code, b)
	}
	// Each recipient's message is an ordinary message, readable through /v1/messages.
	if code, _, b := api(http.MethodGet, "/v1/messages/"+*page.Data[0].MessageId, tokenA, "", nil); code != http.StatusOK {
		t.Errorf("blast message: %d %s", code, b)
	}
	code, _, b = api(http.MethodGet, "/v1/blasts/"+created.Id+"/recipients?limit=2&cursor="+*page.NextCursor, tokenA, "", nil)
	page = publicapi.BlastRecipientList{}
	_ = json.Unmarshal(b, &page)
	if code != http.StatusOK || len(page.Data) != 1 || page.Data[0].Position != 3 || page.NextCursor != nil {
		t.Errorf("second page: %d %s", code, b)
	}

	// 3. Tenant isolation: another organization's blast is unknown.
	for _, target := range []string{"/v1/blasts/" + created.Id, "/v1/blasts/" + created.Id + "/recipients"} {
		if code, _, b := api(http.MethodGet, target, tokenB, "", nil); code != http.StatusNotFound {
			t.Errorf("tenant B reads %s: %d %s", target, code, b)
		}
	}
	if code, _, b := api(http.MethodGet, "/v1/blasts", tokenB, "", nil); code != http.StatusOK || string(b) != "{\"data\":[],\"next_cursor\":null}\n" {
		t.Errorf("tenant B lists: %d %s", code, b)
	}

	// 4. Quotas: a blast that does not fit the remaining quota is refused whole (G10-4).
	five := int64(5)
	if _, _, err := meter.UpdateQuota(ctx, tenantA, usage.QuotaChange{DailyMessages: usage.Change{Set: true, Value: &five}}, "test"); err != nil {
		t.Fatal(err)
	}
	three := `{"sender_id":"ACOMPANY","body":"x","recipients":["+639000000011","+639000000012","+639000000013"]}`
	code, hdr, b = api(http.MethodPost, "/v1/blasts", tokenA, three, map[string]string{"Idempotency-Key": "blast-quota"})
	if code != http.StatusTooManyRequests || problemReason(t, b) != "quota_exhausted" || hdr.Get("Retry-After") == "" {
		t.Errorf("over the remaining quota: %d %q %s", code, hdr.Get("Retry-After"), b)
	}
	six := make([]string, 6)
	for i := range six {
		six[i] = fmt.Sprintf(`"+6390000001%02d"`, i)
	}
	code, hdr, b = api(http.MethodPost, "/v1/blasts", tokenA, `{"sender_id":"ACOMPANY","body":"x","recipients":[`+strings.Join(six, ",")+`]}`,
		map[string]string{"Idempotency-Key": "blast-too-big"})
	if code != http.StatusTooManyRequests || problemReason(t, b) != "blast_exceeds_quota" || hdr.Get("Retry-After") != "" {
		t.Errorf("larger than the quota: %d %q %s", code, hdr.Get("Retry-After"), b)
	}
	if code, _, b := api(http.MethodGet, "/v1/blasts", tokenA, "", nil); code != http.StatusOK || strings.Count(string(b), `"id"`) != 1 {
		t.Errorf("a refused blast was stored: %d %s", code, b)
	}
	if _, _, err := meter.UpdateQuota(ctx, tenantA, usage.QuotaChange{DailyMessages: usage.Change{Set: true}}, "test"); err != nil {
		t.Fatal(err)
	}

	// 5. Portal: review (local forms normalized, invalid entries listed), send, read, report.
	if _, err := accounts.CreateUser(ctx, tenantA, "sender@blasts.example.invalid", portal.RoleSender, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.CreateUser(ctx, tenantA, "viewer@blasts.example.invalid", portal.RoleViewer, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	sender, viewer := &portalClient{t: t, h: h}, &portalClient{t: t, h: h}
	if code, b := sender.signIn("sender@blasts.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", code, b)
	}
	if code, b := viewer.signIn("viewer@blasts.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", code, b)
	}
	review := `{"sender_id":"ACOMPANY","body":"` + strings.Repeat("a", 161) + `","recipients":["0900 000 0021","639000000022","+639000000021","12345"]}`
	code, _, b = sender.send(http.MethodPost, "/portal/v1/blast-previews", review, nil)
	var pv portalapi.BlastPreview
	_ = json.Unmarshal(b, &pv)
	if code != http.StatusOK || pv.RecipientCount != 2 || pv.DuplicateCount != 1 || pv.InvalidCount != 1 || len(pv.InvalidRecipients) != 1 ||
		pv.InvalidRecipients[0].Index != 3 || pv.InvalidRecipients[0].Value != "12345" || pv.SegmentCount != 2 || pv.TotalSegments != 4 ||
		!pv.SenderIdApproved {
		t.Fatalf("preview: %d %s", code, b)
	}
	if code, _, b := sender.send(http.MethodPost, "/portal/v1/blasts", review, map[string]string{"Idempotency-Key": "portal-blast-bad"}); code != http.StatusBadRequest ||
		!strings.Contains(string(b), `"/recipients/3"`) {
		t.Errorf("portal blast with an invalid entry: %d %s", code, b)
	}
	good := `{"sender_id":"ACOMPANY","body":"Reminder: your appointment is tomorrow.","recipients":["0900 000 0021","639000000022","+639000000021"]}`
	if code, _, b := viewer.send(http.MethodPost, "/portal/v1/blasts", good, map[string]string{"Idempotency-Key": "portal-blast"}); code != http.StatusForbidden {
		t.Errorf("viewer sends a blast: %d %s", code, b)
	}
	code, _, b = sender.send(http.MethodPost, "/portal/v1/blasts", good, map[string]string{"Idempotency-Key": "portal-blast"})
	var pb portalapi.Blast
	_ = json.Unmarshal(b, &pb)
	if code != http.StatusAccepted || pb.RecipientCount != 2 || pb.DuplicateCount != 1 || pb.Channel != "portal" {
		t.Fatalf("portal blast: %d %s", code, b)
	}
	drain()
	code, _, b = viewer.do(http.MethodGet, "/portal/v1/blasts/"+pb.Id, "", nil)
	pb = portalapi.Blast{}
	_ = json.Unmarshal(b, &pb)
	if code != http.StatusOK || pb.Status != "completed" {
		t.Errorf("portal read: %d %s", code, b)
	}
	if code, _, b := viewer.do(http.MethodGet, "/portal/v1/blasts", "", nil); code != http.StatusOK || strings.Count(string(b), `"id"`) != 2 {
		t.Errorf("portal list: %d %s", code, b)
	}
	if code, _, b := viewer.do(http.MethodGet, "/portal/v1/blasts/"+pb.Id+"/recipients?status=accepted", "", nil); code != http.StatusOK ||
		string(b) != "{\"data\":[],\"next_cursor\":null}\n" {
		t.Errorf("portal recipients filtered: %d %s", code, b)
	}
	code, hdr, b = viewer.do(http.MethodGet, "/portal/v1/blasts/"+pb.Id+"/reports", "", nil)
	if code != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") ||
		hdr.Get("Content-Disposition") != `attachment; filename="`+pb.Id+`.csv"` {
		t.Fatalf("report: %d %v %s", code, hdr, b)
	}
	rows, err := csv.NewReader(strings.NewReader(string(b))).ReadAll()
	if err != nil || len(rows) != 3 || rows[1][1] != "+639000000021" || rows[2][1] != "+639000000022" || rows[1][2] == "" {
		t.Errorf("report rows = %v (%v)", rows, err)
	}
	// Another organization's portal user cannot read it.
	if _, err := accounts.CreateUser(ctx, tenantB, "viewer@b-blasts.example.invalid", portal.RoleViewer, portalTestPassword); err != nil {
		t.Fatal(err)
	}
	otherViewer := &portalClient{t: t, h: h}
	if code, b := otherViewer.signIn("viewer@b-blasts.example.invalid", portalTestPassword); code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", code, b)
	}
	for _, target := range []string{"/portal/v1/blasts/" + pb.Id, "/portal/v1/blasts/" + pb.Id + "/recipients", "/portal/v1/blasts/" + pb.Id + "/reports"} {
		if code, _, b := otherViewer.do(http.MethodGet, target, "", nil); code != http.StatusNotFound {
			t.Errorf("tenant B reads %s: %d %s", target, code, b)
		}
	}
}
