package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/passwordhash"
	"github.com/hruizjr/sms/backend/internal/portal"
)

// Refusal reasons recorded in Details.FailureReason.
const (
	refusedPermission = "permission_required"
	refusedFreshMFA   = "fresh_mfa_required"
	refusedReason     = "invalid_reason"
	refusedRestricted = "restricted_mode"
)

// restrictedAllowed are the permissions usable while production is restricted to sign-in, enrolment
// and administrator management (G8-49).
var restrictedAllowed = []Permission{PermSelf, PermPublic, PermAdminUsersRead, PermAdminUsersManage}

// Authorize checks that p may use an operation that requires perm (deny by default, G8-12). A pre-MFA
// session reaches nothing here (G8-30, G8-34). A refused permission is recorded once per
// administrator, permission and five minutes (G8-54). In restricted mode, only administrator
// management and self-service are allowed until two active, MFA-enrolled Super Admins exist (G8-49).
func (s *Service) Authorize(ctx context.Context, p Principal, perm Permission) error {
	if p.PreMFA {
		if !p.MFAEnrolled {
			return ErrMFAEnrolmentRequired
		}
		return ErrMFARequired
	}
	now := s.clock()
	if !Can(p.Role, perm) {
		s.recordRefusal(ctx, Event{Action: actionForDenial(perm), Outcome: OutcomeDenied, Actor: adminActor(p),
			Details:  Details{FailureReason: refusedPermission, RequiredPermission: string(perm), Role: string(p.Role)},
			DedupKey: refusalKey("denied-"+sanitizeKey(string(perm)), p.AdminID, actionForDenial(perm), now)})
		return ErrForbidden
	}
	if s.restricted && !slices.Contains(restrictedAllowed, perm) {
		n, err := sqlcgen.New(s.db.Pool()).CountEnrolledSuperAdmins(ctx)
		if err != nil {
			return fmt.Errorf("admin restricted mode: %w", err)
		}
		if n < 2 {
			return ErrRestrictedMode
		}
	}
	return nil
}

// actionForDenial is the action a refused permission is recorded under: the operation's own action
// where it has one in this pull request, otherwise the closest read.
func actionForDenial(perm Permission) Action {
	switch perm {
	case PermPlatformAuditRead:
		return ActionPlatformAuditList
	case PermPlatformAuditRevealSourceIP:
		return ActionPlatformAuditRevealSourceIP
	case PermTenantsCreate:
		return ActionTenantCreate
	case PermRateLimitsRead, PermQuotasRead:
		return ActionTenantDataRead
	case PermRateLimitsManage:
		return ActionRateLimitUpdate
	case PermQuotasManage:
		return ActionQuotaUpdate
	case PermSecurityEventsRead:
		return ActionSecurityEventsList
	case PermSecurityEventsRevealSourceIP:
		return ActionSecurityEventsRevealSourceIP
	default:
		return ActionStepUp // recorded as a refused privileged request; the permission is in the details
	}
}

func sanitizeKey(s string) string { return strings.NewReplacer(":", "_").Replace(s) }

// requireStepUp checks the fresh-MFA window and the reason of a G8-37 action on an administrator (target,
// empty for one's own account) and returns the cleaned reason.
func (s *Service) requireStepUp(ctx context.Context, p Principal, action Action, target string, reason string) (string, error) {
	return s.requireStepUpOn(ctx, p, action, targetTypeOf(target), target, reason)
}

// requireStepUpOn checks the fresh-MFA window and the reason of a G8-37 action and returns the cleaned
// reason. Refusals are recorded once per administrator, action and five minutes, with the target. They do
// not set target_tenant_id: the organization named in the request may not exist (its foreign key would then
// fail the record); the target ID names it.
func (s *Service) requireStepUpOn(ctx context.Context, p Principal, action Action, targetType, target string, reason string) (string, error) {
	now := s.clock()
	if !p.FreshMFA(now) {
		s.recordRefusal(ctx, Event{Action: action, Outcome: OutcomeDenied, Actor: adminActor(p),
			TargetType: targetType, TargetID: target, Details: Details{FailureReason: refusedFreshMFA},
			DedupKey: refusalKey("stepup", p.AdminID, action, now)})
		return "", ErrStepUpRequired
	}
	cleaned, err := ValidateReason(reason)
	if err != nil {
		s.recordRefusal(ctx, Event{Action: action, Outcome: OutcomeDenied, Actor: adminActor(p), FreshMFA: true,
			TargetType: targetType, TargetID: target, Details: Details{FailureReason: refusedReason},
			DedupKey: refusalKey("reason", p.AdminID, action, now)})
		return "", err
	}
	return cleaned, nil
}

func targetTypeOf(target string) string {
	if target == "" {
		return ""
	}
	return TargetAdminUser
}

// AdminSummary is an administrator as listed to holders of admin_users:read. It holds no secret.
type AdminSummary struct {
	ID                 [16]byte
	Email              string
	Role               Role
	Status             string
	MFAEnrolled        bool
	CreatedAt          time.Time
	ActivatedAt        *time.Time
	DisabledAt         *time.Time
	LastSignInAt       *time.Time
	SetupLinkExpiresAt *time.Time
}

// ListAdmins lists every administrator (admin_users:read), with the expiry of a usable setup link.
func (s *Service) ListAdmins(ctx context.Context, p Principal) ([]AdminSummary, error) {
	if err := s.Authorize(ctx, p, PermAdminUsersRead); err != nil {
		return nil, err
	}
	q := sqlcgen.New(s.db.Pool())
	rows, err := q.ListAdmins(ctx)
	if err != nil {
		return nil, fmt.Errorf("list administrators: %w", err)
	}
	links, err := q.ListUsableSetupLinks(ctx, s.clock())
	if err != nil {
		return nil, fmt.Errorf("list setup links: %w", err)
	}
	expiry := make(map[[16]byte]time.Time, len(links))
	for _, l := range links {
		expiry[l.AdminUserID.Bytes] = l.ExpiresAt
	}
	out := make([]AdminSummary, 0, len(rows))
	for _, r := range rows {
		a := AdminSummary{ID: r.ID.Bytes, Email: r.Email, Role: Role(r.Role), Status: r.Status,
			MFAEnrolled: r.MfaConfirmedAt != nil, CreatedAt: r.CreatedAt, ActivatedAt: r.ActivatedAt,
			DisabledAt: r.DisabledAt, LastSignInAt: r.LastSignInAt}
		if e, ok := expiry[r.ID.Bytes]; ok && r.Status == statusInvited {
			a.SetupLinkExpiresAt = ptr(e)
		}
		out = append(out, a)
	}
	return out, nil
}

// manage runs one administrator-management action (admin_users:manage, fresh MFA, reason): it locks
// the active Super Admins (so the last-Super-Admin guard is safe against concurrent changes, G8-17),
// then the target, calls fn and records the action in the same transaction (G8-54).
func (s *Service) manage(ctx context.Context, p Principal, action Action, targetID [16]byte, reason string,
	fn func(q *sqlcgen.Queries, target sqlcgen.AdminUser, activeSuperAdmins []sqlcgen.LockActiveSuperAdminsRow,
		now time.Time, d *Details) error) error {
	if err := s.Authorize(ctx, p, PermAdminUsersManage); err != nil {
		return err
	}
	target := idString(targetID)
	reason, err := s.requireStepUp(ctx, p, action, target, reason)
	if err != nil {
		return err
	}
	now := s.clock()
	var refused error
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		supers, err := q.LockActiveSuperAdmins(ctx)
		if err != nil {
			return fmt.Errorf("lock super admins: %w", err)
		}
		// The actor may have been disabled, demoted or signed out since the request was authenticated
		// (for example by a concurrent request): check again inside the transaction.
		actor, err := q.GetAdminSession(ctx, uuid(p.SessionID))
		if err != nil || actor.Status != statusActive || actor.Role != string(p.Role) || actor.RevokedAt != nil {
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("check actor: %w", err)
			}
			refused = ErrSessionInvalid
			return nil
		}
		a, err := q.GetAdminByIDForUpdate(ctx, uuid(targetID))
		if errors.Is(err, pgx.ErrNoRows) {
			refused = ErrNotFound
			return nil
		}
		if err != nil {
			return fmt.Errorf("load administrator: %w", err)
		}
		var d Details
		if err := fn(q, a, supers, now, &d); err != nil {
			if isRefusal(err) {
				refused = err
				return nil
			}
			return err
		}
		return insertEvent(ctx, tx, Event{Action: action, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: reason, TargetType: TargetAdminUser, TargetID: target, Details: d})
	})
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	if refused != nil {
		if !errors.Is(refused, ErrNotFound) && !errors.Is(refused, ErrSessionInvalid) {
			s.recordRefusal(ctx, Event{Action: action, Outcome: OutcomeDenied, Actor: adminActor(p), FreshMFA: true,
				TargetType: TargetAdminUser, TargetID: target, Details: Details{FailureReason: refusalCode(refused)},
				DedupKey: refusalKey("state", p.AdminID, action, now)})
		}
		return refused
	}
	return nil
}

func isRefusal(err error) bool {
	return errors.Is(err, ErrSelfAction) || errors.Is(err, ErrLastSuperAdmin) || errors.Is(err, ErrInvalidState) ||
		errors.Is(err, ErrInvalidRole)
}

func refusalCode(err error) string {
	switch {
	case errors.Is(err, ErrSelfAction):
		return "own_account"
	case errors.Is(err, ErrLastSuperAdmin):
		return "last_super_admin"
	case errors.Is(err, ErrInvalidRole):
		return "invalid_role"
	default:
		return "invalid_state"
	}
}

// lastSuperAdmin reports whether target is the only active Super Admin.
func lastSuperAdmin(target sqlcgen.AdminUser, supers []sqlcgen.LockActiveSuperAdminsRow) bool {
	if target.Role != string(RoleSuperAdmin) || target.Status != statusActive {
		return false
	}
	return len(supers) <= 1
}

func revokeAll(ctx context.Context, q *sqlcgen.Queries, adminID pgtype.UUID, now time.Time, d *Details) error {
	n, err := q.RevokeAdminSessions(ctx, sqlcgen.RevokeAdminSessionsParams{AdminUserID: adminID, Now: now})
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	d.SessionsRevoked = &n
	return nil
}

// Invite creates an invited administrator with role and returns its setup link (G8-23, G8-41). Emails
// are never reused (TD-7): an existing email, whatever its status, is refused.
func (s *Service) Invite(ctx context.Context, p Principal, email string, role Role, reason string) ([16]byte, SetupLink, error) {
	normalized, err := portal.NormalizeEmail(email)
	if err != nil {
		return [16]byte{}, SetupLink{}, ErrInvalidEmail
	}
	if !role.Valid() {
		return [16]byte{}, SetupLink{}, ErrInvalidRole
	}
	if err := s.Authorize(ctx, p, PermAdminUsersManage); err != nil {
		return [16]byte{}, SetupLink{}, err
	}
	reason, err = s.requireStepUp(ctx, p, ActionInvite, "", reason)
	if err != nil {
		return [16]byte{}, SetupLink{}, err
	}
	now := s.clock()
	var id [16]byte
	var link SetupLink
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		created, err := q.InsertAdmin(ctx, sqlcgen.InsertAdminParams{Email: normalized, Role: string(role),
			CreatedByAdminID: uuid(p.AdminID)})
		if err != nil {
			return err
		}
		id = created.Bytes
		link, err = issueSetupLink(ctx, q, id, purposeInvitation, &p.AdminID, now)
		if err != nil {
			return err
		}
		return insertEvent(ctx, tx, Event{Action: ActionInvite, Outcome: OutcomeSuccess, Actor: adminActor(p), FreshMFA: true,
			Reason: reason, TargetType: TargetAdminUser, TargetID: idString(id),
			Details: Details{NewRole: string(role), NewStatus: statusInvited, SetupLinkExpiresAt: &link.ExpiresAt}})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return [16]byte{}, SetupLink{}, ErrEmailInUse
	}
	if err != nil {
		return [16]byte{}, SetupLink{}, fmt.Errorf("invite administrator: %w", err)
	}
	return id, link, nil
}

// RevokeInvitation disables an administrator who has not completed setup and revokes their setup links.
func (s *Service) RevokeInvitation(ctx context.Context, p Principal, id [16]byte, reason string) error {
	return s.manage(ctx, p, ActionInviteRevoke, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		_ []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		if a.Status != statusInvited {
			return ErrInvalidState
		}
		if _, err := q.RevokeSetupTokens(ctx, sqlcgen.RevokeSetupTokensParams{AdminUserID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("revoke setup links: %w", err)
		}
		if _, err := q.DisableAdmin(ctx, sqlcgen.DisableAdminParams{ID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("disable administrator: %w", err)
		}
		d.NewStatus = statusDisabled
		return revokeAll(ctx, q, a.ID, now, d)
	})
}

// CredentialReset removes another administrator's password and second factor, revokes their sessions
// and recovery codes, and issues a new setup link (G8-32, G8-41). The account is invited again until
// the link is completed, so the last active Super Admin cannot be reset.
func (s *Service) CredentialReset(ctx context.Context, p Principal, id [16]byte, reason string) (SetupLink, error) {
	var link SetupLink
	err := s.manage(ctx, p, ActionCredentialReset, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		supers []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		switch {
		case a.ID.Bytes == p.AdminID:
			return ErrSelfAction
		case a.Status == statusDisabled:
			return ErrInvalidState
		case lastSuperAdmin(a, supers):
			return ErrLastSuperAdmin
		}
		if _, err := q.ResetAdminCredentials(ctx, sqlcgen.ResetAdminCredentialsParams{ID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("reset credentials: %w", err)
		}
		if _, err := q.RevokeRecoveryCodes(ctx, sqlcgen.RevokeRecoveryCodesParams{AdminUserID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("revoke recovery codes: %w", err)
		}
		var err error
		if link, err = issueSetupLink(ctx, q, a.ID.Bytes, purposeCredentialReset, &p.AdminID, now); err != nil {
			return err
		}
		d.NewStatus, d.SetupLinkExpiresAt = statusInvited, &link.ExpiresAt
		return revokeAll(ctx, q, a.ID, now, d)
	})
	return link, err
}

// MFAReset removes another active administrator's second factor and recovery codes and revokes their
// sessions; they enrol again at their next sign-in (G8-32).
func (s *Service) MFAReset(ctx context.Context, p Principal, id [16]byte, reason string) error {
	return s.manage(ctx, p, ActionMFAReset, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		_ []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		switch {
		case a.ID.Bytes == p.AdminID:
			return ErrSelfAction
		case a.Status != statusActive:
			return ErrInvalidState
		}
		if _, err := q.ResetAdminMFA(ctx, sqlcgen.ResetAdminMFAParams{ID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("reset MFA: %w", err)
		}
		if _, err := q.RevokeRecoveryCodes(ctx, sqlcgen.RevokeRecoveryCodesParams{AdminUserID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("revoke recovery codes: %w", err)
		}
		return revokeAll(ctx, q, a.ID, now, d)
	})
}

// Disable disables another administrator, revoking their sessions and setup links (G8-16). The last
// active Super Admin cannot be disabled (G8-17).
func (s *Service) Disable(ctx context.Context, p Principal, id [16]byte, reason string) error {
	return s.manage(ctx, p, ActionDisable, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		supers []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		switch {
		case a.ID.Bytes == p.AdminID:
			return ErrSelfAction
		case a.Status == statusDisabled:
			return ErrInvalidState
		case lastSuperAdmin(a, supers):
			return ErrLastSuperAdmin
		}
		if _, err := q.DisableAdmin(ctx, sqlcgen.DisableAdminParams{ID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("disable administrator: %w", err)
		}
		if _, err := q.RevokeSetupTokens(ctx, sqlcgen.RevokeSetupTokensParams{AdminUserID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("revoke setup links: %w", err)
		}
		d.NewStatus = statusDisabled
		return revokeAll(ctx, q, a.ID, now, d)
	})
}

// Enable re-enables a disabled administrator: active again if they had completed setup, otherwise
// invited (they then need a credential reset for a new setup link). Returns the new status.
func (s *Service) Enable(ctx context.Context, p Principal, id [16]byte, reason string) (string, error) {
	var status string
	err := s.manage(ctx, p, ActionEnable, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		_ []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		if a.Status != statusDisabled {
			return ErrInvalidState
		}
		if _, err := q.EnableAdmin(ctx, sqlcgen.EnableAdminParams{ID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("enable administrator: %w", err)
		}
		status = statusInvited
		if a.PasswordHash != nil && a.ActivatedAt != nil {
			status = statusActive
		}
		d.NewStatus = status
		return nil
	})
	return status, err
}

// ChangeRole changes another administrator's role and revokes their sessions (G8-16). The last
// active Super Admin cannot be demoted (G8-17).
func (s *Service) ChangeRole(ctx context.Context, p Principal, id [16]byte, role Role, reason string) error {
	if !role.Valid() {
		return ErrInvalidRole
	}
	return s.manage(ctx, p, ActionRoleChange, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		supers []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		switch {
		case a.ID.Bytes == p.AdminID:
			return ErrSelfAction
		case a.Status == statusDisabled || a.Role == string(role):
			return ErrInvalidState
		case role != RoleSuperAdmin && lastSuperAdmin(a, supers):
			return ErrLastSuperAdmin
		}
		if _, err := q.UpdateAdminRole(ctx, sqlcgen.UpdateAdminRoleParams{ID: a.ID, Role: string(role), Now: now}); err != nil {
			return fmt.Errorf("change role: %w", err)
		}
		d.PreviousRole, d.NewRole = a.Role, string(role)
		return revokeAll(ctx, q, a.ID, now, d)
	})
}

// RevokeSessions ends every session of another administrator (G8-39).
func (s *Service) RevokeSessions(ctx context.Context, p Principal, id [16]byte, reason string) error {
	return s.manage(ctx, p, ActionSessionsRevoke, id, reason, func(q *sqlcgen.Queries, a sqlcgen.AdminUser,
		_ []sqlcgen.LockActiveSuperAdminsRow, now time.Time, d *Details) error {
		if a.ID.Bytes == p.AdminID {
			return ErrSelfAction // one's own sessions are revoked through the self-service endpoint
		}
		return revokeAll(ctx, q, a.ID, now, d)
	})
}

// ===== Self-service (no permission, a full session) =====

// SessionInfo is one of the administrator's own usable sessions.
type SessionInfo struct {
	ID         [16]byte
	Current    bool
	MFAMethod  string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	SourceIP   string // masked (TD-14)
	UserAgent  string
}

// ListOwnSessions lists the administrator's usable sessions (G8-39).
func (s *Service) ListOwnSessions(ctx context.Context, p Principal) ([]SessionInfo, error) {
	if err := s.Authorize(ctx, p, PermSelf); err != nil {
		return nil, err
	}
	now := s.clock()
	rows, err := sqlcgen.New(s.db.Pool()).ListAdminSessions(ctx, sqlcgen.ListAdminSessionsParams{
		AdminUserID: uuid(p.AdminID), Now: now, IdleSince: now.Add(-SessionIdle)})
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	out := make([]SessionInfo, 0, len(rows))
	for _, r := range rows {
		if r.Stage != stageFull {
			continue
		}
		si := SessionInfo{ID: r.ID.Bytes, Current: r.ID.Bytes == p.SessionID, CreatedAt: r.CreatedAt,
			LastSeenAt: r.LastSeenAt, ExpiresAt: r.ExpiresAt}
		if r.MfaMethod != nil {
			si.MFAMethod = *r.MfaMethod
		}
		if r.SourceIp != nil {
			si.SourceIP = MaskSourceIP(*r.SourceIp)
		}
		if r.UserAgent != nil {
			si.UserAgent = *r.UserAgent
		}
		out = append(out, si)
	}
	return out, nil
}

// RevokeOwnSession ends one of the administrator's own sessions (recorded as a sign-out of that
// session). It needs no fresh MFA: ending a session only reduces access.
func (s *Service) RevokeOwnSession(ctx context.Context, p Principal, sessionID [16]byte) error {
	if err := s.Authorize(ctx, p, PermSelf); err != nil {
		return err
	}
	now := s.clock()
	found := false
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		n, err := sqlcgen.New(tx).RevokeOwnAdminSession(ctx, sqlcgen.RevokeOwnAdminSessionParams{ID: uuid(sessionID),
			AdminUserID: uuid(p.AdminID), Now: now})
		if err != nil {
			return fmt.Errorf("revoke session: %w", err)
		}
		if n == 0 {
			return nil
		}
		found = true
		return insertEvent(ctx, tx, Event{Action: ActionSignOut, Outcome: OutcomeSuccess, Actor: adminActor(p),
			TargetType: TargetAdminSession, TargetID: idString(sessionID)})
	})
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

// ChangePassword changes the administrator's own password: the current password, fresh MFA and a
// reason are required; the administrator's other sessions are revoked (G8-39).
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, next, reason string) error {
	if err := s.Authorize(ctx, p, PermSelf); err != nil {
		return err
	}
	reason, err := s.requireStepUp(ctx, p, ActionPasswordChange, "", reason)
	if err != nil {
		return err
	}
	if err := passwordhash.Validate(next); err != nil {
		return err
	}
	a, err := sqlcgen.New(s.db.Pool()).GetAdminByID(ctx, uuid(p.AdminID))
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if a.PasswordHash == nil || len(current) > passwordhash.MaxBytes {
		return ErrInvalidCredentials
	}
	ok, err := s.hasher.Verify(ctx, current, *a.PasswordHash)
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if !ok {
		s.metrics.AdminFactorFailure("password")
		s.recordRefusal(ctx, Event{Action: ActionPasswordChange, Outcome: OutcomeFailure, Actor: adminActor(p), FreshMFA: true,
			TargetType: TargetAdminUser, TargetID: idString(p.AdminID), Details: Details{FailureReason: failureBadPassword},
			DedupKey: refusalKey("password", p.AdminID, ActionPasswordChange, s.clock())})
		return ErrInvalidCredentials
	}
	hash, err := s.hasher.Hash(ctx, next)
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	now := s.clock()
	return s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if n, err := q.SetAdminPassword(ctx, sqlcgen.SetAdminPasswordParams{ID: a.ID, PasswordHash: &hash, Now: now}); err != nil {
			return fmt.Errorf("change password: %w", err)
		} else if n == 0 {
			return ErrSessionInvalid
		}
		n, err := q.RevokeAdminSessions(ctx, sqlcgen.RevokeAdminSessionsParams{AdminUserID: a.ID, Now: now,
			ExceptID: uuid(p.SessionID)})
		if err != nil {
			return fmt.Errorf("revoke other sessions: %w", err)
		}
		return insertEvent(ctx, tx, Event{Action: ActionPasswordChange, Outcome: OutcomeSuccess, Actor: adminActor(p),
			FreshMFA: true, Reason: reason, TargetType: TargetAdminUser, TargetID: idString(p.AdminID),
			Details: Details{SessionsRevoked: &n}})
	})
}

// RegenerateRecoveryCodes replaces every earlier recovery code with ten new ones, shown once (G8-29;
// fresh MFA and a reason).
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, p Principal, reason string) ([]string, error) {
	if err := s.Authorize(ctx, p, PermSelf); err != nil {
		return nil, err
	}
	reason, err := s.requireStepUp(ctx, p, ActionRecoveryCodesRegenerate, "", reason)
	if err != nil {
		return nil, err
	}
	codes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	now := s.clock()
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		if err := replaceRecoveryCodes(ctx, sqlcgen.New(tx), p.AdminID, codes, now); err != nil {
			return err
		}
		return insertEvent(ctx, tx, Event{Action: ActionRecoveryCodesRegenerate, Outcome: OutcomeSuccess,
			Actor: adminActor(p), FreshMFA: true, Reason: reason, TargetType: TargetAdminUser, TargetID: idString(p.AdminID),
			Details: Details{RemainingRecoveryCodes: ptr(int64(len(codes)))}})
	})
	if err != nil {
		return nil, fmt.Errorf("regenerate recovery codes: %w", err)
	}
	return displayCodes(codes), nil
}

// RecoveryCodesRemaining returns the number of usable recovery codes (shown with a warning at
// RecoveryCodeWarning or fewer).
func (s *Service) RecoveryCodesRemaining(ctx context.Context, p Principal) (int64, error) {
	if err := s.Authorize(ctx, p, PermSelf); err != nil {
		return 0, err
	}
	return sqlcgen.New(s.db.Pool()).CountUsableRecoveryCodes(ctx, uuid(p.AdminID))
}

// ===== Platform administration audit (platform_audit:read) =====

// MaskSourceIP masks an address for display without the reveal permission: IPv4 to /24 and IPv6 to
// /48 (TD-14).
func MaskSourceIP(addr netip.Addr) string {
	addr = addr.Unmap()
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	p, err := addr.Prefix(bits)
	if err != nil {
		return ""
	}
	return p.String()
}

// AuditFilter filters the platform audit list. Empty fields are not applied.
type AuditFilter struct {
	ActorAdminID   *[16]byte
	Action         Action
	Outcome        Outcome
	TargetTenantID *[16]byte
	From, Before   *time.Time
	Cursor         string
	Limit          int
}

// AuditRecord is one platform audit record as shown in the admin application. The source address is
// masked (RevealAuditSourceIP reveals one, TD-14); the user agent is the sanitized display string (TD-13).
type AuditRecord struct {
	ID             [16]byte
	OccurredAt     time.Time
	ActorType      string
	ActorAdminID   *[16]byte
	ActorEmail     string
	ActorRole      string
	Action         string
	Outcome        string
	TargetType     string
	TargetID       string
	TargetTenantID *[16]byte
	FreshMFA       bool
	Reason         string
	RequestID      string
	SourceIP       string
	UserAgent      string
	// UserAgentTruncated reports that UserAgent was cut by DisplayText.
	UserAgentTruncated bool
	Details            []byte
}

// Audit page sizes.
const (
	DefaultAuditPageSize = 50
	MaxAuditPageSize     = 200
)

// ErrInvalidCursor: the pagination cursor is malformed.
var ErrInvalidCursor = errors.New("invalid cursor")

// ListAudit lists platform audit records, newest first. The read is itself recorded before any
// record is returned, once per administrator and filter set per five minutes, and fails closed if it
// cannot be recorded (G8-54, G8-56). Source addresses are masked.
func (s *Service) ListAudit(ctx context.Context, p Principal, f AuditFilter) ([]AuditRecord, string, error) {
	if err := s.Authorize(ctx, p, PermPlatformAuditRead); err != nil {
		return nil, "", err
	}
	if f.Action != "" && !slices.Contains(Actions, f.Action) {
		return nil, "", fmt.Errorf("%w: unknown action", ErrInvalidState)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultAuditPageSize
	}
	limit = min(limit, MaxAuditPageSize)
	params := sqlcgen.ListPlatformAdminAuditEventsParams{OccurredFrom: f.From, OccurredBefore: f.Before,
		PageLimit: int32(limit + 1)} //nolint:gosec // limit is at most MaxAuditPageSize+1
	filters := map[string]string{}
	if f.ActorAdminID != nil {
		params.ActorAdminID = uuid(*f.ActorAdminID)
		filters["actor_admin_id"] = idString(*f.ActorAdminID)
	}
	if f.Action != "" {
		params.Action = ptr(string(f.Action))
		filters["action"] = string(f.Action)
	}
	if f.Outcome != "" {
		params.Outcome = ptr(string(f.Outcome))
		filters["outcome"] = string(f.Outcome)
	}
	if f.TargetTenantID != nil {
		params.TargetTenantID = uuid(*f.TargetTenantID)
		filters["target_tenant_id"] = idString(*f.TargetTenantID)
	}
	if f.From != nil {
		filters["from"] = f.From.UTC().Format(time.RFC3339)
	}
	if f.Before != nil {
		filters["before"] = f.Before.UTC().Format(time.RFC3339)
	}
	if f.Cursor != "" {
		at, id, err := parseAuditCursor(f.Cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		params.CursorOccurredAt, params.CursorID = &at, uuid(id)
	}
	now := s.clock()
	// Recorded first, outside the read: a failure to record refuses the read (fail closed).
	if err := insertEvent(ctx, s.db.Pool(), Event{Action: ActionPlatformAuditList, Outcome: OutcomeSuccess,
		Actor: adminActor(p), Details: Details{Filters: filters, DedupIntervalSeconds: int64(RefusalInterval / time.Second)},
		DedupKey: readKey(p.AdminID, ActionPlatformAuditList, filters, now)}); err != nil {
		s.metrics.AdminAuditWriteFailure()
		return nil, "", fmt.Errorf("platform audit read not recorded: %w", err)
	}
	rows, err := sqlcgen.New(s.db.Pool()).ListPlatformAdminAuditEvents(ctx, params)
	if err != nil {
		return nil, "", fmt.Errorf("list platform audit: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = auditCursor(last.OccurredAt, last.ID.Bytes)
	}
	out := make([]AuditRecord, 0, len(rows))
	for _, r := range rows {
		rec := AuditRecord{ID: r.ID.Bytes, OccurredAt: r.OccurredAt, ActorType: r.ActorType, Action: r.Action,
			Outcome: r.Outcome, FreshMFA: r.FreshMfa, Details: r.Details}
		if r.ActorAdminID.Valid {
			rec.ActorAdminID = ptr(r.ActorAdminID.Bytes)
		}
		if r.TargetTenantID.Valid {
			rec.TargetTenantID = ptr(r.TargetTenantID.Bytes)
		}
		rec.ActorEmail, rec.ActorRole, rec.TargetType = deref(r.ActorEmail), deref(r.ActorRole), deref(r.TargetType)
		rec.TargetID, rec.Reason, rec.RequestID = deref(r.TargetID), deref(r.Reason), deref(r.RequestID)
		rec.UserAgent, rec.UserAgentTruncated = DisplayText(deref(r.UserAgent))
		if r.SourceIp != nil {
			rec.SourceIP = MaskSourceIP(*r.SourceIp)
		}
		out = append(out, rec)
	}
	return out, next, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// readKey deduplicates an audited read per administrator, action and filter set per five minutes
// (G8-56). Pages of one listing share the key.
func readKey(adminID [16]byte, action Action, filters map[string]string, now time.Time) string {
	keys := make([]string, 0, len(filters))
	for k := range filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		_, _ = fmt.Fprintf(h, "%s=%s\n", k, filters[k]) // hash.Hash writes never fail
	}
	return refusalKey("read-"+hex.EncodeToString(h.Sum(nil)[:12]), adminID, action, now)
}

func auditCursor(at time.Time, id [16]byte) string {
	return strconv.FormatInt(at.UnixMicro(), 10) + "_" + hex.EncodeToString(id[:])
}

func parseAuditCursor(c string) (time.Time, [16]byte, error) {
	micros, idHex, ok := strings.Cut(c, "_")
	if !ok {
		return time.Time{}, [16]byte{}, ErrInvalidCursor
	}
	us, err := strconv.ParseInt(micros, 10, 64)
	if err != nil {
		return time.Time{}, [16]byte{}, ErrInvalidCursor
	}
	b, err := hex.DecodeString(idHex)
	if err != nil || len(b) != 16 {
		return time.Time{}, [16]byte{}, ErrInvalidCursor
	}
	return time.UnixMicro(us).UTC(), [16]byte(b), nil
}

// RestrictedNow reports whether the restricted production mode applies now: the service runs in
// restricted mode and fewer than two active, MFA-enrolled Super Admins exist (G8-49).
func (s *Service) RestrictedNow(ctx context.Context) (bool, error) {
	if !s.restricted {
		return false, nil
	}
	n, err := sqlcgen.New(s.db.Pool()).CountEnrolledSuperAdmins(ctx)
	if err != nil {
		return false, fmt.Errorf("admin restricted mode: %w", err)
	}
	return n < 2, nil
}
