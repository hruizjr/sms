package httpserver

import (
	"net/http"
	"time"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Organizations, limits and quotas of the admin API (Phase 4 Group 8, pull request 8.3; G8-6, G8-8, DG-9.4).
// Every handler starts with begin (permission, session stage); the service checks the permission again,
// the step-up and the reason, and writes the change with its audit records in one transaction.

// ListOrganizations implements GET /admin/v1/organizations.
func (a *adminAPI) ListOrganizations(w http.ResponseWriter, r *http.Request, params adminapi.ListOrganizationsParams) {
	p, ok := a.begin(w, r, "listOrganizations")
	if !ok {
		return
	}
	var f admin.OrganizationFilter
	var errs []adminapi.FieldError
	if params.Status != nil {
		if !params.Status.Valid() {
			errs = append(errs, adminParamError("status", "invalid_value", "Use pending, active or suspended."))
		}
		f.Status = string(*params.Status)
	}
	if params.Q != nil {
		if utf8.RuneCountInString(*params.Q) > admin.MaxOrganizationQueryLength {
			errs = append(errs, adminParamError("q", "too_long", "Use at most 200 characters."))
		}
		f.Query = *params.Q
	}
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > admin.MaxOrganizationPageSize {
			errs = append(errs, adminParamError("limit", "out_of_range", "Use 1 to 100."))
		}
		f.Limit = *params.Limit
	}
	if params.Cursor != nil {
		f.Cursor = *params.Cursor
	}
	if len(errs) > 0 {
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "The request has invalid parameters.", errs)
		return
	}
	orgs, next, err := a.svc.ListOrganizations(r.Context(), p, f)
	if err != nil {
		a.fail(w, r, "listOrganizations", err)
		return
	}
	out := adminapi.OrganizationList{Data: make([]adminapi.Organization, 0, len(orgs)), NextCursor: optionalString(next)}
	for _, o := range orgs {
		out.Data = append(out.Data, toAdminOrganization(o))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateOrganization implements POST /admin/v1/organizations.
func (a *adminAPI) CreateOrganization(w http.ResponseWriter, r *http.Request, _ adminapi.CreateOrganizationParams) {
	p, ok := a.begin(w, r, "createOrganization")
	if !ok {
		return
	}
	var req adminapi.CreateOrganizationRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"display_name": &req.DisplayName}) {
		return
	}
	org, err := a.svc.CreateOrganization(r.Context(), p, req.DisplayName)
	if err != nil {
		a.fail(w, r, "createOrganization", err)
		return
	}
	writeJSON(w, http.StatusCreated, toAdminOrganization(org))
}

// GetOrganization implements GET /admin/v1/organizations/{organization_id}.
func (a *adminAPI) GetOrganization(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.GetOrganizationParams) {
	p, ok := a.begin(w, r, "getOrganization")
	if !ok {
		return
	}
	org, err := a.svc.GetOrganization(r.Context(), p, id)
	if err != nil {
		a.fail(w, r, "getOrganization", err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminOrganization(org))
}

// ActivateOrganization implements POST /admin/v1/organizations/{organization_id}/activate.
func (a *adminAPI) ActivateOrganization(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.ActivateOrganizationParams) {
	a.changeOrganizationStatus(w, r, "activateOrganization", id, admin.ActionTenantActivate)
}

// SuspendOrganization implements POST /admin/v1/organizations/{organization_id}/suspend.
func (a *adminAPI) SuspendOrganization(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.SuspendOrganizationParams) {
	a.changeOrganizationStatus(w, r, "suspendOrganization", id, admin.ActionTenantSuspend)
}

// ReactivateOrganization implements POST /admin/v1/organizations/{organization_id}/reactivate.
func (a *adminAPI) ReactivateOrganization(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.ReactivateOrganizationParams) {
	a.changeOrganizationStatus(w, r, "reactivateOrganization", id, admin.ActionTenantReactivate)
}

func (a *adminAPI) changeOrganizationStatus(w http.ResponseWriter, r *http.Request, op string, id adminapi.OrganizationIdPath, action admin.Action) {
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	org, err := a.svc.ChangeOrganizationStatus(r.Context(), p, id, action, req.Reason)
	if err != nil {
		a.fail(w, r, op, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminOrganization(org))
}

// GetOrganizationRateLimits implements GET /admin/v1/organizations/{organization_id}/rate-limits.
func (a *adminAPI) GetOrganizationRateLimits(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.GetOrganizationRateLimitsParams) {
	p, ok := a.begin(w, r, "getOrganizationRateLimits")
	if !ok {
		return
	}
	limits, err := a.svc.OrganizationRateLimits(r.Context(), p, id)
	if err != nil {
		a.fail(w, r, "getOrganizationRateLimits", err)
		return
	}
	out := adminapi.OrganizationRateLimits{Organization: toAdminPolicies(limits.Organization),
		ApiKeys: make([]adminapi.ApiKeyRateLimits, 0, len(limits.APIKeys))}
	for _, k := range limits.APIKeys {
		scopes := k.Scopes
		if scopes == nil {
			scopes = []string{}
		}
		out.ApiKeys = append(out.ApiKeys, adminapi.ApiKeyRateLimits{Id: k.ID, Label: k.Label, Scopes: scopes,
			CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt, Policies: toAdminPolicies(k.Policies)})
	}
	writeJSON(w, http.StatusOK, out)
}

// SetOrganizationRateLimit implements PUT /admin/v1/organizations/{organization_id}/rate-limits/{operation}.
func (a *adminAPI) SetOrganizationRateLimit(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath,
	op adminapi.RateLimitOperationPath, _ adminapi.SetOrganizationRateLimitParams) {
	a.setRateLimit(w, r, "setOrganizationRateLimit", id, nil, op)
}

// ResetOrganizationRateLimit implements POST /admin/v1/organizations/{organization_id}/rate-limits/{operation}/reset.
func (a *adminAPI) ResetOrganizationRateLimit(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath,
	op adminapi.RateLimitOperationPath, _ adminapi.ResetOrganizationRateLimitParams) {
	a.resetRateLimit(w, r, "resetOrganizationRateLimit", id, nil, op)
}

// SetApiKeyRateLimit implements PUT /admin/v1/organizations/{organization_id}/api-keys/{api_key_id}/rate-limits/{operation}.
func (a *adminAPI) SetApiKeyRateLimit(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath,
	keyID adminapi.ApiKeyIdPath, op adminapi.RateLimitOperationPath, _ adminapi.SetApiKeyRateLimitParams) {
	key := [16]byte(keyID)
	a.setRateLimit(w, r, "setApiKeyRateLimit", id, &key, op)
}

// ResetApiKeyRateLimit implements POST /admin/v1/organizations/{organization_id}/api-keys/{api_key_id}/rate-limits/{operation}/reset.
func (a *adminAPI) ResetApiKeyRateLimit(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath,
	keyID adminapi.ApiKeyIdPath, op adminapi.RateLimitOperationPath, _ adminapi.ResetApiKeyRateLimitParams) {
	key := [16]byte(keyID)
	a.resetRateLimit(w, r, "resetApiKeyRateLimit", id, &key, op)
}

func (a *adminAPI) setRateLimit(w http.ResponseWriter, r *http.Request, opID string, id adminapi.OrganizationIdPath,
	keyID *[16]byte, op adminapi.RateLimitOperationPath) {
	p, ok := a.begin(w, r, opID)
	if !ok {
		return
	}
	if !validRateLimitOperation(w, r, op) {
		return
	}
	var req adminapi.RateLimitRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	change, err := a.svc.SetRateLimit(r.Context(), p, id, keyID, ratelimit.Operation(op),
		ratelimit.Policy{RequestsPerSecond: req.RequestsPerSecond, Capacity: req.Capacity}, req.Reason)
	if err != nil {
		a.fail(w, r, opID, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminRateLimitChange(ratelimit.Operation(op), change))
}

func (a *adminAPI) resetRateLimit(w http.ResponseWriter, r *http.Request, opID string, id adminapi.OrganizationIdPath,
	keyID *[16]byte, op adminapi.RateLimitOperationPath) {
	p, ok := a.begin(w, r, opID)
	if !ok {
		return
	}
	if !validRateLimitOperation(w, r, op) {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	change, err := a.svc.ResetRateLimit(r.Context(), p, id, keyID, ratelimit.Operation(op), req.Reason)
	if err != nil {
		a.fail(w, r, opID, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminRateLimitChange(ratelimit.Operation(op), change))
}

func validRateLimitOperation(w http.ResponseWriter, r *http.Request, op adminapi.RateLimitOperationPath) bool {
	if op.Valid() {
		return true
	}
	writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "The request has invalid parameters.",
		[]adminapi.FieldError{adminParamError("operation", "invalid_value", "Use submit or read.")})
	return false
}

// GetOrganizationQuotas implements GET /admin/v1/organizations/{organization_id}/quotas.
func (a *adminAPI) GetOrganizationQuotas(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.GetOrganizationQuotasParams) {
	p, ok := a.begin(w, r, "getOrganizationQuotas")
	if !ok {
		return
	}
	q, err := a.svc.OrganizationQuotas(r.Context(), p, id)
	if err != nil {
		a.fail(w, r, "getOrganizationQuotas", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.OrganizationQuotas{Quotas: toAdminQuotas(q.Quota),
		Today: toAdminUsageTotals(q.Today), ThisMonth: toAdminUsageTotals(q.ThisMonth)})
}

// SetOrganizationQuotas implements PUT /admin/v1/organizations/{organization_id}/quotas.
func (a *adminAPI) SetOrganizationQuotas(w http.ResponseWriter, r *http.Request, id adminapi.OrganizationIdPath, _ adminapi.SetOrganizationQuotasParams) {
	p, ok := a.begin(w, r, "setOrganizationQuotas")
	if !ok {
		return
	}
	var req adminapi.QuotasRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	u, err := a.svc.SetQuotas(r.Context(), p, id, usage.Quota{DailyMessages: req.DailyMessages, MonthlyMessages: req.MonthlyMessages,
		DailySegments: req.DailySegments, MonthlySegments: req.MonthlySegments}, req.Reason)
	if err != nil {
		a.fail(w, r, "setOrganizationQuotas", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.QuotaChange{Previous: toAdminQuotas(u.Previous), Current: toAdminQuotas(u.Current), Changed: u.Changed})
}

func toAdminOrganization(o admin.Organization) adminapi.Organization {
	return adminapi.Organization{Id: o.ID, DisplayName: o.DisplayName, Status: adminapi.OrganizationStatus(o.Status),
		CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt}
}

// toAdminPolicies lists one policy per operation, in display order.
func toAdminPolicies(m map[ratelimit.Operation]ratelimit.EffectivePolicy) []adminapi.RateLimitPolicy {
	out := make([]adminapi.RateLimitPolicy, 0, len(ratelimit.Operations))
	for _, op := range ratelimit.Operations {
		if p, ok := m[op]; ok {
			out = append(out, toAdminPolicy(op, p))
		}
	}
	return out
}

func toAdminPolicy(op ratelimit.Operation, p ratelimit.EffectivePolicy) adminapi.RateLimitPolicy {
	return adminapi.RateLimitPolicy{Operation: adminapi.RateLimitOperation(op), RequestsPerSecond: p.RequestsPerSecond,
		Capacity: p.Capacity, IsDefault: !p.Override}
}

func toAdminRateLimitChange(op ratelimit.Operation, c ratelimit.Change) adminapi.RateLimitChange {
	return adminapi.RateLimitChange{Previous: toAdminPolicy(op, c.Previous), Current: toAdminPolicy(op, c.Current), Changed: c.Changed}
}

func toAdminQuotas(q usage.Quota) adminapi.Quotas {
	return adminapi.Quotas{DailyMessages: q.DailyMessages, MonthlyMessages: q.MonthlyMessages,
		DailySegments: q.DailySegments, MonthlySegments: q.MonthlySegments}
}

func toAdminUsageTotals(t usage.Totals) adminapi.UsageTotals {
	return adminapi.UsageTotals{PeriodStart: openapi_types.Date{Time: t.Start.UTC().Truncate(24 * time.Hour)},
		Messages: t.Messages, Segments: t.Segments}
}
