package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
)

// Action is a platform administration audit action (the closed list of DG-4.6, G8-56). Each value is
// in the table's CHECK constraint.
type Action string

// Actions of pull request 8.1. Later pull requests add theirs with their endpoints.
const (
	ActionBootstrap               Action = "admin.bootstrap"
	ActionInvite                  Action = "admin.invite"
	ActionInviteRevoke            Action = "admin.invite_revoke"
	ActionSetupComplete           Action = "admin.setup_complete"
	ActionCredentialReset         Action = "admin.credential_reset" //nolint:gosec // an audit action name, not a credential
	ActionDisable                 Action = "admin.disable"
	ActionEnable                  Action = "admin.enable"
	ActionRoleChange              Action = "admin.role_change"
	ActionMFAReset                Action = "admin.mfa_reset"
	ActionSessionsRevoke          Action = "admin.sessions_revoke"
	ActionSignIn                  Action = "admin.sign_in"
	ActionSignOut                 Action = "admin.sign_out"
	ActionMFAEnrol                Action = "admin.mfa_enrol"
	ActionMFAFailure              Action = "admin.mfa_failure"
	ActionRecoveryCodeUse         Action = "admin.recovery_code_use"
	ActionRecoveryCodesRegenerate Action = "admin.recovery_codes_regenerate"
	ActionPasswordChange          Action = "admin.password_change"
	ActionThrottled               Action = "admin.throttled"
	ActionStepUp                  Action = "admin.step_up"
	ActionPlatformAuditList       Action = "platform_audit.list"
	ActionProductionEnabled       Action = "admin.production_enabled"

	// Organizations, rate limits and quotas (pull request 8.3; G8-6, G8-8, DG-4.6).
	ActionTenantCreate     Action = "tenant.create"
	ActionTenantActivate   Action = "tenant.activate"
	ActionTenantSuspend    Action = "tenant.suspend"
	ActionTenantReactivate Action = "tenant.reactivate"
	ActionRateLimitUpdate  Action = "rate_limit.update"
	ActionRateLimitReset   Action = "rate_limit.reset"
	ActionQuotaUpdate      Action = "quota.update"
	// ActionTenantDataRead is an audited read of one organization's data, with the data area in the details
	// (DG-4.6, DG-6.1 rule 4).
	ActionTenantDataRead Action = "tenant_data.read"

	// Platform security events and source-address reveals (pull request 8.4; DG-5, G8-76, TD-11 to TD-14).
	// ActionSecurityEventsList is an audited read of the security events with its filters (DG-5.3); the
	// reveals record one full source address shown to an administrator, never deduplicated (G8-76).
	ActionSecurityEventsList           Action = "security_events.list"
	ActionSecurityEventsRevealSourceIP Action = "security_events.reveal_source_ip"
	ActionPlatformAuditRevealSourceIP  Action = "platform_audit.reveal_source_ip"

	// Sender ID review and decisions (pull request 8.5a; G8-62, DG-10.9). ActionSenderIDRequestsList is an
	// audited read of the cross-organization review queue (G8-59); the decisions need fresh MFA and a reason.
	ActionSenderIDRequestsList Action = "sender_id_requests.list"
	ActionSenderIDApprove      Action = "sender_id.approve"
	ActionSenderIDReject       Action = "sender_id.reject"
	ActionSenderIDSuspend      Action = "sender_id.suspend"
	ActionSenderIDReinstate    Action = "sender_id.reinstate"
	ActionSenderIDRevoke       Action = "sender_id.revoke"
)

// Actions lists every action of this pull request (the audit page's filter and the tests).
var Actions = []Action{
	ActionBootstrap, ActionInvite, ActionInviteRevoke, ActionSetupComplete, ActionCredentialReset, ActionDisable,
	ActionEnable, ActionRoleChange, ActionMFAReset, ActionSessionsRevoke, ActionSignIn, ActionSignOut, ActionMFAEnrol,
	ActionMFAFailure, ActionRecoveryCodeUse, ActionRecoveryCodesRegenerate, ActionPasswordChange, ActionThrottled,
	ActionStepUp, ActionPlatformAuditList, ActionProductionEnabled,
	ActionTenantCreate, ActionTenantActivate, ActionTenantSuspend, ActionTenantReactivate,
	ActionRateLimitUpdate, ActionRateLimitReset, ActionQuotaUpdate, ActionTenantDataRead,
	ActionSecurityEventsList, ActionSecurityEventsRevealSourceIP, ActionPlatformAuditRevealSourceIP,
	ActionSenderIDRequestsList, ActionSenderIDApprove, ActionSenderIDReject, ActionSenderIDSuspend,
	ActionSenderIDReinstate, ActionSenderIDRevoke,
}

// StepUpActions are the actions that need a fresh-MFA window and a reason (G8-37). The table's CHECK
// constraint holds the same list for successful records.
var StepUpActions = []Action{
	ActionInvite, ActionInviteRevoke, ActionCredentialReset, ActionDisable, ActionEnable, ActionRoleChange,
	ActionMFAReset, ActionSessionsRevoke, ActionRecoveryCodesRegenerate, ActionPasswordChange,
	ActionTenantActivate, ActionTenantSuspend, ActionTenantReactivate,
	ActionRateLimitUpdate, ActionRateLimitReset, ActionQuotaUpdate,
	ActionSecurityEventsRevealSourceIP, ActionPlatformAuditRevealSourceIP,
	ActionSenderIDApprove, ActionSenderIDReject, ActionSenderIDSuspend, ActionSenderIDReinstate, ActionSenderIDRevoke,
}

// OrganizationActions are the actions that affect one organization: a successful record names it in
// target_tenant_id (G8-52; the table's CHECK constraint holds the same list).
var OrganizationActions = []Action{
	ActionTenantCreate, ActionTenantActivate, ActionTenantSuspend, ActionTenantReactivate,
	ActionRateLimitUpdate, ActionRateLimitReset, ActionQuotaUpdate, ActionTenantDataRead,
	ActionSenderIDApprove, ActionSenderIDReject, ActionSenderIDSuspend, ActionSenderIDReinstate, ActionSenderIDRevoke,
}

// Outcome of an action.
type Outcome string

// Outcomes.
const (
	OutcomeSuccess  Outcome = "success"
	OutcomeFailure  Outcome = "failure"  // credentials or a code were refused
	OutcomeDenied   Outcome = "denied"   // refused by policy: permission, fresh MFA, reason, state
	OutcomeEnforced Outcome = "enforced" // throttling applied (ActionThrottled only)
)

// ActorType is who acted.
type ActorType string

// Actor types (G8-51, G8-82). "system" is reserved for a separately approved scheduled job.
const (
	ActorAdmin     ActorType = "admin"
	ActorBootstrap ActorType = "bootstrap"
	ActorAnonymous ActorType = "anonymous"
)

// Actor is who acted: an authenticated administrator (with the role at the time and the session) or
// an anonymous caller (sign-in attempts before the second factor, setup links).
type Actor struct {
	Type      ActorType
	AdminID   [16]byte
	Role      Role
	SessionID *[16]byte
}

func adminActor(p Principal) Actor {
	return Actor{Type: ActorAdmin, AdminID: p.AdminID, Role: p.Role, SessionID: &p.SessionID}
}

// Target types.
const (
	TargetAdminUser       = "admin_user"
	TargetAdminSession    = "admin_session"
	TargetTenant          = "tenant"
	TargetRateLimitPolicy = "rate_limit_policy"
	TargetQuota           = "quota"
	// TargetSecurityEvent and TargetAuditEvent: the record whose full source address was revealed.
	TargetSecurityEvent = "platform_security_event"
	TargetAuditEvent    = "platform_audit_event"
	// TargetSenderID is a sender ID by its original value (unique within the target organization);
	// TargetSenderIDRequest a request by its identifier (pull request 8.5a).
	TargetSenderID        = "sender_id"
	TargetSenderIDRequest = "sender_id_request"
)

// Details are the closed, non-secret details of a record (at most 4 KiB, G8-51). Never a password,
// TOTP secret or code, recovery code, setup token, session secret, key, hash or message text.
type Details struct {
	// FailureReason explains a failure or refusal (a code, not free text).
	FailureReason string `json:"failure_reason,omitempty"`
	// RequiredPermission and Role describe a refused request.
	RequiredPermission string `json:"required_permission,omitempty"`
	Role               string `json:"role,omitempty"`
	// PreviousRole and NewRole describe a role change; PreviousStatus and NewStatus a status change.
	PreviousRole   string `json:"previous_role,omitempty"`
	NewRole        string `json:"new_role,omitempty"`
	PreviousStatus string `json:"previous_status,omitempty"`
	NewStatus      string `json:"new_status,omitempty"`
	// DisplayName is a created organization's name (registry data, not tenant data).
	DisplayName string `json:"display_name,omitempty"`
	// DataArea names the organization data an audited read returned ("rate_limits" or "quotas").
	DataArea string `json:"data_area,omitempty"`
	// Rate-limit policy changes: the scope ("organization" or "api_key"), the operation and the effective
	// policy before and after. Quota changes: the quotas before and after (null: no quota).
	RateLimitScope     string             `json:"rate_limit_scope,omitempty"`
	RateLimitOperation string             `json:"rate_limit_operation,omitempty"`
	RateLimit          *audit.RatePolicy  `json:"rate_limit,omitempty"`
	PreviousRateLimit  *audit.RatePolicy  `json:"previous_rate_limit,omitempty"`
	Quota              *audit.QuotaLimits `json:"quota,omitempty"`
	PreviousQuota      *audit.QuotaLimits `json:"previous_quota,omitempty"`
	// MFAMethod is how a sign-in completed ("totp" or "recovery_code").
	MFAMethod string `json:"mfa_method,omitempty"`
	// RemainingRecoveryCodes after a recovery code was used (DG-2.6).
	RemainingRecoveryCodes *int64 `json:"remaining_recovery_codes,omitempty"`
	// SessionsRevoked counts the sessions a change ended (G8-16, G8-39).
	SessionsRevoked *int64 `json:"sessions_revoked,omitempty"`
	// SetupLinkExpiresAt is the expiry of an issued setup link (never the link itself).
	SetupLinkExpiresAt *time.Time `json:"setup_link_expires_at,omitempty"`
	// ThrottleLayer and RetryAfterSeconds describe a throttled attempt.
	ThrottleLayer     string `json:"throttle_layer,omitempty"`
	RetryAfterSeconds int64  `json:"retry_after_seconds,omitempty"`
	// DedupIntervalSeconds: a refusal or read recorded once per this many seconds.
	DedupIntervalSeconds int64 `json:"dedup_interval_seconds,omitempty"`
	// Filters of an audited read (G8-56).
	Filters map[string]string `json:"filters,omitempty"`
	// Bootstrap attribution (G8-43): the operator and change reference as declared on the command
	// line, which are not verified.
	DeclaredOperator  string `json:"declared_operator,omitempty"`
	DeclaredReference string `json:"declared_reference,omitempty"`
	Unverified        bool   `json:"declared_values_unverified,omitempty"`
	// Sender ID decisions (DG-10.9): the sender ID's original value, the request decided, the approval
	// generation concerned, the reason shown to the customer and M360's provisioning reference (R7).
	SenderID              string `json:"sender_id,omitempty"`
	RequestID             string `json:"request_id,omitempty"`
	ApprovalGeneration    int    `json:"approval_generation,omitempty"`
	CustomerReason        string `json:"customer_reason,omitempty"`
	ProvisioningReference string `json:"provisioning_reference,omitempty"`
}

// MaxDetailsBytes is the size limit of details (the database checks the same).
const MaxDetailsBytes = 4096

// Event is one platform administration audit record. id, seq and occurred_at are assigned by
// PostgreSQL.
type Event struct {
	Action         Action
	Outcome        Outcome
	Actor          Actor
	TargetType     string
	TargetID       string
	TargetTenantID *[16]byte
	FreshMFA       bool
	Reason         string
	Details        Details
	DedupKey       string
}

// errInvalidEvent reports an event the code should never build.
var errInvalidEvent = errors.New("invalid platform audit event")

func (ev Event) validate() error {
	switch {
	case !slices.Contains(Actions, ev.Action):
		return fmt.Errorf("%w: action %q", errInvalidEvent, ev.Action)
	case (ev.Outcome == OutcomeEnforced) != (ev.Action == ActionThrottled):
		return fmt.Errorf("%w: outcome %q for %q", errInvalidEvent, ev.Outcome, ev.Action)
	case ev.Actor.Type == ActorAdmin && !ev.Actor.Role.Valid():
		return fmt.Errorf("%w: admin actor without a role", errInvalidEvent)
	case ev.Actor.Type != ActorAdmin && ev.Actor.Type != ActorAnonymous:
		return fmt.Errorf("%w: actor type %q (the bootstrap writes its own record)", errInvalidEvent, ev.Actor.Type)
	case ev.Outcome == OutcomeSuccess && slices.Contains(OrganizationActions, ev.Action) && ev.TargetTenantID == nil:
		return fmt.Errorf("%w: %q without its organization", errInvalidEvent, ev.Action)
	}
	return nil
}

// insertEvent writes ev through db (a transaction for state changes, G8-54). The request source is
// taken from ctx (audit.WithSource). An event whose DedupKey exists is not written; that is not an
// error.
func insertEvent(ctx context.Context, db sqlcgen.DBTX, ev Event) error {
	if err := ev.validate(); err != nil {
		return err
	}
	details, err := json.Marshal(ev.Details)
	if err != nil {
		return fmt.Errorf("%w: details: %w", errInvalidEvent, err)
	}
	if len(details) > MaxDetailsBytes {
		return fmt.Errorf("%w: details exceed %d bytes", errInvalidEvent, MaxDetailsBytes)
	}
	src := audit.SourceFrom(ctx)
	p := sqlcgen.InsertPlatformAdminAuditEventParams{
		ActorType:  string(ev.Actor.Type),
		Action:     string(ev.Action),
		Outcome:    string(ev.Outcome),
		TargetType: optional(ev.TargetType),
		TargetID:   optional(ev.TargetID),
		FreshMfa:   ev.FreshMFA,
		Reason:     optional(ev.Reason),
		RequestID:  optional(src.RequestID),
		UserAgent:  optional(audit.NormalizeUserAgent(src.UserAgent)),
		Details:    details,
		DedupKey:   optional(ev.DedupKey),
	}
	if src.IP.IsValid() {
		ip := src.IP.Unmap()
		p.SourceIp = &ip
	}
	if ev.Actor.Type == ActorAdmin {
		p.ActorAdminID = uuid(ev.Actor.AdminID)
		p.ActorRole = ptr(string(ev.Actor.Role))
		if ev.Actor.SessionID != nil {
			p.ActorSessionID = uuid(*ev.Actor.SessionID)
		}
	}
	if ev.TargetTenantID != nil {
		p.TargetTenantID = uuid(*ev.TargetTenantID)
	}
	if _, err := sqlcgen.New(db).InsertPlatformAdminAuditEvent(ctx, p); err != nil {
		return fmt.Errorf("record platform audit event %s: %w", ev.Action, err)
	}
	return nil
}

// refusalKey is the deduplication key of a refusal: one record per administrator, action and
// RefusalInterval (G8-54).
func refusalKey(kind string, adminID [16]byte, action Action, now time.Time) string {
	return fmt.Sprintf("%s:%s:%x:%d", kind, action, adminID, now.UTC().Truncate(RefusalInterval).Unix())
}

// recordRefusal writes a deduplicated refusal outside any transaction. The refusal stands whatever
// happens: a failure to record it is logged and counted (G8-54).
func (s *Service) recordRefusal(ctx context.Context, ev Event) {
	ev.Details.DedupIntervalSeconds = int64(RefusalInterval / time.Second)
	s.recordOutsideTx(ctx, ev)
}

// recordOutsideTx writes an authentication event that accompanies no state change (a refused
// credential or code). The refusal stands if the record cannot be written; the failure is logged and
// counted.
func (s *Service) recordOutsideTx(ctx context.Context, ev Event) {
	if err := insertEvent(ctx, s.db.Pool(), ev); err != nil {
		s.metrics.AdminAuditWriteFailure()
		s.logger.ErrorContext(ctx, "platform audit record not written", "action", string(ev.Action),
			"outcome", string(ev.Outcome), "error", err.Error())
	}
}
