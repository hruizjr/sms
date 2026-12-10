package m360

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
)

// sendRequest is the documented SMS send payload (§4.1 a). One recipient per request (G9-8).
type sendRequest struct {
	AppKey    string      `json:"app_key"`
	AppSecret string      `json:"app_secret"`
	From      string      `json:"from"`
	To        []string    `json:"to"`
	DCS       int         `json:"dcs"`
	RequestID string      `json:"request_id"`
	Content   sendContent `json:"content"`
}

type sendContent struct {
	Text string `json:"text"`
}

// sendResponse is the documented response envelope. data holds one object per recipient on
// success, or strings describing a payload error on a 400 (§4.1 a, sample responses).
type sendResponse struct {
	Code    int               `json:"code"`
	Name    string            `json:"name"`
	Message string            `json:"message"`
	Data    []json.RawMessage `json:"data"`
}

type recipientResult struct {
	Code         int    `json:"code"`
	Name         string `json:"name"`
	Message      string `json:"message"`
	TransID      string `json:"transid"`
	To           string `json:"to"`
	TelcoID      *int   `json:"telco_id"`
	MessageCount *int   `json:"message_count"`
}

// maxResponseBytes bounds how much of a response is read.
const maxResponseBytes = 1 << 20

// Submit implements provider.Provider. It never returns an unclassified error (decision G9-9).
func (a *Adapter) Submit(ctx context.Context, sub provider.Submission) provider.SubmitResult {
	dcs, ok := dcsFor(sub.Encoding)
	if !ok {
		// The engine only produces gsm7 and ucs2; anything else is a programming error, and
		// nothing was sent.
		return provider.SubmitResult{Outcome: provider.OutcomeNotSent, ProviderCode: "M360_LOCAL_UNSUPPORTED_ENCODING"}
	}
	body, err := json.Marshal(sendRequest{
		AppKey:    a.cfg.AppKey,
		AppSecret: a.cfg.AppSecret,
		From:      sub.SenderID,
		To:        []string{sub.Destination},
		DCS:       dcs,
		RequestID: requestID(sub.AttemptID),
		Content:   sendContent{Text: sub.Body},
	})
	if err != nil {
		return provider.SubmitResult{Outcome: provider.OutcomeNotSent, ProviderCode: "M360_LOCAL_ENCODE_ERROR"}
	}

	// wrote records whether the request was fully written: an error after that point may follow a
	// transmission (ambiguous), an error before it may not (messaging reliability §4).
	var wrote atomic.Bool
	trace := &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				wrote.Store(true)
			}
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost, a.sendURL, bytes.NewReader(body))
	if err != nil {
		return provider.SubmitResult{Outcome: provider.OutcomeNotSent, ProviderCode: "M360_LOCAL_REQUEST_ERROR"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		if wrote.Load() {
			return provider.SubmitResult{Outcome: provider.OutcomeUncertain, ProviderCode: "M360_NO_RESPONSE"}
		}
		return provider.SubmitResult{Outcome: provider.OutcomeNotSent, Retryable: true, ProviderCode: "M360_NOT_CONNECTED"}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes)) // drain for connection reuse; errors do not matter
		_ = resp.Body.Close()                                                   // nothing useful to do with a close error after reading
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		// The answer started but could not be read: M360 may have processed the request.
		return provider.SubmitResult{Outcome: provider.OutcomeUncertain, ProviderCode: "M360_UNREADABLE_RESPONSE"}
	}
	result := classify(resp.StatusCode, raw)
	a.warnIfAccountProblem(result)
	return result
}

// classify maps an HTTP status and body to an outcome (decision G9-9; Appendix A).
func classify(status int, raw []byte) provider.SubmitResult {
	var env sendResponse
	parsed := json.Unmarshal(raw, &env) == nil

	switch {
	case status >= 200 && status < 300:
		if !parsed {
			return uncertain("M360_UNREADABLE_RESPONSE")
		}
		return classifyRecipient(env)
	case status == http.StatusBadRequest:
		return classifyMessages(append([]string{env.Message}, stringItems(env.Data)...), "HTTP_400")
	case status == http.StatusUnauthorized, status == http.StatusNotFound,
		status == http.StatusGone, status == http.StatusServiceUnavailable:
		// Account problems: not authorized (401), wrong credentials (404), test credits used up
		// (410), service deactivated (503). The message was not processed; retrying can succeed
		// once the account is fixed.
		return notSentRetryable("HTTP_" + strconv.Itoa(status))
	case status >= 400 && status < 500:
		// Undocumented client error: the platform built a request M360 does not accept. Not the
		// message's fault, and nothing was processed.
		return notSentRetryable("HTTP_" + strconv.Itoa(status))
	}
	// Undocumented 5xx, 1xx or 3xx: M360 may or may not have processed the request.
	return uncertain("HTTP_" + strconv.Itoa(status))
}

// classifyRecipient reads the single per-recipient result of a 2xx answer.
func classifyRecipient(env sendResponse) provider.SubmitResult {
	if len(env.Data) != 1 {
		return uncertain("M360_UNEXPECTED_RESULT_COUNT")
	}
	var r recipientResult
	if err := json.Unmarshal(env.Data[0], &r); err != nil {
		return uncertain("M360_UNREADABLE_RESPONSE")
	}
	switch {
	case r.Code == http.StatusCreated && r.TransID != "":
		return provider.SubmitResult{Outcome: provider.OutcomeAccepted, ProviderMessageRef: r.TransID, ProviderCode: "201"}
	case r.Code == http.StatusCreated:
		// Created without a transaction ID: receipts could never be correlated.
		return uncertain("M360_MISSING_TRANSID")
	case r.Code == http.StatusBadRequest:
		return classifyMessages([]string{r.Message}, "RECIPIENT_400")
	}
	return uncertain("RECIPIENT_" + strconv.Itoa(r.Code))
}

// Documented SMS error messages (Appendix A, "Message for SMS Channel"). M360 documents text, not
// codes (TODO(telco-confirm): stable error codes), so matching uses distinctive phrases.
var messageRules = []struct {
	phrase  string
	code    string
	outcome provider.Outcome
}{
	{"insufficient credits", "M360_INSUFFICIENT_CREDITS", provider.OutcomeNotSent},
	{"unauthorized to use platform", "M360_PLATFORM_NOT_ENABLED", provider.OutcomeNotSent},
	{"credentials are invalid", "M360_INVALID_CREDENTIALS", provider.OutcomeNotSent},
	{"sender id in from field is not provisioned", "M360_SENDER_ID_NOT_PROVISIONED", provider.OutcomeRejected},
	{"sender id in from field is inactive", "M360_SENDER_ID_INACTIVE", provider.OutcomeRejected},
	{"msisdn format in to field is invalid", "M360_INVALID_MSISDN", provider.OutcomeRejected},
	{"unauthorized to send to international", "M360_INTERNATIONAL_NOT_ALLOWED", provider.OutcomeRejected},
	{"may not be greater than", "M360_CONTENT_TOO_LONG", provider.OutcomeRejected},
}

// classifyMessages classifies a refusal by its documented message. A refusal whose message is not
// recognized is treated as a request the platform built wrongly: not sent, retryable.
func classifyMessages(messages []string, fallback string) provider.SubmitResult {
	for _, m := range messages {
		lower := strings.ToLower(m)
		for _, rule := range messageRules {
			if strings.Contains(lower, rule.phrase) {
				if rule.outcome == provider.OutcomeRejected {
					return provider.SubmitResult{Outcome: provider.OutcomeRejected, ProviderCode: rule.code}
				}
				return notSentRetryable(rule.code)
			}
		}
	}
	return notSentRetryable("M360_" + fallback)
}

// stringItems returns the data items that are JSON strings (a 400's payload error descriptions).
func stringItems(items []json.RawMessage) []string {
	var out []string
	for _, item := range items {
		var s string
		if json.Unmarshal(item, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// accountProblems are outcomes an operator must fix (credits, credentials, enablement).
var accountProblems = map[string]bool{
	"M360_INSUFFICIENT_CREDITS": true, "M360_PLATFORM_NOT_ENABLED": true, "M360_INVALID_CREDENTIALS": true,
	"HTTP_401": true, "HTTP_404": true, "HTTP_410": true, "HTTP_503": true,
}

func (a *Adapter) warnIfAccountProblem(r provider.SubmitResult) {
	if accountProblems[r.ProviderCode] {
		a.logger.Warn("M360 refused a submission because of an account problem; messages wait for retries",
			"provider", ID, "provider_code", r.ProviderCode)
	}
}

func notSentRetryable(code string) provider.SubmitResult {
	return provider.SubmitResult{Outcome: provider.OutcomeNotSent, Retryable: true, ProviderCode: code}
}

func uncertain(code string) provider.SubmitResult {
	return provider.SubmitResult{Outcome: provider.OutcomeUncertain, ProviderCode: code}
}

// dcsFor maps the platform's encoding to M360's data coding scheme (Appendix C).
func dcsFor(encoding string) (int, bool) {
	switch encoding {
	case "gsm7":
		return dcsGSM7, true
	case "ucs2":
		return dcsUCS2, true
	}
	return 0, false
}

// requestID derives M360's request_id from the attempt ID: the UUID without hyphens, because M360
// does not allow special characters in request_id (Appendix A). TODO(telco-confirm): allowed
// characters and maximum length (the DLR table documents 100).
func requestID(attemptID string) string {
	return strings.ReplaceAll(attemptID, "-", "")
}
