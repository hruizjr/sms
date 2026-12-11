-- Organizations, rate limits and quotas in the platform administration (Phase 4 Group 8, pull request 8.3;
-- decision log §25: G8-6, G8-8, G7-5; design DG-4.4, DG-4.6, DG-6.2, DG-10.8).
--
-- No new table. This migration:
--   1. extends the platform audit's closed action list with the organization and limit actions of DG-4.6
--      (tenant.create, tenant.activate, tenant.suspend, tenant.reactivate, rate_limit.update,
--      rate_limit.reset, quota.update) and the audited read tenant_data.read, and its fresh-MFA rule with
--      the actions G8-37 lists (activation, suspension, reactivation, rate-limit and quota changes);
--   2. lets the organization's own audit log record those actions with the actor platform_operator, which
--      has no ID (G8-70: customers never see which administrator acted, G8-55);
--   3. grants sms_admin exactly the access of the DG-6.2 inventory: the registry (read, create with a
--      display name, change the status); one organization's rate-limit policies, active API key metadata
--      (never the secret hash), quotas and day and month counters, always in that organization's
--      transaction-local context (row-level security still applies, G8-19); and INSERT only on the
--      organization's audit log, which it cannot read (DG-6.2: "not accessible in Group 8").
--
-- sms_admin still has no privilege on messages, recipients, receipts, usage records, portal users,
-- sessions or the login directory (DG-6.1 rule 1), and no TRUNCATE anywhere.
--
-- Retention: no new data class. The new audit rows are retention class audit (G8-56).
--
-- Locks: the two CHECK constraints are replaced with NOT VALID and validated without blocking writers, as
-- in 20261210120000. lock_timeout makes the migration fail instead of queueing.
--
-- Rollback: Down revokes the grants and restores the previous constraints (local development and tests
-- only; production migrations are forward-only, AGENTS.md §10.1). It fails if rows with the new actions or
-- the new actor already exist, which is intended: they are audit records.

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
        'rate_limit.update', 'rate_limit.reset', 'quota.update')
    OR (fresh_mfa AND reason IS NOT NULL)
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__step_up;

-- Every organization action of an administrator names the organization it affected (G8-52).
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__organization CHECK (
    action NOT IN ('tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
                   'rate_limit.update', 'rate_limit.reset', 'quota.update', 'tenant_data.read')
    OR outcome <> 'success' OR target_tenant_id IS NOT NULL
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__organization;

ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'opt_out.add', 'opt_out.remove',
    'webhook_endpoint.create', 'webhook_endpoint.update', 'webhook_endpoint.delete', 'webhook_endpoint.rotate_secret',
    'billing.rate_set', 'billing.top_up', 'billing.adjust',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate'
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;

ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__actor;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__actor CHECK (
    (actor_type IN ('portal_user', 'api_key') AND actor_id IS NOT NULL)
    OR (actor_type IN ('anonymous', 'system', 'platform_operator') AND actor_id IS NULL)
) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__actor;

-- The organization registry (DG-6.2): read, create with a display name, change the status.
GRANT SELECT ON tenants TO sms_admin;
GRANT INSERT (display_name) ON tenants TO sms_admin;
GRANT UPDATE (status, updated_at) ON tenants TO sms_admin;

-- One organization's rate-limit policies, in its context (rate_limits:*). Reset deletes the override row.
GRANT SELECT, DELETE ON organization_rate_limits TO sms_admin;
GRANT INSERT (tenant_id, operation, requests_per_second, capacity) ON organization_rate_limits TO sms_admin;
GRANT UPDATE (requests_per_second, capacity, updated_at) ON organization_rate_limits TO sms_admin;
GRANT SELECT, DELETE ON api_key_rate_limits TO sms_admin;
GRANT INSERT (tenant_id, api_key_id, operation, requests_per_second, capacity) ON api_key_rate_limits TO sms_admin;
GRANT UPDATE (requests_per_second, capacity, updated_at) ON api_key_rate_limits TO sms_admin;
-- API key metadata only: never secret_hash.
GRANT SELECT (id, tenant_id, label, scopes, created_at, revoked_at, last_used_at) ON api_keys TO sms_admin;

-- One organization's quotas and its day and month counters, in its context (quotas:*). No access to the
-- individual usage records.
GRANT SELECT ON usage_quotas TO sms_admin;
GRANT INSERT (tenant_id, daily_messages, monthly_messages, daily_segments, monthly_segments) ON usage_quotas TO sms_admin;
GRANT UPDATE (daily_messages, monthly_messages, daily_segments, monthly_segments, updated_at) ON usage_quotas TO sms_admin;
GRANT SELECT ON usage_counters TO sms_admin;

-- The organization's audit log: insert only, in the organization's context. sms_admin cannot read it.
GRANT INSERT (tenant_id, action, outcome, actor_type, actor_id, target_type, target_id,
              request_id, source_ip, user_agent, details, dedup_key) ON security_audit_events TO sms_admin;

-- +goose Down
SET LOCAL lock_timeout = '5s';
REVOKE ALL ON security_audit_events FROM sms_admin;
REVOKE ALL ON usage_counters FROM sms_admin;
REVOKE ALL ON usage_quotas FROM sms_admin;
REVOKE ALL ON api_keys FROM sms_admin;
REVOKE ALL ON api_key_rate_limits FROM sms_admin;
REVOKE ALL ON organization_rate_limits FROM sms_admin;
REVOKE ALL ON tenants FROM sms_admin;

ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__actor;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__actor CHECK (
    (actor_type IN ('portal_user', 'api_key') AND actor_id IS NOT NULL)
    OR (actor_type IN ('anonymous', 'system') AND actor_id IS NULL)
);
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'opt_out.add', 'opt_out.remove',
    'webhook_endpoint.create', 'webhook_endpoint.update', 'webhook_endpoint.delete', 'webhook_endpoint.rotate_secret',
    'billing.rate_set', 'billing.top_up', 'billing.adjust'
));

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__organization;
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change')
    OR (fresh_mfa AND reason IS NOT NULL)
);
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__action;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__action CHECK (action IN (
    'admin.bootstrap', 'admin.invite', 'admin.invite_revoke', 'admin.setup_complete',
    'admin.credential_reset', 'admin.disable', 'admin.enable', 'admin.role_change', 'admin.mfa_reset',
    'admin.sessions_revoke',
    'admin.sign_in', 'admin.sign_out', 'admin.mfa_enrol', 'admin.mfa_failure', 'admin.recovery_code_use',
    'admin.recovery_codes_regenerate', 'admin.password_change', 'admin.throttled', 'admin.step_up',
    'platform_audit.list',
    'admin.production_enabled'
));
