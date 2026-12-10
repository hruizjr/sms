package admin

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/passwordhash"
	"github.com/hruizjr/sms/backend/internal/portal"
	"github.com/hruizjr/sms/backend/internal/signinlimit"
)

// Session stages and second-factor methods (stored values).
const (
	stagePreMFA         = "pre_mfa"
	stageFull           = "full"
	methodTOTP          = "totp"
	methodRecoveryCode  = "recovery_code"
	statusActive        = "active"
	statusInvited       = "invited"
	statusDisabled      = "disabled"
	failureBadPassword  = "invalid_password"
	failureNotActive    = "account_not_active"
	failureBadCode      = "invalid_code"
	failureReplayedCode = "replayed_code"
)

// SessionGrant is a new session's cookie value and CSRF token. The token is shown to nobody else and
// never logged.
type SessionGrant struct {
	Token     string
	Principal Principal
}

// throttleKey identifies the three throttle rows of an attempt.
type throttleKey struct {
	source  netip.Prefix
	account []byte
}

func (s *Service) throttleKeyFor(ctx context.Context, normalizedEmail string) throttleKey {
	return throttleKey{source: signinlimit.Source(audit.SourceFrom(ctx).IP), account: accountKey(normalizedEmail)}
}

// reservation is a reserved attempt: the state before it and the state saved with it.
type reservation struct {
	key      throttleKey
	before   throttleState
	reserved throttleState
}

func lockThrottle(ctx context.Context, q *sqlcgen.Queries, k throttleKey, now time.Time) (throttleState, error) {
	src, err := q.LockSourceThrottle(ctx, sqlcgen.LockSourceThrottleParams{Source: k.source, Now: now})
	if err != nil {
		return throttleState{}, fmt.Errorf("lock source throttle: %w", err)
	}
	as, err := q.LockAccountSourceThrottle(ctx, sqlcgen.LockAccountSourceThrottleParams{AccountKey: k.account, Source: k.source, Now: now})
	if err != nil {
		return throttleState{}, fmt.Errorf("lock account throttle: %w", err)
	}
	acct, err := q.LockAccountThrottle(ctx, sqlcgen.LockAccountThrottleParams{AccountKey: k.account, Now: now})
	if err != nil {
		return throttleState{}, fmt.Errorf("lock account throttle: %w", err)
	}
	return throttleState{
		Source:        sourceThrottle{WindowStart: src.WindowStartAt, Failures: src.FailureCount, LastFailure: src.LastFailureAt},
		AccountSource: accountSourceThrottle{Failures: as.FailureCount, LastFailure: as.LastFailureAt},
		Account:       accountThrottle{WindowStart: acct.WindowStartAt, Failures: acct.FailureCount, LastAttempt: acct.LastAttemptAt},
	}, nil
}

func saveThrottle(ctx context.Context, q *sqlcgen.Queries, k throttleKey, st throttleState) error {
	if err := q.SaveSourceThrottle(ctx, sqlcgen.SaveSourceThrottleParams{Source: k.source,
		WindowStartAt: st.Source.WindowStart, FailureCount: st.Source.Failures, LastFailureAt: st.Source.LastFailure}); err != nil {
		return fmt.Errorf("save source throttle: %w", err)
	}
	if err := q.SaveAccountSourceThrottle(ctx, sqlcgen.SaveAccountSourceThrottleParams{AccountKey: k.account, Source: k.source,
		FailureCount: st.AccountSource.Failures, LastFailureAt: st.AccountSource.LastFailure}); err != nil {
		return fmt.Errorf("save account-source throttle: %w", err)
	}
	if err := q.SaveAccountThrottle(ctx, sqlcgen.SaveAccountThrottleParams{AccountKey: k.account,
		WindowStartAt: st.Account.WindowStart, FailureCount: st.Account.Failures, LastAttemptAt: st.Account.LastAttempt}); err != nil {
		return fmt.Errorf("save account throttle: %w", err)
	}
	return nil
}

// reserveAttempt applies the throttling layers to one attempt before any credential is checked. A
// refused attempt is recorded (deduplicated) and returned as *ThrottledError; an allowed one is
// reserved as a failure and must be refunded or reset when its factor is correct. known is the
// administrator the attempt is for, if any.
func (s *Service) reserveAttempt(ctx context.Context, k throttleKey, known *sqlcgen.AdminUser) (reservation, error) {
	now := s.clock()
	var res reservation
	var refused *ThrottledError
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		st, err := lockThrottle(ctx, q, k, now)
		if err != nil {
			return err
		}
		layer, wait, next := decideThrottle(st, now)
		if layer != "" {
			refused = &ThrottledError{Layer: layer, RetryAfter: max(wait.Round(time.Second), time.Second)}
			return nil // nothing is saved: a refused attempt changes no counter
		}
		res = reservation{key: k, before: st.expire(now), reserved: next}
		return saveThrottle(ctx, q, k, next)
	})
	if err != nil {
		return reservation{}, fmt.Errorf("admin sign-in throttle: %w", err)
	}
	if refused != nil {
		s.metrics.AdminThrottled(string(refused.Layer))
		s.recordThrottled(ctx, k, known, refused, now)
		return reservation{}, refused
	}
	return res, nil
}

// recordThrottled records a throttled attempt: for a known administrator a platform audit record
// (once per administrator, layer and interval); for an unknown email a platform security event (once
// per source and interval).
func (s *Service) recordThrottled(ctx context.Context, k throttleKey, known *sqlcgen.AdminUser, e *ThrottledError, now time.Time) {
	if known != nil {
		s.recordRefusal(ctx, Event{
			Action: ActionThrottled, Outcome: OutcomeEnforced, Actor: Actor{Type: ActorAnonymous},
			TargetType: TargetAdminUser, TargetID: idString(known.ID.Bytes),
			Details:  Details{ThrottleLayer: string(e.Layer), RetryAfterSeconds: int64(e.RetryAfter / time.Second)},
			DedupKey: refusalKey("throttled-"+string(e.Layer), known.ID.Bytes, ActionThrottled, now),
		})
		return
	}
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		claimed, err := sqlcgen.New(tx).ClaimSourceRefusalReport(ctx, sqlcgen.ClaimSourceRefusalReportParams{
			Source: k.source, Now: now, ReportBefore: now.Add(-RefusalInterval)})
		if err != nil || claimed == 0 {
			return err
		}
		return audit.InsertPlatform(ctx, tx, audit.PlatformEvent{Action: audit.ActionAdminSignInThrottled,
			Outcome: audit.OutcomeDenied, Details: audit.Details{Reason: audit.ReasonTooManyFailures,
				SourcePrefixLength: k.source.Bits(), DedupIntervalSeconds: int(RefusalInterval / time.Second)}})
	})
	if err != nil {
		s.metrics.AdminAuditWriteFailure()
		s.logger.ErrorContext(ctx, "platform security event not written", "action", string(audit.ActionAdminSignInThrottled),
			"error", err.Error())
	}
}

// settleAttempt refunds a reserved attempt whose factor was correct (complete=false), or resets the
// source and account-and-source counters after a completed sign-in (complete=true), inside tx.
func settleAttempt(ctx context.Context, q *sqlcgen.Queries, r reservation, now time.Time, complete bool) error {
	current, err := lockThrottle(ctx, q, r.key, now)
	if err != nil {
		return err
	}
	next := refundThrottle(current, r.reserved, r.before)
	if complete {
		next = resetAfterSignIn(current, r.reserved, r.before)
	}
	return saveThrottle(ctx, q, r.key, next)
}

// normalizeSignInEmail returns the normalized email, or the trimmed input when it is not a valid
// email (it then matches no administrator but is throttled like any other).
func normalizeSignInEmail(email string) (string, bool) {
	n, err := portal.NormalizeEmail(email)
	if err != nil {
		if len(email) > 254 {
			email = email[:254]
		}
		return email, false
	}
	return n, true
}

// SignIn checks an email and password (G8-34). A correct password for an active administrator creates
// a pre-MFA session (5 minutes) that reaches only the second-factor and enrolment endpoints. Unknown,
// wrong-password, invited and disabled accounts all get ErrInvalidCredentials after the same hashing
// work. Throttled attempts get *ThrottledError without any password check.
func (s *Service) SignIn(ctx context.Context, email, password string) (SessionGrant, error) {
	normalized, valid := normalizeSignInEmail(email)
	var known *sqlcgen.AdminUser
	if valid {
		a, err := sqlcgen.New(s.db.Pool()).GetAdminByEmail(ctx, normalized)
		switch {
		case err == nil:
			known = &a
		case !errors.Is(err, pgx.ErrNoRows):
			return SessionGrant{}, fmt.Errorf("admin sign-in: look up account: %w", err)
		}
	}
	res, err := s.reserveAttempt(ctx, s.throttleKeyFor(ctx, normalized), known)
	if err != nil {
		return SessionGrant{}, err
	}

	usable := known != nil && known.Status == statusActive && known.PasswordHash != nil
	hash := s.dummyHash
	if usable {
		hash = *known.PasswordHash
	}
	ok := false
	if len(password) <= passwordhash.MaxBytes {
		ok, err = s.hasher.Verify(ctx, password, hash)
		if err != nil {
			s.refundOnly(ctx, res) // the password was never checked
			return SessionGrant{}, fmt.Errorf("admin sign-in: verify password: %w", err)
		}
	}
	if !usable || !ok {
		s.metrics.AdminFactorFailure("password")
		s.recordSignInFailure(ctx, known, usable)
		return SessionGrant{}, ErrInvalidCredentials
	}

	now := s.clock()
	var grant SessionGrant
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if err := settleAttempt(ctx, q, res, now, false); err != nil {
			return err
		}
		g, err := s.createSession(ctx, q, *known, stagePreMFA, "", now)
		grant = g
		return err
	})
	if err != nil {
		return SessionGrant{}, fmt.Errorf("admin sign-in: %w", err)
	}
	return grant, nil
}

// refundOnly refunds a reservation whose factor was never checked (hashing capacity exhausted).
func (s *Service) refundOnly(ctx context.Context, r reservation) {
	err := s.db.InTx(ctx, func(tx pgx.Tx) error { return settleAttempt(ctx, sqlcgen.New(tx), r, s.clock(), false) })
	if err != nil {
		s.logger.WarnContext(ctx, "admin sign-in reservation not refunded", "error", err.Error())
	}
}

func (s *Service) recordSignInFailure(ctx context.Context, known *sqlcgen.AdminUser, usable bool) {
	if known == nil {
		err := audit.InsertPlatform(ctx, s.db.Pool(), audit.PlatformEvent{Action: audit.ActionAdminSignIn,
			Outcome: audit.OutcomeFailure, Details: audit.Details{Reason: audit.ReasonUnknownAccount}})
		if err != nil {
			s.metrics.AdminAuditWriteFailure()
			s.logger.ErrorContext(ctx, "platform security event not written", "action", string(audit.ActionAdminSignIn),
				"error", err.Error())
		}
		return
	}
	reason := failureBadPassword
	if !usable {
		reason = failureNotActive
	}
	s.recordOutsideTx(ctx, Event{Action: ActionSignIn, Outcome: OutcomeFailure, Actor: Actor{Type: ActorAnonymous},
		TargetType: TargetAdminUser, TargetID: idString(known.ID.Bytes), Details: Details{FailureReason: reason}})
}

// createSession inserts a session of admin at stage and returns its grant.
func (s *Service) createSession(ctx context.Context, q *sqlcgen.Queries, a sqlcgen.AdminUser, stage, method string,
	now time.Time) (SessionGrant, error) {
	secret, secretText, err := newSecret()
	if err != nil {
		return SessionGrant{}, err
	}
	lifetime := SessionLifetime
	if stage == stagePreMFA {
		lifetime = PreMFALifetime
	}
	src := audit.SourceFrom(ctx)
	p := sqlcgen.InsertAdminSessionParams{AdminUserID: a.ID, SecretHash: hashBytes(secret), Stage: stage,
		MfaMethod: optional(method), Now: now, ExpiresAt: now.Add(lifetime),
		UserAgent: optional(audit.NormalizeUserAgent(src.UserAgent))}
	if src.IP.IsValid() {
		ip := src.IP.Unmap()
		p.SourceIp = &ip
	}
	id, err := q.InsertAdminSession(ctx, p)
	if err != nil {
		return SessionGrant{}, fmt.Errorf("create admin session: %w", err)
	}
	pr := Principal{AdminID: a.ID.Bytes, Email: a.Email, Role: Role(a.Role), SessionID: id.Bytes,
		PreMFA: stage == stagePreMFA, MFAEnrolled: a.MfaConfirmedAt != nil, MFAMethod: method,
		ExpiresAt: now.Add(lifetime), IdleExpiresAt: now.Add(min(lifetime, SessionIdle)), CSRFToken: csrfToken(secret)}
	return SessionGrant{Token: sessionToken(id.Bytes, secretText), Principal: pr}, nil
}

// Authenticate returns the principal of a session token: not revoked, within its absolute lifetime
// and idle timeout (G8-33), and of an active administrator. The role is the administrator's current
// role. The idle timeout is extended at most once a minute.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	id, secret, err := parseSessionToken(token)
	if err != nil {
		return Principal{}, ErrSessionInvalid
	}
	q := sqlcgen.New(s.db.Pool())
	row, err := q.GetAdminSession(ctx, uuid(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrSessionInvalid
	}
	if err != nil {
		return Principal{}, fmt.Errorf("admin session: %w", err)
	}
	now := s.clock()
	idleEnd := row.LastSeenAt.Add(SessionIdle)
	if subtle.ConstantTimeCompare(hashBytes(secret), row.SecretHash) != 1 || row.RevokedAt != nil ||
		!now.Before(row.ExpiresAt) || !now.Before(idleEnd) || row.Status != statusActive {
		return Principal{}, ErrSessionInvalid
	}
	if now.Sub(row.LastSeenAt) >= TouchInterval {
		if err := q.TouchAdminSession(ctx, sqlcgen.TouchAdminSessionParams{ID: row.ID, Now: now,
			TouchBefore: now.Add(-TouchInterval)}); err != nil {
			return Principal{}, fmt.Errorf("touch admin session: %w", err)
		}
		idleEnd = now.Add(SessionIdle)
	}
	p := Principal{AdminID: row.AdminUserID.Bytes, Email: row.Email, Role: Role(row.Role), SessionID: id,
		PreMFA: row.Stage == stagePreMFA, MFAEnrolled: row.MfaConfirmedAt != nil, FreshMFAUntil: row.FreshMfaUntil,
		ExpiresAt: row.ExpiresAt, IdleExpiresAt: earlier(idleEnd, row.ExpiresAt), CSRFToken: csrfToken(secret)}
	if row.MfaMethod != nil {
		p.MFAMethod = *row.MfaMethod
	}
	return p, nil
}

// SecondFactor is the second factor of a sign-in: a TOTP code or a recovery code.
type SecondFactor struct {
	TOTPCode     string
	RecoveryCode string
}

// CompleteSignIn checks the second factor of a pre-MFA session (G8-34). Success discards the pre-MFA
// session and issues a new full session (rotation). A recovery code completes the sign-in but never
// opens the fresh-MFA window (G8-31). Throttled like the password.
func (s *Service) CompleteSignIn(ctx context.Context, pre Principal, factor SecondFactor) (SessionGrant, error) {
	if !pre.PreMFA {
		return SessionGrant{}, ErrSessionInvalid
	}
	if !pre.MFAEnrolled {
		return SessionGrant{}, ErrMFAEnrolmentRequired
	}
	q := sqlcgen.New(s.db.Pool())
	a, err := q.GetAdminByID(ctx, uuid(pre.AdminID))
	if err != nil {
		return SessionGrant{}, fmt.Errorf("admin sign-in: %w", err)
	}
	res, err := s.reserveAttempt(ctx, s.throttleKeyFor(ctx, a.Email), &a)
	if err != nil {
		return SessionGrant{}, err
	}
	now := s.clock()
	method := methodTOTP
	var step int64
	var recoveryHash []byte
	switch {
	case factor.RecoveryCode != "" && factor.TOTPCode == "":
		method = methodRecoveryCode
		code, ok := normalizeRecoveryCode(factor.RecoveryCode)
		if !ok {
			return SessionGrant{}, s.factorFailure(ctx, a, ActionMFAFailure, failureBadCode, method)
		}
		recoveryHash = recoveryCodeHash(code)
	case factor.TOTPCode != "" && factor.RecoveryCode == "":
		st, err := s.checkTOTP(a, factor.TOTPCode, now)
		if err != nil {
			return SessionGrant{}, s.factorFailure(ctx, a, ActionMFAFailure, failureBadCode, method)
		}
		step = st
	default:
		return SessionGrant{}, s.factorFailure(ctx, a, ActionMFAFailure, failureBadCode, method)
	}

	var grant SessionGrant
	var failed string
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		var remaining *int64
		if method == methodRecoveryCode {
			n, err := q.UseRecoveryCode(ctx, sqlcgen.UseRecoveryCodeParams{AdminUserID: a.ID, CodeHash: recoveryHash, Now: now})
			if err != nil {
				return fmt.Errorf("use recovery code: %w", err)
			}
			if n == 0 {
				failed = failureBadCode
				return nil
			}
			left, err := q.CountUsableRecoveryCodes(ctx, a.ID)
			if err != nil {
				return fmt.Errorf("count recovery codes: %w", err)
			}
			remaining = &left
		} else {
			n, err := q.AcceptTOTPStep(ctx, sqlcgen.AcceptTOTPStepParams{ID: a.ID, Step: step})
			if err != nil {
				return fmt.Errorf("accept TOTP step: %w", err)
			}
			if n == 0 {
				failed = failureReplayedCode
				return nil
			}
		}
		g, err := s.finishSignIn(ctx, tx, a, pre, method, res, now)
		if err != nil {
			return err
		}
		if remaining != nil {
			actor := adminActor(g.Principal)
			if err := insertEvent(ctx, tx, Event{Action: ActionRecoveryCodeUse, Outcome: OutcomeSuccess, Actor: actor,
				TargetType: TargetAdminUser, TargetID: idString(a.ID.Bytes),
				Details: Details{RemainingRecoveryCodes: remaining}}); err != nil {
				return err
			}
			s.metrics.AdminRecoveryCodeUsed()
		}
		grant = g
		return nil
	})
	if err != nil {
		return SessionGrant{}, fmt.Errorf("admin sign-in: %w", err)
	}
	if failed != "" {
		return SessionGrant{}, s.factorFailure(ctx, a, ActionMFAFailure, failed, method)
	}
	return grant, nil
}

// finishSignIn revokes the pre-MFA session, creates the full session, resets throttling and records
// the sign-in, inside the caller's transaction.
func (s *Service) finishSignIn(ctx context.Context, tx pgx.Tx, a sqlcgen.AdminUser, pre Principal, method string,
	res reservation, now time.Time) (SessionGrant, error) {
	q := sqlcgen.New(tx)
	n, err := q.RevokeAdminSession(ctx, sqlcgen.RevokeAdminSessionParams{ID: uuid(pre.SessionID), Now: now})
	if err != nil {
		return SessionGrant{}, fmt.Errorf("revoke pre-MFA session: %w", err)
	}
	if n == 0 {
		return SessionGrant{}, ErrSessionInvalid // used concurrently
	}
	if err := settleAttempt(ctx, q, res, now, true); err != nil {
		return SessionGrant{}, err
	}
	a.MfaConfirmedAt = ptr(now) // confirmed (possibly in this transaction)
	g, err := s.createSession(ctx, q, a, stageFull, method, now)
	if err != nil {
		return SessionGrant{}, err
	}
	if err := q.RecordAdminSignIn(ctx, sqlcgen.RecordAdminSignInParams{ID: a.ID, Now: now}); err != nil {
		return SessionGrant{}, fmt.Errorf("record sign-in: %w", err)
	}
	if err := insertEvent(ctx, tx, Event{Action: ActionSignIn, Outcome: OutcomeSuccess, Actor: adminActor(g.Principal),
		TargetType: TargetAdminSession, TargetID: idString(g.Principal.SessionID), Details: Details{MFAMethod: method}}); err != nil {
		return SessionGrant{}, err
	}
	return g, nil
}

// checkTOTP verifies code against the administrator's confirmed or pending secret and returns its time
// step; replay protection is applied by the caller's conditional update.
func (s *Service) checkTOTP(a sqlcgen.AdminUser, code string, now time.Time) (int64, error) {
	if a.MfaSecretCiphertext == nil || a.MfaKeyVersion == nil {
		return 0, ErrInvalidCode
	}
	secret, err := s.keys.decrypt(a.ID.Bytes, a.MfaSecretCiphertext, *a.MfaKeyVersion)
	if err != nil {
		return 0, err
	}
	step, ok := verifyTOTP(secret, code, now)
	if !ok {
		return 0, ErrInvalidCode
	}
	return step, nil
}

// factorFailure records a refused second factor and returns the uniform error.
func (s *Service) factorFailure(ctx context.Context, a sqlcgen.AdminUser, action Action, reason, method string) error {
	s.metrics.AdminFactorFailure(method)
	s.recordOutsideTx(ctx, Event{Action: action, Outcome: OutcomeFailure, Actor: Actor{Type: ActorAnonymous},
		TargetType: TargetAdminUser, TargetID: idString(a.ID.Bytes), Details: Details{FailureReason: reason, MFAMethod: method}})
	return ErrInvalidCredentials
}

// Enrolment is a new TOTP secret, shown once (no-store) for an authenticator application.
type Enrolment struct {
	Secret     string // base32, for manual entry
	OTPAuthURI string // for the QR code rendered in the browser
}

// newEnrolment generates and stores a pending secret for a (whose factor is not confirmed).
func (s *Service) newEnrolment(ctx context.Context, q *sqlcgen.Queries, a sqlcgen.AdminUser, now time.Time) (Enrolment, error) {
	secret, err := randomBytes(TOTPSecretSize)
	if err != nil {
		return Enrolment{}, err
	}
	ct, version, err := s.keys.encrypt(a.ID.Bytes, secret)
	if err != nil {
		return Enrolment{}, err
	}
	n, err := q.SetAdminPendingMFA(ctx, sqlcgen.SetAdminPendingMFAParams{ID: a.ID, MfaSecretCiphertext: ct,
		MfaKeyVersion: &version, Now: now})
	if err != nil {
		return Enrolment{}, fmt.Errorf("store pending TOTP secret: %w", err)
	}
	if n == 0 {
		return Enrolment{}, ErrInvalidState // already confirmed
	}
	return Enrolment{Secret: totpBase32.EncodeToString(secret), OTPAuthURI: otpauthURI(a.Email, secret)}, nil
}

// StartEnrolment gives a pre-MFA session of an administrator without a confirmed factor (after an MFA
// reset, G8-32) a new pending secret. Every other endpoint answers mfa-enrolment-required (G8-30).
func (s *Service) StartEnrolment(ctx context.Context, pre Principal) (Enrolment, error) {
	if !pre.PreMFA || pre.MFAEnrolled {
		return Enrolment{}, ErrInvalidState
	}
	var e Enrolment
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		a, err := q.GetAdminByIDForUpdate(ctx, uuid(pre.AdminID))
		if err != nil {
			return fmt.Errorf("load administrator: %w", err)
		}
		e, err = s.newEnrolment(ctx, q, a, s.clock())
		return err
	})
	return e, err
}

// ConfirmEnrolment confirms the pending secret with a valid code, issues new recovery codes and
// completes the sign-in with a full session (G8-30). Throttled like a second factor.
func (s *Service) ConfirmEnrolment(ctx context.Context, pre Principal, code string) (SessionGrant, []string, error) {
	if !pre.PreMFA || pre.MFAEnrolled {
		return SessionGrant{}, nil, ErrInvalidState
	}
	a, err := sqlcgen.New(s.db.Pool()).GetAdminByID(ctx, uuid(pre.AdminID))
	if err != nil {
		return SessionGrant{}, nil, fmt.Errorf("admin enrolment: %w", err)
	}
	res, err := s.reserveAttempt(ctx, s.throttleKeyFor(ctx, a.Email), &a)
	if err != nil {
		return SessionGrant{}, nil, err
	}
	now := s.clock()
	step, err := s.checkTOTP(a, code, now)
	if err != nil {
		return SessionGrant{}, nil, s.factorFailure(ctx, a, ActionMFAEnrol, failureBadCode, methodTOTP)
	}
	codes, err := newRecoveryCodes()
	if err != nil {
		return SessionGrant{}, nil, err
	}
	var grant SessionGrant
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		n, err := q.ConfirmAdminMFA(ctx, sqlcgen.ConfirmAdminMFAParams{ID: a.ID, MfaLastStep: step, Now: now})
		if err != nil {
			return fmt.Errorf("confirm TOTP: %w", err)
		}
		if n == 0 {
			return ErrInvalidState
		}
		if err := replaceRecoveryCodes(ctx, q, a.ID.Bytes, codes, now); err != nil {
			return err
		}
		g, err := s.finishSignIn(ctx, tx, a, pre, methodTOTP, res, now)
		if err != nil {
			return err
		}
		grant = g
		return insertEvent(ctx, tx, Event{Action: ActionMFAEnrol, Outcome: OutcomeSuccess, Actor: adminActor(g.Principal),
			TargetType: TargetAdminUser, TargetID: idString(a.ID.Bytes)})
	})
	if err != nil {
		return SessionGrant{}, nil, fmt.Errorf("admin enrolment: %w", err)
	}
	return grant, displayCodes(codes), nil
}

func replaceRecoveryCodes(ctx context.Context, q *sqlcgen.Queries, adminID [16]byte, codes []string, now time.Time) error {
	if _, err := q.RevokeRecoveryCodes(ctx, sqlcgen.RevokeRecoveryCodesParams{AdminUserID: uuid(adminID), Now: now}); err != nil {
		return fmt.Errorf("revoke recovery codes: %w", err)
	}
	for _, c := range codes {
		if err := q.InsertRecoveryCode(ctx, sqlcgen.InsertRecoveryCodeParams{AdminUserID: uuid(adminID),
			CodeHash: recoveryCodeHash(c)}); err != nil {
			return fmt.Errorf("store recovery code: %w", err)
		}
	}
	return nil
}

func displayCodes(codes []string) []string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = FormatRecoveryCode(c)
	}
	return out
}

// StepUp opens the session's fresh-MFA window for FreshMFAWindow with a fresh TOTP code (G8-34,
// G8-37). A recovery code never opens it (G8-31). Throttled like a second factor; a code already used
// (for example at sign-in) is refused, so the next code may be needed.
func (s *Service) StepUp(ctx context.Context, p Principal, code string) (time.Time, error) {
	if p.PreMFA {
		return time.Time{}, ErrMFARequired
	}
	a, err := sqlcgen.New(s.db.Pool()).GetAdminByID(ctx, uuid(p.AdminID))
	if err != nil {
		return time.Time{}, fmt.Errorf("admin step-up: %w", err)
	}
	res, err := s.reserveAttempt(ctx, s.throttleKeyFor(ctx, a.Email), &a)
	if err != nil {
		return time.Time{}, err
	}
	now := s.clock()
	step, err := s.checkTOTP(a, code, now)
	if err != nil {
		_ = s.factorFailure(ctx, a, ActionMFAFailure, failureBadCode, methodTOTP) // records; the result is ErrInvalidCode
		return time.Time{}, ErrInvalidCode
	}
	until := now.Add(FreshMFAWindow)
	replayed := false
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		n, err := q.AcceptTOTPStep(ctx, sqlcgen.AcceptTOTPStepParams{ID: a.ID, Step: step})
		if err != nil {
			return fmt.Errorf("accept TOTP step: %w", err)
		}
		if n == 0 {
			replayed = true
			return nil
		}
		if err := settleAttempt(ctx, q, res, now, false); err != nil {
			return err
		}
		if n, err := q.OpenFreshMFAWindow(ctx, sqlcgen.OpenFreshMFAWindowParams{ID: uuid(p.SessionID), Until: until}); err != nil {
			return fmt.Errorf("open fresh-MFA window: %w", err)
		} else if n == 0 {
			return ErrSessionInvalid
		}
		return insertEvent(ctx, tx, Event{Action: ActionStepUp, Outcome: OutcomeSuccess, Actor: adminActor(p),
			TargetType: TargetAdminSession, TargetID: idString(p.SessionID)})
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("admin step-up: %w", err)
	}
	if replayed {
		_ = s.factorFailure(ctx, a, ActionMFAFailure, failureReplayedCode, methodTOTP) // records; the result is ErrInvalidCode
		return time.Time{}, ErrInvalidCode
	}
	return until, nil
}

// SignOut ends the current session (G8-39).
func (s *Service) SignOut(ctx context.Context, p Principal) error {
	now := s.clock()
	return s.db.InTx(ctx, func(tx pgx.Tx) error {
		n, err := sqlcgen.New(tx).RevokeAdminSession(ctx, sqlcgen.RevokeAdminSessionParams{ID: uuid(p.SessionID), Now: now})
		if err != nil {
			return fmt.Errorf("sign out: %w", err)
		}
		if n == 0 || p.PreMFA {
			return nil // already ended; a pre-MFA session is not a sign-in
		}
		return insertEvent(ctx, tx, Event{Action: ActionSignOut, Outcome: OutcomeSuccess, Actor: adminActor(p),
			TargetType: TargetAdminSession, TargetID: idString(p.SessionID)})
	})
}

// earlier returns the earlier of two times.
func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
