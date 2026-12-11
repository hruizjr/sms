-- Platform security events and source-address reveals in the platform administration (Phase 4 Group 8,
-- pull request 8.4; decision log §25: G8-9, G8-12, G8-57, G8-76, G8-82; design DG-5, closure specification
-- §5 TD-11 to TD-14).
--
-- No new table. This migration:
--   1. extends the platform audit's closed action list with the audited read of security events
--      (security_events.list, DG-5.3) and the two reveals of a full source address
--      (security_events.reveal_source_ip, G8-76, TD-11; platform_audit.reveal_source_ip, TD-14), and its
--      fresh-MFA rule with the two reveals: a successful reveal ran inside the fresh-MFA window and has its
--      justification in the reason column (G8-76);
--   2. adds the reveal targets platform_security_event and platform_audit_event (the record whose address
--      was revealed);
--   3. grants sms_admin SELECT on platform_security_events (DG-5.4). sms_app stays insert-only, so the
--      client API and the client portal still cannot read them (G6-1).
--
-- Source addresses stay stored in full; the admin API masks them (IPv4 /24, IPv6 /48) unless one record's
-- address is revealed (G8-76).
--
-- Retention: no new data class. The new audit rows are retention class audit (G8-56).
--
-- Locks: the three CHECK constraints are replaced with NOT VALID and validated without blocking writers, as
-- in 20261212090000. lock_timeout makes the migration fail instead of queueing.
--
-- Rollback: Down revokes the grant and restores the previous constraints (local development and tests only;
-- production migrations are forward-only, AGENTS.md §10.1). It fails if rows with the new actions or targets
-- already exist, which is intended: they are audit records.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__action;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__action CHECK (action IN (
    'admin.bootstrap', 'admin.invite', 'admin.invite_revoke', 'admin.setup_complete',
    'admin.credential_reset', 'admin.disable', 'admin.enable', 'admin.role_change', 'admin.mfa_reset',
    'admin.sessions_revoke',
    'admin.sign_in', 'admin.sign_out', 'admin.mfa_enrol', 'admin.mfa_failure', 'admin.recovery_code_use',
    'admin.recovery_codes_regenerate', 'admin.password_change', 'admin.throttled', 'admin.step_up',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'platform_audit.list', 'tenant_data.read',
    'security_events.list', 'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
    'admin.production_enabled'
)) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__action;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change',
        'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
        'rate_limit.update', 'rate_limit.reset', 'quota.update',
        'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip')
    OR (fresh_mfa AND reason IS NOT NULL)
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__step_up;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__target;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request', 'sender_id',
                        'rate_limit_policy', 'quota', 'platform_security_event', 'platform_audit_event')
        AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__target;

-- DG-5.4: read access for the security events pages. sms_admin already inserts admin.* events (8.1).
GRANT SELECT ON platform_security_events TO sms_admin;

-- +goose Down
SET LOCAL lock_timeout = '5s';

REVOKE SELECT ON platform_security_events FROM sms_admin;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__target;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request', 'sender_id',
                        'rate_limit_policy', 'quota')
        AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
);

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change',
        'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
        'rate_limit.update', 'rate_limit.reset', 'quota.update')
    OR (fresh_mfa AND reason IS NOT NULL)
);

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__action;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__action CHECK (action IN (
    'admin.bootstrap', 'admin.invite', 'admin.invite_revoke', 'admin.setup_complete',
    'admin.credential_reset', 'admin.disable', 'admin.enable', 'admin.role_change', 'admin.mfa_reset',
    'admin.sessions_revoke',
    'admin.sign_in', 'admin.sign_out', 'admin.mfa_enrol', 'admin.mfa_failure', 'admin.recovery_code_use',
    'admin.recovery_codes_regenerate', 'admin.password_change', 'admin.throttled', 'admin.step_up',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'platform_audit.list', 'tenant_data.read',
    'admin.production_enabled'
));
