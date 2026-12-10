package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hruizjr/sms/backend/internal/audit"
	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/passwordhash"
	"github.com/hruizjr/sms/backend/internal/portal"
)

// Setup-link purposes (stored values, G8-41).
const (
	purposeBootstrap       = "bootstrap"
	purposeInvitation      = "invitation"
	purposeCredentialReset = "credential_reset" //nolint:gosec // a setup-link purpose, not a credential
)

// SetupLink is a newly issued setup token: shown once to the issuer, handed over out of band (G8-41),
// stored only as a hash. The admin application's setup page receives it in the URL fragment, so it is
// never sent in a request line, a log or a Referer header.
type SetupLink struct {
	Token     string
	ExpiresAt time.Time
}

// issueSetupLink stores a new setup token for adminID, revoking the administrator's earlier usable
// ones, inside the caller's transaction.
func issueSetupLink(ctx context.Context, q *sqlcgen.Queries, adminID [16]byte, purpose string, issuer *[16]byte,
	now time.Time) (SetupLink, error) {
	secret, text, err := newSecret()
	if err != nil {
		return SetupLink{}, err
	}
	if _, err := q.RevokeSetupTokens(ctx, sqlcgen.RevokeSetupTokensParams{AdminUserID: uuid(adminID), Now: now}); err != nil {
		return SetupLink{}, fmt.Errorf("revoke earlier setup links: %w", err)
	}
	p := sqlcgen.InsertSetupTokenParams{AdminUserID: uuid(adminID), Purpose: purpose, TokenHash: hashBytes(secret),
		CreatedAt: now, ExpiresAt: now.Add(SetupLinkLifetime)}
	if issuer != nil {
		p.CreatedByAdminID = uuid(*issuer)
	}
	if err := q.InsertSetupToken(ctx, p); err != nil {
		return SetupLink{}, fmt.Errorf("store setup link: %w", err)
	}
	return SetupLink{Token: text, ExpiresAt: p.ExpiresAt}, nil
}

// lockSetupLink returns the usable setup token and its administrator, locked, or ErrSetupLinkInvalid.
func lockSetupLink(ctx context.Context, q *sqlcgen.Queries, token string, now time.Time) (sqlcgen.AdminSetupToken,
	sqlcgen.AdminUser, error) {
	secret, err := decodeSecret(token)
	if err != nil {
		return sqlcgen.AdminSetupToken{}, sqlcgen.AdminUser{}, ErrSetupLinkInvalid
	}
	t, err := q.GetSetupTokenForUpdate(ctx, hashBytes(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlcgen.AdminSetupToken{}, sqlcgen.AdminUser{}, ErrSetupLinkInvalid
	}
	if err != nil {
		return sqlcgen.AdminSetupToken{}, sqlcgen.AdminUser{}, fmt.Errorf("load setup link: %w", err)
	}
	if t.UsedAt != nil || t.RevokedAt != nil || !now.Before(t.ExpiresAt) {
		return sqlcgen.AdminSetupToken{}, sqlcgen.AdminUser{}, ErrSetupLinkInvalid
	}
	a, err := q.GetAdminByIDForUpdate(ctx, t.AdminUserID)
	if err != nil {
		return sqlcgen.AdminSetupToken{}, sqlcgen.AdminUser{}, fmt.Errorf("load administrator: %w", err)
	}
	if a.Status != statusInvited {
		return sqlcgen.AdminSetupToken{}, sqlcgen.AdminUser{}, ErrSetupLinkInvalid
	}
	return t, a, nil
}

// SetupStart is what the setup page shows: the account and a new TOTP secret to enrol.
type SetupStart struct {
	Email      string
	Role       Role
	Enrolment  Enrolment
	LinkExpiry time.Time
}

// StartSetup opens a usable setup link: it generates a new pending TOTP secret (replacing any earlier
// pending one) and returns it with the account's email and role. The link stays usable until
// CompleteSetup succeeds, it expires or it is revoked.
func (s *Service) StartSetup(ctx context.Context, token string) (SetupStart, error) {
	now := s.clock()
	var out SetupStart
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		t, a, err := lockSetupLink(ctx, q, token, now)
		if err != nil {
			return err
		}
		e, err := s.newEnrolment(ctx, q, a, now)
		if err != nil {
			return err
		}
		out = SetupStart{Email: a.Email, Role: Role(a.Role), Enrolment: e, LinkExpiry: t.ExpiresAt}
		return nil
	})
	if err != nil && !errors.Is(err, ErrSetupLinkInvalid) {
		return SetupStart{}, fmt.Errorf("admin setup: %w", err)
	}
	return out, err
}

// CompleteSetup accepts a setup link (G8-41): it sets the password, confirms the TOTP secret from
// StartSetup with a valid code, activates the account, consumes the link and returns ten new recovery
// codes, shown once. It creates no session: the administrator signs in normally. Wrong codes are
// throttled like sign-in attempts on the account.
func (s *Service) CompleteSetup(ctx context.Context, token, password, code string) ([]string, error) {
	if err := passwordhash.Validate(password); err != nil {
		return nil, err
	}
	now := s.clock()
	var a sqlcgen.AdminUser
	err := s.db.InTx(ctx, func(tx pgx.Tx) error {
		var err error
		_, a, err = lockSetupLink(ctx, sqlcgen.New(tx), token, now)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrSetupLinkInvalid) {
			return nil, err
		}
		return nil, fmt.Errorf("admin setup: %w", err)
	}
	res, err := s.reserveAttempt(ctx, s.throttleKeyFor(ctx, a.Email), &a)
	if err != nil {
		return nil, err
	}
	step, err := s.checkTOTP(a, code, now)
	if err != nil {
		_ = s.factorFailure(ctx, a, ActionMFAEnrol, failureBadCode, methodTOTP) // records; the result is ErrInvalidCode
		return nil, ErrInvalidCode
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return nil, fmt.Errorf("admin setup: %w", err)
	}
	codes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	err = s.db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		t, locked, err := lockSetupLink(ctx, q, token, now)
		if err != nil {
			return err
		}
		if !equalBytes(locked.MfaSecretCiphertext, a.MfaSecretCiphertext) {
			return ErrSetupLinkInvalid // the setup page was opened again: confirm the newest secret
		}
		n, err := q.CompleteAdminSetup(ctx, sqlcgen.CompleteAdminSetupParams{ID: a.ID, PasswordHash: &hash,
			MfaLastStep: step, Now: now})
		if err != nil {
			return fmt.Errorf("activate administrator: %w", err)
		}
		if n == 0 {
			return ErrSetupLinkInvalid
		}
		if n, err := q.UseSetupToken(ctx, sqlcgen.UseSetupTokenParams{ID: t.ID, Now: now}); err != nil {
			return fmt.Errorf("consume setup link: %w", err)
		} else if n == 0 {
			return ErrSetupLinkInvalid
		}
		if _, err := q.RevokeSetupTokens(ctx, sqlcgen.RevokeSetupTokensParams{AdminUserID: a.ID, Now: now}); err != nil {
			return fmt.Errorf("revoke other setup links: %w", err)
		}
		if err := replaceRecoveryCodes(ctx, q, a.ID.Bytes, codes, now); err != nil {
			return err
		}
		if err := settleAttempt(ctx, q, res, now, true); err != nil {
			return err
		}
		return insertEvent(ctx, tx, Event{Action: ActionSetupComplete, Outcome: OutcomeSuccess,
			Actor: Actor{Type: ActorAnonymous}, TargetType: TargetAdminUser, TargetID: idString(a.ID.Bytes),
			Details: Details{NewStatus: statusActive, MFAMethod: methodTOTP}})
	})
	if err != nil {
		if errors.Is(err, ErrSetupLinkInvalid) {
			return nil, err
		}
		return nil, fmt.Errorf("admin setup: %w", err)
	}
	return displayCodes(codes), nil
}

func equalBytes(a, b []byte) bool { return string(a) == string(b) }

// BootstrapInput is the first Super Admin's email and the operator's declared attribution (G8-43),
// stored as declared and marked unverified.
type BootstrapInput struct {
	Email             string
	DeclaredOperator  string
	DeclaredReference string
}

// Bootstrap creates the first Super Admin (invited) and its setup link (G8-42, G8-48). It runs as
// sms_admin_bootstrap (db is a pool of that role), which may only insert these records. It is refused
// with ErrAlreadyBootstrapped when any administrator exists; the single-row guard makes two concurrent
// runs produce one success. The record's actor is "bootstrap".
func Bootstrap(ctx context.Context, db *database.DB, in BootstrapInput, now time.Time) (SetupLink, error) {
	email, err := portal.NormalizeEmail(in.Email)
	if err != nil {
		return SetupLink{}, ErrInvalidEmail
	}
	if len(in.DeclaredOperator) > 200 || len(in.DeclaredReference) > 200 {
		return SetupLink{}, fmt.Errorf("admin bootstrap: declared operator and reference are limited to 200 bytes")
	}
	now = now.UTC()
	secret, text, err := newSecret()
	if err != nil {
		return SetupLink{}, err
	}
	link := SetupLink{Token: text, ExpiresAt: now.Add(SetupLinkLifetime)}
	err = db.InTx(ctx, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		exists, err := q.BootstrapAdminExists(ctx)
		if err != nil {
			return fmt.Errorf("check administrators: %w", err)
		}
		if exists {
			return ErrAlreadyBootstrapped
		}
		id, err := q.BootstrapInsertAdmin(ctx, email)
		if err != nil {
			return fmt.Errorf("create administrator: %w", err)
		}
		if err := q.BootstrapInsertGuard(ctx, id); err != nil {
			return fmt.Errorf("bootstrap guard: %w", err)
		}
		if err := q.BootstrapInsertSetupToken(ctx, sqlcgen.BootstrapInsertSetupTokenParams{AdminUserID: id,
			TokenHash: hashBytes(secret), CreatedAt: now, ExpiresAt: link.ExpiresAt}); err != nil {
			return fmt.Errorf("store setup link: %w", err)
		}
		details, err := json.Marshal(Details{NewRole: string(RoleSuperAdmin), NewStatus: statusInvited,
			SetupLinkExpiresAt: &link.ExpiresAt, DeclaredOperator: in.DeclaredOperator,
			DeclaredReference: in.DeclaredReference, Unverified: true})
		if err != nil {
			return err
		}
		return q.BootstrapInsertAuditEvent(ctx, sqlcgen.BootstrapInsertAuditEventParams{
			TargetID: ptr(idString(id.Bytes)), RequestID: optional(audit.SourceFrom(ctx).RequestID), Details: details})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation: a concurrent run won
		return SetupLink{}, ErrAlreadyBootstrapped
	}
	if err != nil {
		if errors.Is(err, ErrAlreadyBootstrapped) {
			return SetupLink{}, err
		}
		return SetupLink{}, fmt.Errorf("admin bootstrap: %w", err)
	}
	return link, nil
}
