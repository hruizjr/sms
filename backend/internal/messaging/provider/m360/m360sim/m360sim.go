// Package m360sim is the M360-compatible simulator (decision log §26, M360-2; §27, G9-1): a local
// fake of M360's SMS API built only from M360's official documentation (M360-L3-AP-001 rev. 1.2.3;
// summary in docs/integrations/m360/integration-note.md). It lets the M360 adapter run end to end
// without M360.
//
// It reproduces the documented send endpoint (POST /v4/sms/send: request fields, per-recipient
// results, documented HTTP and error answers) and the documented delivery-report webhook (POST of the
// documented payload with SMS status codes 8, 16 and 34; the client must answer within 10 seconds and
// at most 3 retries follow). Behaviour the documentation does not state is a labelled assumption of
// the simulator, never a claim about M360 (decision log §15, S2 and S7):
//   - the HTTP status of a successful send is 200, with "code": 200 in the body (the samples);
//   - a repeated request_id is processed again (no duplicate protection assumed, S4);
//   - telco_id is 0 ("undefined") for synthetic numbers; transid starts with "M360SIM";
//   - the report "datetime" is written in UTC (the documented time zone is unknown);
//   - message_count uses 160/153 characters (dcs 0, 1) and 70/67 (dcs 3, 8) per segment.
//
// It runs locally, never connects to M360 and never sends an SMS (S6).
//
// # Scenarios
//
// Like the in-process simulator, the outcome is chosen by the destination. Numbers +639000000000 to
// +639000000099 (in any documented local format) select a scenario by their last two digits; every
// other valid Philippine number is accepted with report 8.
//
//	00-09, other  accepted; report 8 (acknowledged by the telco)
//	10            HTTP 400 "The msisdn format in to field is invalid" (rejected)
//	15            per-recipient 400 "Insufficient Credits." (not sent)
//	20            HTTP 503 "Service is deactivated" (not sent)
//	30            no answer: the connection is held until the client gives up (uncertain)
//	35            HTTP 502 (undocumented; uncertain)
//	40            accepted; report 16 (rejected by the telco)
//	41            accepted; report 34 (expired)
//	50            accepted; report 8 sent twice (duplicate)
//	60            accepted; no report (missing)
//	70            accepted; report 16, then report 8 (conflicting reports)
package m360sim

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Documented limits (Appendix C, §4.4).
const (
	maxContentDefault = 1530 // dcs 0 and 1
	maxContentWide    = 670  // dcs 3 and 8
	maxSenderID       = 11
	maxRequestID      = 100
	reportAnswerLimit = 10 * time.Second
	reportRetries     = 3
)

// Config configures the simulator. Every value is synthetic.
type Config struct {
	// AppKey and AppSecret are the synthetic credentials the simulator accepts.
	AppKey    string
	AppSecret string
	// SenderIDs are the sender IDs provisioned on the synthetic account.
	SenderIDs []string
	// ReportURL is the client's delivery-report webhook. Empty disables reports.
	ReportURL string
	// ReportDelay is how long after acceptance a report is sent.
	ReportDelay time.Duration
	// RetryDelay is the wait between report retries; zero uses one second.
	RetryDelay time.Duration
	// QueueSize bounds the reports waiting to be sent; further reports are dropped (missing). Zero
	// uses 4096.
	QueueSize int
	// HTTPClient sends reports; nil uses a client with the documented 10-second limit.
	HTTPClient *http.Client
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

// Server is the simulator. Handler serves the send API; Run sends delivery reports.
type Server struct {
	cfg     Config
	reports chan scheduledReport

	mu       sync.Mutex
	requests []Request

	sent, failed, dropped atomic.Int64
}

// Request is a send request as the simulator received it (for tests).
type Request struct {
	From      string
	To        []string
	DCS       int
	RequestID string
	Text      string
}

// New returns a simulator.
func New(cfg Config) *Server {
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 4096
	}
	if cfg.RetryDelay <= 0 {
		cfg.RetryDelay = time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: reportAnswerLimit}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Server{cfg: cfg, reports: make(chan scheduledReport, cfg.QueueSize)}
}

// Handler returns the send API handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v4/sms/send", s.send)
	return mux
}

type sendRequest struct {
	AppKey    *string         `json:"app_key"`
	AppSecret *string         `json:"app_secret"`
	From      *string         `json:"from"`
	To        json.RawMessage `json:"to"`
	DCS       *int            `json:"dcs"`
	RequestID string          `json:"request_id"`
	Content   *struct {
		Text *string `json:"text"`
	} `json:"content"`
}

type recipientResult struct {
	Code         int    `json:"code"`
	Name         string `json:"name"`
	Message      string `json:"message"`
	TransID      string `json:"transid"`
	To           string `json:"to"`
	TelcoID      *int   `json:"telco_id,omitempty"`
	MessageCount *int   `json:"message_count,omitempty"`
}

var (
	requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9]*$`)
	// Appendix B: local numbers start with 9 or 8 and have 10 digits after the country code. One
	// example in the document ("827240057") has 9 digits; the simulator follows the other, consistent
	// examples. TODO(telco-confirm): the length of numbers starting with 8.
	localPHPattern = regexp.MustCompile(`^[89][0-9]{9}$`)
)

func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		badRequest(w, "Bad Request", nil)
		return
	}
	var req sendRequest
	if err := json.Unmarshal(body, &req); err != nil {
		badRequest(w, "Bad Request", nil)
		return
	}
	// Field presence, in the order of the documented messages (Appendix A).
	var missing []string
	if req.AppKey == nil || *req.AppKey == "" {
		missing = append(missing, "The app_key field is required.")
	}
	if req.AppSecret == nil || *req.AppSecret == "" {
		missing = append(missing, "The app_secret field is required.")
	}
	if len(req.To) == 0 || string(req.To) == "null" {
		missing = append(missing, "The to field is required.")
	}
	if req.From == nil || *req.From == "" {
		missing = append(missing, "The from field is required.")
	}
	if req.Content == nil || req.Content.Text == nil || *req.Content.Text == "" {
		missing = append(missing, "The content.text is required.")
	}
	if len(missing) > 0 {
		badRequest(w, "Bad Request", missing)
		return
	}
	if *req.AppKey != s.cfg.AppKey || *req.AppSecret != s.cfg.AppSecret {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "name": "Not Found", "message": "Not Found"})
		return
	}
	var to []string
	if err := json.Unmarshal(req.To, &to); err != nil || len(to) == 0 {
		badRequest(w, "The data type of to field is invalid", nil)
		return
	}
	if !slices.Contains(s.cfg.SenderIDs, *req.From) || utf8.RuneCountInString(*req.From) > maxSenderID {
		badRequest(w, "The sender ID in from field is not provisioned on your account.", nil)
		return
	}
	dcs := 0
	if req.DCS != nil {
		dcs = *req.DCS
	}
	if dcs != 0 && dcs != 1 && dcs != 3 && dcs != 8 {
		badRequest(w, "The selected dcs is invalid", nil)
		return
	}
	limit := maxContentDefault
	if dcs == 3 || dcs == 8 {
		limit = maxContentWide
	}
	text := *req.Content.Text
	if utf8.RuneCountInString(text) > limit {
		badRequest(w, fmt.Sprintf("The content may not be greater than %d characters for outbound SMS.", limit), nil)
		return
	}
	if len(req.RequestID) > maxRequestID || !requestIDPattern.MatchString(req.RequestID) {
		badRequest(w, "The special characters are not allowed in request_id", nil)
		return
	}
	normalized := make([]string, len(to))
	for i, n := range to {
		local, ok := normalizePH(n)
		if !ok {
			badRequest(w, "The msisdn format in to field is invalid", nil)
			return
		}
		normalized[i] = local
	}
	s.record(Request{From: *req.From, To: to, DCS: dcs, RequestID: req.RequestID, Text: text})

	// Whole-request scenarios, decided by the first recipient.
	switch scenario(normalized[0]) {
	case "10":
		badRequest(w, "The msisdn format in to field is invalid", nil)
		return
	case "20":
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"code": 503, "name": "Service Unavailable", "message": "Service is deactivated"})
		return
	case "30":
		// Hold the connection until the client gives up: an ambiguous outcome.
		<-r.Context().Done()
		return
	case "35":
		w.WriteHeader(http.StatusBadGateway)
		return
	}

	segments := countSegments(text, dcs)
	results := make([]recipientResult, len(to))
	for i, original := range to {
		transid := "M360SIM" + randomHex(12)
		if scenario(normalized[i]) == "15" {
			results[i] = recipientResult{Code: 400, Name: "Bad Request", Message: "Insufficient Credits.", TransID: transid, To: original}
			continue
		}
		telco, count := 0, segments
		results[i] = recipientResult{Code: 201, Name: "Created", Message: "Success", TransID: transid, To: original, TelcoID: &telco, MessageCount: &count}
		s.scheduleReports(scenario(normalized[i]), report{
			TransID: transid, Channel: "sms", From: *req.From, To: original, RequestID: req.RequestID,
			MessageCount: segments, TelcoID: 0,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": 200, "name": "OK", "message": "Success", "data": results})
}

// report is the documented delivery-report payload (§4.4).
type report struct {
	TransID      string `json:"transid"`
	Channel      string `json:"channel"`
	From         string `json:"from"`
	To           string `json:"to"`
	StatusCode   int    `json:"status_code"`
	ErrorCode    string `json:"error_code"`
	ErrorMessage string `json:"error_message"`
	Datetime     string `json:"datetime"`
	SessionID    string `json:"session_id"`
	RequestID    string `json:"request_id"`
	MessageCount int    `json:"message_count"`
	TelcoID      int    `json:"telco_id"`
}

type scheduledReport struct {
	at     time.Time
	report report
}

func (s *Server) scheduleReports(sc string, base report) {
	var codes []int
	switch sc {
	case "40":
		codes = []int{16}
	case "41":
		codes = []int{34}
	case "50":
		codes = []int{8, 8}
	case "60":
		codes = nil
	case "70":
		codes = []int{16, 8}
	default:
		codes = []int{8}
	}
	if s.cfg.ReportURL == "" {
		return
	}
	at := s.cfg.Now().Add(s.cfg.ReportDelay)
	for i, code := range codes {
		r := base
		r.StatusCode = code
		if code == 16 {
			r.ErrorMessage = "Rejected by the telco provider (simulated)"
		}
		select {
		case s.reports <- scheduledReport{at: at.Add(time.Duration(i) * time.Millisecond), report: r}:
		default:
			s.dropped.Add(1)
		}
	}
}

// Run sends scheduled delivery reports until ctx is done. Each report is posted with the documented
// 10-second answer limit and retried at most 3 times when the client does not answer 2xx.
func (s *Server) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case item := <-s.reports:
			if wait := item.at.Sub(s.cfg.Now()); wait > 0 {
				t := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					t.Stop()
					return nil
				case <-t.C:
				}
			}
			s.deliver(ctx, item.report)
		}
	}
}

func (s *Server) deliver(ctx context.Context, r report) {
	r.Datetime = s.cfg.Now().UTC().Format("20060102150405")
	body, err := json.Marshal(r)
	if err != nil {
		s.failed.Add(1)
		return
	}
	for attempt := 0; attempt <= reportRetries; attempt++ {
		if attempt > 0 {
			t := time.NewTimer(s.cfg.RetryDelay)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
		if s.post(ctx, body) {
			s.sent.Add(1)
			return
		}
	}
	s.failed.Add(1)
}

func (s *Server) post(ctx context.Context, body []byte) bool {
	reqCtx, cancel := context.WithTimeout(ctx, reportAnswerLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.cfg.ReportURL, bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16)) // drain; errors do not matter
	_ = resp.Body.Close()                                        // nothing to do with a close error
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// Stats reports how many delivery reports were sent, given up after retries, or dropped.
type Stats struct{ ReportsSent, ReportsFailed, ReportsDropped int64 }

// Stats returns a snapshot of the counters.
func (s *Server) Stats() Stats {
	return Stats{ReportsSent: s.sent.Load(), ReportsFailed: s.failed.Load(), ReportsDropped: s.dropped.Load()}
}

// Requests returns a copy of every accepted-for-processing send request, in order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) record(r Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
}

// normalizePH accepts the documented Philippine formats (Appendix B) and returns the number as
// ten digits starting with 9 or 8. Non-Philippine numbers are not served (D-043).
func normalizePH(n string) (string, bool) {
	n = strings.TrimSpace(n)
	for _, prefix := range []string{"+63", "63", "0"} {
		if rest, ok := strings.CutPrefix(n, prefix); ok {
			n = rest
			break
		}
	}
	if !localPHPattern.MatchString(n) {
		return "", false
	}
	return n, true
}

// scenario returns the two-digit scenario of a normalized number, or "" outside the synthetic range
// 9000000000 to 9000000099.
func scenario(local string) string {
	if rest, ok := strings.CutPrefix(local, "90000000"); ok && len(rest) == 2 {
		return rest
	}
	return ""
}

// countSegments is the simulator's own synthetic segment count (see the package documentation).
func countSegments(text string, dcs int) int {
	n := utf8.RuneCountInString(text)
	single, multi := 160, 153
	if dcs == 3 || dcs == 8 {
		single, multi = 70, 67
	}
	if n <= single {
		return 1
	}
	return (n + multi - 1) / multi
}

func badRequest(w http.ResponseWriter, message string, data []string) {
	body := map[string]any{"code": 400, "name": "Bad Request", "message": message}
	if data != nil {
		body["data"] = data
	}
	writeJSON(w, http.StatusBadRequest, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client may have gone; nothing to do
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read never fails on supported platforms
	return strings.ToUpper(hex.EncodeToString(b))
}
