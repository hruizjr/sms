package m360

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
)

// recordingSink is a hand-written fake receipt sink.
type recordingSink struct {
	mu       sync.Mutex
	receipts []provider.Receipt
	fail     error
}

func (s *recordingSink) Deliver(_ context.Context, providerID string, r provider.Receipt) error {
	if providerID != ID {
		return fmt.Errorf("unexpected provider %q", providerID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	s.receipts = append(s.receipts, r)
	return nil
}

func (s *recordingSink) all() []provider.Receipt {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]provider.Receipt(nil), s.receipts...)
}

func newWebhookAdapter(t *testing.T, sources ...netip.Prefix) *Adapter {
	t.Helper()
	a, err := New(Config{BaseURL: "http://127.0.0.1:1", AppKey: testKey, AppSecret: testSecret,
		DLRListenAddr: "127.0.0.1:0", DLRToken: testToken, DLRAllowedSources: sources})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

func report(status any, extra string) string {
	return fmt.Sprintf(`{"transid":"M360SIMT1","channel":"sms","from":"SYNTHETIC","to":"09000000001","status_code":%v,`+
		`"error_code":"","error_message":"","datetime":"20261209101500","session_id":"","request_id":"r1","message_count":1,"telco_id":0%s}`, status, extra)
}

func post(h http.Handler, path, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.10:40000"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestReportMapping(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status     string
		want       provider.ReceiptStatus
		identity   string
		providerCd string
		extra      string
	}{
		{"8", provider.ReceiptDelivered, "M360SIMT1:8", "8", ""},
		{"16", provider.ReceiptUndelivered, "M360SIMT1:16", "16", ""},
		{"34", provider.ReceiptExpired, "M360SIMT1:34", "34", ""},
		{`"16"`, provider.ReceiptUndelivered, "M360SIMT1:16", "16:7", `,"x":0`},
	}
	for _, tc := range cases {
		a := newWebhookAdapter(t)
		sink := &recordingSink{}
		body := report(tc.status, tc.extra)
		if tc.providerCd == "16:7" {
			body = strings.Replace(body, `"error_code":""`, `"error_code":7`, 1)
		}
		rec := post(a.ReportHandler(sink), DLRPathPrefix+testToken, "application/json; charset=utf-8", body)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"OK"`) {
			t.Fatalf("status %s: answer %d %s", tc.status, rec.Code, rec.Body.String())
		}
		got := sink.all()
		if len(got) != 1 {
			t.Fatalf("status %s: %d receipts stored", tc.status, len(got))
		}
		r := got[0]
		if r.Status != tc.want || r.ProviderMessageRef != "M360SIMT1" || r.IdentityKey != tc.identity ||
			r.ProviderStatusCode != tc.providerCd || r.ProviderReportedAt != nil || string(r.Raw) != body {
			t.Errorf("status %s: receipt %+v", tc.status, r)
		}
	}
}

func TestReportsThatCannotBeMappedAreAcknowledgedNotStored(t *testing.T) {
	t.Parallel()
	a := newWebhookAdapter(t)
	sink := &recordingSink{}
	h := a.ReportHandler(sink)
	for _, body := range []string{
		report(2, ""), // undocumented for SMS
		strings.Replace(report(8, ""), `"channel":"sms"`, `"channel":"viber"`, 1),
	} {
		if rec := post(h, DLRPathPrefix+testToken, "application/json", body); rec.Code != http.StatusOK {
			t.Errorf("answer %d for %s", rec.Code, body)
		}
	}
	if n := len(sink.all()); n != 0 {
		t.Errorf("%d receipts stored", n)
	}
	if s := a.Stats(); s.ReportsIgnored != 2 || s.ReportsStored != 0 {
		t.Errorf("stats %+v", s)
	}
}

func TestReportRefusals(t *testing.T) {
	t.Parallel()
	a := newWebhookAdapter(t)
	sink := &recordingSink{}
	h := a.ReportHandler(sink)
	cases := []struct {
		name, path, contentType, body string
		want                          int
	}{
		{"wrong token", DLRPathPrefix + "wrong-token-0123456789abcdef0123456789", "application/json", report(8, ""), http.StatusNotFound},
		{"empty token", DLRPathPrefix, "application/json", report(8, ""), http.StatusNotFound},
		{"other path", "/other", "application/json", report(8, ""), http.StatusNotFound},
		{"not json", DLRPathPrefix + testToken, "text/plain", report(8, ""), http.StatusUnsupportedMediaType},
		{"no content type", DLRPathPrefix + testToken, "", report(8, ""), http.StatusUnsupportedMediaType},
		{"malformed", DLRPathPrefix + testToken, "application/json", `{"transid":`, http.StatusBadRequest},
		{"trailing data", DLRPathPrefix + testToken, "application/json", report(8, "") + `{}`, http.StatusBadRequest},
		{"missing transid", DLRPathPrefix + testToken, "application/json", strings.Replace(report(8, ""), `"M360SIMT1"`, `""`, 1), http.StatusBadRequest},
		{"missing status", DLRPathPrefix + testToken, "application/json", `{"transid":"T","channel":"sms"}`, http.StatusBadRequest},
		{"too large", DLRPathPrefix + testToken, "application/json", `{"transid":"T","x":"` + strings.Repeat("a", maxReportBytes) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		if rec := post(h, tc.path, tc.contentType, tc.body); rec.Code != tc.want {
			t.Errorf("%s: answer %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, DLRPathPrefix+testToken, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET answered %d", rec.Code)
	}
	if n := len(sink.all()); n != 0 {
		t.Errorf("%d receipts stored from refused requests", n)
	}
}

func TestReportSourceAllowlist(t *testing.T) {
	t.Parallel()
	a := newWebhookAdapter(t, netip.MustParsePrefix("198.51.100.0/24"))
	sink := &recordingSink{}
	if rec := post(a.ReportHandler(sink), DLRPathPrefix+testToken, "application/json", report(8, "")); rec.Code != http.StatusNotFound {
		t.Errorf("a source outside the allowlist was answered %d", rec.Code)
	}
	if !a.sourceAllowed("198.51.100.7:1234") || !a.sourceAllowed("[::ffff:198.51.100.7]:1234") || a.sourceAllowed("garbage") {
		t.Error("allowlist matching is wrong")
	}
}

func TestReportSinkFailureAsksForRetry(t *testing.T) {
	t.Parallel()
	a := newWebhookAdapter(t)
	sink := &recordingSink{fail: errors.New("database unavailable")}
	if rec := post(a.ReportHandler(sink), DLRPathPrefix+testToken, "application/json", report(8, "")); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("answer %d, want 503 so that M360 retries", rec.Code)
	}
	if s := a.Stats(); s.ReportsSinkFailures != 1 {
		t.Errorf("stats %+v", s)
	}
}

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()
	// Reserve a free port, then let the adapter listen on it.
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	a, err := New(Config{BaseURL: "http://127.0.0.1:1", AppKey: testKey, AppSecret: testSecret, DLRListenAddr: addr, DLRToken: testToken})
	if err != nil {
		t.Fatal(err)
	}
	sink := &recordingSink{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx, sink) }()

	var resp *http.Response
	for i := 0; i < 50; i++ {
		req, rerr := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+addr+DLRPathPrefix+testToken, strings.NewReader(report(8, "")))
		if rerr != nil {
			t.Fatal(rerr)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err = http.DefaultClient.Do(req)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("webhook not reachable: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(sink.all()) != 1 {
		t.Fatalf("answer %d, %d receipts", resp.StatusCode, len(sink.all()))
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestRunWithoutListenAddressWaits(t *testing.T) {
	t.Parallel()
	a := newTestAdapter(t, "http://127.0.0.1:1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.Run(ctx, &recordingSink{}); err != nil {
		t.Errorf("Run returned %v", err)
	}
}

func TestRunReportsListenFailure(t *testing.T) {
	t.Parallel()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }() // test cleanup; nothing to report
	a, err := New(Config{BaseURL: "http://127.0.0.1:1", AppKey: testKey, AppSecret: testSecret, DLRListenAddr: ln.Addr().String(), DLRToken: testToken})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Run(context.Background(), &recordingSink{}); err == nil {
		t.Error("Run succeeded on a port in use")
	}
}
