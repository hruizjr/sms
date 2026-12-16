package httpserver

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hruizjr/sms/backend/internal/admin"
	"github.com/hruizjr/sms/backend/internal/adminapi"
	"github.com/hruizjr/sms/backend/internal/middleware"
	"github.com/hruizjr/sms/backend/internal/ratelimit"
	"github.com/hruizjr/sms/backend/internal/senderid"
	"github.com/hruizjr/sms/backend/internal/usage"
)

// AdminSessionCookie is the admin session cookie (G8-33). The __Host- prefix makes browsers accept it
// only with Secure, Path=/ and no Domain. It is distinct from the client portal's cookie, and the two
// applications are on separate origins (G8-20).
const AdminSessionCookie = "__Host-sms_admin_session"

// maxAdminRequestBytes bounds every admin request body (the largest is a password change).
const maxAdminRequestBytes = 16 << 10

// AdminService is what the admin API needs from internal/admin (implemented by *admin.Service).
type AdminService interface {
	SignIn(ctx context.Context, email, password string) (admin.SessionGrant, error)
	Authenticate(ctx context.Context, token string) (admin.Principal, error)
	CompleteSignIn(ctx context.Context, pre admin.Principal, factor admin.SecondFactor) (admin.SessionGrant, error)
	StartEnrolment(ctx context.Context, pre admin.Principal) (admin.Enrolment, error)
	ConfirmEnrolment(ctx context.Context, pre admin.Principal, code string) (admin.SessionGrant, []string, error)
	StepUp(ctx context.Context, p admin.Principal, code string) (time.Time, error)
	SignOut(ctx context.Context, p admin.Principal) error
	StartSetup(ctx context.Context, token string) (admin.SetupStart, error)
	CompleteSetup(ctx context.Context, token, password, code string) ([]string, error)
	Authorize(ctx context.Context, p admin.Principal, perm admin.Permission) error
	RestrictedNow(ctx context.Context) (bool, error)
	ListOwnSessions(ctx context.Context, p admin.Principal) ([]admin.SessionInfo, error)
	RevokeOwnSession(ctx context.Context, p admin.Principal, sessionID [16]byte) error
	ChangePassword(ctx context.Context, p admin.Principal, current, next, reason string) error
	RegenerateRecoveryCodes(ctx context.Context, p admin.Principal, reason string) ([]string, error)
	RecoveryCodesRemaining(ctx context.Context, p admin.Principal) (int64, error)
	ListAdmins(ctx context.Context, p admin.Principal) ([]admin.AdminSummary, error)
	Invite(ctx context.Context, p admin.Principal, email string, role admin.Role, reason string) ([16]byte, admin.SetupLink, error)
	ChangeRole(ctx context.Context, p admin.Principal, id [16]byte, role admin.Role, reason string) error
	Disable(ctx context.Context, p admin.Principal, id [16]byte, reason string) error
	Enable(ctx context.Context, p admin.Principal, id [16]byte, reason string) (string, error)
	MFAReset(ctx context.Context, p admin.Principal, id [16]byte, reason string) error
	CredentialReset(ctx context.Context, p admin.Principal, id [16]byte, reason string) (admin.SetupLink, error)
	RevokeInvitation(ctx context.Context, p admin.Principal, id [16]byte, reason string) error
	RevokeSessions(ctx context.Context, p admin.Principal, id [16]byte, reason string) error
	ListAudit(ctx context.Context, p admin.Principal, f admin.AuditFilter) ([]admin.AuditRecord, string, error)
	ListOrganizations(ctx context.Context, p admin.Principal, f admin.OrganizationFilter) ([]admin.Organization, string, error)
	GetOrganization(ctx context.Context, p admin.Principal, id [16]byte) (admin.Organization, error)
	CreateOrganization(ctx context.Context, p admin.Principal, displayName string) (admin.Organization, error)
	ChangeOrganizationStatus(ctx context.Context, p admin.Principal, id [16]byte, action admin.Action, reason string) (admin.Organization, error)
	OrganizationRateLimits(ctx context.Context, p admin.Principal, id [16]byte) (admin.RateLimits, error)
	SetRateLimit(ctx context.Context, p admin.Principal, id [16]byte, keyID *[16]byte, op ratelimit.Operation, policy ratelimit.Policy, reason string) (ratelimit.Change, error)
	ResetRateLimit(ctx context.Context, p admin.Principal, id [16]byte, keyID *[16]byte, op ratelimit.Operation, reason string) (ratelimit.Change, error)
	OrganizationQuotas(ctx context.Context, p admin.Principal, id [16]byte) (admin.Quotas, error)
	SetQuotas(ctx context.Context, p admin.Principal, id [16]byte, quota usage.Quota, reason string) (usage.QuotaUpdate, error)
	ListSecurityEvents(ctx context.Context, p admin.Principal, f admin.SecurityEventFilter) ([]admin.SecurityEvent, string, error)
	RevealSecurityEventSourceIP(ctx context.Context, p admin.Principal, id [16]byte, justification string) (netip.Addr, error)
	RevealAuditSourceIP(ctx context.Context, p admin.Principal, id [16]byte, justification string) (netip.Addr, error)
	ListSenderIDQueue(ctx context.Context, p admin.Principal, cursor string, limit int) ([]admin.SenderIDQueueEntry, string, error)
	OrganizationSenderIDs(ctx context.Context, p admin.Principal, id [16]byte) (admin.OrganizationSenderIDs, error)
	ApproveSenderIDRequest(ctx context.Context, p admin.Principal, orgID, requestID [16]byte, d admin.SenderIDDecision) (admin.SenderIDChange, error)
	RejectSenderIDRequest(ctx context.Context, p admin.Principal, orgID, requestID [16]byte, d admin.SenderIDDecision) (admin.SenderIDChange, error)
	ChangeSenderIDStatus(ctx context.Context, p admin.Principal, orgID [16]byte, senderID string, action admin.Action, d admin.SenderIDDecision) (admin.SenderIDChange, error)
	ListSenderIDSharing(ctx context.Context, p admin.Principal) ([]admin.SharingAuthorization, error)
	RecordSenderIDSharing(ctx context.Context, p admin.Principal, in admin.SharingInput) (admin.SharingOperationResult, error)
	RenewSenderIDSharing(ctx context.Context, p admin.Principal, authorizationID [16]byte, in admin.SharingInput) (admin.SharingOperationResult, error)
	EndSenderIDSharing(ctx context.Context, p admin.Principal, authorizationID [16]byte, in admin.SharingEndInput) (admin.SharingOperationResult, error)
	AbandonSenderIDSharingOperation(ctx context.Context, p admin.Principal, authorizationID [16]byte, reason string) (senderid.Abandoned, error)
}

var _ AdminService = (*admin.Service)(nil)

// AdminRouterDeps are the dependencies of the admin process's router (cmd/admin, G8-18).
type AdminRouterDeps struct {
	Logger           *slog.Logger
	Metrics          middleware.RequestObserver
	Readiness        *Readiness
	Database         Pinger
	ReadinessTimeout time.Duration
	NewRequestID     middleware.IDGenerator
	TrustedProxies   []netip.Prefix
	// Admin is the administration service. Required.
	Admin AdminService
	// Origin is the admin application's origin (scheme://host[:port]); every state-changing request
	// must carry exactly this Origin header (G8-35). Required.
	Origin string
	// Environment is APP_ENV (development, test or production), returned with the session so that the
	// admin application can show it (DG-9.3). Required.
	Environment string
}

// Session stages of an operation (x-session-stage in the contract; "full" when absent).
const (
	stageNone   = "none"    // no session (x-required-permission: public)
	stagePreMFA = "pre_mfa" // a pre-MFA session only
	stageAny    = "any"     // any session
	stageFull   = "full"    // a full session
)

// adminOperation is the access rule of one contract operation: x-required-permission,
// x-session-stage and x-step-up-required. TestAdminOperationsMatchContract checks this table against
// contracts/openapi/admin-api-v1.yaml; every handler starts with the one central check, begin.
type adminOperation struct {
	permission admin.Permission
	stage      string
	stepUp     bool
}

var adminOperations = map[string]adminOperation{
	"signIn":                      {admin.PermPublic, stageNone, false},
	"getSession":                  {admin.PermSelf, stageAny, false},
	"signOut":                     {admin.PermSelf, stageAny, false},
	"completeSignIn":              {admin.PermSelf, stagePreMFA, false},
	"startMfaEnrolment":           {admin.PermSelf, stagePreMFA, false},
	"confirmMfaEnrolment":         {admin.PermSelf, stagePreMFA, false},
	"stepUp":                      {admin.PermSelf, stageFull, false},
	"startSetup":                  {admin.PermPublic, stageNone, false},
	"completeSetup":               {admin.PermPublic, stageNone, false},
	"listOwnSessions":             {admin.PermSelf, stageFull, false},
	"revokeOwnSession":            {admin.PermSelf, stageFull, false},
	"changeOwnPassword":           {admin.PermSelf, stageFull, true},
	"getRecoveryCodeStatus":       {admin.PermSelf, stageFull, false},
	"regenerateRecoveryCodes":     {admin.PermSelf, stageFull, true},
	"listAdminUsers":              {admin.PermAdminUsersRead, stageFull, false},
	"inviteAdminUser":             {admin.PermAdminUsersManage, stageFull, true},
	"changeAdminUserRole":         {admin.PermAdminUsersManage, stageFull, true},
	"disableAdminUser":            {admin.PermAdminUsersManage, stageFull, true},
	"enableAdminUser":             {admin.PermAdminUsersManage, stageFull, true},
	"resetAdminUserMfa":           {admin.PermAdminUsersManage, stageFull, true},
	"resetAdminUserCredentials":   {admin.PermAdminUsersManage, stageFull, true},
	"revokeAdminUserInvitation":   {admin.PermAdminUsersManage, stageFull, true},
	"revokeAdminUserSessions":     {admin.PermAdminUsersManage, stageFull, true},
	"listPlatformAuditEvents":     {admin.PermPlatformAuditRead, stageFull, false},
	"listOrganizations":           {admin.PermTenantsRead, stageFull, false},
	"createOrganization":          {admin.PermTenantsCreate, stageFull, false},
	"getOrganization":             {admin.PermTenantsRead, stageFull, false},
	"activateOrganization":        {admin.PermTenantsChangeStatus, stageFull, true},
	"suspendOrganization":         {admin.PermTenantsChangeStatus, stageFull, true},
	"reactivateOrganization":      {admin.PermTenantsChangeStatus, stageFull, true},
	"getOrganizationRateLimits":   {admin.PermRateLimitsRead, stageFull, false},
	"setOrganizationRateLimit":    {admin.PermRateLimitsManage, stageFull, true},
	"resetOrganizationRateLimit":  {admin.PermRateLimitsManage, stageFull, true},
	"setApiKeyRateLimit":          {admin.PermRateLimitsManage, stageFull, true},
	"resetApiKeyRateLimit":        {admin.PermRateLimitsManage, stageFull, true},
	"getOrganizationQuotas":       {admin.PermQuotasRead, stageFull, false},
	"setOrganizationQuotas":       {admin.PermQuotasManage, stageFull, true},
	"listSecurityEvents":          {admin.PermSecurityEventsRead, stageFull, false},
	"revealSecurityEventSourceIp": {admin.PermSecurityEventsRevealSourceIP, stageFull, true},
	"revealPlatformAuditSourceIp": {admin.PermPlatformAuditRevealSourceIP, stageFull, true},
	"listSenderIdQueue":           {admin.PermSenderIDsRead, stageFull, false},
	"getOrganizationSenderIds":    {admin.PermSenderIDsRead, stageFull, false},
	"approveSenderIdRequest":      {admin.PermSenderIDsApprove, stageFull, true},
	"rejectSenderIdRequest":       {admin.PermSenderIDsApprove, stageFull, true},
	"suspendSenderId":             {admin.PermSenderIDsApprove, stageFull, true},
	"reinstateSenderId":           {admin.PermSenderIDsApprove, stageFull, true},
	"revokeSenderId":              {admin.PermSenderIDsApprove, stageFull, true},
	"listSenderIdSharing":         {admin.PermSenderIDsRead, stageFull, false},
	"recordSenderIdSharing":       {admin.PermSenderIDsAuthorizeSharing, stageFull, true},
	"renewSenderIdSharing":        {admin.PermSenderIDsAuthorizeSharing, stageFull, true},
	"endSenderIdSharing":          {admin.PermSenderIDsAuthorizeSharing, stageFull, true},
	"abandonSenderIdSharing":      {admin.PermSenderIDsAuthorizeSharing, stageFull, true},
}

// adminPublicRoutes need no session (stage "none").
var adminPublicRoutes = []string{"/admin/v1/session", "/admin/v1/setup/start", "/admin/v1/setup/completion"}

// NewAdminRouter returns the admin process's HTTP handler: the health endpoints and /admin/v1 only. It
// never serves /v1 or /portal/v1, and the client router never serves /admin (G8-18).
func NewAdminRouter(deps AdminRouterDeps) http.Handler {
	if deps.Database == nil || deps.Admin == nil || deps.Origin == "" ||
		!adminapi.SessionEnvironment(deps.Environment).Valid() {
		panic("httpserver: AdminRouterDeps.Database, Admin, Origin and a valid Environment are required") // programmer error at startup
	}
	timeout := deps.ReadinessTimeout
	if timeout <= 0 {
		timeout = DefaultReadinessTimeout
	}
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID(deps.NewRequestID),
		middleware.ClientIP(deps.TrustedProxies),
		auditSource,
		middleware.SecurityHeaders,
		middleware.AccessLog(deps.Logger),
		middleware.Metrics(deps.Metrics),
		middleware.Recover(deps.Logger, http.HandlerFunc(internalError)),
		middleware.LimitRequestBody(maxAdminRequestBytes),
	)
	r.NotFound(notFound)
	r.MethodNotAllowed(methodNotAllowed)
	r.Get("/healthz", healthz)
	r.Method(http.MethodGet, "/readyz", &readinessCheck{
		readiness: deps.Readiness, database: deps.Database, timeout: timeout, logger: deps.Logger,
	})
	api := &adminAPI{svc: deps.Admin, origin: deps.Origin, environment: adminapi.SessionEnvironment(deps.Environment),
		logger: deps.Logger}
	r.Group(func(r chi.Router) {
		r.Use(api.guard)
		adminapi.HandlerWithOptions(api, adminapi.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: adminParameterErrorHandler})
	})
	return r
}

type adminAPI struct {
	svc         AdminService
	origin      string
	environment adminapi.SessionEnvironment
	logger      *slog.Logger
}

var _ adminapi.ServerInterface = (*adminAPI)(nil)

type adminPrincipalKey struct{}

func adminPrincipalFrom(ctx context.Context) (admin.Principal, bool) {
	p, ok := ctx.Value(adminPrincipalKey{}).(admin.Principal)
	return p, ok
}

// guard applies the request protections of every admin request (G8-35) before any body is read: a
// state-changing request must carry exactly the admin Origin; outside the public routes a valid
// session is required, and a state-changing request must carry its CSRF token.
func (a *adminAPI) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isSafeMethod(r.Method) {
			origins := r.Header.Values("Origin")
			if len(origins) != 1 || origins[0] != a.origin {
				writeAdminProblem(w, r, http.StatusForbidden, "origin-not-allowed", "Origin not allowed",
					"This request must come from the admin application.", nil)
				return
			}
		}
		if r.Method == http.MethodPost && slices.Contains(adminPublicRoutes, r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		cookie, err := r.Cookie(AdminSessionCookie)
		if err != nil || cookie.Value == "" {
			adminUnauthenticated(w, r)
			return
		}
		p, err := a.svc.Authenticate(r.Context(), cookie.Value)
		switch {
		case errors.Is(err, admin.ErrSessionInvalid):
			clearAdminCookie(w)
			adminUnauthenticated(w, r)
			return
		case err != nil:
			a.serverError(w, r, "admin session authentication", err)
			return
		}
		if !isSafeMethod(r.Method) {
			values := r.Header.Values("X-CSRF-Token")
			if len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), []byte(p.CSRFToken)) != 1 {
				writeAdminProblem(w, r, http.StatusForbidden, "csrf-token-invalid", "CSRF token missing or invalid",
					"Reload the page and try again.", nil)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminPrincipalKey{}, p)))
	})
}

// begin is the central access check of every operation (DG-1.6): the session stage and the
// operation's x-required-permission. Fresh MFA and the reason are checked by the service in the
// operation itself (x-step-up-required). It writes the refusal and returns false when refused.
func (a *adminAPI) begin(w http.ResponseWriter, r *http.Request, operationID string) (admin.Principal, bool) {
	op, ok := adminOperations[operationID]
	if !ok {
		panic("httpserver: admin operation without an access rule: " + operationID) // programmer error
	}
	if op.stage == stageNone {
		return admin.Principal{}, true
	}
	p, ok := adminPrincipalFrom(r.Context())
	if !ok {
		adminUnauthenticated(w, r)
		return p, false
	}
	switch op.stage {
	case stageAny:
		return p, true
	case stagePreMFA:
		if !p.PreMFA {
			writeAdminProblem(w, r, http.StatusConflict, "invalid-state", "Already signed in",
				"This session has already completed the second factor.", nil)
			return p, false
		}
		return p, true
	}
	if err := a.svc.Authorize(r.Context(), p, op.permission); err != nil {
		a.fail(w, r, operationID, err)
		return p, false
	}
	return p, true
}

// fail maps a service error to its problem response.
func (a *adminAPI) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	var throttled *admin.ThrottledError
	var sharingField *senderid.SharingFieldError
	switch {
	case errors.As(err, &throttled):
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(throttled.RetryAfter/time.Second))))
		writeAdminProblem(w, r, http.StatusTooManyRequests, "too-many-attempts", "Too many attempts",
			"Too many attempts. Wait before trying again.", nil)
	case errors.Is(err, admin.ErrInvalidCredentials):
		writeAdminProblem(w, r, http.StatusUnauthorized, "invalid-credentials", "Invalid credentials",
			"The credentials or the code are not valid.", nil)
	case errors.Is(err, admin.ErrInvalidCode):
		writeAdminProblem(w, r, http.StatusUnprocessableEntity, "invalid-code", "Invalid code",
			"The code is not valid or was already used. Wait for the next code.", nil)
	case errors.Is(err, admin.ErrSessionInvalid):
		clearAdminCookie(w)
		adminUnauthenticated(w, r)
	case errors.Is(err, admin.ErrMFARequired):
		writeAdminProblem(w, r, http.StatusForbidden, "mfa-required", "Second factor required",
			"Complete the sign-in with your authenticator code.", nil)
	case errors.Is(err, admin.ErrMFAEnrolmentRequired):
		writeAdminProblem(w, r, http.StatusForbidden, "mfa-enrolment-required", "MFA enrolment required",
			"Set up your authenticator before continuing.", nil)
	case errors.Is(err, admin.ErrForbidden):
		writeAdminProblem(w, r, http.StatusForbidden, "forbidden", "Permission denied",
			"Your role does not allow this action.", nil)
	case errors.Is(err, admin.ErrStepUpRequired):
		writeAdminProblem(w, r, http.StatusForbidden, "step-up-required", "Fresh authentication required",
			"Enter a code from your authenticator to confirm this action.", nil)
	case errors.Is(err, admin.ErrRestrictedMode):
		writeAdminProblem(w, r, http.StatusForbidden, "restricted-mode", "Restricted until two Super Admins are active",
			"Only sign-in and administrator management are available until two Super Admins have enrolled MFA.", nil)
	case errors.Is(err, admin.ErrInvalidReason):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/reason", "invalid_reason",
				"Give a reason of 10 to 500 characters without control characters.")})
	case errors.Is(err, admin.ErrWeakPassword):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError(passwordPointer(op), "weak_password",
				"Use at least 12 characters and at most 128 bytes.")})
	case errors.Is(err, admin.ErrInvalidEmail):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/email", "invalid_email", "Enter a valid email address.")})
	case errors.Is(err, admin.ErrInvalidRole):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/role", "invalid_role", "Choose a valid role.")})
	case errors.Is(err, admin.ErrInvalidCursor):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid parameters.", []adminapi.FieldError{adminParamError("cursor", "invalid_value", "The cursor is not valid.")})
	case errors.Is(err, admin.ErrSetupLinkInvalid):
		writeAdminProblem(w, r, http.StatusNotFound, "setup-link-invalid", "Setup link not valid",
			"This setup link is unknown, already used, revoked or expired. Ask a Super Admin for a new one.", nil)
	case errors.Is(err, admin.ErrInvalidTimeRange):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid parameters.", []adminapi.FieldError{timeRangeError()})
	case errors.Is(err, admin.ErrInvalidSourcePrefix):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid parameters.", []adminapi.FieldError{sourcePrefixError()})
	case errors.Is(err, admin.ErrNoSourceAddress):
		writeAdminProblem(w, r, http.StatusNotFound, "not-found", "No source address",
			"This record has no source address.", nil)
	case errors.Is(err, admin.ErrNotFound):
		writeAdminProblem(w, r, http.StatusNotFound, "not-found", "Not found", "The requested resource does not exist.", nil)
	case errors.Is(err, admin.ErrEmailInUse):
		writeAdminProblem(w, r, http.StatusConflict, "email-in-use", "Email already used",
			"An administrator with this email exists or existed; emails are not reused.", nil)
	case errors.Is(err, admin.ErrSelfAction):
		writeAdminProblem(w, r, http.StatusConflict, "own-account", "Not allowed on your own account",
			"Another Super Admin must do this.", nil)
	case errors.Is(err, admin.ErrLastSuperAdmin):
		writeAdminProblem(w, r, http.StatusConflict, "last-super-admin", "Last active Super Admin",
			"The last active Super Admin cannot be disabled, demoted or reset.", nil)
	case errors.Is(err, admin.ErrOrganizationState):
		writeAdminProblem(w, r, http.StatusConflict, "invalid-state", "Not allowed in the current state",
			"The organization's current status does not allow this action. Reload it to see its status.", nil)
	case errors.Is(err, admin.ErrInvalidDisplayName):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/display_name", "invalid_display_name",
				"Use 1 to 200 characters without control characters.")})
	case errors.Is(err, admin.ErrInvalidRateLimit):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("", "invalid_rate_limit",
				"Use 1 to 10,000 requests per second and a capacity of 1 to 100,000.")})
	case errors.Is(err, admin.ErrInvalidQuota):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("", "invalid_quota",
				"Each quota is a whole number from 1 to 1,000,000,000,000, or absent for no quota.")})
	case errors.Is(err, admin.ErrInvalidState):
		writeAdminProblem(w, r, http.StatusConflict, "invalid-state", "Not allowed in the current state",
			"The administrator's current state does not allow this action.", nil)
	case errors.Is(err, admin.ErrSenderIDState):
		writeAdminProblem(w, r, http.StatusConflict, "invalid-state", "Not allowed in the current state",
			"The request is no longer pending, or the sender ID's status does not allow this action. Reload to see it.", nil)
	case errors.Is(err, admin.ErrSenderIDHeldElsewhere):
		writeAdminProblem(w, r, http.StatusConflict, "sender-id-conflict", "Sender ID held by another organization",
			"Another organization holds this sender ID. It can be approved only once that holding ends.", nil)
	case errors.Is(err, admin.ErrSenderIDBusy):
		w.Header().Set("Retry-After", "2")
		writeAdminProblem(w, r, http.StatusServiceUnavailable, "service-busy", "Service busy",
			"The sender ID is being changed or used for sending right now. Nothing was changed; try again shortly.", nil)
	case errors.Is(err, admin.ErrInvalidSenderID):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/sender_id", "invalid_sender_id",
				"Give the sender ID exactly as listed: 1 to 32 characters, without control characters or surrounding spaces.")})
	case errors.Is(err, admin.ErrCustomerReasonRequired):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/customer_reason", "required",
				"Give a reason for the customer.")})
	case errors.Is(err, admin.ErrInvalidCustomerReason):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/customer_reason", "invalid_customer_reason",
				"Give a reason for the customer of 10 to 500 characters without control characters.")})
	case errors.Is(err, admin.ErrInvalidProvisioningReference):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError("/provisioning_reference", "invalid_provisioning_reference",
				"Give M360's provisioning reference: 1 to 128 characters without control characters.")})
	case errors.Is(err, admin.ErrSharingConflict):
		writeAdminProblem(w, r, http.StatusConflict, "sharing-conflict", "Sharing does not allow this now",
			"The sender ID's sharing does not allow this change now. Reload to see its current state and any operation in progress.", nil)
	case errors.As(err, &sharingField):
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", []adminapi.FieldError{adminBodyError(sharingPointer(sharingField.Field),
				"invalid_"+sharingField.Field, "This field "+sharingField.Why+".")})
	case errors.Is(err, admin.ErrBusy):
		w.Header().Set("Retry-After", "1")
		writeAdminProblem(w, r, http.StatusServiceUnavailable, "service-busy", "Service busy",
			"The password could not be checked now. Try again shortly.", nil)
	default:
		a.serverError(w, r, op, err)
	}
}

// sharingPointer is the JSON pointer of an invalid sharing field: the terms' fields are nested.
func sharingPointer(field string) string {
	switch field {
	case "organization_ids", "provisioning_reference", "keep_organization_id":
		return "/" + field
	}
	return "/terms/" + field
}

func passwordPointer(op string) string {
	if op == "changeOwnPassword" {
		return "/new_password"
	}
	return "/password"
}

func (a *adminAPI) serverError(w http.ResponseWriter, r *http.Request, op string, err error) {
	a.logger.ErrorContext(r.Context(), "admin request failed", slog.String("operation", op),
		slog.String("request_id", middleware.RequestIDFromContext(r.Context())), slog.String("error", err.Error()))
	writeAdminProblem(w, r, http.StatusInternalServerError, "internal-error", "Internal error", "An unexpected error occurred.", nil)
}

// decodeAdminBody reads a JSON object into v (unknown fields refused) and checks that the named
// string fields are present and not empty. It writes the problem and returns false on failure.
func decodeAdminBody(w http.ResponseWriter, r *http.Request, v any, required map[string]*string) bool {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeAdminProblem(w, r, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type",
			"Send the request body as application/json.", nil)
		return false
	}
	raw, err := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeAdminProblem(w, r, http.StatusRequestEntityTooLarge, "payload-too-large", "Request body too large",
			"The request body exceeds the allowed size.", nil)
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(v) != nil || dec.More() {
		writeAdminProblem(w, r, http.StatusBadRequest, problemMalformedRequest, "The request body is not valid",
			"The request body must be a JSON object with the documented fields.", nil)
		return false
	}
	var errs []adminapi.FieldError
	for name, value := range required {
		if value == nil || *value == "" {
			errs = append(errs, adminBodyError("/"+name, "required", "This field is required."))
		}
	}
	if len(errs) > 0 {
		slices.SortFunc(errs, func(x, y adminapi.FieldError) int { return compareStrings(*x.Pointer, *y.Pointer) })
		writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid",
			"The request has invalid fields.", errs)
		return false
	}
	return true
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func setAdminCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: AdminSessionCookie, Value: token, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: AdminSessionCookie, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func adminUnauthenticated(w http.ResponseWriter, r *http.Request) {
	writeAdminProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Authentication required", "Sign in to continue.", nil)
}

func adminBodyError(pointer, code, detail string) adminapi.FieldError {
	return adminapi.FieldError{Pointer: &pointer, Code: code, Detail: detail}
}

func adminParamError(name, code, detail string) adminapi.FieldError {
	return adminapi.FieldError{Parameter: &name, Code: code, Detail: detail}
}

// writeAdminProblem writes an RFC 9457 problem of the admin API. detail is a fixed, client-safe message.
func writeAdminProblem(w http.ResponseWriter, r *http.Request, status int, slug, title, detail string, fieldErrors []adminapi.FieldError) {
	body := adminapi.Problem{Type: problemTypeBase + slug, Title: title, Status: status, Detail: &detail}
	if id := middleware.RequestIDFromContext(r.Context()); id != "" {
		body.RequestId = &id
	}
	if len(fieldErrors) > 0 {
		body.Errors = &fieldErrors
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // see writeProblem for why the error is not actionable
}

// adminParameterErrorHandler turns a generated parameter-binding error into a 400 problem.
func adminParameterErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var missingHeader *adminapi.RequiredHeaderError
	if errors.As(err, &missingHeader) && missingHeader.ParamName == "X-CSRF-Token" {
		writeAdminProblem(w, r, http.StatusForbidden, "csrf-token-invalid", "CSRF token missing or invalid",
			"Reload the page and try again.", nil)
		return
	}
	name := ""
	var (
		invalidFormat *adminapi.InvalidParamFormatError
		tooMany       *adminapi.TooManyValuesForParamError
		requiredParam *adminapi.RequiredParamError
	)
	switch {
	case errors.As(err, &invalidFormat):
		name = invalidFormat.ParamName
	case errors.As(err, &tooMany):
		name = tooMany.ParamName
	case errors.As(err, &requiredParam):
		name = requiredParam.ParamName
	}
	var errs []adminapi.FieldError
	if name != "" {
		errs = []adminapi.FieldError{adminParamError(name, "invalid_value", "The value could not be parsed as the declared type.")}
	}
	writeAdminProblem(w, r, http.StatusBadRequest, problemValidationError, "The request is invalid", "The request has invalid parameters.", errs)
}

// ===== Conversions =====

func (a *adminAPI) toSession(ctx context.Context, p admin.Principal) (adminapi.Session, error) {
	s := adminapi.Session{AdminUserId: adminapi.Id(p.AdminID), Email: p.Email, Role: adminapi.AdminRole(p.Role),
		Stage: adminapi.Full, MfaEnrolled: p.MFAEnrolled, Permissions: []adminapi.AdminPermission{},
		CsrfToken: p.CSRFToken, ExpiresAt: p.ExpiresAt, IdleExpiresAt: p.IdleExpiresAt, Environment: a.environment}
	restricted, err := a.svc.RestrictedNow(ctx)
	if err != nil {
		return s, err
	}
	s.RestrictedMode = restricted
	if p.PreMFA {
		s.Stage = adminapi.PreMfa
		return s, nil
	}
	for _, perm := range admin.PermissionsOf(p.Role) {
		s.Permissions = append(s.Permissions, adminapi.AdminPermission(perm))
	}
	if p.MFAMethod != "" {
		m := adminapi.SessionMfaMethod(p.MFAMethod)
		s.MfaMethod = &m
	}
	if p.FreshMFAUntil != nil && time.Now().Before(*p.FreshMFAUntil) {
		s.FreshMfaUntil = p.FreshMFAUntil
	}
	n, err := a.svc.RecoveryCodesRemaining(ctx, p)
	if err != nil {
		return s, err
	}
	remaining := int(n)
	s.RecoveryCodesRemaining = &remaining
	return s, nil
}

func (a *adminAPI) writeSession(w http.ResponseWriter, r *http.Request, op string, status int, g admin.SessionGrant) {
	s, err := a.toSession(r.Context(), g.Principal)
	if err != nil {
		a.serverError(w, r, op, err)
		return
	}
	setAdminCookie(w, g.Token)
	writeJSON(w, status, s)
}

func toAdminUser(s admin.AdminSummary) adminapi.AdminUser {
	return adminapi.AdminUser{Id: adminapi.Id(s.ID), Email: s.Email, Role: adminapi.AdminRole(s.Role),
		Status: adminapi.AdminStatus(s.Status), MfaEnrolled: s.MFAEnrolled, CreatedAt: s.CreatedAt,
		ActivatedAt: s.ActivatedAt, DisabledAt: s.DisabledAt, LastSignInAt: s.LastSignInAt,
		SetupLinkExpiresAt: s.SetupLinkExpiresAt}
}

// jsonUnmarshalObject decodes a stored JSON object (audit details).
func jsonUnmarshalObject(raw []byte, out *map[string]any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
