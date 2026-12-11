package httpserver

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/apikey"
	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

// ListAuditEvents implements GET /portal/v1/audit-events: the organization's security audit log,
// read-only, for owners (audit_log:read). The tenant comes from the session; row-level security limits
// the query to it as well.
func (a *portalAPI) ListAuditEvents(w http.ResponseWriter, r *http.Request, params portalapi.ListAuditEventsParams) {
	p, ok := a.requireAudited(w, r, portal.PermissionAuditLogRead, audit.ActionAuditLogList)
	if !ok {
		return
	}
	f := audit.Filter{Limit: 25, OccurredFrom: params.OccurredFrom, OccurredBefore: params.OccurredBefore}
	var errs []portalapi.FieldError
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > 100 {
			errs = append(errs, portalParamError("limit", "out_of_range", "Must be from 1 to 100."))
		}
		f.Limit = *params.Limit
	}
	if params.Action != nil {
		action := audit.Action(*params.Action)
		if !params.Action.Valid() {
			errs = append(errs, portalParamError("action", "invalid_value", "Must be one of the documented audit actions."))
		}
		f.Action = &action
	}
	if params.Outcome != nil {
		outcome := audit.Outcome(*params.Outcome)
		if !outcome.Valid() {
			errs = append(errs, portalParamError("outcome", "invalid_value", "Must be success, failure, denied or enforced."))
		}
		f.Outcome = &outcome
	}
	if f.OccurredFrom != nil && f.OccurredBefore != nil && !f.OccurredBefore.After(*f.OccurredFrom) {
		errs = append(errs, portalParamError("occurred_before", "invalid_range", "Must be later than occurred_from."))
	}
	if params.Cursor != nil {
		if n := len(*params.Cursor); n < 1 || n > 512 {
			errs = append(errs, portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired."))
		}
		f.Cursor = *params.Cursor
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", errs)
		return
	}
	entries, next, err := a.audit.List(r.Context(), p.TenantID, f)
	switch {
	case errors.Is(err, audit.ErrInvalidCursor):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.",
			[]portalapi.FieldError{portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired.")})
	case err != nil:
		a.serverError(w, r, "list audit events", err)
	default:
		page := portalapi.AuditEventList{Data: make([]portalapi.AuditEvent, len(entries))}
		for i, e := range entries {
			page.Data[i] = toPortalAuditEvent(e)
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// toPortalAuditEvent maps an audit entry to the contract. Only the documented detail fields are
// copied; platform-only fields never appear in a tenant's events.
func toPortalAuditEvent(e audit.Entry) portalapi.AuditEvent {
	out := portalapi.AuditEvent{
		Id:         e.ID,
		OccurredAt: e.OccurredAt.UTC(),
		Action:     portalapi.AuditAction(e.Action),
		Outcome:    portalapi.AuditOutcome(e.Outcome),
		Actor:      toPortalAuditParty(e.Actor),
		RequestId:  optionalString(e.RequestID),
		UserAgent:  optionalString(e.UserAgent),
	}
	if e.SourceIP.IsValid() {
		ip := e.SourceIP.String()
		out.SourceIp = &ip
	}
	if e.Target != nil {
		t := toPortalAuditParty(*e.Target)
		out.Target = &t
	}
	d := e.Details
	out.Details = portalapi.AuditDetails{ApiKeyName: optionalString(d.APIKeyName), Via: optionalString(d.Via), SenderId: optionalString(d.SenderID),
		PhoneNumberMasked: optionalString(d.PhoneNumberMasked), WebhookHost: optionalString(d.WebhookHost), WebhookEnabled: d.WebhookEnabled,
		BillingRate: optionalString(d.BillingRate), PreviousBillingRate: optionalString(d.PreviousBillingRate),
		BillingAmount: optionalString(d.BillingAmount), BillingReference: optionalString(d.BillingReference),
		BillingReason: optionalString(d.BillingReason)}
	if d.OptOutCount > 0 {
		count := d.OptOutCount
		out.Details.OptOutCount = &count
	}
	if d.RateLimitScope != "" {
		scope := portalapi.AuditDetailsRateLimitScope(d.RateLimitScope)
		out.Details.RateLimitScope = &scope
	}
	if d.RateLimitOperation != "" {
		op := portalapi.AuditDetailsRateLimitOperation(d.RateLimitOperation)
		out.Details.RateLimitOperation = &op
	}
	out.Details.RateLimit = toPortalRatePolicy(d.RateLimit)
	out.Details.PreviousRateLimit = toPortalRatePolicy(d.PreviousRateLimit)
	out.Details.Quota = toPortalQuota(d.Quota)
	out.Details.PreviousQuota = toPortalQuota(d.PreviousQuota)
	if d.Reason != "" {
		reason := string(d.Reason)
		out.Details.Reason = &reason
	}
	if len(d.APIKeyScopes) > 0 {
		scopes := make([]portalapi.ApiKeyScope, len(d.APIKeyScopes))
		for i, sc := range d.APIKeyScopes {
			scopes[i] = portalapi.ApiKeyScope(sc)
		}
		out.Details.ApiKeyScopes = &scopes
	}
	if d.Role != "" {
		role := portalapi.Role(d.Role)
		out.Details.Role = &role
	}
	if d.RequiredPermission != "" {
		perm := portalapi.Permission(d.RequiredPermission)
		out.Details.RequiredPermission = &perm
	}
	if d.LockedUntil != nil {
		until := d.LockedUntil.UTC()
		out.Details.LockedUntil = &until
	}
	if d.DedupIntervalSeconds > 0 {
		seconds := d.DedupIntervalSeconds
		out.Details.DedupIntervalSeconds = &seconds
	}
	// Sender ID events (Phase 4 Group 8, pull request 8.5a): the operator's reason for the customer and a
	// finalization's count. The operator's identity and internal reason are never in a tenant's events.
	out.Details.CustomerReason = optionalString(d.CustomerReason)
	if d.FinalizedMessages > 0 {
		n := d.FinalizedMessages
		out.Details.FinalizedMessages = &n
	}
	return out
}

func toPortalRatePolicy(p *audit.RatePolicy) *portalapi.AuditRatePolicy {
	if p == nil {
		return nil
	}
	return &portalapi.AuditRatePolicy{RequestsPerSecond: p.RequestsPerSecond, Capacity: p.Capacity, Default: p.Default}
}

func toPortalQuota(q *audit.QuotaLimits) *portalapi.AuditQuota {
	if q == nil {
		return nil
	}
	return &portalapi.AuditQuota{DailyMessages: q.DailyMessages, MonthlyMessages: q.MonthlyMessages, DailySegments: q.DailySegments, MonthlySegments: q.MonthlySegments}
}

func toPortalAuditParty(p audit.Party) portalapi.AuditParty {
	out := portalapi.AuditParty{Type: portalapi.AuditPartyType(p.Type), Email: optionalString(p.Email)}
	if p.ID != ([16]byte{}) {
		var id string
		switch p.Type {
		case string(audit.TargetAPIKey):
			id = apikey.Key{ID: p.ID}.IDString() // the form the API key list uses
		case string(audit.TargetWebhookEndpoint):
			id = webhook.EndpointID(p.ID).String() // the form the endpoint list uses
		default:
			id = pgtype.UUID{Bytes: p.ID, Valid: true}.String()
		}
		out.Id = &id
	}
	return out
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
