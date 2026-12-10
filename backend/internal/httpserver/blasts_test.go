package httpserver

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Unit tests of the blast handlers of the public API with a fake service, and of the CSV report helpers.
// Synthetic numbers only (AGENTS.md rule 20).

type fakeBlasts struct {
	accepted  []messaging.BlastRequest
	acceptRes messaging.BlastAcceptResult
	acceptErr error
	get       messaging.Blast
	getErr    error
	pages     map[string][]messaging.BlastRecipient // by cursor
	next      map[string]string
	filters   []messaging.BlastRecipientFilter
	listErr   error
	tenant    tenancy.ID
}

func (f *fakeBlasts) AcceptBlast(_ context.Context, tenantID tenancy.ID, req messaging.BlastRequest) (messaging.BlastAcceptResult, error) {
	f.tenant = tenantID
	f.accepted = append(f.accepted, req)
	return f.acceptRes, f.acceptErr
}

func (f *fakeBlasts) GetBlast(_ context.Context, tenantID tenancy.ID, _ messaging.BlastID) (messaging.Blast, error) {
	f.tenant = tenantID
	return f.get, f.getErr
}

func (f *fakeBlasts) ListBlasts(_ context.Context, tenantID tenancy.ID, _ int, _ string) ([]messaging.Blast, string, error) {
	f.tenant = tenantID
	return []messaging.Blast{f.get}, "", f.listErr
}

func (f *fakeBlasts) ListBlastRecipients(_ context.Context, tenantID tenancy.ID, _ messaging.BlastID, filter messaging.BlastRecipientFilter) ([]messaging.BlastRecipient, string, error) {
	f.tenant = tenantID
	f.filters = append(f.filters, filter)
	if f.listErr != nil {
		return nil, "", f.listErr
	}
	return f.pages[filter.Cursor], f.next[filter.Cursor], nil
}

var sampleBlast = messaging.Blast{
	ID: messaging.BlastID{0x01, 0x93, 9, 9, 9, 9, 0x70, 9, 0x80, 9, 9, 9, 9, 9, 9, 9}, SenderID: "EXAMPLECO",
	Encoding: messaging.EncodingGSM7, SegmentCount: 1, RecipientCount: 2, DuplicateCount: 1, Channel: "api",
	Status: messaging.BlastProcessing, AcceptedAt: time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC),
	StatusCounts: map[messaging.Status]int64{messaging.StatusAccepted: 2},
}

func blastsRouter(svc BlastService, rates RequestRateLimiter) http.Handler {
	deps, _ := testDeps(true)
	deps.PublicAPI = &PublicAPIDeps{Messages: &fakeMessages{}, Blasts: svc, Auth: allScopes(), RateLimiter: rates}
	return NewRouter(deps)
}

const validBlastBody = `{"sender_id":"EXAMPLECO","body":"Hello","recipients":["+639000000001","+639000000002","+639000000001"]}`

func TestParseBlastRequest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		body      string
		withRef   bool
		malformed bool
		errors    []string // "pointer code"
	}{
		{"valid", validBlastBody, true, false, nil},
		{"valid with reference", `{"sender_id":"S","body":"x","client_reference":"run-1","recipients":["+639000000001"]}`, true, false, nil},
		{"not JSON", `{"sender_id":`, true, true, nil},
		{"trailing data", validBlastBody + ` {}`, true, true, nil},
		{"array", `[1]`, true, false, []string{" invalid_type"}},
		{"empty object", `{}`, true, false, []string{"/sender_id required", "/body required", "/recipients required"}},
		{"null recipients", `{"sender_id":"S","body":"x","recipients":null}`, true, false, []string{"/recipients invalid_type"}},
		{"recipients not an array", `{"sender_id":"S","body":"x","recipients":"+639000000001"}`, true, false, []string{"/recipients invalid_type"}},
		{"no recipients", `{"sender_id":"S","body":"x","recipients":[]}`, true, false, []string{"/recipients too_short"}},
		{"non-string recipients", `{"sender_id":"S","body":"x","recipients":["+639000000001",7,null]}`, true, false,
			[]string{"/recipients/1 invalid_type", "/recipients/2 invalid_type"}},
		{"field formats", `{"sender_id":"","body":"` + strings.Repeat("é", 1601) + `","client_reference":"has space","recipients":["+639000000001"]}`,
			true, false, []string{"/sender_id too_short", "/body too_long", "/client_reference invalid_format"}},
		{"client reference not allowed in the portal", `{"sender_id":"S","body":"x","client_reference":"r","recipients":["+639000000001"]}`,
			false, false, []string{"/client_reference unknown_field"}},
		{"unknown fields", `{"sender_id":"S","body":"x","recipients":["+639000000001"],"to":"x","a/b":1}`, true, false,
			[]string{"/a~1b unknown_field", "/to unknown_field"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, errs, malformed := parseBlastRequest([]byte(tc.body), tc.withRef)
			if malformed != tc.malformed {
				t.Fatalf("malformed = %v", malformed)
			}
			got := make([]string, len(errs))
			for i, e := range errs {
				got[i] = deref(e.Pointer) + " " + e.Code
			}
			if strings.Join(got, ",") != strings.Join(tc.errors, ",") {
				t.Fatalf("errors = %v, want %v", got, tc.errors)
			}
		})
	}

	t.Run("too many recipients", func(t *testing.T) {
		t.Parallel()
		items := make([]string, messaging.MaxBlastRecipients+1)
		for i := range items {
			items[i] = `"+639000000001"`
		}
		_, errs, _ := parseBlastRequest([]byte(`{"sender_id":"S","body":"x","recipients":[`+strings.Join(items, ",")+`]}`), true)
		if len(errs) != 1 || deref(errs[0].Pointer) != "/recipients" || errs[0].Code != "too_long" {
			t.Fatalf("errors = %+v", errs)
		}
	})
}

func TestCreateBlast(t *testing.T) {
	t.Parallel()

	t.Run("accepted", func(t *testing.T) {
		t.Parallel()
		svc := &fakeBlasts{acceptRes: messaging.BlastAcceptResult{Blast: sampleBlast}}
		rates := &fakeRates{}
		req := authedRequest(t, http.MethodPost, "/v1/blasts", validBlastBody)
		req.Header.Set("Idempotency-Key", "blast-1")
		rec, body := serve(blastsRouter(svc, rates), req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("status %d: %s", rec.Code, body)
		}
		if got := rec.Header().Get("Location"); got != "/v1/blasts/"+sampleBlast.ID.String() {
			t.Errorf("Location = %q", got)
		}
		if len(svc.accepted) != 1 || svc.tenant != testTenant || svc.accepted[0].IdempotencyKey != "blast-1" ||
			len(svc.accepted[0].Recipients) != 3 || svc.accepted[0].Origin.Channel != usage.ChannelAPI {
			t.Fatalf("accepted = %+v", svc.accepted)
		}
		// One submit token for the whole blast.
		if len(rates.taken) != 1 || rates.taken[0] != ratelimit.OperationSubmit {
			t.Errorf("rate limit taken = %v", rates.taken)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		counts, _ := got["status_counts"].([]any)
		if got["status"] != "processing" || got["recipient_count"] != float64(2) || len(counts) != len(statusOrder) {
			t.Fatalf("body = %s", body)
		}
	})

	t.Run("public API does not normalize local numbers", func(t *testing.T) {
		t.Parallel()
		svc := &fakeBlasts{acceptRes: messaging.BlastAcceptResult{Blast: sampleBlast}}
		req := authedRequest(t, http.MethodPost, "/v1/blasts", `{"sender_id":"S","body":"x","recipients":["09000000001"]}`)
		req.Header.Set("Idempotency-Key", "k")
		serve(blastsRouter(svc, &fakeRates{}), req)
		if len(svc.accepted) != 1 || svc.accepted[0].Recipients[0] != "09000000001" {
			t.Fatalf("accepted = %+v", svc.accepted)
		}
	})

	tests := []struct {
		name       string
		err        error
		status     int
		slug       string
		reason     string
		retryAfter string
		errors     []string
	}{
		{"invalid recipients", &messaging.InvalidRecipientsError{Total: 2, Problems: []messaging.RecipientProblem{
			{Index: 0, Code: messaging.RecipientInvalidPhoneNumber}, {Index: 4, Code: messaging.RecipientDestinationNotSupported}}},
			400, "validation-error", "", "", []string{"/recipients/0 invalid_phone_number", "/recipients/4 destination_not_supported"}},
		{"quota exhausted", &usage.QuotaExceededError{Reason: usage.ReasonQuotaExhausted, RetryAfter: 90 * time.Second},
			429, "quota-exceeded", "quota_exhausted", "90", nil},
		{"blast larger than a quota", &usage.QuotaExceededError{Reason: usage.ReasonBlastExceedsQuota},
			429, "quota-exceeded", "blast_exceeds_quota", "", nil},
		{"counters busy", usage.ErrBusy, 503, "about:blank", "", "1", nil},
		{"key reused", messaging.ErrIdempotencyKeyReused, 422, "idempotency-key-reused", "", "", nil},
		{"in progress", messaging.ErrIdempotencyInProgress, 409, "idempotency-request-in-progress", "", "1", nil},
		{"sender not approved", messaging.ErrSenderIDNotApproved, 422, "sender-id-not-approved", "", "", nil},
		{"too long", messaging.ErrMessageTooLong, 422, "message-too-long", "", "", nil},
		{"unexpected", errors.New("boom"), 500, "about:blank", "", "", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := authedRequest(t, http.MethodPost, "/v1/blasts", validBlastBody)
			req.Header.Set("Idempotency-Key", "k")
			rec, body := serve(blastsRouter(&fakeBlasts{acceptErr: tc.err}, &fakeRates{}), req)
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.status, body)
			}
			var p struct {
				Type   string `json:"type"`
				Reason string `json:"reason"`
				Errors []struct {
					Pointer string `json:"pointer"`
					Code    string `json:"code"`
				} `json:"errors"`
			}
			if err := json.Unmarshal(body, &p); err != nil {
				t.Fatal(err)
			}
			if (p.Type != tc.slug && !strings.HasSuffix(p.Type, "/"+tc.slug)) || p.Reason != tc.reason || rec.Header().Get("Retry-After") != tc.retryAfter {
				t.Fatalf("problem = %+v, Retry-After %q: %s", p, rec.Header().Get("Retry-After"), body)
			}
			got := make([]string, len(p.Errors))
			for i, e := range p.Errors {
				got[i] = e.Pointer + " " + e.Code
			}
			if strings.Join(got, ",") != strings.Join(tc.errors, ",") {
				t.Fatalf("errors = %v, want %v", got, tc.errors)
			}
		})
	}
}

func TestBlastRequestBodyLimit(t *testing.T) {
	t.Parallel()
	// A body above the 1 MiB limit of other requests and below the 4 MiB limit of blasts.
	recipients := make([]string, 70_000)
	for i := range recipients {
		recipients[i] = fmt.Sprintf(`"+6390%08d"`, i)
	}
	large := `{"sender_id":"S","body":"x","recipients":[` + strings.Join(recipients, ",") + `]}`
	if len(large) <= MaxRequestBodyBytes || len(large) >= MaxBlastRequestBytes {
		t.Fatalf("test body is %d bytes", len(large))
	}
	svc := &fakeBlasts{acceptRes: messaging.BlastAcceptResult{Blast: sampleBlast}}
	req := authedRequest(t, http.MethodPost, "/v1/blasts", large)
	req.Header.Set("Idempotency-Key", "k")
	if rec, body := serve(blastsRouter(svc, &fakeRates{}), req); rec.Code != http.StatusAccepted {
		t.Fatalf("blast: status %d: %s", rec.Code, body)
	}
	req = authedRequest(t, http.MethodPost, "/v1/blasts", large[:len(large)-1]+strings.Repeat(" ", MaxBlastRequestBytes)+"}")
	req.Header.Set("Idempotency-Key", "k")
	if rec, body := serve(blastsRouter(svc, &fakeRates{}), req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized blast: status %d: %s", rec.Code, body)
	}
	req = authedRequest(t, http.MethodPost, "/v1/messages", large)
	req.Header.Set("Idempotency-Key", "k")
	if rec, body := serve(blastsRouter(svc, &fakeRates{}), req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("message: status %d: %s", rec.Code, body)
	}
}

func TestBlastRoutesWithoutService(t *testing.T) {
	t.Parallel()
	deps, _ := testDeps(true)
	deps.PublicAPI = &PublicAPIDeps{Messages: &fakeMessages{}, Auth: allScopes(), RateLimiter: &fakeRates{}}
	h := NewRouter(deps)
	req := authedRequest(t, http.MethodGet, "/v1/blasts", "")
	if rec, body := serve(h, req); rec.Code != http.StatusNotFound {
		t.Fatalf("status %d: %s", rec.Code, body)
	}
}

func TestGetBlastAndRecipients(t *testing.T) {
	t.Parallel()
	mid := messaging.MessageID{0x01, 0x93, 1, 1, 1, 1, 0x70, 1, 0x80, 1, 1, 1, 1, 1, 1, 1}
	at := time.Date(2026, 12, 9, 8, 0, 5, 0, time.UTC)
	reason := messaging.Reason("submission_uncertain")
	svc := &fakeBlasts{
		get: sampleBlast, getErr: nil,
		pages: map[string][]messaging.BlastRecipient{"": {
			{Position: 1, Destination: "+639000000001", MessageID: &mid, Status: messaging.StatusDelivered, StatusUpdatedAt: &at},
			{Position: 2, Destination: "+639000000002", Status: messaging.StatusAccepted, Reason: &reason},
		}},
		next: map[string]string{"": "next-page"},
	}
	h := blastsRouter(svc, &fakeRates{})
	rec, body := serve(h, authedRequest(t, http.MethodGet, "/v1/blasts/"+sampleBlast.ID.String(), ""))
	if rec.Code != http.StatusOK || !strings.Contains(string(body), sampleBlast.ID.String()) {
		t.Fatalf("get: status %d: %s", rec.Code, body)
	}
	rec, body = serve(h, authedRequest(t, http.MethodGet, "/v1/blasts/"+sampleBlast.ID.String()+"/recipients?status=delivered&limit=2", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("recipients: status %d: %s", rec.Code, body)
	}
	if f := svc.filters[len(svc.filters)-1]; f.Limit != 2 || f.Status == nil || *f.Status != messaging.StatusDelivered {
		t.Fatalf("filter = %+v", f)
	}
	var page struct {
		Data []struct {
			MessageID       *string `json:"message_id"`
			StatusUpdatedAt *string `json:"status_updated_at"`
		} `json:"data"`
		NextCursor *string `json:"next_cursor"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 2 || page.Data[0].MessageID == nil || page.Data[1].MessageID != nil || page.Data[1].StatusUpdatedAt != nil ||
		page.NextCursor == nil || *page.NextCursor != "next-page" {
		t.Fatalf("page = %s", body)
	}

	for path, want := range map[string]int{
		"/v1/blasts/not%20an%20id": 400,
		"/v1/blasts/blast_unknown": 404,
		"/v1/blasts/" + sampleBlast.ID.String() + "/recipients?status=nope": 400,
		"/v1/blasts/" + sampleBlast.ID.String() + "/recipients?limit=1001":  400,
	} {
		if rec, body := serve(h, authedRequest(t, http.MethodGet, path, "")); rec.Code != want {
			t.Errorf("%s: status %d, want %d: %s", path, rec.Code, want, body)
		}
	}
	notFoundSvc := &fakeBlasts{getErr: messaging.ErrBlastNotFound, listErr: messaging.ErrBlastNotFound}
	h = blastsRouter(notFoundSvc, &fakeRates{})
	for _, path := range []string{"/v1/blasts/" + sampleBlast.ID.String(), "/v1/blasts/" + sampleBlast.ID.String() + "/recipients"} {
		if rec, body := serve(h, authedRequest(t, http.MethodGet, path, "")); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d: %s", path, rec.Code, body)
		}
	}
}

func TestCSVCell(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"", ""},
		{"+639000000001", "+639000000001"},
		{"delivered", "delivered"},
		{"=HYPERLINK(\"x\")", "'=HYPERLINK(\"x\")"},
		{"+1+1", "'+1+1"},
		{"+SUM(A1)", "'+SUM(A1)"},
		{"-1", "'-1"},
		{"@cmd", "'@cmd"},
		{"\tx", "'\tx"},
		{"\rx", "'\rx"},
		{"a=b", "a=b"},
	}
	for _, tt := range tests {
		if got := csvCell(tt.in); got != tt.want {
			t.Errorf("csvCell(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWriteBlastReport(t *testing.T) {
	t.Parallel()
	mid := messaging.MessageID{0x01, 0x93, 1, 1, 1, 1, 0x70, 1, 0x80, 1, 1, 1, 1, 1, 1, 1}
	at := time.Date(2026, 12, 9, 8, 0, 5, 0, time.FixedZone("PHT", 8*3600))
	reason := messaging.Reason("=evil")
	first := []messaging.BlastRecipient{
		{Position: 1, Destination: "+639000000001", MessageID: &mid, Status: messaging.StatusDelivered, StatusUpdatedAt: &at},
	}
	pages := map[string][]messaging.BlastRecipient{"c2": {{Position: 2, Destination: "+639000000002", Status: messaging.StatusAccepted, Reason: &reason}}}
	var fetched []string
	var out bytes.Buffer
	err := writeBlastReport(context.Background(), &out, first, "c2", func(cursor string) ([]messaging.BlastRecipient, string, error) {
		fetched = append(fetched, cursor)
		return pages[cursor], "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(fetched, ",") != "c2" {
		t.Fatalf("fetched = %v", fetched)
	}
	rows, err := csv.NewReader(&out).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"position", "to", "message_id", "status", "status_category", "status_reason", "status_updated_at"},
		{"1", "+639000000001", mid.String(), "delivered", "final", "", "2026-12-09T00:00:05Z"},
		{"2", "+639000000002", "", "accepted", "in_progress", "'=evil", ""},
	}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("rows =\n%v\nwant\n%v", rows, want)
	}

	t.Run("a failing page ends the report", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("boom")
		err := writeBlastReport(context.Background(), &bytes.Buffer{}, first, "c2", func(string) ([]messaging.BlastRecipient, string, error) {
			return nil, "", boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
