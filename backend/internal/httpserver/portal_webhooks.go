package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

// Status callback endpoints (Phase 4 Group 12, decision log §30): owners manage the organization's endpoints and
// read their delivery logs in the portal (G12-1, G12-4). Creating an endpoint and replacing its secret need the
// owner's current password, like API keys; the secret is returned only in those responses.

// maxWebhookRequestBytes bounds the endpoint requests (a URL of at most 2,048 characters, a description of at
// most 100 characters and a password of at most 1 KiB).
const maxWebhookRequestBytes = 8 << 10

// WebhookService is what the portal needs to manage callback endpoints (implemented by webhook.Service).
type WebhookService interface {
	Available() bool
	List(ctx context.Context, tenantID tenancy.ID) ([]webhook.Endpoint, error)
	// Create, Update, Delete and RotateSecret write their audit event in the same transaction as the change.
	Create(ctx context.Context, tenantID tenancy.ID, rawURL, description string, actor [16]byte) (webhook.Endpoint, string, error)
	Update(ctx context.Context, tenantID tenancy.ID, id webhook.EndpointID, p webhook.Patch, actor [16]byte) (webhook.Endpoint, error)
	Delete(ctx context.Context, tenantID tenancy.ID, id webhook.EndpointID, actor [16]byte) error
	RotateSecret(ctx context.Context, tenantID tenancy.ID, id webhook.EndpointID, actor [16]byte) (webhook.Endpoint, string, error)
	SendTest(ctx context.Context, tenantID tenancy.ID, id webhook.EndpointID) (webhook.EventID, error)
	Deliveries(ctx context.Context, tenantID tenancy.ID, id webhook.EndpointID, f webhook.DeliveryFilter) ([]webhook.Delivery, string, error)
}

// ListWebhookEndpoints implements GET /portal/v1/webhook-endpoints.
func (a *portalAPI) ListWebhookEndpoints(w http.ResponseWriter, r *http.Request, _ portalapi.ListWebhookEndpointsParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionWebhooksManage)
	if !ok {
		return
	}
	eps, err := a.webhooks.List(r.Context(), p.TenantID)
	if err != nil {
		a.serverError(w, r, "list callback endpoints", err)
		return
	}
	out := portalapi.WebhookEndpointList{Data: make([]portalapi.WebhookEndpoint, len(eps)), CallbacksAvailable: a.webhooks.Available()}
	for i, ep := range eps {
		out.Data[i] = toPortalWebhookEndpoint(ep)
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateWebhookEndpoint implements POST /portal/v1/webhook-endpoints. The owner re-enters their current password
// first (G12-4); the signing secret is in the success response only.
func (a *portalAPI) CreateWebhookEndpoint(w http.ResponseWriter, r *http.Request, _ portalapi.CreateWebhookEndpointParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionWebhooksManage, audit.ActionWebhookEndpointCreate)
	if !ok {
		return
	}
	if !a.webhooks.Available() {
		webhooksUnavailable(w, r)
		return
	}
	raw, ok := readJSONBody(w, r, maxWebhookRequestBytes)
	if !ok {
		return
	}
	fields, errs, malformed := parseWebhookObject(raw, "url", "description", "current_password")
	if malformed {
		malformedJSON(w, r)
		return
	}
	rawURL := webhookString(fields, "url", true, &errs)
	description := webhookDescription(fields, &errs)
	password := webhookPassword(fields, &errs)
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.", errs)
		return
	}
	if !a.reauthenticate(w, r, p, password, audit.ActionWebhookEndpointCreate, "callback endpoint creation") {
		return
	}
	ep, secret, err := a.webhooks.Create(r.Context(), p.TenantID, rawURL, description, p.UserID)
	var urlErr *webhook.URLError
	switch {
	case errors.As(err, &urlErr):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.",
			[]portalapi.FieldError{portalBodyError("/url", "invalid_value", urlErr.Reason)})
		return
	case errors.Is(err, webhook.ErrInvalidDescription):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.",
			[]portalapi.FieldError{invalidWebhookDescription()})
		return
	case errors.Is(err, webhook.ErrLimitReached):
		writePortalProblem(w, r, http.StatusConflict, "endpoint-limit-reached", "Endpoint limit reached",
			"The organization already has 5 callback endpoints. Delete one first.", nil)
		return
	case errors.Is(err, webhook.ErrUnavailable):
		webhooksUnavailable(w, r)
		return
	case err != nil:
		a.serverError(w, r, "create callback endpoint", err)
		return
	}
	a.logWebhookChange(r, p, "callback endpoint created", ep.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, portalapi.WebhookEndpointWithSecret{WebhookEndpoint: toPortalWebhookEndpoint(ep), Secret: secret})
}

// UpdateWebhookEndpoint implements PATCH /portal/v1/webhook-endpoints/{webhook_endpoint_id}.
func (a *portalAPI) UpdateWebhookEndpoint(w http.ResponseWriter, r *http.Request, endpointID portalapi.WebhookEndpointIdPath, _ portalapi.UpdateWebhookEndpointParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionWebhooksManage, audit.ActionWebhookEndpointUpdate)
	if !ok {
		return
	}
	id, err := webhook.ParseEndpointID(endpointID)
	if err != nil {
		notFound(w, r)
		return
	}
	raw, ok := readJSONBody(w, r, maxWebhookRequestBytes)
	if !ok {
		return
	}
	fields, errs, malformed := parseWebhookObject(raw, "enabled", "description")
	if malformed {
		malformedJSON(w, r)
		return
	}
	var patch webhook.Patch
	if v, present := fields["enabled"]; present {
		var enabled bool
		if isJSONNull(v) || json.Unmarshal(v, &enabled) != nil {
			errs = append(errs, portalBodyError("/enabled", "invalid_type", "Must be true or false."))
		} else {
			patch.Enabled = &enabled
		}
	}
	if _, present := fields["description"]; present {
		d := webhookDescription(fields, &errs)
		patch.Description = &d
	}
	if len(errs) == 0 && patch.Enabled == nil && patch.Description == nil {
		errs = append(errs, portalBodyError("", "required", "Change enabled, description or both."))
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.", errs)
		return
	}
	ep, err := a.webhooks.Update(r.Context(), p.TenantID, id, patch, p.UserID)
	switch {
	case errors.Is(err, webhook.ErrNotFound):
		notFound(w, r)
		return
	case errors.Is(err, webhook.ErrInvalidDescription):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.",
			[]portalapi.FieldError{invalidWebhookDescription()})
		return
	case err != nil:
		a.serverError(w, r, "update callback endpoint", err)
		return
	}
	a.logWebhookChange(r, p, "callback endpoint updated", ep.ID)
	writeJSON(w, http.StatusOK, toPortalWebhookEndpoint(ep))
}

// DeleteWebhookEndpoint implements DELETE /portal/v1/webhook-endpoints/{webhook_endpoint_id}.
func (a *portalAPI) DeleteWebhookEndpoint(w http.ResponseWriter, r *http.Request, endpointID portalapi.WebhookEndpointIdPath, _ portalapi.DeleteWebhookEndpointParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionWebhooksManage, audit.ActionWebhookEndpointDelete)
	if !ok {
		return
	}
	id, err := webhook.ParseEndpointID(endpointID)
	if err != nil {
		notFound(w, r)
		return
	}
	switch err := a.webhooks.Delete(r.Context(), p.TenantID, id, p.UserID); {
	case errors.Is(err, webhook.ErrNotFound):
		notFound(w, r)
		return
	case err != nil:
		a.serverError(w, r, "delete callback endpoint", err)
		return
	}
	a.logWebhookChange(r, p, "callback endpoint deleted", id)
	w.WriteHeader(http.StatusNoContent)
}

// RotateWebhookEndpointSecret implements POST /portal/v1/webhook-endpoints/{webhook_endpoint_id}/secret-rotations.
func (a *portalAPI) RotateWebhookEndpointSecret(w http.ResponseWriter, r *http.Request, endpointID portalapi.WebhookEndpointIdPath, _ portalapi.RotateWebhookEndpointSecretParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.requireAudited(w, r, portal.PermissionWebhooksManage, audit.ActionWebhookEndpointRotateSecret)
	if !ok {
		return
	}
	id, err := webhook.ParseEndpointID(endpointID)
	if err != nil {
		notFound(w, r)
		return
	}
	if !a.webhooks.Available() {
		webhooksUnavailable(w, r)
		return
	}
	raw, ok := readJSONBody(w, r, maxWebhookRequestBytes)
	if !ok {
		return
	}
	fields, errs, malformed := parseWebhookObject(raw, "current_password")
	if malformed {
		malformedJSON(w, r)
		return
	}
	password := webhookPassword(fields, &errs)
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more fields are invalid.", errs)
		return
	}
	if !a.reauthenticate(w, r, p, password, audit.ActionWebhookEndpointRotateSecret, "callback secret rotation") {
		return
	}
	ep, secret, err := a.webhooks.RotateSecret(r.Context(), p.TenantID, id, p.UserID)
	switch {
	case errors.Is(err, webhook.ErrNotFound):
		notFound(w, r)
		return
	case errors.Is(err, webhook.ErrUnavailable):
		webhooksUnavailable(w, r)
		return
	case err != nil:
		a.serverError(w, r, "rotate callback secret", err)
		return
	}
	a.logWebhookChange(r, p, "callback secret rotated", ep.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, portalapi.WebhookEndpointWithSecret{WebhookEndpoint: toPortalWebhookEndpoint(ep), Secret: secret})
}

// SendWebhookTestEvent implements POST /portal/v1/webhook-endpoints/{webhook_endpoint_id}/test-events.
func (a *portalAPI) SendWebhookTestEvent(w http.ResponseWriter, r *http.Request, endpointID portalapi.WebhookEndpointIdPath, _ portalapi.SendWebhookTestEventParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionWebhooksManage)
	if !ok {
		return
	}
	id, err := webhook.ParseEndpointID(endpointID)
	if err != nil {
		notFound(w, r)
		return
	}
	if !a.webhooks.Available() {
		webhooksUnavailable(w, r)
		return
	}
	eventID, err := a.webhooks.SendTest(r.Context(), p.TenantID, id)
	switch {
	case errors.Is(err, webhook.ErrNotFound):
		notFound(w, r)
	case errors.Is(err, webhook.ErrEndpointDisabled):
		writePortalProblem(w, r, http.StatusConflict, "endpoint-disabled", "Endpoint disabled",
			"Enable the endpoint before sending a test event.", nil)
	case err != nil:
		a.serverError(w, r, "send callback test event", err)
	default:
		writeJSON(w, http.StatusAccepted, portalapi.WebhookTestEventQueued{EventId: eventID.String()})
	}
}

// ListWebhookDeliveries implements GET /portal/v1/webhook-endpoints/{webhook_endpoint_id}/deliveries.
func (a *portalAPI) ListWebhookDeliveries(w http.ResponseWriter, r *http.Request, endpointID portalapi.WebhookEndpointIdPath, params portalapi.ListWebhookDeliveriesParams) {
	if a.webhooks == nil {
		notFound(w, r)
		return
	}
	p, ok := a.require(w, r, portal.PermissionWebhooksManage)
	if !ok {
		return
	}
	id, err := webhook.ParseEndpointID(endpointID)
	if err != nil {
		notFound(w, r)
		return
	}
	limit, cursor, errs := pageParams(params.Limit, params.Cursor, 25, 100)
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", toPortalFieldErrors(errs))
		return
	}
	deliveries, next, err := a.webhooks.Deliveries(r.Context(), p.TenantID, id, webhook.DeliveryFilter{Limit: limit, Cursor: cursor})
	switch {
	case errors.Is(err, webhook.ErrNotFound):
		notFound(w, r)
	case errors.Is(err, webhook.ErrInvalidCursor):
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.",
			[]portalapi.FieldError{portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired.")})
	case err != nil:
		a.serverError(w, r, "list callback deliveries", err)
	default:
		page := portalapi.WebhookDeliveryList{Data: make([]portalapi.WebhookDelivery, len(deliveries))}
		for i, d := range deliveries {
			page.Data[i] = toPortalWebhookDelivery(d)
		}
		if next != "" {
			page.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, page)
	}
}

// reauthenticate checks the owner's current password before a sensitive callback action. It writes the response
// and returns false when the check fails.
func (a *portalAPI) reauthenticate(w http.ResponseWriter, r *http.Request, p portal.Principal, password string, action audit.Action, what string) bool {
	switch err := a.auth.Reauthenticate(r.Context(), p, password, action); {
	case errors.Is(err, portal.ErrReauthenticationFailed):
		a.logger.InfoContext(r.Context(), what+" refused: re-authentication failed",
			slog.String("request_id", middleware.RequestIDFromContext(r.Context())),
			slog.String("tenant_id", p.TenantID.String()), slog.String("user_id", userIDString(p.UserID)))
		writePortalProblem(w, r, http.StatusForbidden, "reauthentication-failed", "Password confirmation failed",
			"The current password is incorrect, or the account is temporarily locked after too many attempts.", nil)
		return false
	case errors.Is(err, portal.ErrBusy):
		serviceBusy(w, r)
		return false
	case err != nil:
		a.serverError(w, r, what+" re-authentication", err)
		return false
	}
	return true
}

func (a *portalAPI) logWebhookChange(r *http.Request, p portal.Principal, msg string, id webhook.EndpointID) {
	a.logger.InfoContext(r.Context(), msg,
		slog.String("request_id", middleware.RequestIDFromContext(r.Context())),
		slog.String("tenant_id", p.TenantID.String()), slog.String("user_id", userIDString(p.UserID)),
		slog.String("webhook_endpoint_id", id.String()))
}

// webhooksUnavailable writes 503 (webhooks-unavailable): WEBHOOK_SECRET_KEY is not configured (G12-7).
func webhooksUnavailable(w http.ResponseWriter, r *http.Request) {
	writePortalProblem(w, r, http.StatusServiceUnavailable, "webhooks-unavailable", "Status callbacks unavailable",
		"Status callbacks are not available yet.", nil)
}

func invalidWebhookDescription() portalapi.FieldError {
	return portalBodyError("/description", "invalid_value", "Must be at most 100 characters, without control characters.")
}

func isJSONNull(v json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(v), []byte("null")) }

// parseWebhookObject decodes a JSON object whose fields must all be in allowed. malformed means the body is not
// one JSON value.
func parseWebhookObject(raw []byte, allowed ...string) (fields map[string]json.RawMessage, errs []portalapi.FieldError, malformed bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var top any
	if err := dec.Decode(&top); err != nil {
		return nil, nil, true
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, true
	}
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, []portalapi.FieldError{portalBodyError("", "invalid_type", "The body must be a JSON object.")}, false
	}
	for field := range fields {
		known := false
		for _, a := range allowed {
			known = known || field == a
		}
		if !known {
			errs = append(errs, portalBodyError("/"+jsonPointerEscape(field), "unknown_field", "This field is not allowed."))
		}
	}
	return fields, errs, false
}

// webhookString reads a string field. The URL's format is checked by the webhook service.
func webhookString(fields map[string]json.RawMessage, name string, required bool, errs *[]portalapi.FieldError) string {
	v, present := fields[name]
	if !present {
		if required {
			*errs = append(*errs, portalBodyError("/"+name, "required", "This field is required."))
		}
		return ""
	}
	var s string
	if isJSONNull(v) || json.Unmarshal(v, &s) != nil {
		*errs = append(*errs, portalBodyError("/"+name, "invalid_type", "Must be a string."))
		return ""
	}
	if required && s == "" {
		*errs = append(*errs, portalBodyError("/"+name, "required", "This field is required."))
	}
	return s
}

// webhookDescription reads the optional description: a string, or null for none ("" too).
func webhookDescription(fields map[string]json.RawMessage, errs *[]portalapi.FieldError) string {
	v, present := fields["description"]
	if !present || isJSONNull(v) {
		return ""
	}
	var s string
	if json.Unmarshal(v, &s) != nil {
		*errs = append(*errs, portalBodyError("/description", "invalid_type", "Must be a string or null."))
	}
	return s
}

// webhookPassword reads current_password. Error details never echo it.
func webhookPassword(fields map[string]json.RawMessage, errs *[]portalapi.FieldError) string {
	var pw string
	switch v, ok := fields["current_password"]; {
	case !ok:
		*errs = append(*errs, portalBodyError("/current_password", "required", "Enter your current password to confirm."))
	case isJSONNull(v) || json.Unmarshal(v, &pw) != nil:
		*errs = append(*errs, portalBodyError("/current_password", "invalid_type", "Must be a string."))
	case pw == "":
		*errs = append(*errs, portalBodyError("/current_password", "required", "Enter your current password to confirm."))
	case len(pw) > portal.MaxPasswordBytes:
		*errs = append(*errs, portalBodyError("/current_password", "too_long", "Must be at most 1024 bytes."))
	}
	return pw
}

func toPortalWebhookEndpoint(ep webhook.Endpoint) portalapi.WebhookEndpoint {
	out := portalapi.WebhookEndpoint{
		Id: ep.ID.String(), Url: ep.URL, Enabled: ep.Enabled,
		CreatedAt: ep.CreatedAt.UTC(), UpdatedAt: ep.UpdatedAt.UTC(), SecretRotatedAt: ep.SecretRotatedAt,
	}
	if ep.Description != "" {
		d := ep.Description
		out.Description = &d
	}
	return out
}

func toPortalWebhookDelivery(d webhook.Delivery) portalapi.WebhookDelivery {
	out := portalapi.WebhookDelivery{
		Id: d.ID.String(), EventId: d.EventID.String(), EventType: portalapi.WebhookDeliveryEventType(d.EventType),
		State: portalapi.WebhookDeliveryState(d.State), AttemptCount: d.Attempts,
		LastResponseStatus: d.LastResponseStatus, LastError: d.LastError,
		LastAttemptAt: d.LastAttemptAt, NextAttemptAt: d.NextAttemptAt, CompletedAt: d.CompletedAt, CreatedAt: d.CreatedAt.UTC(),
	}
	if d.MessageID != nil {
		id := messaging.MessageID(*d.MessageID).String()
		out.MessageId = &id
	}
	if d.Status != nil {
		s := portalapi.MessageStatus(*d.Status)
		out.Status = &s
	}
	return out
}
