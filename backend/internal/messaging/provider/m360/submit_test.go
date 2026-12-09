package m360

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
)

// Synthetic values only (AGENTS.md §2 rule 20): no real credentials, numbers or sender IDs.
//
//nolint:gosec // G101: deliberate synthetic credentials for adapter tests.
const (
	testKey      = "synthetic-app-key"
	testSecret   = "synthetic-app-secret"
	testToken    = "synthetic-dlr-token-0123456789abcdef"
	testNumber   = "+639000000001"
	testSenderID = "SYNTHETIC"
	testAttempt  = "0193a5b2-7c4d-7e8f-9a0b-1c2d3e4f5a6b"
)

func newTestAdapter(t *testing.T, baseURL string) *Adapter {
	t.Helper()
	a, err := New(Config{BaseURL: baseURL, AppKey: testKey, AppSecret: testSecret})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

func submission(encoding string) provider.Submission {
	return provider.Submission{
		AttemptID: testAttempt, Destination: testNumber, SenderID: testSenderID,
		Body: "Synthetic test message", Encoding: encoding, SegmentCount: 1,
	}
}

func TestNewValidatesConfig(t *testing.T) {
	t.Parallel()
	cases := map[string]Config{
		"bad scheme":        {BaseURL: "ftp://127.0.0.1", AppKey: testKey, AppSecret: testSecret},
		"path":              {BaseURL: "http://127.0.0.1/v4", AppKey: testKey, AppSecret: testSecret},
		"user info":         {BaseURL: "http://u:p@127.0.0.1", AppKey: testKey, AppSecret: testSecret}, //nolint:gosec // G101: synthetic URL that must be refused
		"no key":            {BaseURL: "http://127.0.0.1", AppSecret: testSecret},
		"no secret":         {BaseURL: "http://127.0.0.1", AppKey: testKey},
		"short token":       {BaseURL: "http://127.0.0.1", AppKey: testKey, AppSecret: testSecret, DLRListenAddr: ":0", DLRToken: "short"},
		"slash in token":    {BaseURL: "http://127.0.0.1", AppKey: testKey, AppSecret: testSecret, DLRListenAddr: ":0", DLRToken: testToken + "/x"},
		"missing token":     {BaseURL: "http://127.0.0.1", AppKey: testKey, AppSecret: testSecret, DLRListenAddr: ":0"},
		"query in base URL": {BaseURL: "http://127.0.0.1?x=1", AppKey: testKey, AppSecret: testSecret},
	}
	for name, cfg := range cases {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: New accepted an invalid configuration", name)
		}
	}
	if _, err := New(Config{BaseURL: "http://127.0.0.1:8090/", AppKey: testKey, AppSecret: testSecret}); err != nil {
		t.Errorf("valid configuration refused: %v", err)
	}
}

func TestCapabilitiesAreDocumented(t *testing.T) {
	t.Parallel()
	c := newTestAdapter(t, "http://127.0.0.1").Capabilities()
	if c.MaxSegments != 10 || c.DeliveryReceipts != provider.SupportYes || c.DuplicateDetection != provider.SupportUnknown ||
		c.StatusQuery != provider.SupportUnknown || c.EncodingGSM7 != provider.SupportYes || c.EncodingUCS2 != provider.SupportYes {
		t.Errorf("unexpected capabilities %+v", c)
	}
	if !strings.Contains(c.Basis, "M360-L3-AP-001 rev. 1.2.3") {
		t.Errorf("Basis must cite the official documentation, got %q", c.Basis)
	}
}

func TestSubmitSendsTheDocumentedRequest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		encoding string
		dcs      int
	}{{"gsm7", 0}, {"ucs2", 8}} {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/v4/sms/send" || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("unexpected request %s %s %q", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
			}
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Errorf("decode: %v", err)
			}
			_, _ = io.WriteString(w, `{"code":200,"name":"OK","message":"Success","data":[{"code":201,"name":"Created","message":"Success","transid":"M360SIMTEST","to":"`+testNumber+`","telco_id":0,"message_count":1}]}`)
		}))
		res := newTestAdapter(t, srv.URL).Submit(context.Background(), submission(tc.encoding))
		srv.Close()
		if res.Outcome != provider.OutcomeAccepted || res.ProviderMessageRef != "M360SIMTEST" || res.ProviderCode != "201" {
			t.Fatalf("%s: got %+v", tc.encoding, res)
		}
		want := map[string]any{
			"app_key": testKey, "app_secret": testSecret, "from": testSenderID, "to": []any{testNumber},
			"dcs": float64(tc.dcs), "request_id": "0193a5b27c4d7e8f9a0b1c2d3e4f5a6b",
			"content": map[string]any{"text": "Synthetic test message"},
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		if string(gotJSON) != string(wantJSON) {
			t.Errorf("%s: request body\n got %s\nwant %s", tc.encoding, gotJSON, wantJSON)
		}
	}
}

func TestSubmitUnsupportedEncodingIsNotSent(t *testing.T) {
	t.Parallel()
	res := newTestAdapter(t, "http://127.0.0.1:1").Submit(context.Background(), submission("latin1"))
	if res.Outcome != provider.OutcomeNotSent || res.Retryable {
		t.Errorf("got %+v", res)
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()
	recipient := func(code int, extra string) string {
		return `{"code":200,"name":"OK","message":"Success","data":[{"code":` + itoa(code) + extra + `}]}`
	}
	cases := []struct {
		name      string
		status    int
		body      string
		outcome   provider.Outcome
		retryable bool
		code      string
	}{
		{"accepted", 200, recipient(201, `,"transid":"T1","to":"x"`), provider.OutcomeAccepted, false, "201"},
		{"accepted with HTTP 201", 201, recipient(201, `,"transid":"T1"`), provider.OutcomeAccepted, false, "201"},
		{"created without transid", 200, recipient(201, ``), provider.OutcomeUncertain, false, "M360_MISSING_TRANSID"},
		{"recipient insufficient credits", 200, recipient(400, `,"message":"Insufficient Credits."`), provider.OutcomeNotSent, true, "M360_INSUFFICIENT_CREDITS"},
		{"recipient unknown 400", 200, recipient(400, `,"message":"Something new"`), provider.OutcomeNotSent, true, "M360_RECIPIENT_400"},
		{"recipient undocumented code", 200, recipient(500, ``), provider.OutcomeUncertain, false, "RECIPIENT_500"},
		{"two results", 200, `{"code":200,"data":[{"code":201,"transid":"a"},{"code":201,"transid":"b"}]}`, provider.OutcomeUncertain, false, "M360_UNEXPECTED_RESULT_COUNT"},
		{"no results", 200, `{"code":200,"data":[]}`, provider.OutcomeUncertain, false, "M360_UNEXPECTED_RESULT_COUNT"},
		{"unreadable 2xx", 200, `<html>`, provider.OutcomeUncertain, false, "M360_UNREADABLE_RESPONSE"},
		{"sender ID not provisioned", 400, `{"code":400,"name":"Bad Request","message":"The sender ID in from field is not provisioned on your account."}`, provider.OutcomeRejected, false, "M360_SENDER_ID_NOT_PROVISIONED"},
		{"sender ID inactive", 400, `{"code":400,"message":"Bad Request","data":["The sender ID in from field is inactive"]}`, provider.OutcomeRejected, false, "M360_SENDER_ID_INACTIVE"},
		{"invalid msisdn", 400, `{"code":400,"message":"Bad Request","data":["The msisdn format in to field is invalid"]}`, provider.OutcomeRejected, false, "M360_INVALID_MSISDN"},
		{"content too long", 400, `{"code":400,"message":"The content may not be greater than 1530 characters for outbound SMS."}`, provider.OutcomeRejected, false, "M360_CONTENT_TOO_LONG"},
		{"international", 400, `{"code":400,"message":"Unauthorized to send to international (non-PH) mobile number"}`, provider.OutcomeRejected, false, "M360_INTERNATIONAL_NOT_ALLOWED"},
		{"platform not enabled", 400, `{"code":400,"message":"Unauthorized to use Platform."}`, provider.OutcomeNotSent, true, "M360_PLATFORM_NOT_ENABLED"},
		{"invalid credentials", 400, `{"code":400,"message":"The entered credentials are invalid"}`, provider.OutcomeNotSent, true, "M360_INVALID_CREDENTIALS"},
		{"missing field (our bug)", 400, `{"code":400,"name":"Bad Request","message":"Bad Request","data":["The app_key field is required."]}`, provider.OutcomeNotSent, true, "M360_HTTP_400"},
		{"unreadable 400", 400, `oops`, provider.OutcomeNotSent, true, "M360_HTTP_400"},
		{"401", 401, `{}`, provider.OutcomeNotSent, true, "HTTP_401"},
		{"404 credentials", 404, `{}`, provider.OutcomeNotSent, true, "HTTP_404"},
		{"410 test credits", 410, `{}`, provider.OutcomeNotSent, true, "HTTP_410"},
		{"503 deactivated", 503, `{}`, provider.OutcomeNotSent, true, "HTTP_503"},
		{"undocumented 429", 429, ``, provider.OutcomeNotSent, true, "HTTP_429"},
		{"undocumented 500", 500, ``, provider.OutcomeUncertain, false, "HTTP_500"},
		{"undocumented 502", 502, ``, provider.OutcomeUncertain, false, "HTTP_502"},
		{"redirect", 302, ``, provider.OutcomeUncertain, false, "HTTP_302"},
	}
	for _, tc := range cases {
		got := classify(tc.status, []byte(tc.body))
		if got.Outcome != tc.outcome || got.Retryable != tc.retryable || got.ProviderCode != tc.code {
			t.Errorf("%s: got %+v, want outcome %v retryable %v code %s", tc.name, got, tc.outcome, tc.retryable, tc.code)
		}
		if got.Outcome != provider.OutcomeAccepted && got.ProviderMessageRef != "" {
			t.Errorf("%s: a reference is set without acceptance", tc.name)
		}
	}
}

func TestSubmitConnectionRefusedIsNotSent(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens any more: the request cannot be written
	res := newTestAdapter(t, url).Submit(context.Background(), submission("gsm7"))
	if res.Outcome != provider.OutcomeNotSent || !res.Retryable || res.ProviderCode != "M360_NOT_CONNECTED" {
		t.Errorf("got %+v", res)
	}
}

func TestSubmitTimeoutAfterSendingIsUncertain(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // the request arrived
		<-release
	}))
	defer srv.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	res := newTestAdapter(t, srv.URL).Submit(ctx, submission("gsm7"))
	if res.Outcome != provider.OutcomeUncertain || res.ProviderCode != "M360_NO_RESPONSE" {
		t.Errorf("got %+v", res)
	}
}

func TestRequestIDHasNoSpecialCharacters(t *testing.T) {
	t.Parallel()
	got := requestID(testAttempt)
	if strings.ContainsAny(got, "-_ ") || len(got) != 32 {
		t.Errorf("requestID(%q) = %q", testAttempt, got)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
