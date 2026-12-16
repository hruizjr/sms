-- Platform administration (internal/admin, Phase 4 Group 8). Every table is platform-owned (no tenant
-- data, no row-level security). cmd/admin runs these queries as sms_admin, except the Bootstrap*
-- queries, which `cmd/admin bootstrap` runs as sms_admin_bootstrap with only the privileges they need.

-- ===== Bootstrap (sms_admin_bootstrap) =====

-- name: BootstrapAdminExists :one
-- Whether any administrator record exists (the bootstrap role can read only the id column).
SELECT EXISTS (SELECT id FROM admin_users);

-- name: BootstrapInsertAdmin :one
-- The first Super Admin, invited (status defaults to 'invited').
INSERT INTO admin_users (email, role) VALUES (@email, 'super_admin') RETURNING id;

-- name: BootstrapInsertGuard :exec
-- The single-row guard: a second bootstrap fails on the primary key, whatever the timing (G8-48).
INSERT INTO admin_bootstrap (admin_user_id) VALUES (@admin_user_id);

-- name: BootstrapInsertSetupToken :exec
INSERT INTO admin_setup_tokens (admin_user_id, purpose, token_hash, created_at, expires_at)
VALUES (@admin_user_id, 'bootstrap', @token_hash, @created_at, @expires_at);

-- name: BootstrapInsertAuditEvent :exec
-- The bootstrap record (actor type 'bootstrap'; the trigger refuses anything else from this role).
INSERT INTO platform_admin_audit_events (actor_type, action, outcome, target_type, target_id, request_id, details)
VALUES ('bootstrap', 'admin.bootstrap', 'success', 'admin_user', @target_id, sqlc.narg(request_id), @details);

-- ===== Administrators =====

-- name: GetAdminByEmail :one
SELECT * FROM admin_users WHERE email = @email;

-- name: GetAdminByID :one
SELECT * FROM admin_users WHERE id = @id;

-- name: GetAdminByIDForUpdate :one
SELECT * FROM admin_users WHERE id = @id FOR UPDATE;

-- name: LockActiveSuperAdmins :many
-- Locks every active Super Admin row, so that the last-Super-Admin guard (G8-17) is checked and
-- applied in one transaction: two concurrent demotions or disablements serialize here.
SELECT id, mfa_confirmed_at FROM admin_users
WHERE role = 'super_admin' AND status = 'active'
ORDER BY id
FOR UPDATE;

-- name: CountEnrolledSuperAdmins :one
-- Active Super Admins with a confirmed second factor (the two-Super-Admin mode, G8-49).
SELECT count(*) FROM admin_users WHERE role = 'super_admin' AND status = 'active' AND mfa_confirmed_at IS NOT NULL;

-- name: ListAdmins :many
SELECT id, email, role, status, mfa_confirmed_at, created_at, activated_at, disabled_at, last_sign_in_at
FROM admin_users
ORDER BY email
LIMIT 1000;

-- name: ListUsableSetupLinks :many
-- The newest usable setup link of each administrator that has one.
SELECT admin_user_id, max(expires_at)::timestamptz AS expires_at
FROM admin_setup_tokens
WHERE used_at IS NULL AND revoked_at IS NULL AND expires_at > @now::timestamptz
GROUP BY admin_user_id;

-- name: InsertAdmin :one
INSERT INTO admin_users (email, role, status, created_by_admin_id)
VALUES (@email, @role, 'invited', @created_by_admin_id)
RETURNING id;

-- name: UpdateAdminRole :execrows
UPDATE admin_users SET role = @role, updated_at = @now::timestamptz WHERE id = @id;

-- name: DisableAdmin :execrows
UPDATE admin_users SET status = 'disabled', disabled_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE id = @id AND status <> 'disabled';

-- name: EnableAdmin :execrows
-- An administrator who completed setup becomes active again; one who never did is invited again
-- and needs a new setup link.
UPDATE admin_users
SET status = CASE WHEN password_hash IS NOT NULL AND activated_at IS NOT NULL THEN 'active' ELSE 'invited' END,
    disabled_at = NULL, updated_at = @now::timestamptz
WHERE id = @id AND status = 'disabled';

-- name: ResetAdminMFA :execrows
-- Removes the second factor (G8-32): the administrator must enrol again at the next sign-in.
UPDATE admin_users
SET mfa_secret_ciphertext = NULL, mfa_key_version = NULL, mfa_confirmed_at = NULL, mfa_last_step = NULL,
    updated_at = @now::timestamptz
WHERE id = @id;

-- name: ResetAdminCredentials :execrows
-- Removes the password and the second factor; the administrator is invited again and completes a new
-- setup link (G8-32, G8-41).
UPDATE admin_users
SET status = 'invited', password_hash = NULL,
    mfa_secret_ciphertext = NULL, mfa_key_version = NULL, mfa_confirmed_at = NULL, mfa_last_step = NULL,
    updated_at = @now::timestamptz
WHERE id = @id AND status <> 'disabled';

-- name: SetAdminPendingMFA :execrows
-- Stores a new, unconfirmed TOTP secret (enrolment). A confirmed factor is never replaced here.
UPDATE admin_users
SET mfa_secret_ciphertext = @mfa_secret_ciphertext, mfa_key_version = @mfa_key_version, mfa_last_step = NULL,
    updated_at = @now::timestamptz
WHERE id = @id AND mfa_confirmed_at IS NULL;

-- name: CompleteAdminSetup :execrows
-- Accepting a setup link (G8-41): the password, the confirmed factor and activation, together.
UPDATE admin_users
SET status = 'active', password_hash = @password_hash, mfa_confirmed_at = @now::timestamptz, mfa_last_step = @mfa_last_step::bigint,
    activated_at = COALESCE(activated_at, @now::timestamptz), updated_at = @now::timestamptz
WHERE id = @id AND status = 'invited' AND mfa_secret_ciphertext IS NOT NULL AND mfa_confirmed_at IS NULL;

-- name: ConfirmAdminMFA :execrows
-- Enrolment after an MFA reset, inside a pre-MFA session.
UPDATE admin_users
SET mfa_confirmed_at = @now::timestamptz, mfa_last_step = @mfa_last_step::bigint, updated_at = @now::timestamptz
WHERE id = @id AND status = 'active' AND mfa_secret_ciphertext IS NOT NULL AND mfa_confirmed_at IS NULL;

-- name: AcceptTOTPStep :execrows
-- Replay protection (G8-28): a code is accepted only for a time step later than the last accepted
-- one, in one conditional update, so two concurrent requests with one code produce one success.
UPDATE admin_users SET mfa_last_step = @step::bigint
WHERE id = @id AND mfa_confirmed_at IS NOT NULL AND (mfa_last_step IS NULL OR mfa_last_step < @step);

-- name: SetAdminPassword :execrows
UPDATE admin_users SET password_hash = @password_hash, updated_at = @now::timestamptz WHERE id = @id AND status = 'active';

-- name: RecordAdminSignIn :exec
UPDATE admin_users SET last_sign_in_at = @now::timestamptz WHERE id = @id;

-- name: ListAdminsToRekey :many
-- Administrators whose TOTP secret is encrypted with another key version than the current one.
SELECT id, mfa_secret_ciphertext, mfa_key_version FROM admin_users
WHERE mfa_secret_ciphertext IS NOT NULL AND mfa_key_version <> @current_version
ORDER BY id
LIMIT @page_limit;

-- name: RekeyAdminMFA :execrows
-- Replaces a ciphertext with one under the current key, only if it is still the one that was read.
UPDATE admin_users
SET mfa_secret_ciphertext = @new_ciphertext, mfa_key_version = @new_version
WHERE id = @id AND mfa_key_version = @old_version AND mfa_secret_ciphertext = @old_ciphertext;

-- ===== Recovery codes =====

-- name: RevokeRecoveryCodes :execrows
UPDATE admin_recovery_codes SET revoked_at = @now::timestamptz
WHERE admin_user_id = @admin_user_id AND used_at IS NULL AND revoked_at IS NULL;

-- name: InsertRecoveryCode :exec
INSERT INTO admin_recovery_codes (admin_user_id, code_hash) VALUES (@admin_user_id, @code_hash);

-- name: UseRecoveryCode :execrows
-- Single use: one conditional update (G8-29).
UPDATE admin_recovery_codes SET used_at = @now::timestamptz
WHERE admin_user_id = @admin_user_id AND code_hash = @code_hash AND used_at IS NULL AND revoked_at IS NULL;

-- name: CountUsableRecoveryCodes :one
SELECT count(*) FROM admin_recovery_codes WHERE admin_user_id = @admin_user_id AND used_at IS NULL AND revoked_at IS NULL;

-- ===== Setup links =====

-- name: InsertSetupToken :exec
INSERT INTO admin_setup_tokens (admin_user_id, purpose, token_hash, created_by_admin_id, created_at, expires_at)
VALUES (@admin_user_id, @purpose, @token_hash, @created_by_admin_id, @created_at, @expires_at);

-- name: GetSetupTokenForUpdate :one
SELECT * FROM admin_setup_tokens WHERE token_hash = @token_hash FOR UPDATE;

-- name: UseSetupToken :execrows
UPDATE admin_setup_tokens SET used_at = @now::timestamptz WHERE id = @id AND used_at IS NULL AND revoked_at IS NULL;

-- name: RevokeSetupTokens :execrows
UPDATE admin_setup_tokens SET revoked_at = @now::timestamptz
WHERE admin_user_id = @admin_user_id AND used_at IS NULL AND revoked_at IS NULL;

-- ===== Sessions =====

-- name: InsertAdminSession :one
INSERT INTO admin_sessions (admin_user_id, secret_hash, stage, mfa_method, created_at, last_seen_at, expires_at,
                            source_ip, user_agent)
VALUES (@admin_user_id, @secret_hash, @stage, sqlc.narg(mfa_method), @now::timestamptz, @now::timestamptz, @expires_at,
        sqlc.narg(source_ip), sqlc.narg(user_agent))
RETURNING id;

-- name: GetAdminSession :one
-- A session with its administrator's current role and status: the role is read on every request
-- (G8-39).
SELECT s.id, s.admin_user_id, s.secret_hash, s.stage, s.mfa_method, s.created_at, s.last_seen_at, s.expires_at,
       s.fresh_mfa_until, s.revoked_at,
       a.email, a.role, a.status, a.mfa_confirmed_at
FROM admin_sessions s
JOIN admin_users a ON a.id = s.admin_user_id
WHERE s.id = @id;

-- name: TouchAdminSession :exec
-- Extends the idle timeout at most once a minute (G8-33).
UPDATE admin_sessions SET last_seen_at = @now::timestamptz
WHERE id = @id AND revoked_at IS NULL AND last_seen_at <= @touch_before::timestamptz;

-- name: RevokeAdminSession :execrows
UPDATE admin_sessions SET revoked_at = @now::timestamptz WHERE id = @id AND revoked_at IS NULL;

-- name: RevokeOwnAdminSession :execrows
UPDATE admin_sessions SET revoked_at = @now::timestamptz WHERE id = @id AND admin_user_id = @admin_user_id AND revoked_at IS NULL;

-- name: RevokeAdminSessions :execrows
-- Every session of the administrator, except one when except_id is given (an own password change
-- keeps the current session, G8-39).
UPDATE admin_sessions SET revoked_at = @now::timestamptz
WHERE admin_user_id = @admin_user_id AND revoked_at IS NULL
  AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid);

-- name: OpenFreshMFAWindow :execrows
UPDATE admin_sessions SET fresh_mfa_until = @until::timestamptz
WHERE id = @id AND stage = 'full' AND revoked_at IS NULL;

-- name: ListAdminSessions :many
-- The administrator's sessions that can still be used.
SELECT id, stage, mfa_method, created_at, last_seen_at, expires_at, source_ip, user_agent
FROM admin_sessions
WHERE admin_user_id = @admin_user_id AND revoked_at IS NULL AND expires_at > @now::timestamptz
  AND last_seen_at > @idle_since::timestamptz
ORDER BY created_at DESC
LIMIT 100;

-- ===== Sign-in throttling (G8-47) =====
-- Each Lock* statement creates the row if needed and locks it (an upsert locks the conflicting row),
-- so concurrent attempts on one source or account serialize. cmd/admin locks the rows of an attempt
-- in the order source, account and source, account, then decides and saves them.

-- name: LockSourceThrottle :one
INSERT INTO admin_sign_in_source_throttles AS t (source, window_start_at, failure_count, last_failure_at)
VALUES (@source, @now::timestamptz, 0, @now::timestamptz)
ON CONFLICT (source) DO UPDATE SET failure_count = t.failure_count
RETURNING window_start_at, failure_count, last_failure_at;

-- name: SaveSourceThrottle :exec
UPDATE admin_sign_in_source_throttles
SET window_start_at = @window_start_at, failure_count = @failure_count, last_failure_at = @last_failure_at
WHERE source = @source;

-- name: ClaimSourceRefusalReport :execrows
-- Claims the one platform security event per source and five minutes for throttled attempts on unknown
-- accounts: 1 row for the first caller of the interval, 0 for every later one.
UPDATE admin_sign_in_source_throttles SET refusal_reported_at = @now::timestamptz
WHERE source = @source AND (refusal_reported_at IS NULL OR refusal_reported_at <= @report_before::timestamptz);

-- name: LockAccountSourceThrottle :one
INSERT INTO admin_sign_in_account_source_throttles AS t (account_key, source, failure_count, last_failure_at)
VALUES (@account_key, @source, 0, @now::timestamptz)
ON CONFLICT (account_key, source) DO UPDATE SET failure_count = t.failure_count
RETURNING failure_count, last_failure_at;

-- name: SaveAccountSourceThrottle :exec
UPDATE admin_sign_in_account_source_throttles
SET failure_count = @failure_count, last_failure_at = @last_failure_at
WHERE account_key = @account_key AND source = @source;

-- name: LockAccountThrottle :one
INSERT INTO admin_sign_in_account_throttles AS t (account_key, window_start_at, failure_count, last_attempt_at)
VALUES (@account_key, @now::timestamptz, 0, 'epoch'::timestamptz)
ON CONFLICT (account_key) DO UPDATE SET failure_count = t.failure_count
RETURNING window_start_at, failure_count, last_attempt_at;

-- name: SaveAccountThrottle :exec
UPDATE admin_sign_in_account_throttles
SET window_start_at = @window_start_at, failure_count = @failure_count, last_attempt_at = @last_attempt_at
WHERE account_key = @account_key;

-- name: CountAccountsUnderDelay :one
-- Accounts under the account-wide delay (a metric, G8-47 item 8).
SELECT count(*) FROM admin_sign_in_account_throttles
WHERE failure_count >= @threshold AND window_start_at > @window_since::timestamptz;

-- name: DeleteIdleSourceThrottles :execrows
DELETE FROM admin_sign_in_source_throttles
WHERE source IN (SELECT source FROM admin_sign_in_source_throttles WHERE last_failure_at < @before::timestamptz
                 AND window_start_at < @before::timestamptz
                 ORDER BY last_failure_at LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: DeleteIdleAccountSourceThrottles :execrows
DELETE FROM admin_sign_in_account_source_throttles
WHERE (account_key, source) IN (SELECT account_key, source FROM admin_sign_in_account_source_throttles
                                WHERE last_failure_at < @before::timestamptz
                                ORDER BY last_failure_at LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: DeleteIdleAccountThrottles :execrows
DELETE FROM admin_sign_in_account_throttles
WHERE account_key IN (SELECT account_key FROM admin_sign_in_account_throttles
                      WHERE last_attempt_at < @before::timestamptz AND window_start_at < @before::timestamptz
                      ORDER BY last_attempt_at LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- ===== Platform administration audit (G8-51 to G8-56) =====

-- name: InsertPlatformAdminAuditEvent :execrows
-- PostgreSQL assigns id, seq and occurred_at. An event with a dedup_key that already exists is not
-- written (0 rows); no existing event is changed.
INSERT INTO platform_admin_audit_events (
    actor_type, actor_admin_id, actor_role, actor_session_id, action, outcome, target_type, target_id,
    target_tenant_id, fresh_mfa, reason, request_id, source_ip, user_agent, details, dedup_key
) VALUES (
    @actor_type, sqlc.narg(actor_admin_id), sqlc.narg(actor_role), sqlc.narg(actor_session_id), @action, @outcome,
    sqlc.narg(target_type), sqlc.narg(target_id), sqlc.narg(target_tenant_id), @fresh_mfa, sqlc.narg(reason),
    sqlc.narg(request_id), sqlc.narg(source_ip), sqlc.narg(user_agent), @details, sqlc.narg(dedup_key)
)
ON CONFLICT (dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING;

-- name: InsertPlatformAdminAuditEventReturningID :one
-- The same, for a record another platform record refers to (the initiating record of a sender ID registry
-- operation, pull request 8.5b); never deduplicated.
INSERT INTO platform_admin_audit_events (
    actor_type, actor_admin_id, actor_role, actor_session_id, action, outcome, target_type, target_id,
    target_tenant_id, fresh_mfa, reason, request_id, source_ip, user_agent, details
) VALUES (
    @actor_type, sqlc.narg(actor_admin_id), sqlc.narg(actor_role), sqlc.narg(actor_session_id), @action, @outcome,
    sqlc.narg(target_type), sqlc.narg(target_id), sqlc.narg(target_tenant_id), @fresh_mfa, sqlc.narg(reason),
    sqlc.narg(request_id), sqlc.narg(source_ip), sqlc.narg(user_agent), @details
)
RETURNING id;

-- name: ListPlatformAdminAuditEvents :many
-- Newest first; keyset pagination on (occurred_at, id). Optional filters are NULL when not given.
SELECT e.id, e.seq, e.occurred_at, e.actor_type, e.actor_admin_id, e.actor_role, e.actor_session_id, e.action,
       e.outcome, e.target_type, e.target_id, e.target_tenant_id, e.fresh_mfa, e.reason, e.request_id, e.source_ip,
       e.user_agent, e.details, actor.email AS actor_email
FROM platform_admin_audit_events e
LEFT JOIN admin_users actor ON actor.id = e.actor_admin_id
WHERE (sqlc.narg(actor_admin_id)::uuid IS NULL OR e.actor_admin_id = sqlc.narg(actor_admin_id)::uuid)
  AND (sqlc.narg(action)::text IS NULL OR e.action = sqlc.narg(action)::text)
  AND (sqlc.narg(outcome)::text IS NULL OR e.outcome = sqlc.narg(outcome)::text)
  AND (sqlc.narg(target_tenant_id)::uuid IS NULL OR e.target_tenant_id = sqlc.narg(target_tenant_id)::uuid)
  AND (sqlc.narg(occurred_from)::timestamptz IS NULL OR e.occurred_at >= sqlc.narg(occurred_from)::timestamptz)
  AND (sqlc.narg(occurred_before)::timestamptz IS NULL OR e.occurred_at < sqlc.narg(occurred_before)::timestamptz)
  AND (sqlc.narg(cursor_occurred_at)::timestamptz IS NULL
       OR (e.occurred_at, e.id) < (sqlc.narg(cursor_occurred_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY e.occurred_at DESC, e.id DESC
LIMIT @page_limit;

-- name: ListTenantsForAdmin :many
-- The organization registry for the admin application (tenants:read, Phase 4 Group 8 pull request 8.3):
-- newest first (UUIDv7 IDs), optionally one status and a case-insensitive substring of the display name,
-- keyset-paginated by ID. The registry is platform-owned, not tenant data (DG-6.2).
SELECT id, display_name, status, created_at, updated_at
FROM tenants
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(name_query)::text IS NULL OR strpos(lower(display_name), lower(sqlc.narg(name_query)::text)) > 0)
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC
LIMIT @page_limit;

-- name: ListPlatformSecurityEventsForAdmin :many
-- Platform security events for the admin application (security_events:read, Phase 4 Group 8 pull request 8.4;
-- DG-5.3): a required time range, optional action, outcome and masked source prefix (TD-12: a prefix no
-- narrower than IPv4 /24 or IPv6 /48, checked by the application), newest first, keyset-paginated on
-- (occurred_at, id). The occurred_at index serves the range.
SELECT id, occurred_at, action, outcome, request_id, source_ip, user_agent, details
FROM platform_security_events
WHERE occurred_at >= @occurred_from::timestamptz
  AND occurred_at < @occurred_before::timestamptz
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(outcome)::text IS NULL OR outcome = sqlc.narg(outcome)::text)
  AND (sqlc.narg(source_prefix)::cidr IS NULL OR source_ip <<= sqlc.narg(source_prefix)::cidr)
  AND (sqlc.narg(cursor_occurred_at)::timestamptz IS NULL
       OR (occurred_at, id) < (sqlc.narg(cursor_occurred_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY occurred_at DESC, id DESC
LIMIT @page_limit;

-- name: GetPlatformSecurityEventSourceIP :one
-- One security event's full source address, for an audited reveal (G8-76). No row: no such event.
SELECT source_ip FROM platform_security_events WHERE id = @id;

-- name: GetPlatformAdminAuditEventSourceIP :one
-- One platform audit record's full source address, for an audited reveal (TD-14). No row: no such record.
SELECT source_ip FROM platform_admin_audit_events WHERE id = @id;
