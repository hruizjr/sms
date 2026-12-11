// Package admin is the platform administration module (Phase 4 Group 8, decision log §25): internal
// administrator accounts with mandatory TOTP MFA, recovery codes, setup links and the one-time
// bootstrap, admin sessions with fresh-MFA windows, admin sign-in throttling, the fixed admin
// permission matrix, and the platform administration audit.
//
// It is used only by cmd/admin, which connects as sms_admin (G8-19); the bootstrap connects as
// sms_admin_bootstrap (G8-48). Administrators are a separate identity population from portal users
// (G8-11): no table, session or token is shared with the client portal.
//
// Every state change and its platform audit record commit in one transaction (G8-54). Refusals stand
// even if their record cannot be written; reads of the platform audit are audited first and fail
// closed. No secret (password, TOTP secret or code, recovery code, setup token, session secret, key)
// is ever logged, recorded in the audit or returned in an error.
package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/passwordhash"
)

// Lifetimes (G8-33, G8-34, G8-41).
const (
	PreMFALifetime    = 5 * time.Minute
	SessionIdle       = 15 * time.Minute
	SessionLifetime   = 8 * time.Hour
	TouchInterval     = time.Minute
	FreshMFAWindow    = 5 * time.Minute
	SetupLinkLifetime = 24 * time.Hour
	// RefusalInterval: refusals are recorded once per administrator, action and interval (G8-54), and
	// audited reads once per administrator, action and filter set per interval (G8-56).
	RefusalInterval = 5 * time.Minute
	// RecoveryCodeWarning: a warning is shown at this many usable recovery codes or fewer (DG-2.6).
	RecoveryCodeWarning = 2
)

// Reasons (G8-15, DG-3.5): 10 to 500 characters, no control characters.
const (
	MinReasonCharacters = 10
	MaxReasonCharacters = 500
)

// Errors. The HTTP layer maps them to problem details; none carries a secret.
var (
	// ErrInvalidCredentials: a sign-in or a second factor was refused. Unknown, wrong-password,
	// invited and disabled accounts all get this error (uniform responses, G8-35).
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidCode: a TOTP or recovery code was refused inside a session (step-up, enrolment).
	ErrInvalidCode = errors.New("invalid code")
	// ErrSessionInvalid: no session, or an expired, revoked or malformed one.
	ErrSessionInvalid = errors.New("session invalid or expired")
	// ErrMFARequired: a pre-MFA session used an endpoint that needs a full session.
	ErrMFARequired = errors.New("second factor required")
	// ErrMFAEnrolmentRequired: the administrator must enrol a second factor first (G8-30).
	ErrMFAEnrolmentRequired = errors.New("mfa enrolment required")
	// ErrForbidden: the administrator's role lacks the operation's permission.
	ErrForbidden = errors.New("forbidden")
	// ErrStepUpRequired: the operation needs a fresh-MFA window (G8-37).
	ErrStepUpRequired = errors.New("step-up required")
	// ErrRestrictedMode: production has fewer than two active, MFA-enrolled Super Admins (G8-49).
	ErrRestrictedMode = errors.New("restricted until two super admins are active")
	// ErrInvalidReason: the reason is missing or not 10 to 500 characters without control characters.
	ErrInvalidReason = errors.New("invalid reason")
	// ErrSetupLinkInvalid: the setup link is unknown, used, revoked or expired, or its account cannot
	// accept it.
	ErrSetupLinkInvalid = errors.New("setup link invalid or expired")
	// ErrEmailInUse: an administrator record with this email exists; it is re-enabled, never
	// re-created (TD-7).
	ErrEmailInUse = errors.New("an administrator with this email exists")
	// ErrInvalidEmail: not an acceptable email address.
	ErrInvalidEmail = errors.New("invalid email address")
	// ErrInvalidRole: not a known role.
	ErrInvalidRole = errors.New("invalid role")
	// ErrNotFound: no such administrator or session.
	ErrNotFound = errors.New("not found")
	// ErrSelfAction: nobody changes their own role, disables themselves, resets their own MFA or
	// credentials, or revokes their own sessions through administrator management (G8-17).
	ErrSelfAction = errors.New("not allowed on your own account")
	// ErrLastSuperAdmin: the last active Super Admin is never disabled or demoted (G8-17).
	ErrLastSuperAdmin = errors.New("the last active super admin cannot be disabled or demoted")
	// ErrInvalidState: the administrator is not in a state that allows the action.
	ErrInvalidState = errors.New("not allowed in the administrator's current state")
	// ErrAlreadyBootstrapped: an administrator record exists, so the bootstrap is refused (G8-40).
	ErrAlreadyBootstrapped = errors.New("an administrator already exists; the bootstrap runs only once")
	// ErrWeakPassword and ErrBusy are the shared password rules and hashing capacity.
	ErrWeakPassword = passwordhash.ErrWeakPassword
	ErrBusy         = passwordhash.ErrBusy
)

// ThrottledError: an attempt was refused by sign-in throttling (G8-47); retry after RetryAfter.
type ThrottledError struct {
	Layer      ThrottleLayer
	RetryAfter time.Duration
}

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("too many attempts (%s); retry in %s", e.Layer, e.RetryAfter.Round(time.Second))
}

// Metrics counts admin authentication outcomes, with no email, address or account labels (G8-47 item 8).
type Metrics interface {
	AdminThrottled(layer string)
	AdminFactorFailure(factor string)
	AdminRecoveryCodeUsed()
	AdminAuditWriteFailure()
}

type noMetrics struct{}

func (noMetrics) AdminThrottled(string)     {}
func (noMetrics) AdminFactorFailure(string) {}
func (noMetrics) AdminRecoveryCodeUsed()    {}
func (noMetrics) AdminAuditWriteFailure()   {}

// Service is the platform administration service. It is safe for concurrent use.
type Service struct {
	db         *database.DB
	review     *database.DB // sms_admin_review: the sender ID review queue only (WithReviewDB, G8-59)
	keys       *MFAKeyRing
	hasher     *passwordhash.Hasher
	hashLimits passwordhash.Limits
	dummyHash  string
	now        func() time.Time
	restricted bool
	metrics    Metrics
	logger     *slog.Logger
}

// Option configures a Service.
type Option func(*Service)

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithHashLimits bounds password hashing; the admin process has its own queue (G8-18).
func WithHashLimits(l passwordhash.Limits) Option { return func(s *Service) { s.hashLimits = l } }

// WithRestrictedMode enables the production two-Super-Admin mode (G8-49): until two active,
// MFA-enrolled Super Admins exist, only sign-in, enrolment, one's own account and administrator
// management are allowed.
func WithRestrictedMode(on bool) Option { return func(s *Service) { s.restricted = on } }

// WithLogger sets the logger of failures that do not change a result (a refusal that could not be
// recorded, G8-54). Default: slog.Default().
func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.logger = l } }

// WithMetrics sets the metrics recorder.
func WithMetrics(m Metrics) Option { return func(s *Service) { s.metrics = m } }

// NewService returns a Service using db (connected as sms_admin) and keys.
func NewService(db *database.DB, keys *MFAKeyRing, opts ...Option) (*Service, error) {
	if keys == nil {
		return nil, errors.New("admin: the TOTP encryption key is required")
	}
	s := &Service{db: db, keys: keys, now: time.Now, hashLimits: passwordhash.DefaultLimits, metrics: noMetrics{},
		logger: slog.Default()}
	for _, o := range opts {
		o(s)
	}
	h, err := passwordhash.New(s.hashLimits)
	if err != nil {
		return nil, fmt.Errorf("admin: %w", err)
	}
	s.hasher = h
	// A hash of a random password, verified for unknown and inactive accounts so that every refused
	// sign-in costs the same hashing work (G8-35).
	_, random, err := newSecret()
	if err != nil {
		return nil, fmt.Errorf("admin: %w", err)
	}
	if s.dummyHash, err = s.hasher.Hash(context.Background(), random); err != nil {
		return nil, fmt.Errorf("admin: %w", err)
	}
	return s, nil
}

func (s *Service) clock() time.Time { return s.now().UTC() }

// Principal is an authenticated admin session. The role is read from the administrator's record on
// every request (G8-39), never from the session.
type Principal struct {
	AdminID       [16]byte
	Email         string
	Role          Role
	SessionID     [16]byte
	PreMFA        bool // a pre-MFA session: only the MFA and enrolment endpoints
	MFAEnrolled   bool
	MFAMethod     string // "totp" or "recovery_code" (full sessions)
	FreshMFAUntil *time.Time
	ExpiresAt     time.Time
	IdleExpiresAt time.Time
	CSRFToken     string
}

// FreshMFA reports whether the session's fresh-MFA window is open at now.
func (p Principal) FreshMFA(now time.Time) bool {
	return p.FreshMFAUntil != nil && now.Before(*p.FreshMFAUntil)
}

// ValidateReason checks a reason (G8-15, DG-3.5) and returns it unchanged.
func ValidateReason(reason string) (string, error) {
	n := utf8.RuneCountInString(reason)
	if !utf8.ValidString(reason) || n < MinReasonCharacters || n > MaxReasonCharacters {
		return "", ErrInvalidReason
	}
	for _, r := range reason {
		if unicode.IsControl(r) {
			return "", ErrInvalidReason
		}
	}
	return reason, nil
}

func uuid(id [16]byte) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func idString(id [16]byte) string {
	u := pgtype.UUID{Bytes: id, Valid: true}
	v, _ := u.Value() // cannot fail for a valid UUID
	return v.(string)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ptr[T any](v T) *T { return &v }
