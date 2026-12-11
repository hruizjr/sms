package admin

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// Organizations, rate limits and quotas (pull request 8.3; G8-6, G8-8, G7-5; design DG-4.4, DG-6.2).
//
// The organization registry (tenants) is platform-owned: it is read and written directly. Everything else
// belongs to one organization and is read and written only in that organization's transaction-local
// context (database.InTenantTx, G8-19; DG-6.1 rules 2 and 3), through the same functions the local
// administration tool uses (internal/ratelimit, internal/usage). Every change writes, in one transaction,
// the change, its record in the organization's audit log (actor "platform operator", no identity, G8-70)
// and its platform audit record (the administrator, role, session, fresh MFA and reason, G8-54). Every read
// of an organization's data is recorded first, once per administrator, organization and data area per five
// minutes, and is refused if it cannot be recorded (DG-4.6, G8-56).

// Errors of the organization operations.
var (
	// ErrOrganizationState: the organization's status does not allow the transition (for example
	// suspending a pending organization).
	ErrOrganizationState = errors.New("not allowed in the organization's current status")
	// ErrInvalidDisplayName: not an acceptable organization name (1 to 200 characters, no control
	// characters).
	ErrInvalidDisplayName = tenancy.ErrInvalidDisplayName
	// ErrInvalidRateLimit: a request rate or capacity outside the bounds (G7-16), or an unknown operation.
	ErrInvalidRateLimit = ratelimit.ErrInvalidPolicy
	// ErrInvalidQuota: a quota outside the bounds (G7-8).
	ErrInvalidQuota = usage.ErrInvalidQuota
)

// Organization is one entry of the organization registry.
type Organization struct {
	ID          [16]byte
	DisplayName string
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// OrganizationFilter filters the organization list. Empty fields are not applied.
type OrganizationFilter struct {
	Status string // pending, active or suspended
	Query  string // a case-insensitive part of the display name
	Cursor string
	Limit  int
}

// Organization list page sizes, and the longest name query.
const (
	DefaultOrganizationPageSize = 50
	MaxOrganizationPageSize     = 100
	MaxOrganizationQueryLength  = tenancy.MaxDisplayNameLength
)

// Data areas of audited organization reads (Details.DataArea).
const (
	DataAreaRateLimits = "rate_limits"
	DataAreaQuotas     = "quotas"
)

// ListOrganizations lists the organization registry, newest first (tenants:read). The registry is platform
// data, not an organization's data, so listing it is not an audited read.
func (s *Service) ListOrganizations(ctx context.Context, p Principal, f OrganizationFilter) ([]Organization, string, error) {
	if err := s.Authorize(ctx, p, PermTenantsRead); err != nil {
		return nil, "", err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultOrganizationPageSize
	}
	limit = min(limit, MaxOrganizationPageSize)
	params := sqlcgen.ListTenantsForAdminParams{PageLimit: int32(limit + 1)} //nolint:gosec // at most MaxOrganizationPageSize+1
	if f.Status != "" {
		if f.Status != string(tenancy.StatusPending) && f.Status != string(tenancy.StatusActive) && f.Status != string(tenancy.StatusSuspended) {
			return nil, "", fmt.Errorf("%w: unknown status", ErrInvalidState)
		}
		params.Status = ptr(f.Status)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		if utf8.RuneCountInString(q) > MaxOrganizationQueryLength {
			q = string([]rune(q)[:MaxOrganizationQueryLength])
		}
		params.NameQuery = ptr(q)
	}
	if f.Cursor != "" {
		id, err := parseOrganizationCursor(f.Cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		params.BeforeID = uuid(id)
	}
	rows, err := sqlcgen.New(s.db.Pool()).ListTenantsForAdmin(ctx, params)
	if err != nil {
		return nil, "", fmt.Errorf("list organizations: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = hex.EncodeToString(rows[len(rows)-1].ID.Bytes[:])
	}
	out := make([]Organization, 0, len(rows))
	for _, r := range rows {
		out = append(out, organizationFromRow(r))
	}
	return out, next, nil
}

func parseOrganizationCursor(c string) ([16]byte, error) {
	var id [16]byte
	b, err := hex.DecodeString(c)
	if err != nil || len(b) != len(id) {
		return id, ErrInvalidCursor
	}
	copy(id[:], b)
	return id, nil
}

func organizationFromRow(r sqlcgen.Tenant) Organization {
	return Organization{ID: r.ID.Bytes, DisplayName: r.DisplayName, Status: r.Status,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

// GetOrganization returns one organization of the registry (tenants:read).
func (s *Service) GetOrganization(ctx context.Context, p Principal, id [16]byte) (Organization, error) {
	if err := s.Authorize(ctx, p, PermTenantsRead); err != nil {
		return Organization{}, err
	}
	t, err := tenancy.NewRepository(s.db.Pool()).Get(ctx, tenancy.ID(id))
	if errors.Is(err, tenancy.ErrNotFound) || errors.Is(err, tenancy.ErrInvalidID) {
		return Organization{}, ErrNotFound
	}
	if err != nil {
		return Organization{}, err
	}
	return fromTenant(t), nil
}

func fromTenant(t tenancy.Tenant) Organization {
	return Organization{ID: t.ID, DisplayName: t.DisplayName, Status: string(t.Status), CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

// actorValid checks, inside a change's transaction, that the acting administrator is still active, still
// has the role the request was authorized with, and that the session is not revoked: a concurrent request
// may have changed them since the request was authenticated.
func actorValid(ctx context.Context, q *sqlcgen.Queries, p Principal) (bool, error) {
	actor, err := q.GetAdminSession(ctx, uuid(p.SessionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check actor: %w", err)
	}
	return actor.Status == statusActive && actor.Role == string(p.Role) && actor.RevokedAt == nil, nil
}

// CreateOrganization registers an organization in the pending status (tenants:create, G8-6). The
// organization's first audit record (tenant.create, actor platform operator) and the platform audit record
// are written in the same transaction. Creation needs neither fresh MFA nor a reason (G8-37).
func (s *Service) CreateOrganization(ctx context.Context, p Principal, displayName string) (Organization, error) {
	if err := s.Authorize(ctx, p, PermTenantsCreate); err != nil {
		return Organization{}, err
	}
	name, err := tenancy.NormalizeDisplayName(displayName)
	if err != nil {
		return Organization{}, err
	}
	var (
		created tenancy.Tenant
		refused error
	)
	err = s.db.InNewTenantTx(ctx, func(tx pgx.Tx) ([16]byte, error) {
		ok, err := actorValid(ctx, sqlcgen.New(tx), p)
		if err != nil {
			return [16]byte{}, err
		}
		if !ok {
			refused = ErrSessionInvalid
			return [16]byte{}, refused
		}
		created, err = tenancy.NewRepository(tx).Create(ctx, name)
		return created.ID, err
	}, func(tx pgx.Tx) error {
		if err := audit.Insert(ctx, tx, created.ID, audit.Event{Action: audit.ActionTenantCreate,
			Outcome: audit.OutcomeSuccess, Actor: audit.PlatformOperator}); err != nil {
			return err
		}
		tid := [16]byte(created.ID)
		return insertEvent(ctx, tx, Event{Action: ActionTenantCreate, Outcome: OutcomeSuccess, Actor: adminActor(p),
			TargetType: TargetTenant, TargetID: created.ID.String(), TargetTenantID: &tid,
			Details: Details{DisplayName: name, NewStatus: string(created.Status)}})
	})
	if refused != nil {
		return Organization{}, refused
	}
	if err != nil {
		return Organization{}, fmt.Errorf("%s: %w", ActionTenantCreate, err)
	}
	return fromTenant(created), nil
}

// organizationTx runs fn in the organization's transaction-local context after checking that the acting
// administrator is still valid and that the organization exists. It returns ErrSessionInvalid or
// ErrNotFound without calling fn.
func (s *Service) organizationTx(ctx context.Context, p Principal, id [16]byte, fn func(tx pgx.Tx, org sqlcgen.Tenant) error) error {
	if database.ValidateTenantID(id) != nil {
		return ErrNotFound // no organization has this identifier
	}
	var refused error
	err := s.db.InTenantTx(ctx, id, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		ok, err := actorValid(ctx, q, p)
		if err != nil {
			return err
		}
		if !ok {
			refused = ErrSessionInvalid
			return nil
		}
		org, err := q.GetTenant(ctx, uuid(id))
		if errors.Is(err, pgx.ErrNoRows) {
			refused = ErrNotFound
			return nil
		}
		if err != nil {
			return fmt.Errorf("load organization: %w", err)
		}
		return fn(tx, org)
	})
	if refused != nil {
		return refused
	}
	return err
}

// statusTransitions are the organization status actions: the action of the organization's audit log, the
// required current status and the new status (the transitions tenancy allows).
var statusTransitions = map[Action]struct {
	tenantAction audit.Action
	from, to     tenancy.Status
}{
	ActionTenantActivate:   {audit.ActionTenantActivate, tenancy.StatusPending, tenancy.StatusActive},
	ActionTenantSuspend:    {audit.ActionTenantSuspend, tenancy.StatusActive, tenancy.StatusSuspended},
	ActionTenantReactivate: {audit.ActionTenantReactivate, tenancy.StatusSuspended, tenancy.StatusActive},
}

// ChangeOrganizationStatus activates, suspends or reactivates an organization (tenants:change_status, fresh
// MFA and a reason, G8-6, G8-15, G8-37). The conditional update makes two concurrent changes of the same
// organization safe: only one succeeds. A suspended organization's users and API keys are refused by the
// client API and portal, as before.
func (s *Service) ChangeOrganizationStatus(ctx context.Context, p Principal, id [16]byte, action Action, reason string) (Organization, error) {
	tr, ok := statusTransitions[action]
	if !ok {
		return Organization{}, fmt.Errorf("%w: %q is not an organization status action", errInvalidEvent, action)
	}
	if err := s.Authorize(ctx, p, PermTenantsChangeStatus); err != nil {
		return Organization{}, err
	}
	target := idString(id)
	reason, err := s.requireStepUpOn(ctx, p, action, TargetTenant, target, reason)
	if err != nil {
		return Organization{}, err
	}
	now := s.clock()
	var (
		changed tenancy.Tenant
		refused error
	)
	err = s.organizationTx(ctx, p, id, func(tx pgx.Tx, org sqlcgen.Tenant) error {
		if tenancy.Status(org.Status) != tr.from {
			refused = ErrOrganizationState
			return nil
		}
		var err error
		changed, err = transition(ctx, tenancy.NewRepository(tx), action, tenancy.ID(id))
		if errors.Is(err, tenancy.ErrInvalidTransition) {
			refused = ErrOrganizationState
			return nil
		}
		if err != nil {
			return err
		}
		if err := audit.Insert(ctx, tx, tenancy.ID(id), audit.Event{Action: tr.tenantAction, Outcome: audit.OutcomeSuccess,
			Actor: audit.PlatformOperator}); err != nil {
			return err
		}
		return insertEvent(ctx, tx, Event{Action: action, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: reason, TargetType: TargetTenant, TargetID: target, TargetTenantID: &id,
			Details: Details{PreviousStatus: string(tr.from), NewStatus: string(tr.to)}})
	})
	if refused != nil {
		if errors.Is(refused, ErrOrganizationState) {
			s.recordRefusal(ctx, Event{Action: action, Outcome: OutcomeDenied, Actor: adminActor(p), FreshMFA: true,
				TargetType: TargetTenant, TargetID: target, TargetTenantID: &id, Details: Details{FailureReason: "invalid_state"},
				DedupKey: refusalKey("state", p.AdminID, action, now)})
		}
		return Organization{}, refused
	}
	if err != nil {
		return Organization{}, fmt.Errorf("%s: %w", action, err)
	}
	return fromTenant(changed), nil
}

func transition(ctx context.Context, r *tenancy.Repository, action Action, id tenancy.ID) (tenancy.Tenant, error) {
	switch action {
	case ActionTenantActivate:
		return r.Activate(ctx, id)
	case ActionTenantSuspend:
		return r.Suspend(ctx, id)
	default:
		return r.Reactivate(ctx, id)
	}
}

// recordRead records an audited read of one organization's data area inside the read's transaction, once
// per administrator, organization and area per five minutes. If it cannot be recorded, the read fails
// (G8-54, G8-56).
func (s *Service) recordRead(ctx context.Context, tx pgx.Tx, p Principal, id [16]byte, area string) error {
	filters := map[string]string{"organization_id": idString(id), "data_area": area}
	err := insertEvent(ctx, tx, Event{Action: ActionTenantDataRead, Outcome: OutcomeSuccess, Actor: adminActor(p),
		TargetType: TargetTenant, TargetID: idString(id), TargetTenantID: &id,
		Details:  Details{DataArea: area, DedupIntervalSeconds: int64(RefusalInterval / time.Second)},
		DedupKey: readKey(p.AdminID, ActionTenantDataRead, filters, s.clock())})
	if err != nil {
		s.metrics.AdminAuditWriteFailure()
		return fmt.Errorf("organization read not recorded: %w", err)
	}
	return nil
}

// APIKeyLimits are one active API key's metadata and effective rate-limit policies. Never the key or its
// hash (DG-6.2).
type APIKeyLimits struct {
	ID         [16]byte
	Label      string
	Scopes     []string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	Policies   map[ratelimit.Operation]ratelimit.EffectivePolicy
}

// RateLimits are an organization's effective request-rate policies and those of its active API keys.
type RateLimits struct {
	Organization map[ratelimit.Operation]ratelimit.EffectivePolicy
	APIKeys      []APIKeyLimits
}

// OrganizationRateLimits returns the organization's rate-limit policies and its active API keys' metadata
// and policies (rate_limits:read). The read is audited.
func (s *Service) OrganizationRateLimits(ctx context.Context, p Principal, id [16]byte) (RateLimits, error) {
	if err := s.Authorize(ctx, p, PermRateLimitsRead); err != nil {
		return RateLimits{}, err
	}
	var out RateLimits
	err := s.organizationTx(ctx, p, id, func(tx pgx.Tx, _ sqlcgen.Tenant) error {
		if err := s.recordRead(ctx, tx, p, id, DataAreaRateLimits); err != nil {
			return err
		}
		tid := tenancy.ID(id)
		var err error
		if out.Organization, err = ratelimit.PoliciesTx(ctx, tx, tid, nil); err != nil {
			return err
		}
		keys, err := sqlcgen.New(tx).ListAPIKeys(ctx, uuid(id))
		if err != nil {
			return err
		}
		out.APIKeys = make([]APIKeyLimits, 0, len(keys))
		for _, k := range keys {
			if k.RevokedAt != nil {
				continue
			}
			kid := k.ID.Bytes
			policies, err := ratelimit.PoliciesTx(ctx, tx, tid, &kid)
			if err != nil {
				return err
			}
			out.APIKeys = append(out.APIKeys, APIKeyLimits{ID: kid, Label: k.Label, Scopes: k.Scopes, CreatedAt: k.CreatedAt.UTC(),
				LastUsedAt: k.LastUsedAt, Policies: policies})
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrSessionInvalid) {
			return RateLimits{}, err
		}
		return RateLimits{}, fmt.Errorf("read organization rate limits: %w", err)
	}
	return out, nil
}

// rateLimitTarget is the platform audit target of a policy: the organization's or an API key's, for one
// operation.
func rateLimitTarget(keyID *[16]byte, op ratelimit.Operation) (scope, target string) {
	if keyID == nil {
		return "organization", "organization:" + string(op)
	}
	return "api_key", "api_key:" + idString(*keyID) + ":" + string(op)
}

func auditPolicy(p ratelimit.EffectivePolicy) *audit.RatePolicy {
	return &audit.RatePolicy{RequestsPerSecond: p.RequestsPerSecond, Capacity: p.Capacity, Default: !p.Override}
}

// SetRateLimit sets the organization's (keyID nil) or one active API key's policy for op (rate_limits:manage,
// fresh MFA and a reason, G8-8, G8-37). Setting the policy that already applies changes and records nothing.
func (s *Service) SetRateLimit(ctx context.Context, p Principal, id [16]byte, keyID *[16]byte, op ratelimit.Operation,
	policy ratelimit.Policy, reason string) (ratelimit.Change, error) {
	if err := s.Authorize(ctx, p, PermRateLimitsManage); err != nil {
		return ratelimit.Change{}, err
	}
	if !op.Valid() {
		return ratelimit.Change{}, fmt.Errorf("%w: unknown operation", ErrInvalidRateLimit)
	}
	if err := policy.Validate(); err != nil {
		return ratelimit.Change{}, err
	}
	return s.changeRateLimit(ctx, p, id, keyID, op, ActionRateLimitUpdate, reason, func(tx pgx.Tx) (ratelimit.Change, error) {
		return ratelimit.SetPolicyTx(ctx, tx, tenancy.ID(id), keyID, op, policy, ratelimit.Changer{Actor: audit.PlatformOperator})
	})
}

// ResetRateLimit removes the organization's (keyID nil) or one active API key's override for op, so the
// approved default applies again (rate_limits:manage, fresh MFA and a reason). Without an override it changes
// and records nothing.
func (s *Service) ResetRateLimit(ctx context.Context, p Principal, id [16]byte, keyID *[16]byte, op ratelimit.Operation,
	reason string) (ratelimit.Change, error) {
	if err := s.Authorize(ctx, p, PermRateLimitsManage); err != nil {
		return ratelimit.Change{}, err
	}
	if !op.Valid() {
		return ratelimit.Change{}, fmt.Errorf("%w: unknown operation", ErrInvalidRateLimit)
	}
	return s.changeRateLimit(ctx, p, id, keyID, op, ActionRateLimitReset, reason, func(tx pgx.Tx) (ratelimit.Change, error) {
		return ratelimit.ResetPolicyTx(ctx, tx, tenancy.ID(id), keyID, op, ratelimit.Changer{Actor: audit.PlatformOperator})
	})
}

func (s *Service) changeRateLimit(ctx context.Context, p Principal, id [16]byte, keyID *[16]byte, op ratelimit.Operation,
	action Action, reason string, change func(tx pgx.Tx) (ratelimit.Change, error)) (ratelimit.Change, error) {
	scope, target := rateLimitTarget(keyID, op)
	reason, err := s.requireStepUpOn(ctx, p, action, TargetRateLimitPolicy, target, reason)
	if err != nil {
		return ratelimit.Change{}, err
	}
	var c ratelimit.Change
	err = s.organizationTx(ctx, p, id, func(tx pgx.Tx, _ sqlcgen.Tenant) error {
		var err error
		if c, err = change(tx); err != nil || !c.Changed {
			return err
		}
		return insertEvent(ctx, tx, Event{Action: action, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: reason, TargetType: TargetRateLimitPolicy, TargetID: target, TargetTenantID: &id,
			Details: Details{RateLimitScope: scope, RateLimitOperation: string(op),
				RateLimit: auditPolicy(c.Current), PreviousRateLimit: auditPolicy(c.Previous)}})
	})
	switch {
	case errors.Is(err, ratelimit.ErrKeyNotFound):
		return ratelimit.Change{}, ErrNotFound
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrSessionInvalid), errors.Is(err, ErrInvalidRateLimit):
		return ratelimit.Change{}, err
	case err != nil:
		return ratelimit.Change{}, fmt.Errorf("%s: %w", action, err)
	}
	return c, nil
}

// Quotas are an organization's quotas and its accepted messages and segments of the current Asia/Manila day
// and month.
type Quotas struct {
	Quota     usage.Quota
	Today     usage.Totals
	ThisMonth usage.Totals
}

// OrganizationQuotas returns the organization's quotas and current usage counters (quotas:read). The read is
// audited.
func (s *Service) OrganizationQuotas(ctx context.Context, p Principal, id [16]byte) (Quotas, error) {
	if err := s.Authorize(ctx, p, PermQuotasRead); err != nil {
		return Quotas{}, err
	}
	var out Quotas
	err := s.organizationTx(ctx, p, id, func(tx pgx.Tx, _ sqlcgen.Tenant) error {
		if err := s.recordRead(ctx, tx, p, id, DataAreaQuotas); err != nil {
			return err
		}
		var err error
		if out.Quota, err = usage.QuotaTx(ctx, tx, tenancy.ID(id)); err != nil {
			return err
		}
		out.Today, out.ThisMonth, err = usage.CurrentTx(ctx, tx, tenancy.ID(id), s.clock())
		return err
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrSessionInvalid) {
			return Quotas{}, err
		}
		return Quotas{}, fmt.Errorf("read organization quotas: %w", err)
	}
	return out, nil
}

// SetQuotas replaces the organization's four quotas (a nil value: no quota) (quotas:manage, fresh MFA and a
// reason, G8-8, G8-37). Setting the quotas that already apply changes and records nothing.
func (s *Service) SetQuotas(ctx context.Context, p Principal, id [16]byte, quota usage.Quota, reason string) (usage.QuotaUpdate, error) {
	if err := s.Authorize(ctx, p, PermQuotasManage); err != nil {
		return usage.QuotaUpdate{}, err
	}
	if err := quota.Validate(); err != nil {
		return usage.QuotaUpdate{}, err
	}
	target := idString(id)
	reason, err := s.requireStepUpOn(ctx, p, ActionQuotaUpdate, TargetQuota, target, reason)
	if err != nil {
		return usage.QuotaUpdate{}, err
	}
	change := usage.QuotaChange{
		DailyMessages: usage.Change{Set: true, Value: quota.DailyMessages}, MonthlyMessages: usage.Change{Set: true, Value: quota.MonthlyMessages},
		DailySegments: usage.Change{Set: true, Value: quota.DailySegments}, MonthlySegments: usage.Change{Set: true, Value: quota.MonthlySegments},
	}
	var u usage.QuotaUpdate
	err = s.organizationTx(ctx, p, id, func(tx pgx.Tx, _ sqlcgen.Tenant) error {
		var err error
		if u, err = usage.UpdateQuotaTx(ctx, tx, tenancy.ID(id), change, audit.PlatformOperator, ""); err != nil || !u.Changed {
			return err
		}
		return insertEvent(ctx, tx, Event{Action: ActionQuotaUpdate, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: reason, TargetType: TargetQuota, TargetID: target, TargetTenantID: &id,
			Details: Details{Quota: auditQuota(u.Current), PreviousQuota: auditQuota(u.Previous)}})
	})
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrSessionInvalid), errors.Is(err, ErrInvalidQuota):
		return usage.QuotaUpdate{}, err
	case err != nil:
		return usage.QuotaUpdate{}, fmt.Errorf("%s: %w", ActionQuotaUpdate, err)
	}
	return u, nil
}

func auditQuota(q usage.Quota) *audit.QuotaLimits {
	return &audit.QuotaLimits{DailyMessages: q.DailyMessages, MonthlyMessages: q.MonthlyMessages,
		DailySegments: q.DailySegments, MonthlySegments: q.MonthlySegments}
}
