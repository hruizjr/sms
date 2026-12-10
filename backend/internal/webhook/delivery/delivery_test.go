package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

var testTenant = [16]byte{9, 9, 9}

func testCipher(t *testing.T) *webhook.Cipher {
	t.Helper()
	c, err := webhook.NewCipher(bytes.Repeat([]byte{3}, webhook.KeySize)) // synthetic test key
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newTestDeliverer(t *testing.T, allowPrivate bool, timeout time.Duration) *Deliverer {
	t.Helper()
	d, err := New(nil, testCipher(t), Config{AllowPrivateDestinations: allowPrivate, Timeout: timeout}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	d.now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	return d
}

// sealedFor seals secret with the Deliverer's cipher, as the endpoint service does.
func sealedFor(t *testing.T, d *Deliverer, secret []byte) []byte {
	t.Helper()
	sealed, err := d.cipher.Seal(testTenant, secret)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func TestSendSignsAndSucceedsOn2xx(t *testing.T) {
	t.Parallel()
	secret := []byte("synthetic-test-secret-0123456789")
	var got *http.Request
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	d := newTestDeliverer(t, true, time.Second)
	payload := []byte(`{"id":"evt_X","type":"webhook.test"}`)
	o := d.send(context.Background(), testTenant, request{url: srv.URL + "/hook", eventID: "evt_X", body: payload, sealedSecret: sealedFor(t, d, secret)})
	if !o.ok || o.status != http.StatusNoContent {
		t.Fatalf("outcome = %+v", o)
	}
	if got.Method != http.MethodPost || got.Header.Get("Content-Type") != "application/json" || !bytes.Equal(body, payload) {
		t.Errorf("request = %s %s %q", got.Method, got.Header.Get("Content-Type"), body)
	}
	if got.Header.Get("webhook-id") != "evt_X" || got.Header.Get("webhook-timestamp") != "1800000000" {
		t.Errorf("headers = %v", got.Header)
	}
	if want := webhook.Sign(secret, "evt_X", 1_800_000_000, payload); got.Header.Get("webhook-signature") != want {
		t.Errorf("signature = %s, want %s", got.Header.Get("webhook-signature"), want)
	}
}

func TestSendClassifiesFailures(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error":
			w.WriteHeader(http.StatusInternalServerError)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/slow":
			time.Sleep(300 * time.Millisecond)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()
	d := newTestDeliverer(t, true, 100*time.Millisecond)
	sealed := sealedFor(t, d, []byte("synthetic-test-secret-0123456789"))
	for path, want := range map[string]outcome{
		"/error":    {status: 500, class: errHTTPStatus},
		"/redirect": {status: 302, class: errRedirect},
		"/slow":     {class: errTimeout},
	} {
		o := d.send(context.Background(), testTenant, request{url: srv.URL + path, eventID: "evt_X", body: []byte(`{}`), sealedSecret: sealed})
		if o != want {
			t.Errorf("%s: outcome = %+v, want %+v", path, o, want)
		}
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	if o := d.send(context.Background(), testTenant, request{url: closedURL, eventID: "evt_X", body: []byte(`{}`), sealedSecret: sealed}); o.class != errConnection {
		t.Errorf("closed server: outcome = %+v", o)
	}
	if o := d.send(context.Background(), testTenant, request{url: srv.URL, eventID: "evt_X", body: []byte(`{}`), sealedSecret: []byte("garbage")}); o.class != errInternal {
		t.Errorf("unreadable secret: outcome = %+v", o)
	}
}

// Without the development override, private and loopback destinations are refused before and at connection time
// (G12-6).
func TestSendRefusesPrivateDestinations(t *testing.T) {
	t.Parallel()
	called := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()
	d := newTestDeliverer(t, false, time.Second)
	sealed := sealedFor(t, d, []byte("synthetic-test-secret-0123456789"))
	for _, u := range []string{srv.URL, "http://example.com/hook"} {
		o := d.send(context.Background(), testTenant, request{url: u, eventID: "evt_X", body: []byte(`{}`), sealedSecret: sealed})
		if o.class != errBlockedDestination {
			t.Errorf("%s: outcome = %+v, want blocked_destination", u, o)
		}
	}
	if called {
		t.Error("the private destination was reached")
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()
	if c := classify(webhook.ErrBlockedDestination); c != errBlockedDestination {
		t.Errorf("blocked = %s", c)
	}
	if c := classify(context.DeadlineExceeded); c != errTimeout {
		t.Errorf("deadline = %s", c)
	}
	if c := classify(errors.New("connection refused")); c != errConnection {
		t.Errorf("other = %s", c)
	}
}

func TestBackoff(t *testing.T) {
	t.Parallel()
	d := newTestDeliverer(t, true, time.Second)
	d.jitter = func() float64 { return 1 }
	for n, want := range map[int]time.Duration{1: 30 * time.Second, 2: time.Minute, 3: 2 * time.Minute, 8: time.Hour, 50: time.Hour} {
		if got := d.backoff(n); got != want {
			t.Errorf("backoff(%d) = %s, want %s", n, got, want)
		}
	}
	d.jitter = func() float64 { return 0.5 }
	if got := d.backoff(1); got != 15*time.Second {
		t.Errorf("backoff with jitter 0.5 = %s", got)
	}
}

func TestPayload(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	status, reason, to, sender, ref := "undelivered", "provider_reported_expired", "+639000000001", "SYNTHCO", "order-1"
	row := sqlcgen.GetWebhookDeliveryRequestsRow{
		EventID: pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, EventType: webhook.EventMessageStatusChanged, EventCreatedAt: at,
		Status: &status, StatusReason: &reason, StatusUpdatedAt: &at, MessageID: pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		ClientReference: &ref, Destination: &to, SenderID: &sender, BlastID: pgtype.UUID{Bytes: [16]byte{3}, Valid: true},
	}
	b, err := payload(row)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	data, _ := got["data"].(map[string]any)
	if got["type"] != "message.status_changed" || got["created_at"] != "2026-12-10T08:00:00Z" || data == nil {
		t.Fatalf("payload = %s", b)
	}
	for k, want := range map[string]any{
		"to": to, "sender_id": sender, "client_reference": ref, "status": status, "status_category": "final",
		"status_updated_at": "2026-12-10T08:00:00Z",
	} {
		if data[k] != want {
			t.Errorf("data.%s = %v, want %v", k, data[k], want)
		}
	}
	if r, _ := data["status_reason"].(map[string]any); r["code"] != reason || r["description"] == "" {
		t.Errorf("status_reason = %v", data["status_reason"])
	}
	if id, _ := data["message_id"].(string); len(id) != 30 || id[:4] != "msg_" {
		t.Errorf("message_id = %v", data["message_id"])
	}
	if id, _ := data["blast_id"].(string); id[:6] != "blast_" {
		t.Errorf("blast_id = %v", data["blast_id"])
	}
	if bytes.Contains(b, []byte("text")) || bytes.Contains(b, []byte("body")) {
		t.Errorf("payload mentions message text: %s", b)
	}

	test := sqlcgen.GetWebhookDeliveryRequestsRow{EventID: pgtype.UUID{Bytes: [16]byte{4}, Valid: true}, EventType: webhook.EventTest, EventCreatedAt: at}
	b, err = payload(test)
	if err != nil || !bytes.Contains(b, []byte(`"data":{}`)) {
		t.Errorf("test payload = %s, %v", b, err)
	}
	if _, err := payload(sqlcgen.GetWebhookDeliveryRequestsRow{EventType: "other"}); err == nil {
		t.Error("payload accepted an unknown event type")
	}
}
