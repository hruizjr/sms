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

// Prepaid credits over HTTP (Phase 4 Group 13, G13-3, G13-5, G13-7): 402 refusals in both APIs, the owner-only
// Billing endpoints and the cost estimates of the compose and blast review steps. Synthetic data only.
func TestIntegrationBillingEndToEnd(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	roles := dbtest.NewMigratedDatabase(t)
	db, err := database.Open(ctx, roles.App, "sms-billing-http-test", database.RequireApplicationRole())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	sim := simulator.New(simulator.Config{})
	msgs := messaging.NewService(db, sim.Capabilities())
	keys := apikey.NewService(db)
	accounts, err := portal.NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	ledger := billing.NewService(db)
	deps, _ := testDeps(true)
	deps.PublicAPI = &PublicAPIDeps{Messages: msgs, Blasts: msgs, Auth: keys, RateLimiter: ratelimit.New(db)}
	deps.Portal = &PortalDeps{Billing: ledger, Messages: msgs, Blasts: msgs, Auth: accounts, APIKeys: keys, Audit: audit.NewService(db),
		SignInLimiter: testSignInLimiter(t, db), RateLimiter: ratelimit.New(db), Usage: usage.NewService(db)}
	h := NewRouter(deps)

	tenants := tenancy.NewRepository(db.Pool())
	tn, err := tenants.Create(ctx, "Billing HTTP Co")
	if err != nil {
		t.Fatal(err)
	}
	tid := tn.ID
	if _, err := tenants.Activate(ctx, tid); err != nil {
		t.Fatal(err)
	}
	senderidtest.Approve(t, ctx, roles, tid, "EXAMPLECO")
	_, token, err := keys.Create(ctx, tid, "billing", []apikey.Scope{apikey.ScopeMessagesSend, apikey.ScopeMessagesRead}, audit.System, "test")
	if err != nil {
		t.Fatal(err)
	}
	signedIn := func(email string, role portal.Role) *portalClient {
		if _, err := accounts.CreateUser(ctx, tid, email, role, portalTestPassword); err != nil {
			t.Fatal(err)
		}
		c := &portalClient{t: t, h: h}
		if code, b := c.signIn(email, portalTestPassword); code != http.StatusOK {
			t.Fatalf("sign-in %s: %d %s", email, code, b)
		}
		return c
	}
	owner := signedIn("owner@billing.example.invalid", portal.RoleOwner)
	sender := signedIn("sender@billing.example.invalid", portal.RoleSender)

	seq := 0
	public := func(path, body string) (int, []byte) {
		t.Helper()
		seq++
		req := newRequest(t, http.MethodPost, path, body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", "billing-"+strconv.Itoa(seq))
		rec, b := serve(h, req)
		return rec.Code, b
	}
	const message = `{"to":"+639000000001","sender_id":"EXAMPLECO","body":"Billing test."}`
	blast := func(n int) string {
		recipients := make([]string, n)
		for i := range recipients {
			recipients[i] = `"+6390000001` + strconv.Itoa(10+i) + `"`
		}
		return `{"sender_id":"EXAMPLECO","body":"Billing test.","recipients":[` + strings.Join(recipients, ",") + `]}`
	}
	estimate := func(c *portalClient) portalapi.CostEstimate {
		t.Helper()
		code, _, b := c.send(http.MethodPost, "/portal/v1/message-estimates", `{"body":"Billing test."}`, nil)
		var est portalapi.MessageEstimate
		if code != http.StatusOK || json.Unmarshal(b, &est) != nil {
			t.Fatalf("estimate: %d %s", code, b)
		}
		return est.Cost
	}

	// 1. Without a rate nothing can be sent: 402 rate-not-configured in both APIs; the estimate says so.
	for _, tc := range []struct {
		name string
		do   func() (int, []byte)
	}{
		{"public message", func() (int, []byte) { return public("/v1/messages", message) }},
		{"public blast", func() (int, []byte) { return public("/v1/blasts", blast(2)) }},
		{"portal message", func() (int, []byte) {
			code, _, b := sender.send(http.MethodPost, "/portal/v1/messages", message, map[string]string{"Idempotency-Key": "p-1"})
			return code, b
		}},
	} {
		if code, b := tc.do(); code != http.StatusPaymentRequired || problemType(t, b) != "rate-not-configured" {
			t.Errorf("%s without a rate: %d %s", tc.name, code, b)
		}
	}
	if c := estimate(sender); c.RateConfigured || c.EstimatedCost != nil || c.RatePerSegment != nil || c.Sufficient ||
		c.AvailableBalance != "0.0000" || c.Currency != "PHP" {
		t.Errorf("estimate without a rate: %+v", c)
	}

	// 2. A rate of ₱0.35 and ₱1.05: three one-segment messages.
	if _, err := ledger.SetRate(ctx, tid, 3500, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.TopUp(ctx, tid, 10500, "OR-HTTP-1", "test"); err != nil {
		t.Fatal(err)
	}
	if c := estimate(sender); !c.RateConfigured || *c.RatePerSegment != "0.3500" || *c.EstimatedCost != "0.3500" ||
		c.AvailableBalance != "1.0500" || !c.Sufficient {
		t.Errorf("estimate with a rate: %+v", c)
	}
	// The blast review prices every sending recipient: 4 × ₱0.35 is more than ₱1.05.
	code, _, b := sender.send(http.MethodPost, "/portal/v1/blast-previews", blast(4), nil)
	var pv portalapi.BlastPreview
	if code != http.StatusOK || json.Unmarshal(b, &pv) != nil || *pv.Cost.EstimatedCost != "1.4000" || pv.Cost.Sufficient {
		t.Errorf("blast preview: %d %s", code, b)
	}
	// A blast the balance cannot cover is refused whole; one that fits is accepted.
	if code, b := public("/v1/blasts", blast(4)); code != http.StatusPaymentRequired || problemType(t, b) != "insufficient-credit" {
		t.Errorf("blast beyond the balance: %d %s", code, b)
	}
	if code, b := public("/v1/blasts", blast(2)); code != http.StatusAccepted {
		t.Fatalf("blast within the balance: %d %s", code, b)
	}
	if code, b := public("/v1/messages", message); code != http.StatusAccepted {
		t.Fatalf("message within the balance: %d %s", code, b)
	}
	// Nothing is left: both APIs refuse, and the refused portal key can be used again after a top-up.
	if code, b := public("/v1/messages", message); code != http.StatusPaymentRequired || problemType(t, b) != "insufficient-credit" {
		t.Errorf("message beyond the balance: %d %s", code, b)
	}
	if code, _, b := sender.send(http.MethodPost, "/portal/v1/messages", message, map[string]string{"Idempotency-Key": "p-2"}); code != http.StatusPaymentRequired || problemType(t, b) != "insufficient-credit" {
		t.Errorf("portal message beyond the balance: %d %s", code, b)
	}
	if _, err := ledger.TopUp(ctx, tid, 3500, "OR-HTTP-2", "test"); err != nil {
		t.Fatal(err)
	}
	if code, _, b := sender.send(http.MethodPost, "/portal/v1/messages", message, map[string]string{"Idempotency-Key": "p-2"}); code != http.StatusAccepted {
		t.Errorf("portal message after a top-up: %d %s", code, b)
	}

	// 3. The Billing page: owners only.
	for _, target := range []string{"/portal/v1/billing", "/portal/v1/billing/entries"} {
		if code, _, b := sender.do(http.MethodGet, target, "", nil); code != http.StatusForbidden {
			t.Errorf("sender GET %s: %d %s", target, code, b)
		}
	}
	code, _, b = owner.do(http.MethodGet, "/portal/v1/billing", "", nil)
	var sum portalapi.BillingSummary
	if code != http.StatusOK || json.Unmarshal(b, &sum) != nil || sum.AvailableBalance != "0.0000" || sum.ReservedBalance != "1.4000" ||
		sum.Rate == nil || sum.Rate.PerSegment != "0.3500" || sum.Currency != "PHP" {
		t.Errorf("GET billing: %d %s", code, b)
	}
	if strings.Contains(string(b), tid.String()) {
		t.Error("the billing response exposes the tenant ID")
	}
	// Entries, newest first, two per page: portal message, top-up, message, blast, top-up.
	var types []string
	var amounts []string
	target := "/portal/v1/billing/entries?limit=2"
	for pages := 0; target != ""; pages++ {
		if pages > 5 {
			t.Fatal("too many pages")
		}
		code, _, b := owner.do(http.MethodGet, target, "", nil)
		var page portalapi.BillingEntryList
		if code != http.StatusOK || json.Unmarshal(b, &page) != nil {
			t.Fatalf("GET %s: %d %s", target, code, b)
		}
		for _, e := range page.Data {
			types = append(types, string(e.Type))
			amounts = append(amounts, e.Amount)
			if e.Type == portalapi.Reservation && (e.MessageId == nil) == (e.BlastId == nil) {
				t.Errorf("reservation %+v names neither or both a message and a blast", e)
			}
			if e.Type == portalapi.TopUp && (e.Reference == nil || !strings.HasPrefix(*e.Reference, "OR-HTTP-")) {
				t.Errorf("top-up %+v without its reference", e)
			}
		}
		target = ""
		if page.NextCursor != nil {
			target = "/portal/v1/billing/entries?limit=2&cursor=" + *page.NextCursor
		}
	}
	if got := strings.Join(types, ","); got != "reservation,top_up,reservation,reservation,top_up" {
		t.Errorf("entry types %s", got)
	}
	if got := strings.Join(amounts, ","); got != "0.3500,0.3500,0.3500,0.7000,1.0500" {
		t.Errorf("entry amounts %s", got)
	}
	for _, bad := range []string{"limit=0", "limit=101", "cursor=not-a-cursor"} {
		if code, _, b := owner.do(http.MethodGet, "/portal/v1/billing/entries?"+bad, "", nil); code != http.StatusBadRequest || problemType(t, b) != "validation-error" {
			t.Errorf("GET entries?%s: %d %s", bad, code, b)
		}
	}

	// 4. Billing changes appear in the owner's audit log with their details.
	code, _, b = owner.do(http.MethodGet, "/portal/v1/audit-events?action=billing.top_up", "", nil)
	var events portalapi.AuditEventList
	if code != http.StatusOK || json.Unmarshal(b, &events) != nil || len(events.Data) != 2 ||
		events.Data[0].Details.BillingAmount == nil || *events.Data[0].Details.BillingAmount != "0.3500" ||
		*events.Data[0].Details.BillingReference != "OR-HTTP-2" {
		t.Errorf("billing.top_up audit events: %d %s", code, b)
	}
	code, _, b = owner.do(http.MethodGet, "/portal/v1/audit-events?action=billing.rate_set", "", nil)
	if code != http.StatusOK || json.Unmarshal(b, &events) != nil || len(events.Data) != 1 ||
		*events.Data[0].Details.BillingRate != "0.3500" || events.Data[0].Details.PreviousBillingRate != nil {
		t.Errorf("billing.rate_set audit events: %d %s", code, b)
	}
}
