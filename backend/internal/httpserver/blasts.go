package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/publicapi"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// SMS blasts in the public API (Phase 4 Group 10, decision log §28): POST /v1/blasts, GET /v1/blasts,
// GET /v1/blasts/{blast_id} and GET /v1/blasts/{blast_id}/recipients.

// MaxBlastRequestBytes bounds the body of a blast submission (POST /v1/blasts and the portal's blast routes):
// 100,000 recipients of up to 20 bytes each as JSON, plus the message text. It replaces the router-wide
// MaxRequestBodyBytes on those routes only (limitRequestBody).
const MaxBlastRequestBytes = 4 << 20 // 4 MiB

// blastSubmissionRoutes are the POST routes that accept a blast body (limitRequestBody).
var blastSubmissionRoutes = []string{"/v1/blasts", "/portal/v1/blasts", "/portal/v1/blast-previews"}

// limitRequestBody caps every request body at MaxRequestBodyBytes, except blast submissions, which get
// MaxBlastRequestBytes.
func limitRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(MaxRequestBodyBytes)
		if r.Method == http.MethodPost && slices.Contains(blastSubmissionRoutes, r.URL.Path) {
			limit = MaxBlastRequestBytes
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// BlastService is what the APIs need from the messaging engine for blasts (implemented by messaging.Service).
type BlastService interface {
	AcceptBlast(ctx context.Context, tenantID tenancy.ID, req messaging.BlastRequest) (messaging.BlastAcceptResult, error)
	GetBlast(ctx context.Context, tenantID tenancy.ID, id messaging.BlastID) (messaging.Blast, error)
	ListBlasts(ctx context.Context, tenantID tenancy.ID, limit int, cursor string) ([]messaging.Blast, string, error)
	ListBlastRecipients(ctx context.Context, tenantID tenancy.ID, id messaging.BlastID, f messaging.BlastRecipientFilter) ([]messaging.BlastRecipient, string, error)
}

// statusOrder is the contract's MessageStatus order, used for status counts.
var statusOrder = []messaging.Status{
	messaging.StatusAccepted, messaging.StatusProviderAccepted, messaging.StatusSubmissionUncertain, messaging.StatusDelivered,
	messaging.StatusUndelivered, messaging.StatusUnknown, messaging.StatusRejected, messaging.StatusFailed,
}

// CreateBlast implements POST /v1/blasts.
func (a *messagesAPI) CreateBlast(w http.ResponseWriter, r *http.Request, params publicapi.CreateBlastParams) {
	if a.blasts == nil {
		notFound(w, r)
		return
	}
	p, _ := principalFrom(r.Context())
	key, ok := normalizeIdempotencyKey(params.IdempotencyKey)
	if !ok {
		writePublicProblem(w, r, http.StatusBadRequest, "idempotency-key-invalid", "Idempotency-Key header is invalid",
			"The Idempotency-Key must be 1 to 255 visible ASCII characters, optionally in double quotes.", nil)
		return
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writePublicProblem(w, r, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type",
			"Send the request body as application/json.", nil)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBlastRequestBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writePublicProblem(w, r, http.StatusRequestEntityTooLarge, "payload-too-large", "Request body too large",
			"The request body exceeds the allowed size.", nil)
		return
	case err != nil:
		writePublicProblem(w, r, http.StatusBadRequest, problemMalformedRequest,
			"The request body is not valid JSON", "The request body could not be read.", nil)
		return
	}
	req, fieldErrors, malformed := parseBlastRequest(raw, true)
	if malformed {
		writePublicProblem(w, r, http.StatusBadRequest, problemMalformedRequest,
			"The request body is not valid JSON", "The request body could not be parsed as JSON.", nil)
		return
	}
	if len(fieldErrors) > 0 {
		writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"One or more fields are invalid.", fieldErrors)
		return
	}
	req.IdempotencyKey = key
	req.Origin = usage.Origin{Channel: usage.ChannelAPI, APIKeyID: p.KeyID, RequestID: middleware.RequestIDFromContext(r.Context())}
	res, err := a.blasts.AcceptBlast(r.Context(), p.TenantID, req)
	if err != nil {
		a.blastRefused(w, r, err)
		return
	}
	if res.Replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	w.Header().Set("Location", "/v1/blasts/"+res.Blast.ID.String())
	writeJSON(w, http.StatusAccepted, toPublicBlast(res.Blast))
}

// blastRefused answers a refused blast submission.
func (a *messagesAPI) blastRefused(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *messaging.InvalidRecipientsError
	switch {
	case errors.As(err, &invalid):
		writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			invalidRecipientsDetail(invalid), recipientFieldErrors(invalid))
	case errors.Is(err, messaging.ErrNoRecipients), errors.Is(err, messaging.ErrTooManyRecipients), errors.Is(err, messaging.ErrInvalidBody):
		writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"One or more fields are invalid.", []publicapi.FieldError{blastFieldError(err)})
	case errors.Is(err, usage.ErrQuotaExceeded):
		if a.metrics != nil {
			a.metrics.ObserveQuotaRefusal(string(usage.ChannelAPI))
		}
		blastQuotaExceeded(w, r, writePublicQuotaProblem, err, "account")
	case isCreditRefusal(err):
		creditRefused(w, r, publicProblem, err)
	case errors.Is(err, usage.ErrBusy):
		limitsBusy(w, r, publicProblem)
	case errors.Is(err, messaging.ErrIdempotencyKeyReused):
		writePublicProblem(w, r, http.StatusUnprocessableEntity, "idempotency-key-reused", "Idempotency-Key reused with a different request",
			"This Idempotency-Key was already used for a different request body.", nil)
	case errors.Is(err, messaging.ErrIdempotencyInProgress):
		w.Header().Set("Retry-After", "1")
		writePublicProblem(w, r, http.StatusConflict, "idempotency-request-in-progress", "A request with this Idempotency-Key is in progress",
			"Retry after the indicated delay with the same key and body.", nil)
	case errors.Is(err, messaging.ErrRecipientOptedOut):
		writePublicProblem(w, r, http.StatusUnprocessableEntity, "recipient-opted-out", "Recipient opted out",
			"Every recipient is on an opt-out list, so the blast would send nothing. Nothing was accepted.", nil)
	case errors.Is(err, messaging.ErrSenderIDNotApproved):
		writePublicProblem(w, r, http.StatusUnprocessableEntity, "sender-id-not-approved", "Sender ID not approved",
			"The sender_id is not an approved sender ID for this account.", nil)
	case errors.Is(err, messaging.ErrMessageTooLong):
		writePublicProblem(w, r, http.StatusUnprocessableEntity, "message-too-long", "Message too long",
			"The message needs more segments than are allowed.", nil)
	default:
		a.serverError(w, r, "accept blast", err)
	}
}

// blastFieldError is the field error of a refusal that concerns one whole field.
func blastFieldError(err error) publicapi.FieldError {
	switch {
	case errors.Is(err, messaging.ErrNoRecipients):
		return bodyError("/recipients", "too_short", "Must contain at least one recipient.")
	case errors.Is(err, messaging.ErrTooManyRecipients):
		return bodyError("/recipients", "too_long", fmt.Sprintf("Must contain at most %d recipients.", messaging.MaxBlastRecipients))
	default:
		return bodyError("/body", "invalid_value", "Must be 1 to 1600 characters of valid text.")
	}
}

func invalidRecipientsDetail(e *messaging.InvalidRecipientsError) string {
	if e.Total > len(e.Problems) {
		return fmt.Sprintf("%d recipients are invalid; the first %d are listed. Nothing was accepted.", e.Total, len(e.Problems))
	}
	if e.Total == 1 {
		return "1 recipient is invalid. Nothing was accepted."
	}
	return fmt.Sprintf("%d recipients are invalid. Nothing was accepted.", e.Total)
}

func recipientFieldErrors(e *messaging.InvalidRecipientsError) []publicapi.FieldError {
	out := make([]publicapi.FieldError, len(e.Problems))
	for i, p := range e.Problems {
		detail := "Must be an E.164 phone number, for example +639000000001."
		if p.Code == messaging.RecipientDestinationNotSupported {
			detail = "The platform does not serve this destination. Only Philippine mobile numbers are supported."
		}
		out[i] = bodyError("/recipients/"+strconv.Itoa(p.Index), string(p.Code), detail)
	}
	return out
}

// blastQuotaExceeded answers 429 quota-exceeded for a blast (G10-4): quota_exhausted with Retry-After, or
// blast_exceeds_quota without it.
func blastQuotaExceeded(w http.ResponseWriter, r *http.Request, write quotaProblemWriter, err error, subject string) {
	var qe *usage.QuotaExceededError
	if errors.As(err, &qe) && qe.Reason == usage.ReasonQuotaExhausted && qe.RetryAfter > 0 {
		setRetryAfter(w, qe.RetryAfter)
		write(w, r, "Accepting this blast would exceed a usage quota of the "+subject+
			". Nothing was accepted. Retry after the indicated delay.", usage.ReasonQuotaExhausted)
		return
	}
	write(w, r, "This blast alone is larger than a usage quota of the "+subject+
		", so it cannot be accepted under the current quotas.", usage.ReasonBlastExceedsQuota)
}

// parseBlastRequest validates a BlastCreateRequest body against the contract: a JSON object with exactly the
// declared properties, the required ones present, strings where strings are declared (no null), and the
// recipients an array of 1 to MaxBlastRecipients strings. The recipients' format is checked by the messaging
// engine (messaging.Service.PlanBlast). withClientReference is false for the portal, which does not accept
// client_reference. malformed means the body is not valid JSON.
func parseBlastRequest(raw []byte, withClientReference bool) (req messaging.BlastRequest, errs []publicapi.FieldError, malformed bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var top json.RawMessage
	if err := dec.Decode(&top); err != nil {
		return req, nil, true
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return req, nil, true
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return req, []publicapi.FieldError{bodyError("", "invalid_type", "The body must be a JSON object.")}, false
	}
	str := func(name string, required bool) (string, bool) {
		v, present := fields[name]
		if !present {
			if required {
				errs = append(errs, bodyError("/"+name, "required", "This field is required."))
			}
			return "", false
		}
		var s string
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) || json.Unmarshal(v, &s) != nil {
			errs = append(errs, bodyError("/"+name, "invalid_type", "Must be a string."))
			return "", false
		}
		return s, true
	}
	if sender, ok := str("sender_id", true); ok {
		switch n := utf8.RuneCountInString(sender); {
		case n < 1:
			errs = append(errs, bodyError("/sender_id", "too_short", "Must not be empty."))
		case n > 32:
			errs = append(errs, bodyError("/sender_id", "too_long", "Must be at most 32 characters."))
		}
		req.SenderID = sender
	}
	if body, ok := str("body", true); ok {
		switch n := utf8.RuneCountInString(body); {
		case n < 1:
			errs = append(errs, bodyError("/body", "too_short", "Must not be empty."))
		case n > messaging.MaxBodyCharacters:
			errs = append(errs, bodyError("/body", "too_long", "Must be at most 1600 characters."))
		}
		req.Body = body
	}
	if withClientReference {
		if ref, ok := str("client_reference", false); ok {
			if !clientReferencePattern.MatchString(ref) {
				errs = append(errs, bodyError("/client_reference", "invalid_format", "Must be 1 to 64 characters from A-Z, a-z, 0-9, '.', '_', ':' and '-'."))
			}
			req.ClientReference = &ref
		}
	}
	if v, present := fields["recipients"]; !present {
		errs = append(errs, bodyError("/recipients", "required", "This field is required."))
	} else {
		var items []json.RawMessage
		switch {
		case bytes.Equal(bytes.TrimSpace(v), []byte("null")) || json.Unmarshal(v, &items) != nil:
			errs = append(errs, bodyError("/recipients", "invalid_type", "Must be an array of phone numbers."))
		case len(items) == 0:
			errs = append(errs, bodyError("/recipients", "too_short", "Must contain at least one recipient."))
		case len(items) > messaging.MaxBlastRecipients:
			errs = append(errs, bodyError("/recipients", "too_long", fmt.Sprintf("Must contain at most %d recipients.", messaging.MaxBlastRecipients)))
		default:
			req.Recipients = make([]string, len(items))
			reported := 0
			for i, item := range items {
				if bytes.Equal(bytes.TrimSpace(item), []byte("null")) || json.Unmarshal(item, &req.Recipients[i]) != nil {
					if reported < messaging.MaxReportedRecipientProblems {
						errs = append(errs, bodyError("/recipients/"+strconv.Itoa(i), "invalid_type", "Must be a string."))
					}
					reported++
				}
			}
		}
	}
	allowed := []string{"sender_id", "body", "recipients"}
	if withClientReference {
		allowed = append(allowed, "client_reference")
	}
	unknown := make([]string, 0)
	for name := range fields {
		if !slices.Contains(allowed, name) {
			unknown = append(unknown, name)
		}
	}
	slices.Sort(unknown)
	for _, name := range unknown {
		errs = append(errs, bodyError("/"+jsonPointerEscape(name), "unknown_field", "This field is not allowed."))
	}
	return req, errs, false
}

// GetBlast implements GET /v1/blasts/{blast_id}.
func (a *messagesAPI) GetBlast(w http.ResponseWriter, r *http.Request, blastID publicapi.BlastId, _ publicapi.GetBlastParams) {
	if a.blasts == nil {
		notFound(w, r)
		return
	}
	p, _ := principalFrom(r.Context())
	if !messageIDPattern.MatchString(blastID) {
		parameterProblem(w, r, "blast_id", "invalid_format", "Must be a blast id returned at acceptance.")
		return
	}
	id, err := messaging.ParseBlastID(blastID)
	if err != nil {
		notFound(w, r)
		return
	}
	b, err := a.blasts.GetBlast(r.Context(), p.TenantID, id)
	switch {
	case errors.Is(err, messaging.ErrBlastNotFound):
		notFound(w, r)
	case err != nil:
		a.serverError(w, r, "get blast", err)
	default:
		writeJSON(w, http.StatusOK, toPublicBlast(b))
	}
}

// ListBlasts implements GET /v1/blasts.
func (a *messagesAPI) ListBlasts(w http.ResponseWriter, r *http.Request, params publicapi.ListBlastsParams) {
	if a.blasts == nil {
		notFound(w, r)
		return
	}
	p, _ := principalFrom(r.Context())
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 50, 100)
	if len(errs) > 0 {
		writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", errs)
		return
	}
	blasts, next, err := a.blasts.ListBlasts(r.Context(), p.TenantID, limit, cursor)
	switch {
	case errors.Is(err, messaging.ErrInvalidCursor):
		parameterProblem(w, r, "cursor", "invalid_cursor", "The cursor is invalid or expired.")
	case err != nil:
		a.serverError(w, r, "list blasts", err)
	default:
		page := publicapi.BlastList{Data: make([]publicapi.BlastSummary, len(blasts))}
		for i, b := range blasts {
			page.Data[i] = toPublicBlastSummary(b)
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// ListBlastRecipients implements GET /v1/blasts/{blast_id}/recipients.
func (a *messagesAPI) ListBlastRecipients(w http.ResponseWriter, r *http.Request, blastID publicapi.BlastId, params publicapi.ListBlastRecipientsParams) {
	if a.blasts == nil {
		notFound(w, r)
		return
	}
	p, _ := principalFrom(r.Context())
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 100, 1000)
	f := messaging.BlastRecipientFilter{Limit: limit, Cursor: cursor}
	if params.Status != nil {
		if !params.Status.Valid() {
			errs = append(errs, paramError("status", "invalid_value", "Must be one of the documented message statuses."))
		}
		s := messaging.Status(*params.Status)
		f.Status = &s
	}
	if !messageIDPattern.MatchString(blastID) {
		errs = append(errs, paramError("blast_id", "invalid_format", "Must be a blast id returned at acceptance."))
	}
	if len(errs) > 0 {
		writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", errs)
		return
	}
	id, err := messaging.ParseBlastID(blastID)
	if err != nil {
		notFound(w, r)
		return
	}
	recipients, next, err := a.blasts.ListBlastRecipients(r.Context(), p.TenantID, id, f)
	switch {
	case errors.Is(err, messaging.ErrBlastNotFound):
		notFound(w, r)
	case errors.Is(err, messaging.ErrInvalidCursor):
		parameterProblem(w, r, "cursor", "invalid_cursor", "The cursor is invalid or expired.")
	case err != nil:
		a.serverError(w, r, "list blast recipients", err)
	default:
		page := publicapi.BlastRecipientList{Data: make([]publicapi.BlastRecipient, len(recipients))}
		for i, rec := range recipients {
			page.Data[i] = toPublicBlastRecipient(rec)
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// pageParams validates the limit (1 to maxLimit, default def) and cursor (1 to 512 characters) parameters.
func pageParams(limit *int, cursor *string, def, maxLimit int) (int, string, []publicapi.FieldError) {
	var errs []publicapi.FieldError
	n, c := def, ""
	if limit != nil {
		if *limit < 1 || *limit > maxLimit {
			errs = append(errs, paramError("limit", "out_of_range", fmt.Sprintf("Must be from 1 to %d.", maxLimit)))
		}
		n = *limit
	}
	if cursor != nil {
		if l := len(*cursor); l < 1 || l > 512 {
			errs = append(errs, paramError("cursor", "invalid_cursor", "The cursor is invalid or expired."))
		}
		c = *cursor
	}
	return n, c, errs
}

func toPublicBlastSummary(b messaging.Blast) publicapi.BlastSummary {
	return publicapi.BlastSummary{
		Id: b.ID.String(), ClientReference: b.ClientReference, SenderId: b.SenderID,
		Encoding: publicapi.Encoding(b.Encoding), SegmentCount: b.SegmentCount,
		RecipientCount: b.RecipientCount, DuplicateCount: b.DuplicateCount, OptedOutCount: b.OptedOutCount,
		MessagesCreated: b.MessagesCreated, Status: publicapi.BlastStatus(b.Status), AcceptedAt: b.AcceptedAt.UTC(),
	}
}

func toPublicBlast(b messaging.Blast) publicapi.Blast {
	s := toPublicBlastSummary(b)
	out := publicapi.Blast{
		Id: s.Id, ClientReference: s.ClientReference, SenderId: s.SenderId, Encoding: s.Encoding,
		SegmentCount: s.SegmentCount, RecipientCount: s.RecipientCount, DuplicateCount: s.DuplicateCount,
		OptedOutCount: s.OptedOutCount, MessagesCreated: s.MessagesCreated, Status: s.Status, AcceptedAt: s.AcceptedAt,
		StatusCounts: make([]publicapi.BlastStatusCount, len(statusOrder)),
	}
	for i, st := range statusOrder {
		out.StatusCounts[i] = publicapi.BlastStatusCount{Status: publicapi.MessageStatus(st), Count: int(b.StatusCounts[st])}
	}
	return out
}

func toPublicBlastRecipient(rec messaging.BlastRecipient) publicapi.BlastRecipient {
	out := publicapi.BlastRecipient{
		Position: rec.Position, To: rec.Destination, Status: publicapi.MessageStatus(rec.Status),
		StatusCategory: publicapi.StatusCategory(rec.Status.Category()),
	}
	if rec.MessageID != nil {
		id := rec.MessageID.String()
		out.MessageId = &id
	}
	if rec.StatusUpdatedAt != nil {
		t := rec.StatusUpdatedAt.UTC()
		out.StatusUpdatedAt = &t
	}
	if rec.Reason != nil {
		out.StatusReason = &publicapi.StatusReason{Code: string(*rec.Reason), Description: rec.Reason.Description()}
	}
	return out
}
