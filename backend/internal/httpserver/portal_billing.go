package httpserver

import (
	"context"
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/hruizjr/sms/backend/internal/billing"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/portalapi"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// PortalBillingService reads an organization's prepaid credit for the portal (implemented by billing.Service;
// Phase 4 Group 13, G13-7). Nothing here changes a balance: rates and top-ups are entered with smsctl.
type PortalBillingService interface {
	Estimate(ctx context.Context, tenantID tenancy.ID, count int64) (billing.Estimate, error)
	Summary(ctx context.Context, tenantID tenancy.ID) (billing.Summary, error)
	Entries(ctx context.Context, tenantID tenancy.ID, limit int, after *billing.Cursor) ([]billing.Entry, bool, error)
}

// costEstimate prices count segments (segments × recipients for a blast) at the organization's current rate, for
// the compose and blast review steps. Nothing is reserved.
func (a *portalAPI) costEstimate(ctx context.Context, tenantID tenancy.ID, count int64) (portalapi.CostEstimate, error) {
	e, err := a.billing.Estimate(ctx, tenantID, count)
	if err != nil {
		return portalapi.CostEstimate{}, err
	}
	out := portalapi.CostEstimate{
		Currency: portalapi.CostEstimateCurrencyPHP, RateConfigured: e.RateConfigured, AvailableBalance: e.Available.String(),
	}
	if e.RateConfigured {
		rate, cost := e.Rate.String(), e.Cost.String()
		out.RatePerSegment, out.EstimatedCost = &rate, &cost
		out.Sufficient = e.Cost <= e.Available
	}
	return out, nil
}

// GetBilling implements GET /portal/v1/billing: the organization's balance and current rate (owners only).
func (a *portalAPI) GetBilling(w http.ResponseWriter, r *http.Request, _ portalapi.GetBillingParams) {
	p, ok := a.require(w, r, portal.PermissionBillingRead)
	if !ok {
		return
	}
	sum, err := a.billing.Summary(r.Context(), p.TenantID)
	if err != nil {
		a.serverError(w, r, "read billing summary", err)
		return
	}
	out := portalapi.BillingSummary{
		Currency:         portalapi.BillingSummaryCurrencyPHP,
		AvailableBalance: sum.Balance.Available.String(),
		ReservedBalance:  sum.Balance.Reserved.String(),
	}
	if sum.Rate != nil {
		out.Rate = &portalapi.BillingRate{PerSegment: sum.Rate.PerSegment.String(), Since: sum.Rate.Since.UTC()}
	}
	writeJSON(w, http.StatusOK, out)
}

// ListBillingEntries implements GET /portal/v1/billing/entries: the organization's ledger, newest first (owners
// only).
func (a *portalAPI) ListBillingEntries(w http.ResponseWriter, r *http.Request, params portalapi.ListBillingEntriesParams) {
	p, ok := a.require(w, r, portal.PermissionBillingRead)
	if !ok {
		return
	}
	limit := 25
	var (
		errs  []portalapi.FieldError
		after *billing.Cursor
	)
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > 100 {
			errs = append(errs, portalParamError("limit", "out_of_range", "Must be from 1 to 100."))
		}
		limit = *params.Limit
	}
	if params.Cursor != nil {
		c, err := billing.ParseCursor(*params.Cursor)
		if err != nil {
			errs = append(errs, portalParamError("cursor", "invalid_cursor", "The cursor is invalid or expired."))
		}
		after = &c
	}
	if len(errs) > 0 {
		writePortalProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "One or more parameters are invalid.", errs)
		return
	}
	entries, more, err := a.billing.Entries(r.Context(), p.TenantID, limit, after)
	if err != nil {
		a.serverError(w, r, "list billing entries", err)
		return
	}
	page := portalapi.BillingEntryList{Data: make([]portalapi.BillingEntry, len(entries))}
	for i, e := range entries {
		page.Data[i] = toPortalBillingEntry(e)
	}
	if more && len(entries) > 0 {
		last := entries[len(entries)-1]
		next := billing.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}.String()
		page.NextCursor = &next
	}
	writeJSON(w, http.StatusOK, page)
}

func toPortalBillingEntry(e billing.Entry) portalapi.BillingEntry {
	out := portalapi.BillingEntry{
		Id: openapi_types.UUID(e.ID), Type: portalapi.BillingEntryType(e.Type), Amount: e.Amount.String(),
		AvailableAfter: e.AvailableAfter.String(), ReservedAfter: e.ReservedAfter.String(), CreatedAt: e.CreatedAt.UTC(),
		Reference: optionalString(e.Reference), Reason: optionalString(e.Reason),
	}
	if e.MessageID != ([16]byte{}) {
		id := messaging.MessageID(e.MessageID).String()
		out.MessageId = &id
	}
	if e.BlastID != ([16]byte{}) {
		id := messaging.BlastID(e.BlastID).String()
		out.BlastId = &id
	}
	return out
}

// isCreditRefusal reports whether err refused a message or blast for prepaid credit (G13-3, G13-5).
func isCreditRefusal(err error) bool {
	return errors.Is(err, billing.ErrInsufficientCredit) || errors.Is(err, billing.ErrRateNotConfigured)
}

// creditRefused answers 402 insufficient-credit or 402 rate-not-configured. Nothing was stored and the idempotency
// key was not recorded (D-094c).
func creditRefused(w http.ResponseWriter, r *http.Request, write problemWriter, err error) {
	if errors.Is(err, billing.ErrRateNotConfigured) {
		write(w, r, http.StatusPaymentRequired, "rate-not-configured", "Rate not configured",
			"No rate is configured for this account, so it cannot send messages.")
		return
	}
	write(w, r, http.StatusPaymentRequired, "insufficient-credit", "Insufficient credit",
		"The account does not have enough available credit for this request.")
}
