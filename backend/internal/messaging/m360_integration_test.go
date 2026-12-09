//go:build integration

package messaging

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider/m360"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/m360/m360sim"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// TestIntegrationM360EndToEnd runs the whole engine with the M360 adapter against the M360-compatible
// simulator and a real PostgreSQL: acceptance, dispatch, submission over HTTP, delivery reports
// posted to the adapter's webhook, receipt storage and application. Results are "verified against the
// M360-compatible simulator" (decision log §27), not against M360.
func TestIntegrationM360EndToEnd(t *testing.T) {
	t.Parallel()
	//nolint:gosec // G101: deliberate synthetic credentials for the end-to-end test.
	const (
		key, secret = "synthetic-app-key", "synthetic-app-secret"
		token       = "synthetic-dlr-token-0123456789abcdef"
	)
	e := newEnv(t, nil)

	hook := httptest.NewServer(nil)
	t.Cleanup(hook.Close)
	sim := m360sim.New(m360sim.Config{AppKey: key, AppSecret: secret, SenderIDs: []string{senderID},
		ReportURL: hook.URL + m360.DLRPathPrefix + token, RetryDelay: 10 * time.Millisecond})
	api := httptest.NewServer(sim.Handler())
	t.Cleanup(api.Close)
	adapter, err := m360.New(m360.Config{BaseURL: api.URL, AppKey: key, AppSecret: secret, DLRListenAddr: "127.0.0.1:0", DLRToken: token})
	if err != nil {
		t.Fatal(err)
	}
	hook.Config.Handler = adapter.ReportHandler(e.sink) // the engine's receipt inbox
	ctx, cancel := context.WithCancel(e.ctx)
	t.Cleanup(cancel)
	go func() { _ = sim.Run(ctx) }()

	e.svc = NewService(e.app, adapter.Capabilities())
	e.d = e.dispatcher(adapter)
	tenantID := e.tenant("M360 Co")

	// G9-3: M360's 10-segment limit is enforced at acceptance (422 message-too-long at the API).
	long := e.request(tenantID, "+639000000001", "too-long")
	long.Body = strings.Repeat("a", 1531) // 11 GSM-7 segments
	if _, err := e.svc.Accept(e.ctx, tenantID, long); !errors.Is(err, ErrMessageTooLong) {
		t.Errorf("an 11-segment message: %v, want ErrMessageTooLong", err)
	}

	type want struct {
		state  State
		reason *Reason
	}
	cases := map[string]want{
		"+639000000001": {StateDelivered, nil}, // report 8: acknowledged by the telco (G9-2)
		"+639000000040": {StateUndelivered, reasonPtr(ReasonProviderReportedUndelivered)},
		"+639000000041": {StateUndelivered, reasonPtr(ReasonProviderReportedExpired)},
		"+639000000050": {StateDelivered, nil}, // duplicate report
		"+639000000010": {StateRejected, reasonPtr(ReasonProviderRejected)},
		"+639000000015": {StateFailed, reasonPtr(ReasonRetriesExhausted)}, // insufficient credits, retried
	}
	ids := map[string]MessageID{}
	for number := range cases {
		ids[number] = e.accept(tenantID, number, "k"+number).ID
	}

	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := e.d.RunOnce(e.ctx); err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
		if allFinal(t, e, tenantID, ids) || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	for number, w := range cases {
		m, err := e.svc.Get(e.ctx, tenantID, ids[number])
		if err != nil {
			t.Fatal(err)
		}
		if m.State != w.state || !sameReason(m.Reason, w.reason) {
			t.Errorf("%s: state %s reason %v, want %s %v", number, m.State, m.Reason, w.state, w.reason)
		}
	}

	// The accepted submission records M360's transid; the duplicate report is recorded as such.
	tr := e.trace(tenantID, ids["+639000000050"])
	if len(tr.Attempts) != 1 || tr.Attempts[0].ProviderID != m360.ID || tr.Attempts[0].ProviderMessageRef == nil ||
		!strings.HasPrefix(*tr.Attempts[0].ProviderMessageRef, "M360SIM") {
		t.Errorf("attempts %+v", tr.Attempts)
	}
	effects := map[string]int{}
	for _, r := range tr.Receipts {
		effects[r.Effect]++
	}
	if effects["applied"] != 1 || effects["duplicate"] != 1 {
		t.Errorf("receipt effects %v, want one applied and one duplicate", effects)
	}
	// Insufficient credits is retried up to the attempt limit, never sent.
	if tr := e.trace(tenantID, ids["+639000000015"]); len(tr.Attempts) != e.cfg.MaxAttempts {
		t.Errorf("insufficient credits: %d attempts, want %d", len(tr.Attempts), e.cfg.MaxAttempts)
	}
	if st := adapter.Stats(); st.ReportsSinkFailures != 0 || st.ReportsRefused != 0 {
		t.Errorf("webhook stats %+v", st)
	}
}

func allFinal(t *testing.T, e *env, tenantID tenancy.ID, ids map[string]MessageID) bool {
	t.Helper()
	for _, id := range ids {
		m, err := e.svc.Get(e.ctx, tenantID, id)
		if err != nil {
			t.Fatal(err)
		}
		if !m.State.IsFinal() {
			return false
		}
	}
	return true
}
