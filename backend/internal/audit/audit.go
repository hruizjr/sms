// Package audit records security events in the durable, append-only security audit log (owner
// decision G4-8; security baseline §9, S-8; Phase 4 Group 6) and lists an organization's events for
// its owners.
//
// # Two tables
//
// An event that belongs to an organization (a sign-in of one of its users, an API key change, a
// refused request of a signed-in user) is stored in security_audit_events, a tenant-owned table under
// forced row-level security: it is written and read only inside that tenant's transaction-local
// context, and only the organization's owners can list it through the portal API. An event that
// belongs to no identifiable organization (a sign-in for an address that is not registered, a
// rate-limited sign-in) is stored in platform_security_events, which has no tenant column; the
// application can insert into it but cannot read it, so no portal user can see platform-wide records.
//
// # Append-only
//
// The application role may insert (and, for its own tenant, read) audit events but has no UPDATE,
// DELETE or TRUNCATE privilege; triggers additionally reject those statements by any role, including
// the table owner. The application cannot choose an event's ID or time either: PostgreSQL assigns
// both when the row is inserted, so an event can be neither back-dated nor made to collide with an
// existing one. Database superusers, and the table owner after disabling the triggers, can still alter
// rows: the log is append-only under the application's permissions, not tamper-proof, and evidence
// that holds against a superuser needs an external immutable export (security baseline S-8).
//
// # Deduplication
//
// Some events would otherwise be written once per request, so that a caller could multiply audit
// writes at will: the refusals of a signed-in user's requests and the attempts on a locked account.
// They carry a DedupKey built from server-side values only (DeniedKey, LockedAttemptKey); the database
// writes the first event of a key and silently skips every later one (INSERT ... ON CONFLICT DO
// NOTHING on a unique index). No existing event is modified and no auxiliary record is created.
//
// # Same transaction
//
// Insert writes an event through the caller's transaction, so a security-sensitive change (an API key
// created or revoked, a session started) and its audit event are committed together or not at all:
// if the event cannot be written, the change is rolled back and the caller reports an error.
//
// # What is never recorded
//
// Passwords, session tokens, API keys and their hashes, authorization headers and message text are
// never part of an event: the request context contributes only the request ID, the client IP address
// and a sanitized user agent, and Details has a fixed set of non-secret fields.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/tenancy"
)

// Action is what happened. Its values are stored and returned by the portal API.
type Action string

// Actions of tenant events (security_audit_events).
//
//nolint:gosec // G101 false positive: these are audit action names, not credentials.
const (
	// ActionSignIn: a portal sign-in (success: a session started; failure: refused credentials).
	ActionSignIn Action = "portal.sign_in"
	// ActionSignOut: a portal user ended their session.
	ActionSignOut Action = "portal.sign_out"
	// ActionAccountLocked: repeated failed sign-ins or re-authentications locked the account.
	ActionAccountLocked Action = "portal.account_locked"
	// ActionAPIKeyList: listing the API keys (recorded only when refused).
	ActionAPIKeyList Action = "api_key.list"
	// ActionAPIKeyCreate: creating an API key (success, failed re-authentication, or refused).
	ActionAPIKeyCreate Action = "api_key.create"
	// ActionAPIKeyRevoke: revoking an API key (success or refused).
	ActionAPIKeyRevoke Action = "api_key.revoke"
	// ActionAuditLogList: reading the audit log (recorded only when refused).
	ActionAuditLogList Action = "audit_log.list"
	// ActionPortalUserCreate: the local administration tool created a portal user.
	ActionPortalUserCreate Action = "portal_user.create"
	// ActionPortalUserUnlock: the local administration tool cleared a portal user's lockout.
	ActionPortalUserUnlock Action = "portal_user.unlock"
	// ActionPortalUserSessionsRevoke: the local administration tool ended a portal user's sessions.
	ActionPortalUserSessionsRevoke Action = "portal_user.sessions_revoke"
	// ActionSenderIDApprove: a platform operator (or the smsctl development fixture) approved a sender ID for the
	// organization.
	ActionSenderIDApprove Action = "sender_id.approve"
	// ActionSenderIDRequest: an owner requested a sender ID (Phase 4 Group 8, G8-63).
	ActionSenderIDRequest Action = "sender_id.request"
	// ActionSenderIDRequestWithdraw: an owner withdrew a pending sender ID request.
	ActionSenderIDRequestWithdraw Action = "sender_id.request_withdraw"
	// ActionSenderIDReject: a platform operator rejected a sender ID request (G8-70).
	ActionSenderIDReject Action = "sender_id.reject"
	// ActionSenderIDSuspend: a platform operator suspended a sender ID; its queued messages are held.
	ActionSenderIDSuspend Action = "sender_id.suspend"
	// ActionSenderIDReinstate: a platform operator reinstated a suspended sender ID.
	ActionSenderIDReinstate Action = "sender_id.reinstate"
	// ActionSenderIDRevoke: a platform operator revoked a sender ID; its queued messages are rejected.
	ActionSenderIDRevoke Action = "sender_id.revoke"
	// ActionSenderIDFinalize: the dispatcher rejected a batch of queued messages of a revoked sender ID (TD-5).
	ActionSenderIDFinalize Action = "sender_id.finalize"
	// ActionSenderIDShare: the organization holds the sender ID under a sharing authorization, or under its renewed
	// terms (pull request 8.5b); the customer reason is the authorization's note, never other organizations' names.
	ActionSenderIDShare Action = "sender_id.share"
	// ActionSenderIDUnshare: the sharing authorization ended and the organization keeps the sender ID alone.
	ActionSenderIDUnshare Action = "sender_id.unshare"
	// ActionRateLimitUpdate: the local administration tool set an organization's or an API key's
	// request-rate policy for one operation (Phase 4 Group 7, G7-5).
	ActionRateLimitUpdate Action = "rate_limit.update"
	// ActionRateLimitReset: the local administration tool removed such a policy, so the default applies.
	ActionRateLimitReset Action = "rate_limit.reset"
	// ActionQuotaUpdate: the local administration tool changed the organization's usage quotas (G7-8).
	ActionQuotaUpdate Action = "quota.update"
	// ActionOptOutAdd: a portal user or an API key added numbers to the organization's opt-out list (G11-5).
	ActionOptOutAdd Action = "opt_out.add"
	// ActionOptOutRemove: an owner removed a number from the organization's opt-out list (G11-4, G11-5).
	ActionOptOutRemove Action = "opt_out.remove"
	// ActionWebhookEndpointCreate: an owner added a callback endpoint (G12-9).
	ActionWebhookEndpointCreate Action = "webhook_endpoint.create"
	// ActionWebhookEndpointUpdate: an owner enabled or disabled a callback endpoint or changed its description.
	ActionWebhookEndpointUpdate Action = "webhook_endpoint.update"
	// ActionWebhookEndpointDelete: an owner deleted a callback endpoint.
	ActionWebhookEndpointDelete Action = "webhook_endpoint.delete"
	// ActionWebhookEndpointRotateSecret: an owner replaced a callback endpoint's signing secret.
	ActionWebhookEndpointRotateSecret Action = "webhook_endpoint.rotate_secret"
	// ActionBillingRateSet: the local administration tool set the organization's rate (a new rate version, G13-6).
	ActionBillingRateSet Action = "billing.rate_set"
	// ActionBillingTopUp: the local administration tool added a top-up to the organization's balance.
	ActionBillingTopUp Action = "billing.top_up"
	// ActionBillingAdjust: the local administration tool corrected the organization's balance, with a reason.
	ActionBillingAdjust Action = "billing.adjust"
	// ActionTenantCreate, ActionTenantActivate, ActionTenantSuspend and ActionTenantReactivate: a platform
	// administrator created, activated, suspended or reactivated the organization (Phase 4 Group 8, G8-6). The
	// actor is the platform operator; the administrator and the internal reason stay in the platform audit.
	ActionTenantCreate     Action = "tenant.create"
	ActionTenantActivate   Action = "tenant.activate"
	ActionTenantSuspend    Action = "tenant.suspend"
	ActionTenantReactivate Action = "tenant.reactivate"
)

// Actions of platform events (platform_security_events): no organization can be identified.
const (
	// ActionSignInRateLimited: sign-in attempts from one source exceeded the per-source limit.
	ActionSignInRateLimited Action = "portal.sign_in_rate_limited"
	// ActionPlatformOptOutAdd and ActionPlatformOptOutRemove: the local administration tool changed the
	// platform-wide opt-out list (G11-5).
	ActionPlatformOptOutAdd    Action = "opt_out.platform_add"
	ActionPlatformOptOutRemove Action = "opt_out.platform_remove"
	// ActionAdminSignIn and ActionAdminSignInThrottled: an admin sign-in attempt for an email that is not an
	// administrator, and a throttled one (Phase 4 Group 8, DG-4.4 item 4). Attempts on known administrator
	// accounts are platform administration audit records instead (internal/admin).
	ActionAdminSignIn          Action = "admin.sign_in"
	ActionAdminSignInThrottled Action = "admin.sign_in_throttled"
)

// TenantActions are the actions of tenant events, in display order.
var TenantActions = []Action{
	ActionSignIn, ActionSignOut, ActionAccountLocked,
	ActionAPIKeyCreate, ActionAPIKeyRevoke, ActionAPIKeyList, ActionAuditLogList,
	ActionPortalUserCreate, ActionPortalUserUnlock, ActionPortalUserSessionsRevoke,
	ActionSenderIDRequest, ActionSenderIDRequestWithdraw, ActionSenderIDApprove, ActionSenderIDReject,
	ActionSenderIDSuspend, ActionSenderIDReinstate, ActionSenderIDRevoke, ActionSenderIDFinalize,
	ActionSenderIDShare, ActionSenderIDUnshare,
	ActionRateLimitUpdate, ActionRateLimitReset, ActionQuotaUpdate, ActionOptOutAdd, ActionOptOutRemove,
	ActionWebhookEndpointCreate, ActionWebhookEndpointUpdate, ActionWebhookEndpointDelete, ActionWebhookEndpointRotateSecret,
	ActionBillingRateSet, ActionBillingTopUp, ActionBillingAdjust,
	ActionTenantCreate, ActionTenantActivate, ActionTenantSuspend, ActionTenantReactivate,
}

// senderIDActions are the sender_id actions; each names its sender ID in Details.SenderID, except a refusal.
var senderIDActions = map[Action]bool{
	ActionSenderIDRequest: true, ActionSenderIDRequestWithdraw: true, ActionSenderIDApprove: true, ActionSenderIDReject: true,
	ActionSenderIDSuspend: true, ActionSenderIDReinstate: true, ActionSenderIDRevoke: true, ActionSenderIDFinalize: true,
	ActionSenderIDShare: true, ActionSenderIDUnshare: true,
}

// senderIDDecisions are the platform operator's decisions, which may carry a customer reason (G8-70).
var senderIDDecisions = map[Action]bool{
	ActionSenderIDApprove: true, ActionSenderIDReject: true, ActionSenderIDSuspend: true, ActionSenderIDReinstate: true,
	ActionSenderIDRevoke: true, ActionSenderIDShare: true, ActionSenderIDUnshare: true,
}

// platformActions are the actions of platform events.
var platformActions = []Action{ActionSignIn, ActionSignInRateLimited, ActionPlatformOptOutAdd, ActionPlatformOptOutRemove,
	ActionAdminSignIn, ActionAdminSignInThrottled}

// PlatformActions returns the actions of platform security events (the admin application's filter).
func PlatformActions() []Action { return slices.Clone(platformActions) }

// Outcome is the result of the action.
type Outcome string

// Outcomes.
const (
	OutcomeSuccess Outcome = "success"
	OutcomeFailure Outcome = "failure" // the actor could not prove who they are (credentials)
	OutcomeDenied  Outcome = "denied"  // refused by policy: missing permission, rate limit
	// OutcomeEnforced: the platform applied a security control (an account lock). It is the outcome
	// of ActionAccountLocked, and of nothing else.
	OutcomeEnforced Outcome = "enforced"
)

// Valid reports whether o is a known outcome.
func (o Outcome) Valid() bool {
	return o == OutcomeSuccess || o == OutcomeFailure || o == OutcomeDenied || o == OutcomeEnforced
}

// ActorType is who performed the action.
type ActorType string

// Actor types.
const (
	ActorPortalUser ActorType = "portal_user" // a signed-in portal user (ID: the user)
	ActorAnonymous  ActorType = "anonymous"   // an unauthenticated caller
	ActorSystem     ActorType = "system"      // the platform itself, or the local administration tool
	ActorAPIKey     ActorType = "api_key"     // an API key of the organization (ID: the key)
	// ActorPlatformOperator is a platform administrator acting in the admin application (Phase 4 Group 8,
	// G8-70). It has no ID: customers never see which administrator acted; the platform audit records that.
	ActorPlatformOperator ActorType = "platform_operator"
)

// Actor is who performed the action.
type Actor struct {
	Type ActorType
	ID   [16]byte // the portal user's ID; zero for anonymous and system actors
}

// PortalUser is the actor of a signed-in portal user.
func PortalUser(id [16]byte) Actor { return Actor{Type: ActorPortalUser, ID: id} }

// APIKey is the actor of a request authenticated with an API key of the organization.
func APIKey(id [16]byte) Actor { return Actor{Type: ActorAPIKey, ID: id} }

// Anonymous is the actor of an unauthenticated request.
var Anonymous = Actor{Type: ActorAnonymous}

// System is the platform itself or the local administration tool (smsctl).
var System = Actor{Type: ActorSystem}

// PlatformOperator is a platform administrator, shown to the organization without an identity (G8-70).
var PlatformOperator = Actor{Type: ActorPlatformOperator}

// TargetType is the kind of resource an action concerned.
type TargetType string

// Target types.
const (
	TargetPortalUser    TargetType = "portal_user"
	TargetPortalSession TargetType = "portal_session"
	TargetAPIKey        TargetType = "api_key"
	// TargetWebhookEndpoint is a callback endpoint (G12-9).
	TargetWebhookEndpoint TargetType = "webhook_endpoint"
	// TargetSenderIDRequest is a sender ID request (G8-63).
	TargetSenderIDRequest TargetType = "sender_id_request"
)

// Target is the resource an action concerned.
type Target struct {
	Type TargetType
	ID   [16]byte
}

// Reason explains a failure, a refusal or a lock. Its values are stored and returned.
type Reason string

// Reasons.
const (
	ReasonInvalidPassword       Reason = "invalid_password"
	ReasonAccountLocked         Reason = "account_locked"
	ReasonUnknownAccount        Reason = "unknown_account" // platform events only
	ReasonInvalidInput          Reason = "invalid_input"   // platform events only: not an acceptable email or password
	ReasonOrganizationNotActive Reason = "organization_not_active"
	ReasonInsufficientRole      Reason = "insufficient_role"
	ReasonTooManyAttempts       Reason = "too_many_attempts"
	ReasonTooManyRequests       Reason = "too_many_requests" // platform events only: the all-attempt rate
	ReasonTooManyFailures       Reason = "too_many_failures" // platform events only: a failure budget
)

// Details are the event's structured metadata. The fields are fixed and none holds a secret: an API
// key's name and permissions are not secret, its value and hash are never included.
type Details struct {
	Reason Reason `json:"reason,omitempty"`
	// APIKeyName and APIKeyScopes describe the key that was created or revoked.
	APIKeyName   string   `json:"api_key_name,omitempty"`
	APIKeyScopes []string `json:"api_key_scopes,omitempty"`
	// Role and RequiredPermission describe a refused request.
	Role               string `json:"role,omitempty"`
	RequiredPermission string `json:"required_permission,omitempty"`
	// LockedUntil is the end of an account lock.
	LockedUntil *time.Time `json:"locked_until,omitempty"`
	// Via names the local administration tool for actions it performed ("smsctl").
	Via string `json:"via,omitempty"`
	// SenderID is the sender ID of a sender_id event (a sender name, not secret).
	SenderID string `json:"sender_id,omitempty"`
	// CustomerReason is the platform operator's reason written for the customer (G8-70): required for a rejection,
	// a suspension and a revocation, optional for an approval and a reinstatement. The operator's identity and
	// internal reason are never included.
	CustomerReason string `json:"customer_reason,omitempty"`
	// FinalizedMessages is the number of queued messages a revocation finalization batch rejected (TD-5).
	FinalizedMessages int `json:"finalized_messages,omitempty"`
	// DedupIntervalSeconds is set on a refusal recorded once per actor, action and interval of this
	// many seconds: repeated refusals in the same interval are not recorded again.
	DedupIntervalSeconds int `json:"dedup_interval_seconds,omitempty"`

	// Request-rate policy changes (ActionRateLimitUpdate, ActionRateLimitReset): the policy's scope
	// ("organization" or "api_key"; an API key is also the event's target), its operation ("submit" or
	// "read"), and the effective policy before and after the change (a default or an override).
	RateLimitScope     string      `json:"rate_limit_scope,omitempty"`
	RateLimitOperation string      `json:"rate_limit_operation,omitempty"`
	RateLimit          *RatePolicy `json:"rate_limit,omitempty"`
	PreviousRateLimit  *RatePolicy `json:"previous_rate_limit,omitempty"`
	// Quota changes (ActionQuotaUpdate): the organization's quotas before and after the change.
	Quota         *QuotaLimits `json:"quota,omitempty"`
	PreviousQuota *QuotaLimits `json:"previous_quota,omitempty"`

	// Opt-out list changes (ActionOptOutAdd, ActionOptOutRemove and the platform actions): how many numbers
	// were added or removed, and, when it is one number, that number masked (MaskPhoneNumber).
	OptOutCount       int    `json:"opt_out_count,omitempty"`
	PhoneNumberMasked string `json:"phone_number_masked,omitempty"`

	// Callback endpoint changes (the webhook_endpoint actions): the endpoint's host only, never its full URL (its
	// path or query may hold the customer's own tokens), and whether it is enabled after the change.
	WebhookHost    string `json:"webhook_host,omitempty"`
	WebhookEnabled *bool  `json:"webhook_enabled,omitempty"`

	// Billing changes (the billing actions, G13-6), amounts in pesos with 4 decimals ("0.3500"): the new rate and the
	// previous one (empty when there was none), a top-up's or adjustment's amount, a top-up's reference and an
	// adjustment's reason.
	BillingRate         string `json:"billing_rate,omitempty"`
	PreviousBillingRate string `json:"previous_billing_rate,omitempty"`
	BillingAmount       string `json:"billing_amount,omitempty"`
	BillingReference    string `json:"billing_reference,omitempty"`
	BillingReason       string `json:"billing_reason,omitempty"`

	// Platform events only: the sign-in limit that refused (Limit is a failure budget's limit or the
	// token bucket's burst), its window or rate, and the prefix length of the limited source.
	Limit              int     `json:"limit,omitempty"`
	WindowSeconds      int     `json:"window_seconds,omitempty"`
	RatePerSecond      float64 `json:"rate_per_second,omitempty"`
	SourcePrefixLength int     `json:"source_prefix_length,omitempty"`
}

// RatePolicy is a request-rate policy in an event's details.
type RatePolicy struct {
	RequestsPerSecond int  `json:"requests_per_second"`
	Capacity          int  `json:"capacity"`
	Default           bool `json:"default"` // the approved default, not an override
}

// QuotaLimits are an organization's quotas in an event's details; nil (JSON null) is no quota.
type QuotaLimits struct {
	DailyMessages   *int64 `json:"daily_messages"`
	MonthlyMessages *int64 `json:"monthly_messages"`
	DailySegments   *int64 `json:"daily_segments"`
	MonthlySegments *int64 `json:"monthly_segments"`
}

// Event is a tenant security event. Its ID and time are assigned by the database.
type Event struct {
	Action  Action
	Outcome Outcome
	Actor   Actor
	Target  *Target // nil when the action concerns no single resource
	Details Details
	// DedupKey, when set, records the event only if the organization has no event with this key yet
	// (DeniedKey, LockedAttemptKey). Empty: always recorded.
	DedupKey string
}

// PlatformEvent is a security event that belongs to no identifiable organization. Its ID and time are
// assigned by the database.
type PlatformEvent struct {
	Action  Action
	Outcome Outcome
	Details Details
}

// DeniedInterval is the interval within which the refusals of one actor's requests for one action
// are recorded once (owner decision, decision log §23).
const DeniedInterval = 5 * time.Minute

// DeniedKey is the deduplication key of a refused request of actor for action at now: one event per
// actor, action and DeniedInterval (intervals are aligned to the Unix epoch).
func DeniedKey(actor Actor, action Action, now time.Time) string {
	interval := now.UTC().Truncate(DeniedInterval).Unix()
	return fmt.Sprintf("denied:%s:%x:%d", action, actor.ID, interval)
}

// LockedAttemptKey is the deduplication key of an attempt (action) on the locked account userID:
// one event per account, action and lock (identified by the time the lock ends).
func LockedAttemptKey(action Action, userID [16]byte, lockedUntil time.Time) string {
	return fmt.Sprintf("locked:%s:%x:%d", action, userID, lockedUntil.UTC().UnixMicro())
}

// dedupKeyAllowed is the form of a deduplication key (the database checks the same).
func dedupKeyAllowed(k string) bool {
	if len(k) < 1 || len(k) > 160 {
		return false
	}
	return strings.Trim(k, "abcdefghijklmnopqrstuvwxyz0123456789_.:-") == ""
}

// Source is the request an event came from. Every field is optional (the local administration tool
// has none).
type Source struct {
	RequestID string
	IP        netip.Addr
	UserAgent string
}

type sourceKey struct{}

// WithSource returns ctx carrying the request source of the events recorded while handling it.
func WithSource(ctx context.Context, s Source) context.Context {
	return context.WithValue(ctx, sourceKey{}, s)
}

// SourceFrom returns the request source stored by WithSource (zero outside an HTTP request).
func SourceFrom(ctx context.Context) Source {
	s, _ := ctx.Value(sourceKey{}).(Source)
	return s
}

// MaxUserAgentCharacters bounds the stored user agent.
const MaxUserAgentCharacters = 256

// NormalizeUserAgent returns ua without control characters, trimmed and cut to
// MaxUserAgentCharacters characters ("" for an empty or invalid value).
func NormalizeUserAgent(ua string) string {
	if !utf8.ValidString(ua) {
		return ""
	}
	ua = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, ua))
	if utf8.RuneCountInString(ua) > MaxUserAgentCharacters {
		ua = strings.TrimSpace(string([]rune(ua)[:MaxUserAgentCharacters]))
	}
	return ua
}

// ErrInvalidEvent reports an event the code should never build (a programmer error).
var ErrInvalidEvent = errors.New("invalid audit event")

// Insert writes ev for tenantID through tx. tx MUST be a transaction of database.DB.InTenantTx for
// tenantID, so that the event commits or rolls back with the change it records. The request source is
// taken from ctx (WithSource). An event whose DedupKey the organization already has is not written,
// and that is not an error.
func Insert(ctx context.Context, tx pgx.Tx, tenantID tenancy.ID, ev Event) error {
	if err := ev.validate(); err != nil {
		return err
	}
	details, err := json.Marshal(ev.Details)
	if err != nil {
		return fmt.Errorf("%w: details: %w", ErrInvalidEvent, err)
	}
	src := SourceFrom(ctx)
	params := sqlcgen.InsertSecurityAuditEventParams{
		TenantID:  pgtype.UUID{Bytes: tenantID, Valid: true},
		Action:    string(ev.Action),
		Outcome:   string(ev.Outcome),
		ActorType: string(ev.Actor.Type),
		RequestID: optional(src.RequestID),
		SourceIp:  optionalAddr(src.IP),
		UserAgent: optional(NormalizeUserAgent(src.UserAgent)),
		Details:   details,
		DedupKey:  optional(ev.DedupKey),
	}
	if ev.Actor.Type == ActorPortalUser || ev.Actor.Type == ActorAPIKey {
		params.ActorID = pgtype.UUID{Bytes: ev.Actor.ID, Valid: true}
	}
	if ev.Target != nil {
		t := string(ev.Target.Type)
		params.TargetType = &t
		params.TargetID = pgtype.UUID{Bytes: ev.Target.ID, Valid: true}
	}
	q := sqlcgen.New(tx)
	if ev.DedupKey == "" {
		// Always written: no ON CONFLICT clause, so a role that cannot read the log can write it.
		err = q.InsertSecurityAuditEventWithoutDedup(ctx, sqlcgen.InsertSecurityAuditEventWithoutDedupParams{
			TenantID: params.TenantID, Action: params.Action, Outcome: params.Outcome, ActorType: params.ActorType,
			ActorID: params.ActorID, TargetType: params.TargetType, TargetID: params.TargetID, RequestID: params.RequestID,
			SourceIp: params.SourceIp, UserAgent: params.UserAgent, Details: params.Details})
	} else {
		_, err = q.InsertSecurityAuditEvent(ctx, params)
	}
	if err != nil {
		return fmt.Errorf("record audit event %s: %w", ev.Action, err)
	}
	return nil
}

// InsertPlatform writes a platform event through db (a pool, a connection or a transaction; no tenant
// context is needed or used). The request source is taken from ctx (WithSource).
func InsertPlatform(ctx context.Context, db sqlcgen.DBTX, ev PlatformEvent) error {
	if !slices.Contains(platformActions, ev.Action) || !ev.Outcome.Valid() || ev.Outcome == OutcomeEnforced {
		return fmt.Errorf("%w: platform event %q (%q)", ErrInvalidEvent, ev.Action, ev.Outcome)
	}
	details, err := json.Marshal(ev.Details)
	if err != nil {
		return fmt.Errorf("%w: details: %w", ErrInvalidEvent, err)
	}
	src := SourceFrom(ctx)
	err = sqlcgen.New(db).InsertPlatformSecurityEvent(ctx, sqlcgen.InsertPlatformSecurityEventParams{
		Action:    string(ev.Action),
		Outcome:   string(ev.Outcome),
		RequestID: optional(src.RequestID),
		SourceIp:  optionalAddr(src.IP),
		UserAgent: optional(NormalizeUserAgent(src.UserAgent)),
		Details:   details,
	})
	if err != nil {
		return fmt.Errorf("record platform security event %s: %w", ev.Action, err)
	}
	return nil
}

func (ev Event) validate() error {
	switch {
	case !slices.Contains(TenantActions, ev.Action):
		return fmt.Errorf("%w: unknown action %q", ErrInvalidEvent, ev.Action)
	case !ev.Outcome.Valid():
		return fmt.Errorf("%w: unknown outcome %q", ErrInvalidEvent, ev.Outcome)
	case (ev.Outcome == OutcomeEnforced) != (ev.Action == ActionAccountLocked):
		return fmt.Errorf("%w: outcome %q is not valid for %q", ErrInvalidEvent, ev.Outcome, ev.Action)
	case ev.DedupKey != "" && !dedupKeyAllowed(ev.DedupKey):
		return fmt.Errorf("%w: deduplication key %q", ErrInvalidEvent, ev.DedupKey)
	case ev.Details.SenderID != "" && !senderIDActions[ev.Action],
		ev.Details.SenderID == "" && senderIDActions[ev.Action] && ev.Outcome != OutcomeDenied:
		// A refused request (a role without the permission) is recorded before its body is read, so it names no
		// sender ID.
		return fmt.Errorf("%w: a sender ID belongs to sender_id events only, and is required there unless refused", ErrInvalidEvent)
	case ev.Details.CustomerReason != "" && !senderIDDecisions[ev.Action],
		ev.Outcome == OutcomeSuccess && ev.Details.CustomerReason == "" &&
			(ev.Action == ActionSenderIDReject || ev.Action == ActionSenderIDSuspend || ev.Action == ActionSenderIDRevoke):
		return fmt.Errorf("%w: a customer reason belongs to sender ID decisions only, and is required for %q", ErrInvalidEvent, ev.Action)
	case (ev.Details.FinalizedMessages > 0) != (ev.Action == ActionSenderIDFinalize):
		return fmt.Errorf("%w: a finalized message count belongs to %q events only, and is required there", ErrInvalidEvent, ActionSenderIDFinalize)
	case (ev.Details.RateLimit != nil) != (ev.Action == ActionRateLimitUpdate || ev.Action == ActionRateLimitReset),
		(ev.Details.RateLimit != nil) != (ev.Details.PreviousRateLimit != nil),
		(ev.Details.RateLimit != nil) != (ev.Details.RateLimitOperation != ""),
		(ev.Details.RateLimit != nil) != (ev.Details.RateLimitScope != ""):
		return fmt.Errorf("%w: a rate-limit policy belongs to rate-limit events only, and is required there", ErrInvalidEvent)
	case (ev.Details.Quota != nil) != (ev.Action == ActionQuotaUpdate), (ev.Details.Quota != nil) != (ev.Details.PreviousQuota != nil):
		return fmt.Errorf("%w: quotas belong to %q events only, and are required there", ErrInvalidEvent, ActionQuotaUpdate)
	}
	optOutChange := ev.Action == ActionOptOutAdd || ev.Action == ActionOptOutRemove
	if (ev.Details.OptOutCount > 0 && !optOutChange) || (optOutChange && ev.Outcome == OutcomeSuccess && ev.Details.OptOutCount < 1) {
		return fmt.Errorf("%w: an opt-out count belongs to opt-out events only, and is required for a change", ErrInvalidEvent)
	}
	d := ev.Details
	switch {
	case (d.BillingRate != "") != (ev.Action == ActionBillingRateSet), d.PreviousBillingRate != "" && ev.Action != ActionBillingRateSet:
		return fmt.Errorf("%w: a billing rate belongs to %q events only, and is required there", ErrInvalidEvent, ActionBillingRateSet)
	case (d.BillingAmount != "") != (ev.Action == ActionBillingTopUp || ev.Action == ActionBillingAdjust):
		return fmt.Errorf("%w: a billing amount belongs to top-up and adjustment events only, and is required there", ErrInvalidEvent)
	case (d.BillingReference != "") != (ev.Action == ActionBillingTopUp):
		return fmt.Errorf("%w: a top-up reference belongs to %q events only, and is required there", ErrInvalidEvent, ActionBillingTopUp)
	case (d.BillingReason != "") != (ev.Action == ActionBillingAdjust):
		return fmt.Errorf("%w: an adjustment reason belongs to %q events only, and is required there", ErrInvalidEvent, ActionBillingAdjust)
	}
	webhookChange := ev.Action == ActionWebhookEndpointCreate || ev.Action == ActionWebhookEndpointUpdate ||
		ev.Action == ActionWebhookEndpointDelete || ev.Action == ActionWebhookEndpointRotateSecret
	if (ev.Details.WebhookHost != "" || ev.Details.WebhookEnabled != nil) && !webhookChange {
		return fmt.Errorf("%w: callback endpoint details belong to webhook_endpoint events only", ErrInvalidEvent)
	}
	switch ev.Actor.Type {
	case ActorPortalUser, ActorAPIKey:
		if ev.Actor.ID == ([16]byte{}) {
			return fmt.Errorf("%w: %s actor without an ID", ErrInvalidEvent, ev.Actor.Type)
		}
	case ActorAnonymous, ActorSystem, ActorPlatformOperator:
		if ev.Actor.ID != ([16]byte{}) {
			return fmt.Errorf("%w: %s actor with an ID", ErrInvalidEvent, ev.Actor.Type)
		}
	default:
		return fmt.Errorf("%w: unknown actor type %q", ErrInvalidEvent, ev.Actor.Type)
	}
	if t := ev.Target; t != nil {
		if (t.Type != TargetPortalUser && t.Type != TargetPortalSession && t.Type != TargetAPIKey && t.Type != TargetWebhookEndpoint &&
			t.Type != TargetSenderIDRequest) ||
			t.ID == ([16]byte{}) {
			return fmt.Errorf("%w: target %q", ErrInvalidEvent, t.Type)
		}
	}
	return nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optionalAddr(ip netip.Addr) *netip.Addr {
	if !ip.IsValid() {
		return nil
	}
	ip = ip.Unmap().WithZone("")
	return &ip
}

// MaskPhoneNumber returns an E.164 number with its middle digits replaced by asterisks, for example
// +63917****567: the country code and the first three and last three digits stay (AGENTS.md §7.6). A value too
// short to mask is replaced entirely.
func MaskPhoneNumber(number string) string {
	if len(number) < 9 {
		return strings.Repeat("*", len(number))
	}
	return number[:6] + strings.Repeat("*", len(number)-9) + number[len(number)-3:]
}
