-- Platform administration foundation (Phase 4 Group 8, pull request 8.1; decision log §25): internal
-- administrator accounts with mandatory TOTP MFA, recovery codes, setup links, the one-time bootstrap
-- guard, admin sessions, admin sign-in throttling and the platform administration audit.
--
-- Tables (all platform-owned: none has a tenant_id column, none holds tenant data):
--   admin_users                   internal administrators (G8-11, G8-13, G8-23). Separate from portal
--                                 users. An email address is never reused across records (TD-7):
--                                 a disabled administrator is re-enabled, never re-created, and there
--                                 is no DELETE privilege.
--   admin_recovery_codes          single-use recovery codes, SHA-256 hashes only (G8-29, G8-31).
--   admin_setup_tokens            setup links for the bootstrap, invitations and credential resets:
--                                 256-bit tokens stored as SHA-256 hashes, single-use, revocable,
--                                 valid for 24 hours (G8-41).
--   admin_bootstrap               the bootstrap guard: a table that can hold exactly one row, inserted
--                                 with the first administrator, so a second bootstrap fails on the key
--                                 whatever the timing (G8-48).
--   admin_sessions                server-side admin sessions (G8-33 to G8-36, G8-39): the 256-bit
--                                 secret is stored as a SHA-256 hash; a pre-MFA session (5 minutes)
--                                 reaches only the MFA and enrolment endpoints; the full session is a
--                                 new row (rotation at MFA).
--   admin_sign_in_source_throttles, admin_sign_in_account_source_throttles, admin_sign_in_account_throttles
--                                 admin sign-in throttling (G8-47): per source, per account and source,
--                                 and per account. Accounts are keyed by the SHA-256 of the normalized
--                                 email, for unknown emails as well (uniform responses).
--   platform_admin_audit_events   the platform administration audit (G8-51 to G8-56): append-only;
--                                 PostgreSQL assigns id, seq (the export cursor; not gap-free) and
--                                 occurred_at; target_tenant_id is a platform reference to the affected
--                                 organization, not tenant-owned data (G8-52).
--
-- platform_security_events gains the actions of admin sign-ins for unknown accounts (DG-4.4 item 4):
-- events of known administrators are platform audit records, events for unknown emails are platform
-- security events.
--
-- Roles (G8-19, G8-42, G8-48, G8-53): sms_admin (cmd/admin) and sms_admin_bootstrap (`cmd/admin
-- bootstrap`) receive only the column privileges below; sms_app receives nothing on any admin table
-- and nothing on the platform audit. No role receives UPDATE, DELETE or TRUNCATE on the audit, and the
-- Group 6 change-rejecting trigger rejects them for every role. A SECURITY INVOKER trigger restricts
-- sms_admin_bootstrap to the bootstrap record and refuses bootstrap records from every other role.
--
-- Retention classes (AGENTS.md §10.8; periods are NOT defined, S-4):
--   admin_users, admin_recovery_codes, admin_setup_tokens, admin_bootstrap   account (security credentials)
--   admin_sessions                       operational (personal data: source IP addresses, user agents)
--   admin_sign_in_*_throttles            operational (personal data: source IP prefixes); rows are
--                                        deleted by cmd/admin once they no longer delay anything
--   platform_admin_audit_events          audit; never deleted automatically (G8-56)
--
-- Locks: only new tables, and a CHECK constraint replaced on platform_security_events (added NOT VALID
-- and validated without blocking writers, as in 20261210120000). lock_timeout makes the migration fail
-- instead of queueing.
--
-- Rollback: Down drops the new tables and functions with all their rows and restores the previous
-- platform_security_events actions (local development and tests only; production migrations are
-- forward-only, AGENTS.md §10.1). Down fails if admin events were already recorded as platform security
-- events, which is intended: they are audit records.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE admin_users (
    id                    uuid        NOT NULL DEFAULT uuidv7(),
    -- Normalized (trimmed, lower-case) by the application; unique for ever (TD-7).
    email                 text        NOT NULL,
    role                  text        NOT NULL,
    status                text        NOT NULL DEFAULT 'invited',
    -- Argon2id PHC string (G3-2, G8-39); NULL until the setup link is accepted.
    password_hash         text,
    -- TOTP secret (160 bits) encrypted with AES-256-GCM, the administrator's ID as additional
    -- authenticated data, and the version of the key that encrypted it (G8-27, TD-8). Written at
    -- enrolment; mfa_confirmed_at is set when a valid code confirms it.
    mfa_secret_ciphertext bytea,
    mfa_key_version       integer,
    mfa_confirmed_at      timestamptz,
    -- The last accepted TOTP time step (replay protection, G8-28).
    mfa_last_step         bigint,
    created_by_admin_id   uuid,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    activated_at          timestamptz,
    disabled_at           timestamptz,
    last_sign_in_at       timestamptz,
    CONSTRAINT pk_admin_users PRIMARY KEY (id),
    CONSTRAINT ux_admin_users__email UNIQUE (email),
    CONSTRAINT fk_admin_users__created_by_admin_id FOREIGN KEY (created_by_admin_id) REFERENCES admin_users (id),
    CONSTRAINT ck_admin_users__email CHECK (
        char_length(email) BETWEEN 3 AND 254 AND email = lower(email) AND email ~ '^[^@[:space:][:cntrl:]]+@[^@[:space:][:cntrl:]]+$'
    ),
    CONSTRAINT ck_admin_users__role CHECK (role IN ('super_admin', 'operations', 'finance')),
    CONSTRAINT ck_admin_users__status CHECK (status IN ('invited', 'active', 'disabled')),
    CONSTRAINT ck_admin_users__mfa_secret CHECK ((mfa_secret_ciphertext IS NULL) = (mfa_key_version IS NULL)),
    CONSTRAINT ck_admin_users__mfa_key_version CHECK (mfa_key_version BETWEEN 1 AND 2147483647),
    CONSTRAINT ck_admin_users__mfa_confirmed CHECK (mfa_confirmed_at IS NULL OR mfa_secret_ciphertext IS NOT NULL),
    CONSTRAINT ck_admin_users__mfa_last_step CHECK (mfa_last_step IS NULL OR mfa_last_step >= 0),
    -- Only an administrator with a password and a confirmed second factor can be active (G8-30, G8-41);
    -- an administrator whose MFA was reset stays active and must enrol before any other endpoint.
    CONSTRAINT ck_admin_users__active CHECK (
        status <> 'active' OR (password_hash IS NOT NULL AND activated_at IS NOT NULL)
    ),
    CONSTRAINT ck_admin_users__disabled_at CHECK ((status = 'disabled') = (disabled_at IS NOT NULL))
);
CREATE INDEX ix_admin_users__created_by_admin_id ON admin_users (created_by_admin_id);
-- The last-Super-Admin guard and the two-Super-Admin mode count these (G8-17, G8-49).
CREATE INDEX ix_admin_users__role_status ON admin_users (role, status);

CREATE TABLE admin_recovery_codes (
    id            uuid        NOT NULL DEFAULT uuidv7(),
    admin_user_id uuid        NOT NULL,
    code_hash     bytea       NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    used_at       timestamptz,
    revoked_at    timestamptz,
    CONSTRAINT pk_admin_recovery_codes PRIMARY KEY (id),
    CONSTRAINT ux_admin_recovery_codes__code_hash UNIQUE (code_hash),
    CONSTRAINT fk_admin_recovery_codes__admin_user_id FOREIGN KEY (admin_user_id) REFERENCES admin_users (id),
    CONSTRAINT ck_admin_recovery_codes__code_hash CHECK (octet_length(code_hash) = 32),
    CONSTRAINT ck_admin_recovery_codes__used_or_revoked CHECK (used_at IS NULL OR revoked_at IS NULL)
);
CREATE INDEX ix_admin_recovery_codes__admin_user_id ON admin_recovery_codes (admin_user_id) WHERE used_at IS NULL AND revoked_at IS NULL;

CREATE TABLE admin_setup_tokens (
    id                  uuid        NOT NULL DEFAULT uuidv7(),
    admin_user_id       uuid        NOT NULL,
    purpose             text        NOT NULL,
    token_hash          bytea       NOT NULL,
    created_by_admin_id uuid,
    -- Written by cmd/admin from its clock together with expires_at, so the 24-hour bound is exact.
    created_at          timestamptz NOT NULL DEFAULT now(),
    expires_at          timestamptz NOT NULL,
    used_at             timestamptz,
    revoked_at          timestamptz,
    CONSTRAINT pk_admin_setup_tokens PRIMARY KEY (id),
    CONSTRAINT ux_admin_setup_tokens__token_hash UNIQUE (token_hash),
    CONSTRAINT fk_admin_setup_tokens__admin_user_id FOREIGN KEY (admin_user_id) REFERENCES admin_users (id),
    CONSTRAINT fk_admin_setup_tokens__created_by_admin_id FOREIGN KEY (created_by_admin_id) REFERENCES admin_users (id),
    CONSTRAINT ck_admin_setup_tokens__purpose CHECK (purpose IN ('bootstrap', 'invitation', 'credential_reset')),
    CONSTRAINT ck_admin_setup_tokens__token_hash CHECK (octet_length(token_hash) = 32),
    -- A bootstrap link has no issuing administrator; every other link has one.
    CONSTRAINT ck_admin_setup_tokens__issuer CHECK ((purpose = 'bootstrap') = (created_by_admin_id IS NULL)),
    CONSTRAINT ck_admin_setup_tokens__expires_at CHECK (expires_at > created_at AND expires_at <= created_at + interval '24 hours'),
    CONSTRAINT ck_admin_setup_tokens__used_or_revoked CHECK (used_at IS NULL OR revoked_at IS NULL)
);
CREATE INDEX ix_admin_setup_tokens__admin_user_id ON admin_setup_tokens (admin_user_id);
CREATE INDEX ix_admin_setup_tokens__created_by_admin_id ON admin_setup_tokens (created_by_admin_id);

CREATE TABLE admin_bootstrap (
    is_singleton  boolean     NOT NULL DEFAULT true,
    admin_user_id uuid        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_admin_bootstrap PRIMARY KEY (is_singleton),
    CONSTRAINT fk_admin_bootstrap__admin_user_id FOREIGN KEY (admin_user_id) REFERENCES admin_users (id),
    CONSTRAINT ck_admin_bootstrap__is_singleton CHECK (is_singleton)
);
CREATE INDEX ix_admin_bootstrap__admin_user_id ON admin_bootstrap (admin_user_id);

CREATE TABLE admin_sessions (
    id                 uuid        NOT NULL DEFAULT uuidv7(),
    admin_user_id      uuid        NOT NULL,
    secret_hash        bytea       NOT NULL,
    stage              text        NOT NULL,
    -- How the second factor was completed (full sessions only). A recovery code never opens the
    -- fresh-MFA window (G8-31).
    mfa_method         text,
    -- Written by cmd/admin from its clock, as are the other times of the session.
    created_at         timestamptz NOT NULL DEFAULT now(),
    last_seen_at       timestamptz NOT NULL,
    -- Absolute expiry: 5 minutes for pre-MFA sessions, 8 hours for full sessions (G8-33, G8-34).
    expires_at         timestamptz NOT NULL,
    -- End of the fresh-MFA window bound to this session (G8-34, G8-37).
    fresh_mfa_until    timestamptz,
    revoked_at         timestamptz,
    source_ip          inet,
    user_agent         text,
    CONSTRAINT pk_admin_sessions PRIMARY KEY (id),
    CONSTRAINT fk_admin_sessions__admin_user_id FOREIGN KEY (admin_user_id) REFERENCES admin_users (id),
    CONSTRAINT ck_admin_sessions__secret_hash CHECK (octet_length(secret_hash) = 32),
    CONSTRAINT ck_admin_sessions__stage CHECK (stage IN ('pre_mfa', 'full')),
    CONSTRAINT ck_admin_sessions__mfa_method CHECK (
        (stage = 'pre_mfa' AND mfa_method IS NULL AND fresh_mfa_until IS NULL)
        OR (stage = 'full' AND mfa_method IN ('totp', 'recovery_code'))
    ),
    CONSTRAINT ck_admin_sessions__expires_at CHECK (
        expires_at > created_at AND expires_at <= created_at + CASE stage WHEN 'pre_mfa' THEN interval '5 minutes' ELSE interval '8 hours' END
    ),
    CONSTRAINT ck_admin_sessions__user_agent CHECK (char_length(user_agent) BETWEEN 1 AND 256 AND user_agent !~ '[[:cntrl:]]')
);
CREATE INDEX ix_admin_sessions__admin_user_id ON admin_sessions (admin_user_id) WHERE revoked_at IS NULL;

-- Admin sign-in throttling (G8-47). The delays are computed by cmd/admin from these counters; an
-- attempt is reserved as a failure before any credential is checked and refunded on success.
CREATE TABLE admin_sign_in_source_throttles (
    source          cidr        NOT NULL, -- an IPv4 address (/32) or an IPv6 /64
    window_start_at timestamptz NOT NULL,
    failure_count   integer     NOT NULL,
    last_failure_at timestamptz NOT NULL,
    -- The last time a throttled attempt for an unknown account from this source was recorded as a
    -- platform security event: at most one per source and five minutes, so a flood of refused
    -- attempts cannot multiply audit writes.
    refusal_reported_at timestamptz,
    CONSTRAINT pk_admin_sign_in_source_throttles PRIMARY KEY (source),
    CONSTRAINT ck_admin_sign_in_source_throttles__failure_count CHECK (failure_count >= 0)
);
CREATE INDEX ix_admin_sign_in_source_throttles__last_failure_at ON admin_sign_in_source_throttles (last_failure_at);

CREATE TABLE admin_sign_in_account_source_throttles (
    account_key     bytea       NOT NULL, -- SHA-256 of the normalized email
    source          cidr        NOT NULL,
    failure_count   integer     NOT NULL,
    last_failure_at timestamptz NOT NULL,
    CONSTRAINT pk_admin_sign_in_account_source_throttles PRIMARY KEY (account_key, source),
    CONSTRAINT ck_admin_sign_in_account_source_throttles__account_key CHECK (octet_length(account_key) = 32),
    CONSTRAINT ck_admin_sign_in_account_source_throttles__failure_count CHECK (failure_count >= 0)
);
CREATE INDEX ix_admin_sign_in_account_source_throttles__last_failure_at ON admin_sign_in_account_source_throttles (last_failure_at);

CREATE TABLE admin_sign_in_account_throttles (
    account_key     bytea       NOT NULL,
    window_start_at timestamptz NOT NULL,
    failure_count   integer     NOT NULL,
    last_attempt_at timestamptz NOT NULL,
    CONSTRAINT pk_admin_sign_in_account_throttles PRIMARY KEY (account_key),
    CONSTRAINT ck_admin_sign_in_account_throttles__account_key CHECK (octet_length(account_key) = 32),
    CONSTRAINT ck_admin_sign_in_account_throttles__failure_count CHECK (failure_count >= 0)
);
CREATE INDEX ix_admin_sign_in_account_throttles__last_attempt_at ON admin_sign_in_account_throttles (last_attempt_at);

CREATE TABLE platform_admin_audit_events (
    id               uuid        NOT NULL DEFAULT uuidv7(),
    -- The export cursor (DG-4.5): increases with insertion order, but is not gap-free.
    seq              bigint      GENERATED ALWAYS AS IDENTITY,
    occurred_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_type       text        NOT NULL,
    actor_admin_id   uuid,
    -- The administrator's role at the time of the action.
    actor_role       text,
    actor_session_id uuid,
    action           text        NOT NULL,
    outcome          text        NOT NULL,
    target_type      text,
    target_id        text,
    target_tenant_id uuid,
    fresh_mfa        boolean     NOT NULL DEFAULT false,
    reason           text,
    request_id       text,
    source_ip        inet,
    user_agent       text,
    details          jsonb       NOT NULL DEFAULT '{}'::jsonb,
    dedup_key        text,
    CONSTRAINT pk_platform_admin_audit_events PRIMARY KEY (id),
    CONSTRAINT ux_platform_admin_audit_events__seq UNIQUE (seq),
    CONSTRAINT fk_platform_admin_audit_events__actor_admin_id FOREIGN KEY (actor_admin_id) REFERENCES admin_users (id),
    CONSTRAINT fk_platform_admin_audit_events__actor_session_id FOREIGN KEY (actor_session_id) REFERENCES admin_sessions (id),
    CONSTRAINT fk_platform_admin_audit_events__target_tenant_id FOREIGN KEY (target_tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_platform_admin_audit_events__actor CHECK (
        (actor_type = 'admin' AND actor_admin_id IS NOT NULL AND actor_role IN ('super_admin', 'operations', 'finance'))
        OR (actor_type IN ('bootstrap', 'anonymous', 'system')
            AND actor_admin_id IS NULL AND actor_role IS NULL AND actor_session_id IS NULL)
    ),
    -- The closed list of DG-4.6, extended in the same pull request as each new admin endpoint (G8-56).
    CONSTRAINT ck_platform_admin_audit_events__action CHECK (action IN (
        'admin.bootstrap', 'admin.invite', 'admin.invite_revoke', 'admin.setup_complete',
        'admin.credential_reset', 'admin.disable', 'admin.enable', 'admin.role_change', 'admin.mfa_reset',
        'admin.sessions_revoke',
        'admin.sign_in', 'admin.sign_out', 'admin.mfa_enrol', 'admin.mfa_failure', 'admin.recovery_code_use',
        'admin.recovery_codes_regenerate', 'admin.password_change', 'admin.throttled', 'admin.step_up',
        'platform_audit.list',
        'admin.production_enabled'
    )),
    CONSTRAINT ck_platform_admin_audit_events__outcome CHECK (outcome IN ('success', 'failure', 'denied', 'enforced')),
    CONSTRAINT ck_platform_admin_audit_events__enforced CHECK ((outcome = 'enforced') = (action = 'admin.throttled')),
    CONSTRAINT ck_platform_admin_audit_events__target CHECK (
        (target_type IS NULL AND target_id IS NULL)
        OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request', 'sender_id',
                            'rate_limit_policy', 'quota')
            AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
    ),
    -- Reasons (G8-15, DG-3.5): 10 to 500 characters, no control characters.
    CONSTRAINT ck_platform_admin_audit_events__reason CHECK (
        char_length(reason) BETWEEN 10 AND 500 AND reason !~ '[[:cntrl:]]'
    ),
    -- Every successful fresh-MFA action (G8-37) ran inside the window and has a reason.
    CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
        outcome <> 'success' OR action NOT IN (
            'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
            'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
            'admin.password_change')
        OR (fresh_mfa AND reason IS NOT NULL)
    ),
    CONSTRAINT ck_platform_admin_audit_events__request_id CHECK (request_id ~ '^[A-Za-z0-9._-]{1,128}$'),
    CONSTRAINT ck_platform_admin_audit_events__user_agent CHECK (
        char_length(user_agent) BETWEEN 1 AND 256 AND user_agent !~ '[[:cntrl:]]'
    ),
    CONSTRAINT ck_platform_admin_audit_events__details CHECK (
        jsonb_typeof(details) = 'object' AND octet_length(details::text) <= 4096
    ),
    CONSTRAINT ck_platform_admin_audit_events__dedup_key CHECK (dedup_key ~ '^[a-z0-9_.:-]{1,200}$')
);
-- The audit page lists events newest first, optionally for one administrator (G8-53).
CREATE INDEX ix_platform_admin_audit_events__occurred_at ON platform_admin_audit_events (occurred_at DESC, id DESC);
CREATE INDEX ix_platform_admin_audit_events__actor_admin_id_occurred_at
    ON platform_admin_audit_events (actor_admin_id, occurred_at DESC, id DESC);
CREATE INDEX ix_platform_admin_audit_events__actor_session_id ON platform_admin_audit_events (actor_session_id);
CREATE INDEX ix_platform_admin_audit_events__target_tenant_id_occurred_at
    ON platform_admin_audit_events (target_tenant_id, occurred_at DESC, id DESC);
-- One event per deduplication key (refusals and reads, G8-54, G8-56).
CREATE UNIQUE INDEX ux_platform_admin_audit_events__dedup_key
    ON platform_admin_audit_events (dedup_key) WHERE dedup_key IS NOT NULL;

CREATE TRIGGER platform_admin_audit_events_append_only
    BEFORE UPDATE OR DELETE ON platform_admin_audit_events
    FOR EACH ROW EXECUTE FUNCTION reject_audit_event_change();
CREATE TRIGGER platform_admin_audit_events_no_truncate
    BEFORE TRUNCATE ON platform_admin_audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_event_change();

-- The bootstrap role may record only the bootstrap, and only the bootstrap role may record it (G8-53).
-- SECURITY INVOKER: current_user is the role that inserts the row.
-- +goose StatementBegin
CREATE FUNCTION restrict_bootstrap_audit_event() RETURNS trigger
    LANGUAGE plpgsql
    SECURITY INVOKER
    SET search_path = pg_catalog
AS $$
BEGIN
    IF current_user = 'sms_admin_bootstrap'
       AND NOT (NEW.actor_type = 'bootstrap' AND NEW.action = 'admin.bootstrap') THEN
        RAISE EXCEPTION 'sms_admin_bootstrap may record only the bootstrap'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.actor_type = 'bootstrap' AND current_user <> 'sms_admin_bootstrap' THEN
        RAISE EXCEPTION 'bootstrap records are written only by sms_admin_bootstrap'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER platform_admin_audit_events_bootstrap_only
    BEFORE INSERT ON platform_admin_audit_events
    FOR EACH ROW EXECUTE FUNCTION restrict_bootstrap_audit_event();
GRANT EXECUTE ON FUNCTION restrict_bootstrap_audit_event() TO sms_admin, sms_admin_bootstrap;

-- Admin sign-ins for unknown accounts are platform security events (DG-4.4 item 4).
ALTER TABLE platform_security_events DROP CONSTRAINT ck_platform_security_events__action;
ALTER TABLE platform_security_events ADD CONSTRAINT ck_platform_security_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_in_rate_limited', 'opt_out.platform_add', 'opt_out.platform_remove',
    'admin.sign_in', 'admin.sign_in_throttled'
)) NOT VALID;
ALTER TABLE platform_security_events VALIDATE CONSTRAINT ck_platform_security_events__action;

-- sms_admin (cmd/admin): no DELETE on accounts, codes, links or sessions; no TRUNCATE anywhere.
GRANT SELECT ON admin_users TO sms_admin;
GRANT INSERT (email, role, status, created_by_admin_id) ON admin_users TO sms_admin;
GRANT UPDATE (role, status, password_hash, mfa_secret_ciphertext, mfa_key_version, mfa_confirmed_at, mfa_last_step,
              updated_at, activated_at, disabled_at, last_sign_in_at) ON admin_users TO sms_admin;
GRANT SELECT ON admin_recovery_codes TO sms_admin;
GRANT INSERT (admin_user_id, code_hash) ON admin_recovery_codes TO sms_admin;
GRANT UPDATE (used_at, revoked_at) ON admin_recovery_codes TO sms_admin;
GRANT SELECT ON admin_setup_tokens TO sms_admin;
GRANT INSERT (admin_user_id, purpose, token_hash, created_by_admin_id, created_at, expires_at) ON admin_setup_tokens TO sms_admin;
GRANT UPDATE (used_at, revoked_at) ON admin_setup_tokens TO sms_admin;
GRANT SELECT ON admin_bootstrap TO sms_admin;
GRANT SELECT ON admin_sessions TO sms_admin;
GRANT INSERT (admin_user_id, secret_hash, stage, mfa_method, created_at, last_seen_at, expires_at, fresh_mfa_until,
              source_ip, user_agent) ON admin_sessions TO sms_admin;
GRANT UPDATE (last_seen_at, fresh_mfa_until, revoked_at) ON admin_sessions TO sms_admin;
GRANT SELECT, INSERT, UPDATE, DELETE ON admin_sign_in_source_throttles TO sms_admin;
GRANT SELECT, INSERT, UPDATE, DELETE ON admin_sign_in_account_source_throttles TO sms_admin;
GRANT SELECT, INSERT, UPDATE, DELETE ON admin_sign_in_account_throttles TO sms_admin;
GRANT SELECT ON platform_admin_audit_events TO sms_admin;
GRANT INSERT (actor_type, actor_admin_id, actor_role, actor_session_id, action, outcome, target_type, target_id,
              target_tenant_id, fresh_mfa, reason, request_id, source_ip, user_agent, details, dedup_key)
    ON platform_admin_audit_events TO sms_admin;
GRANT INSERT (action, outcome, request_id, source_ip, user_agent, details) ON platform_security_events TO sms_admin;

-- sms_admin_bootstrap: only what creating the first Super Admin needs (G8-48). It can see that an
-- administrator exists (the id column), but no email address, hash or secret.
GRANT SELECT (id) ON admin_users TO sms_admin_bootstrap;
GRANT INSERT (email, role) ON admin_users TO sms_admin_bootstrap;
GRANT INSERT (admin_user_id, purpose, token_hash, created_at, expires_at) ON admin_setup_tokens TO sms_admin_bootstrap;
GRANT INSERT (admin_user_id) ON admin_bootstrap TO sms_admin_bootstrap;
GRANT INSERT (actor_type, action, outcome, target_type, target_id, request_id, details)
    ON platform_admin_audit_events TO sms_admin_bootstrap;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE platform_security_events DROP CONSTRAINT ck_platform_security_events__action;
ALTER TABLE platform_security_events ADD CONSTRAINT ck_platform_security_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_in_rate_limited', 'opt_out.platform_add', 'opt_out.platform_remove'
));
DROP TABLE platform_admin_audit_events;
DROP FUNCTION restrict_bootstrap_audit_event();
DROP TABLE admin_sign_in_account_throttles;
DROP TABLE admin_sign_in_account_source_throttles;
DROP TABLE admin_sign_in_source_throttles;
DROP TABLE admin_sessions;
DROP TABLE admin_bootstrap;
DROP TABLE admin_setup_tokens;
DROP TABLE admin_recovery_codes;
DROP TABLE admin_users;
