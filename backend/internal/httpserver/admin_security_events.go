package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"slices"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
)

// Platform security events and source-address reveals (Phase 4 Group 8 pull request 8.4; DG-5, G8-76,
// TD-11 to TD-14). Every response is no-store (the security headers middleware).

// ListSecurityEvents implements GET /admin/v1/security-events.
func (a *adminAPI) ListSecurityEvents(w http.ResponseWriter, r *http.Request, params adminapi.ListSecurityEventsParams) {
	p, ok := a.begin(w, r, "listSecurityEvents")
	if !ok {
		return
	}
	f := admin.SecurityEventFilter{From: params.From, Before: params.Before}
	var errs []adminapi.FieldError
	if params.Action != nil {
		f.Action = string(*params.Action)
		if !params.Action.Valid() {
			errs = append(errs, adminParamError("action", "invalid_value", "Unknown action."))
		}
	}
	if params.Outcome != nil {
		f.Outcome = string(*params.Outcome)
		if !slices.Contains(admin.SecurityEventOutcomes, f.Outcome) {
			errs = append(errs, adminParamError("outcome", "invalid_value", "Unknown outcome."))
		}
	}
	if params.SourcePrefix != nil {
		prefix, err := netip.ParsePrefix(*params.SourcePrefix)
		if err != nil || !admin.ValidSourcePrefix(prefix) {
			errs = append(errs, sourcePrefixError())
		} else {
			f.SourcePrefix = &prefix
		}
	}
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > admin.MaxSecurityEventPageSize {
			errs = append(errs, adminParamError("limit", "out_of_range", "Use 1 to 100."))
		}
		f.Limit = *params.Limit
	}
	if params.Cursor != nil {
		f.Cursor = *params.Cursor
	}
	if !f.From.Before(f.Before) || f.Before.Sub(f.From) > admin.MaxSecurityEventRange {
		errs = append(errs, timeRangeError())
	}
	if len(errs) > 0 {
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "The request has invalid parameters.", errs)
		return
	}
	events, next, err := a.svc.ListSecurityEvents(r.Context(), p, f)
	if err != nil {
		a.fail(w, r, "listSecurityEvents", err)
		return
	}
	out := adminapi.SecurityEventList{Data: make([]adminapi.SecurityEvent, 0, len(events)), NextCursor: optionalString(next)}
	for _, ev := range events {
		item := adminapi.SecurityEvent{Id: adminapi.Id(ev.ID), OccurredAt: ev.OccurredAt, Action: ev.Action,
			Outcome: adminapi.SecurityEventOutcome(ev.Outcome), RequestId: optionalString(ev.RequestID),
			SourceIpMasked: optionalString(ev.SourceIPMasked), UserAgent: optionalString(ev.UserAgent),
			UserAgentTruncated: ev.UserAgentTruncated, Details: map[string]any{}}
		if err := jsonUnmarshalObject(ev.Details, &item.Details); err != nil {
			a.serverError(w, r, "listSecurityEvents", err)
			return
		}
		out.Data = append(out.Data, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// RevealSecurityEventSourceIp implements POST /admin/v1/security-events/{security_event_id}/source-ip.
func (a *adminAPI) RevealSecurityEventSourceIp(w http.ResponseWriter, r *http.Request, id adminapi.SecurityEventIdPath, _ adminapi.RevealSecurityEventSourceIpParams) {
	a.reveal(w, r, "revealSecurityEventSourceIp", [16]byte(id), a.svc.RevealSecurityEventSourceIP)
}

// RevealPlatformAuditSourceIp implements POST /admin/v1/platform-audit-events/{audit_event_id}/source-ip.
func (a *adminAPI) RevealPlatformAuditSourceIp(w http.ResponseWriter, r *http.Request, id adminapi.AuditEventIdPath, _ adminapi.RevealPlatformAuditSourceIpParams) {
	a.reveal(w, r, "revealPlatformAuditSourceIp", [16]byte(id), a.svc.RevealAuditSourceIP)
}

type revealFunc func(ctx context.Context, p admin.Principal, id [16]byte, justification string) (netip.Addr, error)

func (a *adminAPI) reveal(w http.ResponseWriter, r *http.Request, op string, id [16]byte, reveal revealFunc) {
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.RevealRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"justification": &req.Justification}) {
		return
	}
	addr, err := reveal(r.Context(), p, id, req.Justification)
	switch {
	case errors.Is(err, admin.ErrInvalidReason):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/justification", "invalid_justification",
				"Use 10 to 500 characters without control characters.")})
		return
	case err != nil:
		a.fail(w, r, op, err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.RevealedSourceAddress{SourceIp: addr.String()})
}

func sourcePrefixError() adminapi.FieldError {
	return adminParamError("source_prefix", "invalid_value",
		"Use a network prefix without host bits, at most /24 for IPv4 or /48 for IPv6.")
}

func timeRangeError() adminapi.FieldError {
	return adminParamError("before", "invalid_range", "Choose a time range of at most 31 days, with before after from.")
}
