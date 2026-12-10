package httpserver

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/publicapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// SMS blasts in the client portal (Phase 4 Group 10, decision log §28): review, send, list, read, recipients
// and the CSV report.

// PortalBlastService is what the portal needs for blasts (implemented by messaging.Service).
type PortalBlastService interface {
	BlastService
	PreviewBlast(ctx context.Context, tenantID tenancy.ID, senderID, body string, recipients []string) (messaging.BlastPreview, error)
}

// blastReportPageSize is the page size in which the CSV report reads a blast's recipients.
const blastReportPageSize = 1000

// readPortalBlastRequest reads and validates a portal blast body (the public API's validation, without
// client_reference) and normalizes the recipients (messaging.NormalizeRecipient). On failure it writes the
// problem and returns false.
func (a *portalAPI) readPortalBlastRequest(w http.ResponseWriter, r *http.Request) (messaging.BlastRequest, []string, bool) {
	raw, ok := readJSONBody(w, r, MaxBlastRequestBytes)
	if !ok {
		return messaging.BlastRequest{}, nil, false
	}
	req, publicErrs, malformed := parseBlastRequest(raw, false)
	if malformed {
		malformedJSON(w, r)
		return messaging.BlastRequest{}, nil, false
	}
	if len(publicErrs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.", toPortalFieldErrors(publicErrs))
		return messaging.BlastRequest{}, nil, false
	}
	entered := req.Recipients
	req.Recipients = make([]string, len(entered))
	for i, v := range entered {
		req.Recipients[i] = messaging.NormalizeRecipient(v)
	}
	return req, entered, true
}

func toPortalFieldErrors(errs []publicapi.FieldError) []portalapi.FieldError {
	out := make([]portalapi.FieldError, len(errs))
	for i, e := range errs {
		out[i] = portalapi.FieldError{Pointer: e.Pointer, Parameter: e.Parameter, Code: e.Code, Detail: e.Detail}
	}
	return out
}

// PreviewBlast implements POST /portal/v1/blast-previews: the review step. Nothing is stored.
func (a *portalAPI) PreviewBlast(w http.ResponseWriter, r *http.Request, _ portalapi.PreviewBlastParams) {
	p, ok := a.require(w, r, portal.PermissionMessagesSend)
	if !ok {
		return
	}
	req, entered, ok := a.readPortalBlastRequest(w, r)
	if !ok {
		return
	}
	pv, err := a.blasts.PreviewBlast(r.Context(), p.TenantID, req.SenderID, req.Body, req.Recipients)
	switch {
	case errors.Is(err, messaging.ErrMessageTooLong):
		writePortalProblem(w, r, http.StatusUnprocessableEntity, "message-too-long", "Message too long",
			"The message needs more segments than are allowed.", nil)
		return
	case errors.Is(err, messaging.ErrNoRecipients), errors.Is(err, messaging.ErrTooManyRecipients), errors.Is(err, messaging.ErrInvalidBody):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.",
			toPortalFieldErrors([]publicapi.FieldError{blastFieldError(err)}))
		return
	case err != nil:
		a.serverError(w, r, "preview blast", err)
		return
	}
	out := portalapi.BlastPreview{
		RecipientCount: len(pv.Plan.Recipients) - pv.OptedOut, DuplicateCount: pv.Plan.Duplicates, OptedOutCount: pv.OptedOut,
		InvalidRecipients: []portalapi.InvalidRecipient{},
		Encoding:          portalapi.Encoding(pv.Plan.Segmentation.Encoding), Characters: pv.Plan.Characters,
		MaxCharacters: messaging.MaxBodyCharacters, SegmentCount: pv.Plan.Segmentation.Segments,
		TotalSegments: (len(pv.Plan.Recipients) - pv.OptedOut) * pv.Plan.Segmentation.Segments, SenderIdApproved: pv.SenderIDApproved,
	}
	cost, err := a.costEstimate(r.Context(), p.TenantID, int64(out.TotalSegments))
	if err != nil {
		a.serverError(w, r, "estimate blast cost", err)
		return
	}
	out.Cost = cost
	if pv.Invalid != nil {
		out.InvalidCount = pv.Invalid.Total
		for _, prob := range pv.Invalid.Problems {
			value := entered[prob.Index]
			if utf8.RuneCountInString(value) > 64 {
				value = string([]rune(value)[:64])
			}
			out.InvalidRecipients = append(out.InvalidRecipients, portalapi.InvalidRecipient{
				Index: prob.Index, Value: value, Code: portalapi.InvalidRecipientCode(prob.Code),
			})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateBlast implements POST /portal/v1/blasts through the same messaging engine and rules as
// POST /v1/blasts.
func (a *portalAPI) CreateBlast(w http.ResponseWriter, r *http.Request, params portalapi.CreateBlastParams) {
	p, ok := a.require(w, r, portal.PermissionMessagesSend)
	if !ok {
		return
	}
	// One request of the organization's submit bucket, shared with its API keys, before the body is read.
	d, err := a.rates.TakeOrganization(r.Context(), p.TenantID, ratelimit.OperationSubmit)
	switch {
	case errors.Is(err, ratelimit.ErrBusy):
		limitsBusy(w, r, portalProblem)
		return
	case err != nil:
		a.serverError(w, r, "portal blast rate limit", err)
		return
	case !d.Allowed:
		if a.metrics != nil {
			a.metrics.ObserveRateLimitRefusal(string(ratelimit.OperationSubmit), string(usage.ChannelPortal), string(d.Layer))
		}
		rateLimited(w, r, portalProblem, d.RetryAfter)
		return
	}
	key, ok := normalizeIdempotencyKey(params.IdempotencyKey)
	if !ok {
		writePortalProblem(w, r, http.StatusBadRequest, "idempotency-key-invalid", "Idempotency-Key header is invalid",
			"The Idempotency-Key must be 1 to 255 visible ASCII characters, optionally in double quotes.", nil)
		return
	}
	req, _, ok := a.readPortalBlastRequest(w, r)
	if !ok {
		return
	}
	req.IdempotencyKey = key
	req.Origin = usage.Origin{Channel: usage.ChannelPortal, PortalUserID: p.UserID, RequestID: middleware.RequestIDFromContext(r.Context())}
	res, err := a.blasts.AcceptBlast(r.Context(), p.TenantID, req)
	var invalid *messaging.InvalidRecipientsError
	switch {
	case err == nil:
		if res.Replayed {
			w.Header().Set("Idempotent-Replayed", "true")
		}
		writeJSON(w, http.StatusAccepted, toPortalBlast(res.Blast))
	case errors.As(err, &invalid):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			invalidRecipientsDetail(invalid), toPortalFieldErrors(recipientFieldErrors(invalid)))
	case errors.Is(err, messaging.ErrNoRecipients), errors.Is(err, messaging.ErrTooManyRecipients), errors.Is(err, messaging.ErrInvalidBody):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.",
			toPortalFieldErrors([]publicapi.FieldError{blastFieldError(err)}))
	case errors.Is(err, usage.ErrQuotaExceeded):
		if a.metrics != nil {
			a.metrics.ObserveQuotaRefusal(string(usage.ChannelPortal))
		}
		blastQuotaExceeded(w, r, writePortalQuotaProblem, err, "organization")
	case isCreditRefusal(err):
		creditRefused(w, r, portalProblem, err)
	case errors.Is(err, usage.ErrBusy):
		limitsBusy(w, r, portalProblem)
	case errors.Is(err, messaging.ErrIdempotencyKeyReused):
		writePortalProblem(w, r, http.StatusUnprocessableEntity, "idempotency-key-reused", "Idempotency-Key reused with a different request",
			"This Idempotency-Key was already used for a different blast.", nil)
	case errors.Is(err, messaging.ErrIdempotencyInProgress):
		w.Header().Set("Retry-After", "1")
		writePortalProblem(w, r, http.StatusConflict, "idempotency-request-in-progress", "A request with this Idempotency-Key is in progress",
			"Retry after the indicated delay with the same key and body.", nil)
	case errors.Is(err, messaging.ErrRecipientOptedOut):
		writePortalProblem(w, r, http.StatusUnprocessableEntity, "recipient-opted-out", "Recipient opted out",
			"Every recipient is on an opt-out list, so the blast would send nothing. Nothing was sent.", nil)
	case errors.Is(err, messaging.ErrSenderIDNotApproved):
		writePortalProblem(w, r, http.StatusUnprocessableEntity, "sender-id-not-approved", "Sender ID not approved",
			"The sender ID is not an approved sender ID for this account.", nil)
	case errors.Is(err, messaging.ErrMessageTooLong):
		writePortalProblem(w, r, http.StatusUnprocessableEntity, "message-too-long", "Message too long",
			"The message needs more segments than are allowed.", nil)
	default:
		a.serverError(w, r, "accept portal blast", err)
	}
}

// ListBlasts implements GET /portal/v1/blasts.
func (a *portalAPI) ListBlasts(w http.ResponseWriter, r *http.Request, params portalapi.ListBlastsParams) {
	p, ok := a.require(w, r, portal.PermissionMessagesRead)
	if !ok {
		return
	}
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 25, 100)
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", toPortalFieldErrors(errs))
		return
	}
	blasts, next, err := a.blasts.ListBlasts(r.Context(), p.TenantID, limit, cursor)
	switch {
	case errors.Is(err, messaging.ErrInvalidCursor):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.",
			[]portalapi.FieldError{portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired.")})
	case err != nil:
		a.serverError(w, r, "list blasts", err)
	default:
		page := portalapi.BlastList{Data: make([]portalapi.BlastSummary, len(blasts))}
		for i, b := range blasts {
			page.Data[i] = toPortalBlastSummary(b)
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// portalBlastID checks a blast_id path parameter: a malformed one answers 400, a well-formed unknown one 404.
func portalBlastID(w http.ResponseWriter, r *http.Request, v string) (messaging.BlastID, bool) {
	if !messageIDPattern.MatchString(v) {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.",
			[]portalapi.FieldError{portalParamError("blast_id", "invalid_format", "Must be a blast id returned at acceptance.")})
		return messaging.BlastID{}, false
	}
	id, err := messaging.ParseBlastID(v)
	if err != nil {
		notFound(w, r)
		return messaging.BlastID{}, false
	}
	return id, true
}

// GetBlast implements GET /portal/v1/blasts/{blast_id}.
func (a *portalAPI) GetBlast(w http.ResponseWriter, r *http.Request, blastID portalapi.BlastIdPath, _ portalapi.GetBlastParams) {
	p, ok := a.require(w, r, portal.PermissionMessagesRead)
	if !ok {
		return
	}
	id, ok := portalBlastID(w, r, blastID)
	if !ok {
		return
	}
	b, err := a.blasts.GetBlast(r.Context(), p.TenantID, id)
	switch {
	case errors.Is(err, messaging.ErrBlastNotFound):
		notFound(w, r)
	case err != nil:
		a.serverError(w, r, "get blast", err)
	default:
		writeJSON(w, http.StatusOK, toPortalBlast(b))
	}
}

// ListBlastRecipients implements GET /portal/v1/blasts/{blast_id}/recipients.
func (a *portalAPI) ListBlastRecipients(w http.ResponseWriter, r *http.Request, blastID portalapi.BlastIdPath, params portalapi.ListBlastRecipientsParams) {
	p, ok := a.require(w, r, portal.PermissionMessagesRead)
	if !ok {
		return
	}
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 25, 100)
	f := messaging.BlastRecipientFilter{Limit: limit, Cursor: cursor}
	if params.Status != nil {
		if !params.Status.Valid() {
			errs = append(errs, paramError("status", "invalid_value", "Must be one of the documented message statuses."))
		}
		s := messaging.Status(*params.Status)
		f.Status = &s
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", toPortalFieldErrors(errs))
		return
	}
	id, ok := portalBlastID(w, r, blastID)
	if !ok {
		return
	}
	recipients, next, err := a.blasts.ListBlastRecipients(r.Context(), p.TenantID, id, f)
	switch {
	case errors.Is(err, messaging.ErrBlastNotFound):
		notFound(w, r)
	case errors.Is(err, messaging.ErrInvalidCursor):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.",
			[]portalapi.FieldError{portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired.")})
	case err != nil:
		a.serverError(w, r, "list blast recipients", err)
	default:
		page := portalapi.BlastRecipientList{Data: make([]portalapi.BlastRecipient, len(recipients))}
		for i, rec := range recipients {
			pub := toPublicBlastRecipient(rec)
			page.Data[i] = portalapi.BlastRecipient{
				Position: pub.Position, To: pub.To, MessageId: pub.MessageId, Status: portalapi.MessageStatus(pub.Status),
				StatusCategory: portalapi.StatusCategory(pub.StatusCategory), StatusReason: portalReason(rec.Reason),
				StatusUpdatedAt: pub.StatusUpdatedAt,
			}
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// GetBlastReport implements GET /portal/v1/blasts/{blast_id}/reports: every recipient with its status as CSV,
// read page by page. Cells are protected against formula injection (csvCell).
func (a *portalAPI) GetBlastReport(w http.ResponseWriter, r *http.Request, blastID portalapi.BlastIdPath, _ portalapi.GetBlastReportParams) {
	p, ok := a.require(w, r, portal.PermissionMessagesRead)
	if !ok {
		return
	}
	id, ok := portalBlastID(w, r, blastID)
	if !ok {
		return
	}
	// The first page before anything is written, so that an unknown blast is still a 404 problem.
	page, next, err := a.blasts.ListBlastRecipients(r.Context(), p.TenantID, id, messaging.BlastRecipientFilter{Limit: blastReportPageSize})
	switch {
	case errors.Is(err, messaging.ErrBlastNotFound):
		notFound(w, r)
		return
	case err != nil:
		a.serverError(w, r, "blast report", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+id.String()+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if err := writeBlastReport(r.Context(), w, page, next, func(cursor string) ([]messaging.BlastRecipient, string, error) {
		return a.blasts.ListBlastRecipients(r.Context(), p.TenantID, id, messaging.BlastRecipientFilter{Limit: blastReportPageSize, Cursor: cursor})
	}); err != nil {
		// The status line is sent: the download ends early, which the browser reports as failed.
		a.logger.ErrorContext(r.Context(), "blast report failed",
			slog.String("request_id", middleware.RequestIDFromContext(r.Context())), slog.String("error", err.Error()))
	}
}

// writeBlastReport writes the CSV header and every page of recipients, fetching the next page with more.
func writeBlastReport(ctx context.Context, out io.Writer, page []messaging.BlastRecipient, next string,
	more func(cursor string) ([]messaging.BlastRecipient, string, error)) error {
	cw := csv.NewWriter(out)
	if err := cw.Write([]string{"position", "to", "message_id", "status", "status_category", "status_reason", "status_updated_at"}); err != nil {
		return err
	}
	for {
		for _, rec := range page {
			row := []string{strconv.Itoa(rec.Position), rec.Destination, "", string(rec.Status), string(rec.Status.Category()), "", ""}
			if rec.MessageID != nil {
				row[2] = rec.MessageID.String()
			}
			if rec.Reason != nil {
				row[5] = string(*rec.Reason)
			}
			if rec.StatusUpdatedAt != nil {
				row[6] = rec.StatusUpdatedAt.UTC().Format(time.RFC3339)
			}
			for i := range row {
				row[i] = csvCell(row[i])
			}
			if err := cw.Write(row); err != nil {
				return err
			}
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
		if next == "" || ctx.Err() != nil {
			return ctx.Err()
		}
		var err error
		if page, next, err = more(next); err != nil {
			return err
		}
	}
}

// e164Cell is a phone number in E.164 form: '+' and digits only, which a spreadsheet can at most read as a
// number, never as a formula that calls a function or references a cell.
var e164Cell = regexp.MustCompile(`^\+[0-9]{1,15}$`)

// csvCell protects a CSV cell against formula injection (AGENTS.md §12): a cell starting with '=', '+', '-',
// '@', a tab or a carriage return is prefixed with a single quote, except an E.164 phone number.
func csvCell(v string) string {
	if v == "" || e164Cell.MatchString(v) || !strings.ContainsAny(v[:1], "=+-@\t\r") {
		return v
	}
	return "'" + v
}

func toPortalBlastSummary(b messaging.Blast) portalapi.BlastSummary {
	return portalapi.BlastSummary{
		Id: b.ID.String(), SenderId: b.SenderID, Encoding: portalapi.Encoding(b.Encoding), SegmentCount: b.SegmentCount,
		RecipientCount: b.RecipientCount, DuplicateCount: b.DuplicateCount, OptedOutCount: b.OptedOutCount, MessagesCreated: b.MessagesCreated,
		Status: portalapi.BlastStatus(b.Status), Channel: portalapi.BlastSummaryChannel(b.Channel), AcceptedAt: b.AcceptedAt.UTC(),
	}
}

func toPortalBlast(b messaging.Blast) portalapi.Blast {
	s := toPortalBlastSummary(b)
	out := portalapi.Blast{
		Id: s.Id, SenderId: s.SenderId, Encoding: s.Encoding, SegmentCount: s.SegmentCount, RecipientCount: s.RecipientCount,
		DuplicateCount: s.DuplicateCount, OptedOutCount: s.OptedOutCount, MessagesCreated: s.MessagesCreated, Status: s.Status,
		Channel: portalapi.BlastChannel(s.Channel), AcceptedAt: s.AcceptedAt,
		StatusCounts: make([]portalapi.BlastStatusCount, len(statusOrder)),
	}
	for i, st := range statusOrder {
		out.StatusCounts[i] = portalapi.BlastStatusCount{Status: portalapi.MessageStatus(st), Count: int(b.StatusCounts[st])}
	}
	return out
}
