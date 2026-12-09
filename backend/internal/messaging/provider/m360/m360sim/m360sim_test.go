package m360sim

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

//nolint:gosec // G101: deliberate synthetic credentials for simulator tests.
const (
	key    = "synthetic-app-key"
	secret = "synthetic-app-secret"
	sender = "SYNTHETIC"
)

func newSim(reportURL string) *Server {
	return New(Config{AppKey: key, AppSecret: secret, SenderIDs: []string{sender}, ReportURL: reportURL, RetryDelay: 10 * time.Millisecond})
}

func send(t *testing.T, h http.Handler, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v4/sms/send", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func payload(to, text string, dcs int, from string) string {
	b, _ := json.Marshal(map[string]any{
		"app_key": key, "app_secret": secret, "from": from, "to": []string{to}, "dcs": dcs,
		"request_id": "abc123", "content": map[string]any{"text": text},
	})
	return string(b)
}

func TestSendValidation(t *testing.T) {
	t.Parallel()
	h := newSim("").Handler()
	cases := []struct {
		name    string
		body    string
		status  int
		message string
	}{
		{"missing fields", `{"to":["09000000001"]}`, 400, "Bad Request"},
		{"wrong credentials", strings.Replace(payload("09000000001", "hi", 0, sender), secret, "other", 1), 404, "Not Found"},
		{"sender not provisioned", payload("09000000001", "hi", 0, "OTHER"), 400, "The sender ID in from field is not provisioned on your account."},
		{"invalid dcs", payload("09000000001", "hi", 2, sender), 400, "The selected dcs is invalid"},
		{"too long default", payload("09000000001", strings.Repeat("a", 1531), 0, sender), 400, "The content may not be greater than 1530 characters for outbound SMS."},
		{"too long ucs2", payload("09000000001", strings.Repeat("é", 671), 8, sender), 400, "The content may not be greater than 670 characters for outbound SMS."},
		{"special request_id", strings.Replace(payload("09000000001", "hi", 0, sender), "abc123", "abc-123", 1), 400, "The special characters are not allowed in request_id"},
		{"non-PH number", payload("+12025550100", "hi", 0, sender), 400, "The msisdn format in to field is invalid"},
		{"scenario 10", payload("09000000010", "hi", 0, sender), 400, "The msisdn format in to field is invalid"},
		{"scenario 20", payload("09000000020", "hi", 0, sender), 503, "Service is deactivated"},
	}
	for _, tc := range cases {
		status, out := send(t, h, tc.body)
		if status != tc.status || out["message"] != tc.message {
			t.Errorf("%s: %d %v", tc.name, status, out)
		}
	}
	if status, out := send(t, h, `{"to":["09000000001"]}`); status != 400 || len(out["data"].([]any)) != 4 {
		t.Errorf("missing fields must be listed in data: %v", out)
	}
}

func TestSendAcceptsDocumentedFormatsAndCountsSegments(t *testing.T) {
	t.Parallel()
	s := newSim("")
	for _, to := range []string{"+639000000001", "639000000001", "09000000001", "9000000001", "+638000000001"} {
		status, out := send(t, s.Handler(), payload(to, strings.Repeat("a", 161), 0, sender))
		data, _ := out["data"].([]any)
		if status != 200 || len(data) != 1 {
			t.Fatalf("%s: %d %v", to, status, out)
		}
		r := data[0].(map[string]any)
		if r["code"] != float64(201) || !strings.HasPrefix(r["transid"].(string), "M360SIM") || r["to"] != to || r["message_count"] != float64(2) {
			t.Errorf("%s: result %v", to, r)
		}
	}
	if n := len(s.Requests()); n != 5 {
		t.Errorf("%d requests recorded", n)
	}
}

func TestSendInsufficientCreditsPerRecipient(t *testing.T) {
	t.Parallel()
	b, _ := json.Marshal(map[string]any{"app_key": key, "app_secret": secret, "from": sender,
		"to": []string{"09000000001", "09000000015"}, "content": map[string]any{"text": "hi"}})
	status, out := send(t, newSim("").Handler(), string(b))
	data := out["data"].([]any)
	if status != 200 || len(data) != 2 || data[0].(map[string]any)["code"] != float64(201) ||
		data[1].(map[string]any)["code"] != float64(400) || data[1].(map[string]any)["message"] != "Insufficient Credits." {
		t.Errorf("%d %v", status, out)
	}
}

func TestReportsAreRetriedAtMostThreeTimes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		failures   int32
		sent, fail int64
		calls      int32
	}{{2, 1, 0, 3}, {10, 0, 1, 4}} {
		var calls atomic.Int32
		hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			if calls.Add(1) <= tc.failures {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		s := newSim(hook.URL)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { _ = s.Run(ctx); close(done) }()
		if status, _ := send(t, s.Handler(), payload("09000000001", "hi", 0, sender)); status != 200 {
			t.Fatalf("send answered %d", status)
		}
		deadline := time.Now().Add(5 * time.Second)
		for s.Stats().ReportsSent+s.Stats().ReportsFailed == 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		<-done
		hook.Close()
		if st := s.Stats(); st.ReportsSent != tc.sent || st.ReportsFailed != tc.fail || calls.Load() != tc.calls {
			t.Errorf("failures %d: stats %+v, calls %d", tc.failures, st, calls.Load())
		}
	}
}

func TestReportPayloadIsDocumented(t *testing.T) {
	t.Parallel()
	got := make(chan map[string]any, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type %q", r.Header.Get("Content-Type"))
		}
		got <- m
	}))
	defer hook.Close()
	fixed := time.Date(2026, 12, 9, 2, 3, 4, 0, time.UTC)
	s := New(Config{AppKey: key, AppSecret: secret, SenderIDs: []string{sender}, ReportURL: hook.URL, Now: func() time.Time { return fixed }})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = s.Run(ctx) }()
	send(t, s.Handler(), payload("09000000040", "hi", 0, sender))
	select {
	case m := <-got:
		for _, field := range []string{"transid", "channel", "from", "to", "status_code", "error_code", "error_message", "datetime", "session_id", "request_id", "message_count", "telco_id"} {
			if _, ok := m[field]; !ok {
				t.Errorf("field %s missing", field)
			}
		}
		if m["status_code"] != float64(16) || m["channel"] != "sms" || m["datetime"] != "20261209020304" || m["request_id"] != "abc123" {
			t.Errorf("payload %v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no report")
	}
}

func TestScenarioSelection(t *testing.T) {
	t.Parallel()
	cases := map[string]string{"9000000010": "10", "9000000099": "99", "9171234567": "", "900000001": ""}
	for in, want := range cases {
		if got := scenario(in); got != want {
			t.Errorf("scenario(%s) = %q, want %q", in, got, want)
		}
	}
	if _, ok := normalizePH("+6391234"); ok {
		t.Error("a short number was accepted")
	}
}
