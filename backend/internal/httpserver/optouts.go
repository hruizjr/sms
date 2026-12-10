package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/optout"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/publicapi"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Opt-out lists (Phase 4 Group 11, decision log §29): POST and GET /v1/opt-outs, and GET, POST and
// DELETE /portal/v1/opt-outs in the portal. Only the organization's own list is reachable; the platform-wide
// list is never listed (G11-6).

// OptOutService is what the APIs need to maintain an organization's opt-out list (implemented by
// optout.Service).
type OptOutService interface {
	Add(ctx context.Context, tenantID tenancy.ID, numbers []string, origin usage.Origin) (optout.AddResult, error)
	Remove(ctx context.Context, tenantID tenancy.ID, id optout.ID, actor audit.Actor) error
	List(ctx context.Context, tenantID tenancy.ID, f optout.Filter) ([]optout.Entry, string, error)
}

// parseOptOutRequest validates an OptOutAddRequest body: a JSON object with exactly phone_numbers, an array of
// 1 to optout.MaxNumbersPerRequest strings. The numbers' format is checked by the opt-out service. malformed
// means the body is not valid JSON.
func parseOptOutRequest(raw []byte) (numbers []string, errs []publicapi.FieldError, malformed bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var top json.RawMessage
	if err := dec.Decode(&top); err != nil {
		return nil, nil, true
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, true
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, []publicapi.FieldError{bodyError("", "invalid_type", "The body must be a JSON object.")}, false
	}
	if v, present := fields["phone_numbers"]; !present {
		errs = append(errs, bodyError("/phone_numbers", "required", "This field is required."))
	} else {
		var items []json.RawMessage
		switch {
		case bytes.Equal(bytes.TrimSpace(v), []byte("null")) || json.Unmarshal(v, &items) != nil:
			errs = append(errs, bodyError("/phone_numbers", "invalid_type", "Must be an array of phone numbers."))
		case len(items) == 0:
			errs = append(errs, bodyError("/phone_numbers", "too_short", "Must contain at least one number."))
		case len(items) > optout.MaxNumbersPerRequest:
			errs = append(errs, bodyError("/phone_numbers", "too_long", fmt.Sprintf("Must contain at most %d numbers.", optout.MaxNumbersPerRequest)))
		default:
			numbers = make([]string, len(items))
			reported := 0
			for i, item := range items {
				if bytes.Equal(bytes.TrimSpace(item), []byte("null")) || json.Unmarshal(item, &numbers[i]) != nil {
					if reported < messaging.MaxReportedRecipientProblems {
						errs = append(errs, bodyError("/phone_numbers/"+strconv.Itoa(i), "invalid_type", "Must be a string."))
					}
					reported++
				}
			}
		}
	}
	unknown := make([]string, 0)
	for name := range fields {
		if name != "phone_numbers" {
			unknown = append(unknown, name)
		}
	}
	slices.Sort(unknown)
	for _, name := range unknown {
		errs = append(errs, bodyError("/"+jsonPointerEscape(name), "unknown_field", "This field is not allowed."))
	}
	return numbers, errs, false
}

// optOutAddRefusal maps a refused Add to the problem's detail and field errors; ok is false for an unexpected
// error.
func optOutAddRefusal(err error) (detail string, errs []publicapi.FieldError, ok bool) {
	var invalid *messaging.InvalidRecipientsError
	switch {
	case errors.As(err, &invalid):
		errs = make([]publicapi.FieldError, len(invalid.Problems))
		for i, p := range invalid.Problems {
			d := "Must be an E.164 phone number, for example +639000000001."
			if p.Code == messaging.RecipientDestinationNotSupported {
				d = "The platform does not serve this destination. Only Philippine mobile numbers are supported."
			}
			errs[i] = bodyError("/phone_numbers/"+strconv.Itoa(p.Index), string(p.Code), d)
		}
		detail = fmt.Sprintf("%d numbers are invalid. Nothing was added.", invalid.Total)
		if invalid.Total == 1 {
			detail = "1 number is invalid. Nothing was added."
		}
		return detail, errs, true
	case errors.Is(err, optout.ErrNoNumbers):
		return "One or more fields are invalid.", []publicapi.FieldError{bodyError("/phone_numbers", "too_short", "Must contain at least one number.")}, true
	case errors.Is(err, optout.ErrTooManyNumbers):
		return "One or more fields are invalid.", []publicapi.FieldError{bodyError("/phone_numbers", "too_long",
			fmt.Sprintf("Must contain at most %d numbers.", optout.MaxNumbersPerRequest))}, true
	}
	return "", nil, false
}

// AddOptOuts implements POST /v1/opt-outs.
func (a *messagesAPI) AddOptOuts(w http.ResponseWriter, r *http.Request, _ publicapi.AddOptOutsParams) {
	if a.optOuts == nil {
		notFound(w, r)
		return
	}
	p, _ := principalFrom(r.Context())
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writePublicProblem(w, r, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type",
			"Send the request body as application/json.", nil)
		return
	}
	raw, err := io.ReadAll(r.Body) // bounded by limitRequestBody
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
	numbers, fieldErrors, malformed := parseOptOutRequest(raw)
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
	origin := usage.Origin{Channel: usage.ChannelAPI, APIKeyID: p.KeyID, RequestID: middleware.RequestIDFromContext(r.Context())}
	res, err := a.optOuts.Add(r.Context(), p.TenantID, numbers, origin)
	if err != nil {
		if detail, errs, ok := optOutAddRefusal(err); ok {
			writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", detail, errs)
			return
		}
		a.serverError(w, r, "add opt-outs", err)
		return
	}
	writeJSON(w, http.StatusOK, publicapi.OptOutAddResult{AddedCount: res.Added, AlreadyListedCount: res.AlreadyListed, DuplicateCount: res.Duplicates})
}

// ListOptOuts implements GET /v1/opt-outs.
func (a *messagesAPI) ListOptOuts(w http.ResponseWriter, r *http.Request, params publicapi.ListOptOutsParams) {
	if a.optOuts == nil {
		notFound(w, r)
		return
	}
	p, _ := principalFrom(r.Context())
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 50, 100)
	f := optout.Filter{Limit: limit, Cursor: cursor}
	if params.PhoneNumber != nil {
		if !phoneNumberPattern.MatchString(*params.PhoneNumber) {
			errs = append(errs, paramError("phone_number", "invalid_format", "Must be an E.164 phone number, for example +639000000001."))
		}
		f.PhoneNumber = params.PhoneNumber
	}
	if len(errs) > 0 {
		writePublicProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", errs)
		return
	}
	entries, next, err := a.optOuts.List(r.Context(), p.TenantID, f)
	switch {
	case errors.Is(err, optout.ErrInvalidCursor):
		parameterProblem(w, r, "cursor", "invalid_cursor", "The cursor is invalid or expired.")
	case err != nil:
		a.serverError(w, r, "list opt-outs", err)
	default:
		page := publicapi.OptOutList{Data: make([]publicapi.OptOut, len(entries))}
		for i, e := range entries {
			out := publicapi.OptOut{Id: e.ID.String(), PhoneNumber: e.PhoneNumber, AddedVia: publicapi.OptOutAddedVia(e.Channel), CreatedAt: e.CreatedAt}
			if e.APIKeyID != nil {
				id := apikey.Key{ID: *e.APIKeyID}.IDString()
				out.ApiKeyId = &id
			}
			page.Data[i] = out
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// maxOptOutRequestBytes bounds the portal's add request: 10,000 entries of up to 64 characters as JSON.
const maxOptOutRequestBytes = 1 << 20

// ListOptOuts implements GET /portal/v1/opt-outs.
func (a *portalAPI) ListOptOuts(w http.ResponseWriter, r *http.Request, params portalapi.ListOptOutsParams) {
	if a.optOuts == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionMessagesRead)
	if !ok {
		return
	}
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 25, 100)
	f := optout.Filter{Limit: limit, Cursor: cursor}
	if params.PhoneNumber != nil {
		number := messaging.NormalizeRecipient(*params.PhoneNumber)
		if !phoneNumberPattern.MatchString(number) {
			errs = append(errs, paramError("phone_number", "invalid_format", "Must be a phone number, for example 09171234567 or +639171234567."))
		}
		f.PhoneNumber = &number
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", toPortalFieldErrors(errs))
		return
	}
	entries, next, err := a.optOuts.List(r.Context(), p.TenantID, f)
	switch {
	case errors.Is(err, optout.ErrInvalidCursor):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.",
			[]portalapi.FieldError{portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired.")})
	case err != nil:
		a.serverError(w, r, "list opt-outs", err)
	default:
		page := portalapi.OptOutList{Data: make([]portalapi.OptOut, len(entries))}
		for i, e := range entries {
			out := portalapi.OptOut{Id: e.ID.String(), PhoneNumber: e.PhoneNumber, AddedVia: portalapi.OptOutAddedVia(e.Channel), CreatedAt: e.CreatedAt, AddedBy: e.PortalUserEmail}
			if e.APIKeyID != nil {
				out.AddedBy = apikey.Key{ID: *e.APIKeyID}.IDString()
			}
			page.Data[i] = out
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// AddOptOuts implements POST /portal/v1/opt-outs (owners and senders, G11-3). Entries are normalized as for
// blasts.
func (a *portalAPI) AddOptOuts(w http.ResponseWriter, r *http.Request, _ portalapi.AddOptOutsParams) {
	if a.optOuts == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionMessagesSend)
	if !ok {
		return
	}
	raw, ok := readJSONBody(w, r, maxOptOutRequestBytes)
	if !ok {
		return
	}
	numbers, errs, malformed := parseOptOutRequest(raw)
	if malformed {
		malformedJSON(w, r)
		return
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.", toPortalFieldErrors(errs))
		return
	}
	for i, v := range numbers {
		numbers[i] = messaging.NormalizeRecipient(v)
	}
	origin := usage.Origin{Channel: usage.ChannelPortal, PortalUserID: p.UserID, RequestID: middleware.RequestIDFromContext(r.Context())}
	res, err := a.optOuts.Add(r.Context(), p.TenantID, numbers, origin)
	if err != nil {
		if detail, errs, ok := optOutAddRefusal(err); ok {
			writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", detail, toPortalFieldErrors(errs))
			return
		}
		a.serverError(w, r, "add opt-outs", err)
		return
	}
	writeJSON(w, http.StatusOK, portalapi.OptOutAddResult{AddedCount: res.Added, AlreadyListedCount: res.AlreadyListed, DuplicateCount: res.Duplicates})
}

// RemoveOptOut implements DELETE /portal/v1/opt-outs/{opt_out_id} (owners only, G11-4). A refusal is recorded
// in the audit log like the other owner-only operations.
func (a *portalAPI) RemoveOptOut(w http.ResponseWriter, r *http.Request, optOutID string, _ portalapi.RemoveOptOutParams) {
	if a.optOuts == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionOptOutsRemove, audit.ActionOptOutRemove)
	if !ok {
		return
	}
	id, err := optout.ParseID(optOutID)
	if err != nil {
		notFound(w, r)
		return
	}
	err = a.optOuts.Remove(r.Context(), p.TenantID, id, audit.PortalUser(p.UserID))
	switch {
	case errors.Is(err, optout.ErrNotFound):
		notFound(w, r)
	case err != nil:
		a.serverError(w, r, "remove opt-out", err)
	default:
		a.logger.InfoContext(r.Context(), "opt-out removed",
			slog.String("request_id", middleware.RequestIDFromContext(r.Context())),
			slog.String("tenant_id", p.TenantID.String()), slog.String("user_id", userIDString(p.UserID)))
		w.WriteHeader(http.StatusNoContent)
	}
}
