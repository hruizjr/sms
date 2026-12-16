-- Sender ID sharing authorizations (Phase 4 Group 8, pull request 8.5b; decision log §25: G8-69, G8-79, G8-82, G8-88;
-- closure specification §1.1 and §5 TD-3, TD-17; design DG-10.7).
--
-- The registry tables of the sharing authorizations, their terms, members, registry operations and steps were
-- created by 20261214090000 (pull request 8.5a); this migration only adds what their use needs:
--
--   sender_id_registry_operations.customer_reason and provisioning_reference: the inputs an operation's steps
--   apply in each organization's transaction (a revocation's reason for the customer when an authorization ends;
--   M360's provisioning reference when a member's pending request is approved under a new authorization, R7).
--   Both are written once with the operation.
--
--   sender_ids.is_shared: whether the organization holds the sender ID under a sharing authorization, shown to
--   customers as "Shared (authorized)" (TD-17). A display column only: the dispatcher and acceptance keep reading
--   status and authorized_until, and the registry stays the authority (P1, P2).
--
--   sender_id_lifecycle_events: the events shared (the organization's holder was linked to an authorization or to
--   renewed terms) and unshared (it became the only, exclusive holder when the authorization ended), and the
--   actor system with source sharing (the expiry sweep and the reinstatement after a renewal, TD-3).
--
--   the audit lists: the organization's log gains sender_id.share and sender_id.unshare; the platform audit gains
--   sender_id_sharing.record, .renew, .end and .abandon (Super Admin, fresh MFA and a reason, TD-3; an abandonment
--   may also be the system's, when a step can no longer succeed) and sender_id_sharing.expire (the system's sweep),
--   with the target sender_id_sharing_authorization.
--
-- Retention: audit (G8-56), as the rest of the registry. Personal data: none added (customer notes and reasons are
-- written by administrators for customers).
--
-- Locks: sender_ids, the operations table and the audit tables are changed with columns without a rewrite and
-- NOT VALID constraints validated in the same transaction; lock_timeout makes the migration fail instead of
-- queueing behind a long transaction.
--
-- Rollback: Down restores the previous lists, grants and columns (local development and tests only; production
-- migrations are forward-only, AGENTS.md §10.1). It fails if rows with the new values exist, which is intended.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE sender_id_registry_operations
    ADD COLUMN customer_reason        text,
    ADD COLUMN provisioning_reference text;
ALTER TABLE sender_id_registry_operations
    ADD CONSTRAINT ck_sender_id_registry_operations__customer_reason CHECK (
        customer_reason IS NULL OR (char_length(customer_reason) BETWEEN 10 AND 500 AND customer_reason !~ '[[:cntrl:]]')),
    ADD CONSTRAINT ck_sender_id_registry_operations__provisioning_reference CHECK (
        provisioning_reference IS NULL
        OR (char_length(provisioning_reference) BETWEEN 1 AND 128 AND provisioning_reference !~ '[[:cntrl:]]'));
GRANT INSERT (customer_reason, provisioning_reference) ON sender_id_registry_operations TO sms_admin;

ALTER TABLE sender_ids ADD COLUMN is_shared boolean NOT NULL DEFAULT false;
-- A revoked sender ID is never shown as shared.
ALTER TABLE sender_ids ADD CONSTRAINT ck_sender_ids__is_shared CHECK (NOT (is_shared AND status = 'revoked')) NOT VALID;
ALTER TABLE sender_ids VALIDATE CONSTRAINT ck_sender_ids__is_shared;
GRANT INSERT (is_shared), UPDATE (is_shared) ON sender_ids TO sms_admin;

ALTER TABLE sender_id_lifecycle_events DROP CONSTRAINT ck_sender_id_lifecycle_events__event;
ALTER TABLE sender_id_lifecycle_events ADD CONSTRAINT ck_sender_id_lifecycle_events__event CHECK (event IN (
    'requested', 'request_withdrawn', 'approved', 'rejected', 'suspended', 'reinstated', 'revoked',
    'shared', 'unshared')) NOT VALID;
ALTER TABLE sender_id_lifecycle_events VALIDATE CONSTRAINT ck_sender_id_lifecycle_events__event;
ALTER TABLE sender_id_lifecycle_events DROP CONSTRAINT ck_sender_id_lifecycle_events__actor;
ALTER TABLE sender_id_lifecycle_events ADD CONSTRAINT ck_sender_id_lifecycle_events__actor CHECK (
       (actor_type = 'portal_user' AND actor_id IS NOT NULL AND source = 'portal')
    OR (actor_type = 'platform_operator' AND actor_id IS NULL AND source = 'admin')
    OR (actor_type = 'system' AND actor_id IS NULL AND source IN ('fixture', 'sharing'))) NOT VALID;
ALTER TABLE sender_id_lifecycle_events VALIDATE CONSTRAINT ck_sender_id_lifecycle_events__actor;
-- The system's sharing actions are status changes of an existing holder only: suspension at expiry and
-- reinstatement after a renewal.
ALTER TABLE sender_id_lifecycle_events ADD CONSTRAINT ck_sender_id_lifecycle_events__sharing_system CHECK (
    source <> 'sharing' OR event IN ('suspended', 'reinstated')) NOT VALID;
ALTER TABLE sender_id_lifecycle_events VALIDATE CONSTRAINT ck_sender_id_lifecycle_events__sharing_system;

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
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'sender_id.request', 'sender_id.request_withdraw', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke', 'sender_id.finalize',
    'sender_id.share', 'sender_id.unshare'
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;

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
    'sender_id_requests.list', 'sender_id.approve', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke',
    'sender_id_sharing.record', 'sender_id_sharing.renew', 'sender_id_sharing.end', 'sender_id_sharing.abandon',
    'sender_id_sharing.expire',
    'admin.production_enabled'
)) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__action;

-- An administrator's sharing action needs fresh MFA and a reason (TD-3). The system's abandonment of an operation
-- whose step can no longer succeed and its expiry sweep have neither.
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change',
        'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
        'rate_limit.update', 'rate_limit.reset', 'quota.update',
        'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
        'sender_id.approve', 'sender_id.reject', 'sender_id.suspend', 'sender_id.reinstate', 'sender_id.revoke',
        'sender_id_sharing.record', 'sender_id_sharing.renew', 'sender_id_sharing.end', 'sender_id_sharing.abandon')
    OR (fresh_mfa AND reason IS NOT NULL)
    OR (actor_type = 'system' AND action = 'sender_id_sharing.abandon')
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__step_up;

-- Only the system sweeps expired authorizations; only Super Admins or the system act on sharing (TD-3).
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__sharing_actor CHECK (
    outcome <> 'success'
    OR action NOT IN ('sender_id_sharing.record', 'sender_id_sharing.renew', 'sender_id_sharing.end',
                      'sender_id_sharing.abandon', 'sender_id_sharing.expire')
    OR (action = 'sender_id_sharing.expire' AND actor_type = 'system')
    OR (action <> 'sender_id_sharing.expire' AND actor_type = 'admin' AND actor_role = 'super_admin')
    OR (action = 'sender_id_sharing.abandon' AND actor_type = 'system')
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__sharing_actor;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__target;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request',
                        'rate_limit_policy', 'quota', 'platform_security_event', 'platform_audit_event',
                        'sender_id_sharing_authorization')
        AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
    OR (target_type = 'sender_id' AND char_length(target_id) BETWEEN 1 AND 32 AND target_id !~ '[[:cntrl:]]')
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__target;

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__target;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request',
                        'rate_limit_policy', 'quota', 'platform_security_event', 'platform_audit_event')
        AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
    OR (target_type = 'sender_id' AND char_length(target_id) BETWEEN 1 AND 32 AND target_id !~ '[[:cntrl:]]')
);
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__sharing_actor;
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change',
        'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
        'rate_limit.update', 'rate_limit.reset', 'quota.update',
        'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
        'sender_id.approve', 'sender_id.reject', 'sender_id.suspend', 'sender_id.reinstate', 'sender_id.revoke')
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
    'security_events.list', 'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
    'sender_id_requests.list', 'sender_id.approve', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke',
    'admin.production_enabled'
));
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
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'sender_id.request', 'sender_id.request_withdraw', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke', 'sender_id.finalize'
));
ALTER TABLE sender_id_lifecycle_events DROP CONSTRAINT ck_sender_id_lifecycle_events__sharing_system;
ALTER TABLE sender_id_lifecycle_events DROP CONSTRAINT ck_sender_id_lifecycle_events__actor;
ALTER TABLE sender_id_lifecycle_events ADD CONSTRAINT ck_sender_id_lifecycle_events__actor CHECK (
       (actor_type = 'portal_user' AND actor_id IS NOT NULL AND source = 'portal')
    OR (actor_type = 'platform_operator' AND actor_id IS NULL AND source = 'admin')
    OR (actor_type = 'system' AND actor_id IS NULL AND source = 'fixture'));
ALTER TABLE sender_id_lifecycle_events DROP CONSTRAINT ck_sender_id_lifecycle_events__event;
ALTER TABLE sender_id_lifecycle_events ADD CONSTRAINT ck_sender_id_lifecycle_events__event CHECK (event IN (
    'requested', 'request_withdrawn', 'approved', 'rejected', 'suspended', 'reinstated', 'revoked'));

REVOKE INSERT (is_shared), UPDATE (is_shared) ON sender_ids FROM sms_admin;
ALTER TABLE sender_ids DROP CONSTRAINT ck_sender_ids__is_shared;
ALTER TABLE sender_ids DROP COLUMN is_shared;

REVOKE INSERT (customer_reason, provisioning_reference) ON sender_id_registry_operations FROM sms_admin;
ALTER TABLE sender_id_registry_operations
    DROP CONSTRAINT ck_sender_id_registry_operations__provisioning_reference,
    DROP CONSTRAINT ck_sender_id_registry_operations__customer_reason,
    DROP COLUMN provisioning_reference,
    DROP COLUMN customer_reason;
