package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
)

// ThrottleRetention is how long an idle throttle row is kept: longer than every throttling window and
// memory (G8-47), so removing it never shortens a delay.
const ThrottleRetention = 2 * time.Hour

// CleanupResult counts the idle throttle rows removed.
type CleanupResult struct {
	Sources, AccountSources, Accounts int64
}

// CleanupThrottles removes idle throttle rows in batches (SKIP LOCKED, so it never waits for a sign-in
// attempt). Sessions, setup links and recovery codes are kept: they are small and their history is
// useful; their retention is S-4.
func (s *Service) CleanupThrottles(ctx context.Context) (CleanupResult, error) {
	before := s.clock().Add(-ThrottleRetention)
	q := sqlcgen.New(s.db.Pool())
	var r CleanupResult
	for _, step := range []struct {
		total *int64
		run   func() (int64, error)
	}{
		{&r.Sources, func() (int64, error) { return q.DeleteIdleSourceThrottles(ctx, before) }},
		{&r.AccountSources, func() (int64, error) { return q.DeleteIdleAccountSourceThrottles(ctx, before) }},
		{&r.Accounts, func() (int64, error) { return q.DeleteIdleAccountThrottles(ctx, before) }},
	} {
		for {
			n, err := step.run()
			if err != nil {
				return r, fmt.Errorf("clean up admin throttles: %w", err)
			}
			*step.total += n
			if n < 1000 {
				break
			}
		}
	}
	return r, nil
}

// AccountsUnderDelay counts administrator accounts under the account-wide delay (a metric and alert
// source, G8-47 item 8).
func (s *Service) AccountsUnderDelay(ctx context.Context) (int64, error) {
	return sqlcgen.New(s.db.Pool()).CountAccountsUnderDelay(ctx, sqlcgen.CountAccountsUnderDelayParams{
		Threshold: AccountWideFailures, WindowSince: s.clock().Add(-AccountWindow)})
}

// Rekey re-encrypts every TOTP secret stored under an older key version with the current key (TD-8,
// `cmd/admin mfa-rekey`). Each row is replaced only if it is unchanged since it was read. It returns
// the number re-encrypted; a secret that no configured key opens stops the run with an error.
func (s *Service) Rekey(ctx context.Context) (int, error) {
	q := sqlcgen.New(s.db.Pool())
	current := s.keys.CurrentVersion()
	done := 0
	for {
		rows, err := q.ListAdminsToRekey(ctx, sqlcgen.ListAdminsToRekeyParams{CurrentVersion: &current, PageLimit: 100})
		if err != nil {
			return done, fmt.Errorf("mfa rekey: list: %w", err)
		}
		if len(rows) == 0 {
			return done, nil
		}
		progress := 0
		for _, r := range rows {
			if r.MfaKeyVersion == nil {
				continue
			}
			secret, err := s.keys.decrypt(r.ID.Bytes, r.MfaSecretCiphertext, *r.MfaKeyVersion)
			if err != nil {
				return done, fmt.Errorf("mfa rekey: administrator %s: %w", idString(r.ID.Bytes), err)
			}
			ct, version, err := s.keys.encrypt(r.ID.Bytes, secret)
			if err != nil {
				return done, fmt.Errorf("mfa rekey: %w", err)
			}
			n, err := q.RekeyAdminMFA(ctx, sqlcgen.RekeyAdminMFAParams{ID: r.ID, NewCiphertext: ct, NewVersion: &version,
				OldVersion: r.MfaKeyVersion, OldCiphertext: r.MfaSecretCiphertext})
			if err != nil {
				return done, fmt.Errorf("mfa rekey: update: %w", err)
			}
			done += int(n)
			progress++
		}
		if progress == 0 {
			return done, nil
		}
	}
}
