package httpserver

import (
	"net/http"
	"slices"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
)

// SignIn implements POST /admin/v1/session.
func (a *adminAPI) SignIn(w http.ResponseWriter, r *http.Request, _ adminapi.SignInParams) {
	if _, ok := a.begin(w, r, "signIn"); !ok {
		return
	}
	var req adminapi.SignInRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"email": &req.Email, "password": &req.Password}) {
		return
	}
	g, err := a.svc.SignIn(r.Context(), req.Email, req.Password)
	if err != nil {
		a.fail(w, r, "signIn", err)
		return
	}
	a.writeSession(w, r, "signIn", http.StatusCreated, g)
}

// GetSession implements GET /admin/v1/session.
func (a *adminAPI) GetSession(w http.ResponseWriter, r *http.Request, _ adminapi.GetSessionParams) {
	p, ok := a.begin(w, r, "getSession")
	if !ok {
		return
	}
	s, err := a.toSession(r.Context(), p)
	if err != nil {
		a.serverError(w, r, "getSession", err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// SignOut implements DELETE /admin/v1/session.
func (a *adminAPI) SignOut(w http.ResponseWriter, r *http.Request, _ adminapi.SignOutParams) {
	p, ok := a.begin(w, r, "signOut")
	if !ok {
		return
	}
	if err := a.svc.SignOut(r.Context(), p); err != nil {
		a.serverError(w, r, "signOut", err)
		return
	}
	clearAdminCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// CompleteSignIn implements POST /admin/v1/session/second-factor.
func (a *adminAPI) CompleteSignIn(w http.ResponseWriter, r *http.Request, _ adminapi.CompleteSignInParams) {
	p, ok := a.begin(w, r, "completeSignIn")
	if !ok {
		return
	}
	var req adminapi.SecondFactorRequest
	if !decodeAdminBody(w, r, &req, nil) {
		return
	}
	factor := admin.SecondFactor{}
	if req.TotpCode != nil {
		factor.TOTPCode = *req.TotpCode
	}
	if req.RecoveryCode != nil {
		factor.RecoveryCode = *req.RecoveryCode
	}
	if (factor.TOTPCode == "") == (factor.RecoveryCode == "") {
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"Send exactly one of totp_code and recovery_code.", []adminapi.FieldError{
				adminBodyError("/totp_code", "one_required", "Send exactly one of totp_code and recovery_code.")})
		return
	}
	g, err := a.svc.CompleteSignIn(r.Context(), p, factor)
	if err != nil {
		a.fail(w, r, "completeSignIn", err)
		return
	}
	a.writeSession(w, r, "completeSignIn", http.StatusOK, g)
}

// StartMfaEnrolment implements POST /admin/v1/session/mfa-enrolment.
func (a *adminAPI) StartMfaEnrolment(w http.ResponseWriter, r *http.Request, _ adminapi.StartMfaEnrolmentParams) {
	p, ok := a.begin(w, r, "startMfaEnrolment")
	if !ok {
		return
	}
	e, err := a.svc.StartEnrolment(r.Context(), p)
	if err != nil {
		a.fail(w, r, "startMfaEnrolment", err)
		return
	}
	writeJSON(w, http.StatusCreated, adminapi.TotpEnrolment{Secret: e.Secret, OtpauthUri: e.OTPAuthURI})
}

// ConfirmMfaEnrolment implements POST /admin/v1/session/mfa-enrolment/confirmation.
func (a *adminAPI) ConfirmMfaEnrolment(w http.ResponseWriter, r *http.Request, _ adminapi.ConfirmMfaEnrolmentParams) {
	p, ok := a.begin(w, r, "confirmMfaEnrolment")
	if !ok {
		return
	}
	var req adminapi.TotpCodeRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"totp_code": &req.TotpCode}) {
		return
	}
	g, codes, err := a.svc.ConfirmEnrolment(r.Context(), p, req.TotpCode)
	if err != nil {
		a.fail(w, r, "confirmMfaEnrolment", err)
		return
	}
	s, err := a.toSession(r.Context(), g.Principal)
	if err != nil {
		a.serverError(w, r, "confirmMfaEnrolment", err)
		return
	}
	setAdminCookie(w, g.Token)
	writeJSON(w, http.StatusOK, adminapi.EnrolmentResult{Session: s, RecoveryCodes: codes})
}

// StepUp implements POST /admin/v1/session/step-up.
func (a *adminAPI) StepUp(w http.ResponseWriter, r *http.Request, _ adminapi.StepUpParams) {
	p, ok := a.begin(w, r, "stepUp")
	if !ok {
		return
	}
	var req adminapi.TotpCodeRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"totp_code": &req.TotpCode}) {
		return
	}
	until, err := a.svc.StepUp(r.Context(), p, req.TotpCode)
	if err != nil {
		a.fail(w, r, "stepUp", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.StepUpResult{FreshMfaUntil: until})
}

// StartSetup implements POST /admin/v1/setup/start.
func (a *adminAPI) StartSetup(w http.ResponseWriter, r *http.Request, _ adminapi.StartSetupParams) {
	if _, ok := a.begin(w, r, "startSetup"); !ok {
		return
	}
	var req adminapi.SetupTokenRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"token": &req.Token}) {
		return
	}
	s, err := a.svc.StartSetup(r.Context(), req.Token)
	if err != nil {
		a.fail(w, r, "startSetup", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.SetupStart{Email: s.Email, Role: adminapi.AdminRole(s.Role), ExpiresAt: s.LinkExpiry,
		Enrolment: adminapi.TotpEnrolment{Secret: s.Enrolment.Secret, OtpauthUri: s.Enrolment.OTPAuthURI}})
}

// CompleteSetup implements POST /admin/v1/setup/completion.
func (a *adminAPI) CompleteSetup(w http.ResponseWriter, r *http.Request, _ adminapi.CompleteSetupParams) {
	if _, ok := a.begin(w, r, "completeSetup"); !ok {
		return
	}
	var req adminapi.CompleteSetupRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"token": &req.Token, "password": &req.Password, "totp_code": &req.TotpCode}) {
		return
	}
	codes, err := a.svc.CompleteSetup(r.Context(), req.Token, req.Password, req.TotpCode)
	if err != nil {
		a.fail(w, r, "completeSetup", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.RecoveryCodes{RecoveryCodes: codes})
}

// ListOwnSessions implements GET /admin/v1/me/sessions.
func (a *adminAPI) ListOwnSessions(w http.ResponseWriter, r *http.Request, _ adminapi.ListOwnSessionsParams) {
	p, ok := a.begin(w, r, "listOwnSessions")
	if !ok {
		return
	}
	list, err := a.svc.ListOwnSessions(r.Context(), p)
	if err != nil {
		a.fail(w, r, "listOwnSessions", err)
		return
	}
	out := adminapi.OwnSessionList{Data: make([]adminapi.OwnSession, 0, len(list))}
	for _, s := range list {
		out.Data = append(out.Data, adminapi.OwnSession{Id: adminapi.Id(s.ID), Current: s.Current, CreatedAt: s.CreatedAt,
			LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt, MfaMethod: optionalString(s.MFAMethod),
			SourceIp: optionalString(s.SourceIP), UserAgent: optionalString(s.UserAgent)})
	}
	writeJSON(w, http.StatusOK, out)
}

// RevokeOwnSession implements DELETE /admin/v1/me/sessions/{session_id}.
func (a *adminAPI) RevokeOwnSession(w http.ResponseWriter, r *http.Request, sessionID adminapi.Id, _ adminapi.RevokeOwnSessionParams) {
	p, ok := a.begin(w, r, "revokeOwnSession")
	if !ok {
		return
	}
	if err := a.svc.RevokeOwnSession(r.Context(), p, sessionID); err != nil {
		a.fail(w, r, "revokeOwnSession", err)
		return
	}
	if [16]byte(sessionID) == p.SessionID {
		clearAdminCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ChangeOwnPassword implements POST /admin/v1/me/password.
func (a *adminAPI) ChangeOwnPassword(w http.ResponseWriter, r *http.Request, _ adminapi.ChangeOwnPasswordParams) {
	p, ok := a.begin(w, r, "changeOwnPassword")
	if !ok {
		return
	}
	var req adminapi.ChangePasswordRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"current_password": &req.CurrentPassword,
		"new_password": &req.NewPassword, "reason": &req.Reason}) {
		return
	}
	if err := a.svc.ChangePassword(r.Context(), p, req.CurrentPassword, req.NewPassword, req.Reason); err != nil {
		a.fail(w, r, "changeOwnPassword", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetRecoveryCodeStatus implements GET /admin/v1/me/recovery-codes.
func (a *adminAPI) GetRecoveryCodeStatus(w http.ResponseWriter, r *http.Request, _ adminapi.GetRecoveryCodeStatusParams) {
	p, ok := a.begin(w, r, "getRecoveryCodeStatus")
	if !ok {
		return
	}
	n, err := a.svc.RecoveryCodesRemaining(r.Context(), p)
	if err != nil {
		a.fail(w, r, "getRecoveryCodeStatus", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.RecoveryCodeStatus{Remaining: int(n)})
}

// RegenerateRecoveryCodes implements POST /admin/v1/me/recovery-codes.
func (a *adminAPI) RegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request, _ adminapi.RegenerateRecoveryCodesParams) {
	p, ok := a.begin(w, r, "regenerateRecoveryCodes")
	if !ok {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	codes, err := a.svc.RegenerateRecoveryCodes(r.Context(), p, req.Reason)
	if err != nil {
		a.fail(w, r, "regenerateRecoveryCodes", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.RecoveryCodes{RecoveryCodes: codes})
}

// ListAdminUsers implements GET /admin/v1/admin-users.
func (a *adminAPI) ListAdminUsers(w http.ResponseWriter, r *http.Request, _ adminapi.ListAdminUsersParams) {
	p, ok := a.begin(w, r, "listAdminUsers")
	if !ok {
		return
	}
	list, err := a.svc.ListAdmins(r.Context(), p)
	if err != nil {
		a.fail(w, r, "listAdminUsers", err)
		return
	}
	out := adminapi.AdminUserList{Data: make([]adminapi.AdminUser, 0, len(list))}
	for _, s := range list {
		out.Data = append(out.Data, toAdminUser(s))
	}
	writeJSON(w, http.StatusOK, out)
}

// InviteAdminUser implements POST /admin/v1/admin-users.
func (a *adminAPI) InviteAdminUser(w http.ResponseWriter, r *http.Request, _ adminapi.InviteAdminUserParams) {
	p, ok := a.begin(w, r, "inviteAdminUser")
	if !ok {
		return
	}
	var req adminapi.InviteRequest
	role := ""
	if !decodeAdminBody(w, r, &req, map[string]*string{"email": &req.Email, "reason": &req.Reason}) {
		return
	}
	role = string(req.Role)
	id, link, err := a.svc.Invite(r.Context(), p, req.Email, admin.Role(role), req.Reason)
	if err != nil {
		a.fail(w, r, "inviteAdminUser", err)
		return
	}
	list, err := a.svc.ListAdmins(r.Context(), p)
	if err != nil {
		a.serverError(w, r, "inviteAdminUser", err)
		return
	}
	i := slices.IndexFunc(list, func(s admin.AdminSummary) bool { return s.ID == id })
	if i < 0 {
		a.serverError(w, r, "inviteAdminUser", admin.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusCreated, adminapi.Invitation{AdminUser: toAdminUser(list[i]),
		SetupLink: adminapi.SetupLink{Token: link.Token, ExpiresAt: link.ExpiresAt}})
}

// manageAdmin runs one reason-only management operation.
func (a *adminAPI) manageAdmin(w http.ResponseWriter, r *http.Request, op string,
	run func(p admin.Principal, reason string) error) {
	p, ok := a.begin(w, r, op)
	if !ok {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	if err := run(p, req.Reason); err != nil {
		a.fail(w, r, op, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ChangeAdminUserRole implements POST /admin/v1/admin-users/{admin_user_id}/role-change.
func (a *adminAPI) ChangeAdminUserRole(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.ChangeAdminUserRoleParams) {
	p, ok := a.begin(w, r, "changeAdminUserRole")
	if !ok {
		return
	}
	var req adminapi.RoleChangeRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	if err := a.svc.ChangeRole(r.Context(), p, id, admin.Role(req.Role), req.Reason); err != nil {
		a.fail(w, r, "changeAdminUserRole", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DisableAdminUser implements POST /admin/v1/admin-users/{admin_user_id}/disable.
func (a *adminAPI) DisableAdminUser(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.DisableAdminUserParams) {
	a.manageAdmin(w, r, "disableAdminUser", func(p admin.Principal, reason string) error {
		return a.svc.Disable(r.Context(), p, id, reason)
	})
}

// ResetAdminUserMfa implements POST /admin/v1/admin-users/{admin_user_id}/mfa-reset.
func (a *adminAPI) ResetAdminUserMfa(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.ResetAdminUserMfaParams) {
	a.manageAdmin(w, r, "resetAdminUserMfa", func(p admin.Principal, reason string) error {
		return a.svc.MFAReset(r.Context(), p, id, reason)
	})
}

// RevokeAdminUserInvitation implements POST /admin/v1/admin-users/{admin_user_id}/invitation-revocation.
func (a *adminAPI) RevokeAdminUserInvitation(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.RevokeAdminUserInvitationParams) {
	a.manageAdmin(w, r, "revokeAdminUserInvitation", func(p admin.Principal, reason string) error {
		return a.svc.RevokeInvitation(r.Context(), p, id, reason)
	})
}

// RevokeAdminUserSessions implements POST /admin/v1/admin-users/{admin_user_id}/session-revocation.
func (a *adminAPI) RevokeAdminUserSessions(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.RevokeAdminUserSessionsParams) {
	a.manageAdmin(w, r, "revokeAdminUserSessions", func(p admin.Principal, reason string) error {
		return a.svc.RevokeSessions(r.Context(), p, id, reason)
	})
}

// EnableAdminUser implements POST /admin/v1/admin-users/{admin_user_id}/enable.
func (a *adminAPI) EnableAdminUser(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.EnableAdminUserParams) {
	p, ok := a.begin(w, r, "enableAdminUser")
	if !ok {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	status, err := a.svc.Enable(r.Context(), p, id, req.Reason)
	if err != nil {
		a.fail(w, r, "enableAdminUser", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.StatusResult{Status: adminapi.AdminStatus(status)})
}

// ResetAdminUserCredentials implements POST /admin/v1/admin-users/{admin_user_id}/credential-reset.
func (a *adminAPI) ResetAdminUserCredentials(w http.ResponseWriter, r *http.Request, id adminapi.AdminUserIdPath, _ adminapi.ResetAdminUserCredentialsParams) {
	p, ok := a.begin(w, r, "resetAdminUserCredentials")
	if !ok {
		return
	}
	var req adminapi.ReasonRequest
	if !decodeAdminBody(w, r, &req, map[string]*string{"reason": &req.Reason}) {
		return
	}
	link, err := a.svc.CredentialReset(r.Context(), p, id, req.Reason)
	if err != nil {
		a.fail(w, r, "resetAdminUserCredentials", err)
		return
	}
	writeJSON(w, http.StatusOK, adminapi.SetupLink{Token: link.Token, ExpiresAt: link.ExpiresAt})
}

// ListPlatformAuditEvents implements GET /admin/v1/platform-audit-events.
func (a *adminAPI) ListPlatformAuditEvents(w http.ResponseWriter, r *http.Request, params adminapi.ListPlatformAuditEventsParams) {
	p, ok := a.begin(w, r, "listPlatformAuditEvents")
	if !ok {
		return
	}
	f := admin.AuditFilter{From: params.From, Before: params.Before}
	if params.ActorAdminId != nil {
		id := [16]byte(*params.ActorAdminId)
		f.ActorAdminID = &id
	}
	if params.TargetTenantId != nil {
		id := [16]byte(*params.TargetTenantId)
		f.TargetTenantID = &id
	}
	var errs []adminapi.FieldError
	if params.Action != nil {
		f.Action = admin.Action(*params.Action)
		if !slices.Contains(admin.Actions, f.Action) {
			errs = append(errs, adminParamError("action", "invalid_value", "Unknown action."))
		}
	}
	if params.Outcome != nil {
		f.Outcome = admin.Outcome(*params.Outcome)
		if !slices.Contains([]admin.Outcome{admin.OutcomeSuccess, admin.OutcomeFailure, admin.OutcomeDenied, admin.OutcomeEnforced}, f.Outcome) {
			errs = append(errs, adminParamError("outcome", "invalid_value", "Unknown outcome."))
		}
	}
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > admin.MaxAuditPageSize {
			errs = append(errs, adminParamError("limit", "out_of_range", "Use 1 to 200."))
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
	recs, next, err := a.svc.ListAudit(r.Context(), p, f)
	if err != nil {
		a.fail(w, r, "listPlatformAuditEvents", err)
		return
	}
	out := adminapi.AuditEventList{Data: make([]adminapi.AuditEvent, 0, len(recs)), NextCursor: optionalString(next)}
	for _, rec := range recs {
		ev := adminapi.AuditEvent{Id: adminapi.Id(rec.ID), OccurredAt: rec.OccurredAt, ActorType: adminapi.AuditEventActorType(rec.ActorType),
			ActorEmail: optionalString(rec.ActorEmail), Action: rec.Action, Outcome: adminapi.AuditOutcome(rec.Outcome),
			TargetType: optionalString(rec.TargetType), TargetId: optionalString(rec.TargetID), FreshMfa: rec.FreshMFA,
			Reason: optionalString(rec.Reason), RequestId: optionalString(rec.RequestID), SourceIp: optionalString(rec.SourceIP),
			UserAgent: optionalString(rec.UserAgent), UserAgentTruncated: &rec.UserAgentTruncated, Details: map[string]any{}}
		if rec.ActorAdminID != nil {
			id := adminapi.Id(*rec.ActorAdminID)
			ev.ActorAdminId = &id
		}
		if rec.ActorRole != "" {
			role := adminapi.AdminRole(rec.ActorRole)
			ev.ActorRole = &role
		}
		if rec.TargetTenantID != nil {
			id := adminapi.Id(*rec.TargetTenantID)
			ev.TargetTenantId = &id
		}
		if err := jsonUnmarshalObject(rec.Details, &ev.Details); err != nil {
			a.serverError(w, r, "listPlatformAuditEvents", err)
			return
		}
		out.Data = append(out.Data, ev)
	}
	writeJSON(w, http.StatusOK, out)
}
