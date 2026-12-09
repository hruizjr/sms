package m360_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/m360"
	"github.com/hruizjr/sms/backend/internal/messaging/provider/m360/m360sim"
)

// TestAdapterAgainstSimulator runs the adapter end to end against the M360-compatible simulator:
// submission over HTTP, then delivery reports posted back to the adapter's webhook. Results are
// "verified against the M360-compatible simulator", not against M360 (decision log §27).
func TestAdapterAgainstSimulator(t *testing.T) {
	t.Parallel()
	//nolint:gosec // G101: deliberate synthetic credentials for the end-to-end test.
	const (
		key, secret, sender = "synthetic-app-key", "synthetic-app-secret", "SYNTHETIC"
		token               = "synthetic-dlr-token-0123456789abcdef"
	)
	sink := newSink()
	adapterCfg := m360.Config{AppKey: key, AppSecret: secret, DLRListenAddr: "127.0.0.1:0", DLRToken: token}

	// The adapter's webhook, mounted on a test server.
	var adapter *m360.Adapter
	hook := httptest.NewServer(nil)
	defer hook.Close()

	sim := m360sim.New(m360sim.Config{AppKey: key, AppSecret: secret, SenderIDs: []string{sender},
		ReportURL: hook.URL + m360.DLRPathPrefix + token, RetryDelay: 10 * time.Millisecond})
	api := httptest.NewServer(sim.Handler())
	defer api.Close()

	adapterCfg.BaseURL = api.URL
	adapter, err := m360.New(adapterCfg)
	if err != nil {
		t.Fatal(err)
	}
	hook.Config.Handler = adapter.ReportHandler(sink)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = sim.Run(ctx) }()

	cases := []struct {
		number    string
		outcome   provider.Outcome
		retryable bool
		code      string
		reports   []provider.ReceiptStatus
	}{
		{"+639000000001", provider.OutcomeAccepted, false, "201", []provider.ReceiptStatus{provider.ReceiptDelivered}},
		{"+639171234567", provider.OutcomeAccepted, false, "201", []provider.ReceiptStatus{provider.ReceiptDelivered}},
		{"+639000000010", provider.OutcomeRejected, false, "M360_INVALID_MSISDN", nil},
		{"+639000000015", provider.OutcomeNotSent, true, "M360_INSUFFICIENT_CREDITS", nil},
		{"+639000000020", provider.OutcomeNotSent, true, "HTTP_503", nil},
		{"+639000000035", provider.OutcomeUncertain, false, "HTTP_502", nil},
		{"+639000000040", provider.OutcomeAccepted, false, "201", []provider.ReceiptStatus{provider.ReceiptUndelivered}},
		{"+639000000041", provider.OutcomeAccepted, false, "201", []provider.ReceiptStatus{provider.ReceiptExpired}},
		{"+639000000050", provider.OutcomeAccepted, false, "201", []provider.ReceiptStatus{provider.ReceiptDelivered, provider.ReceiptDelivered}},
		{"+639000000060", provider.OutcomeAccepted, false, "201", nil},
		{"+639000000070", provider.OutcomeAccepted, false, "201", []provider.ReceiptStatus{provider.ReceiptUndelivered, provider.ReceiptDelivered}},
	}
	refs := map[string][]provider.ReceiptStatus{}
	for i, tc := range cases {
		res := adapter.Submit(ctx, provider.Submission{
			AttemptID: "0193a5b2-7c4d-7e8f-9a0b-00000000000" + string(rune('a'+i)), Destination: tc.number,
			SenderID: sender, Body: "Synthetic test message", Encoding: "gsm7", SegmentCount: 1,
		})
		if res.Outcome != tc.outcome || res.Retryable != tc.retryable || res.ProviderCode != tc.code {
			t.Errorf("%s: got %+v", tc.number, res)
			continue
		}
		if res.Outcome == provider.OutcomeAccepted {
			refs[res.ProviderMessageRef] = tc.reports
		}
	}

	// Uncertain: the simulator holds the connection, the dispatcher's deadline ends the wait.
	short, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	res := adapter.Submit(short, provider.Submission{AttemptID: "0193a5b2-7c4d-7e8f-9a0b-0000000000ff",
		Destination: "+639000000030", SenderID: sender, Body: "x", Encoding: "gsm7", SegmentCount: 1})
	stop()
	if res.Outcome != provider.OutcomeUncertain {
		t.Errorf("timeout: got %+v", res)
	}
	// Refusals decided by the simulator's validation.
	for _, sub := range []provider.Submission{
		{AttemptID: "a", Destination: "+639000000001", SenderID: "UNKNOWN", Body: "x", Encoding: "gsm7"},
		{AttemptID: "b", Destination: "+639000000001", SenderID: sender, Body: strings.Repeat("é", 671), Encoding: "ucs2"},
	} {
		if got := adapter.Submit(ctx, sub); got.Outcome != provider.OutcomeRejected {
			t.Errorf("sender %s, %d characters: got %+v", sub.SenderID, len([]rune(sub.Body)), got)
		}
	}

	want := 0
	for _, r := range refs {
		want += len(r)
	}
	got := sink.wait(t, want, 5*time.Second)
	byRef := map[string][]provider.ReceiptStatus{}
	for _, r := range got {
		byRef[r.ProviderMessageRef] = append(byRef[r.ProviderMessageRef], r.Status)
	}
	for ref, reports := range refs {
		if strings.Join(statuses(byRef[ref]), ",") != strings.Join(statuses(reports), ",") {
			t.Errorf("%s: reports %v, want %v", ref, byRef[ref], reports)
		}
	}
	// The duplicate report of scenario 50 carries the same identity key, so the engine records it
	// as a duplicate (messaging reliability §5).
	keys := map[string]int{}
	for _, r := range got {
		keys[r.IdentityKey]++
	}
	duplicates := 0
	for _, n := range keys {
		if n > 1 {
			duplicates++
		}
	}
	if duplicates != 1 {
		t.Errorf("%d identity keys repeated, want exactly 1 (scenario 50)", duplicates)
	}
}

func statuses(s []provider.ReceiptStatus) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = string(v)
	}
	return out
}

// sink is a hand-written fake receipt sink that can be waited on.
type sink struct {
	ch chan provider.Receipt
}

func newSink() *sink { return &sink{ch: make(chan provider.Receipt, 64)} }

func (s *sink) Deliver(_ context.Context, _ string, r provider.Receipt) error {
	s.ch <- r
	return nil
}

// wait collects n receipts, then waits briefly for unexpected extra ones.
func (s *sink) wait(t *testing.T, n int, timeout time.Duration) []provider.Receipt {
	t.Helper()
	var out []provider.Receipt
	deadline := time.After(timeout)
	for len(out) < n {
		select {
		case r := <-s.ch:
			out = append(out, r)
		case <-deadline:
			t.Fatalf("received %d of %d receipts", len(out), n)
		}
	}
	select {
	case r := <-s.ch:
		t.Errorf("unexpected extra receipt %+v", r)
	case <-time.After(200 * time.Millisecond):
	}
	return out
}
