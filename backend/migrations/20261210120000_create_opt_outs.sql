-- Opt-out lists (Phase 4 Group 11, decision log §29): numbers that must not receive messages.
--
-- Two lists are checked for every outbound message (D-024, MVP-14):
--   platform_opt_outs  the platform-wide list. It belongs to no organization: it has no tenant_id, is maintained
--                      only with the local administration tool (smsctl) until the admin application exists, and
--                      no portal or API endpoint reads or lists it.
--   opt_outs           each organization's own list (tenant-owned, forced row-level security). Owners and senders
--                      add numbers in the portal, API keys with messages:send through POST /v1/opt-outs; only
--                      owners remove them (G11-3, G11-4).
--
-- A number is checked when a message or blast is accepted and again just before each hand-off to the provider
-- (G11-1). Every change of either list is recorded in the security audit log, in the same transaction.
--
-- Blasts (G11-2): entries on an opt-out list at acceptance are skipped. They are stored as recipients after the
-- blast's other recipients (positions recipient_count + 1 onwards) with opted_out = true and never get a message,
-- so blast expansion, which creates messages for positions 1 to recipient_count only, is unchanged.
--
-- Changes to existing tables:
--   blasts                    new column opted_out_count; the entry limit (G10-3) now counts skipped entries too.
--   blast_recipients          new column opted_out.
--   security_audit_events     new actions opt_out.add and opt_out.remove; new actor type api_key (an API key that
--                             added numbers).
--   platform_security_events  new actions opt_out.platform_add and opt_out.platform_remove.
--
-- Retention classes (AGENTS.md §10.8; periods NOT defined, they depend on the consent obligations, D-122):
--   platform_opt_outs, opt_outs  opt-out records (phone numbers: personal data)
--
-- Locks (AGENTS.md §10.1): replacing check constraints of the audit tables and blasts takes brief exclusive
-- locks; lock_timeout makes the migration fail instead of queueing behind a long transaction. New constraints
-- are added NOT VALID and validated separately (existing rows satisfy them).
--
-- Rollback: Down removes the lists, the new columns and the skipped blast entries, and keeps the audit events
-- and the audit tables' wider checks (local development and tests only; production migrations are forward-only,
-- AGENTS.md §10.1).

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE platform_opt_outs (
    phone_number text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_platform_opt_outs PRIMARY KEY (phone_number),
    CONSTRAINT ck_platform_opt_outs__phone_number CHECK (phone_number ~ '^\+[1-9][0-9]{6,14}$')
);

CREATE TABLE opt_outs (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id      uuid        NOT NULL,
    phone_number   text        NOT NULL,
    -- Who added the number: a portal user or an API key.
    channel        text        NOT NULL,
    portal_user_id uuid,
    api_key_id     uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_opt_outs PRIMARY KEY (id),
    CONSTRAINT ux_opt_outs__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT ux_opt_outs__tenant_id_phone_number UNIQUE (tenant_id, phone_number),
    CONSTRAINT fk_opt_outs__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_opt_outs__portal_user FOREIGN KEY (tenant_id, portal_user_id) REFERENCES portal_users (tenant_id, id),
    CONSTRAINT fk_opt_outs__api_key FOREIGN KEY (tenant_id, api_key_id) REFERENCES api_keys (tenant_id, id),
    CONSTRAINT ck_opt_outs__phone_number CHECK (phone_number ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT ck_opt_outs__channel CHECK (
        (channel = 'api' AND api_key_id IS NOT NULL AND portal_user_id IS NULL)
        OR (channel = 'portal' AND portal_user_id IS NOT NULL AND api_key_id IS NULL)
    )
);

-- The list in the portal and the API: newest first, keyset pagination.
CREATE INDEX ix_opt_outs__tenant_id_created_at_id ON opt_outs (tenant_id, created_at DESC, id DESC);
CREATE INDEX ix_opt_outs__portal_user ON opt_outs (tenant_id, portal_user_id) WHERE portal_user_id IS NOT NULL;
CREATE INDEX ix_opt_outs__api_key ON opt_outs (tenant_id, api_key_id) WHERE api_key_id IS NOT NULL;

ALTER TABLE opt_outs ENABLE ROW LEVEL SECURITY;
ALTER TABLE opt_outs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON opt_outs
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Blasts: skipped entries (G11-2).
ALTER TABLE blasts ADD COLUMN opted_out_count integer NOT NULL DEFAULT 0;
ALTER TABLE blasts DROP CONSTRAINT ck_blasts__counts;
ALTER TABLE blasts ADD CONSTRAINT ck_blasts__counts CHECK (
    recipient_count >= 1 AND duplicate_count >= 0 AND opted_out_count >= 0
    AND recipient_count + duplicate_count + opted_out_count <= 100000
) NOT VALID;
ALTER TABLE blasts VALIDATE CONSTRAINT ck_blasts__counts;

ALTER TABLE blast_recipients ADD COLUMN opted_out boolean NOT NULL DEFAULT false;
ALTER TABLE blast_recipients ADD CONSTRAINT ck_blast_recipients__opted_out CHECK (NOT opted_out OR message_id IS NULL) NOT VALID;
ALTER TABLE blast_recipients VALIDATE CONSTRAINT ck_blast_recipients__opted_out;

-- Audit (G11-5).
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'opt_out.add', 'opt_out.remove'
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__actor;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__actor CHECK (
    (actor_type IN ('portal_user', 'api_key') AND actor_id IS NOT NULL)
    OR (actor_type IN ('anonymous', 'system') AND actor_id IS NULL)
) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__actor;

ALTER TABLE platform_security_events DROP CONSTRAINT ck_platform_security_events__action;
ALTER TABLE platform_security_events ADD CONSTRAINT ck_platform_security_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_in_rate_limited', 'opt_out.platform_add', 'opt_out.platform_remove'
)) NOT VALID;
ALTER TABLE platform_security_events VALIDATE CONSTRAINT ck_platform_security_events__action;

-- The application role (the API, the dispatcher and smsctl) reads both lists; it adds and removes entries. It
-- cannot choose an entry's ID or time.
GRANT SELECT, DELETE ON platform_opt_outs TO sms_app;
GRANT INSERT (phone_number) ON platform_opt_outs TO sms_app;
GRANT SELECT, DELETE ON opt_outs TO sms_app;
GRANT INSERT (tenant_id, phone_number, channel, portal_user_id, api_key_id) ON opt_outs TO sms_app;
GRANT INSERT (opted_out_count) ON blasts TO sms_app;
GRANT INSERT (opted_out) ON blast_recipients TO sms_app;

-- +goose Down
SET LOCAL lock_timeout = '5s';

REVOKE INSERT (opted_out_count) ON blasts FROM sms_app;
REVOKE INSERT (opted_out) ON blast_recipients FROM sms_app;

-- The audit tables keep their wider checks: audit records are never deleted (AGENTS.md §10.9), so opt-out
-- events recorded before the rollback stay, and the next Up replaces the checks again.

-- Blasts keep their skipped entries' recipients only while the column exists; they are removed with it.
ALTER TABLE blast_recipients NO FORCE ROW LEVEL SECURITY;
DELETE FROM blast_recipients WHERE opted_out;
ALTER TABLE blast_recipients FORCE ROW LEVEL SECURITY;
ALTER TABLE blast_recipients DROP CONSTRAINT ck_blast_recipients__opted_out;
ALTER TABLE blast_recipients DROP COLUMN opted_out;
ALTER TABLE blasts DROP CONSTRAINT ck_blasts__counts;
ALTER TABLE blasts ADD CONSTRAINT ck_blasts__counts CHECK (
    recipient_count >= 1 AND duplicate_count >= 0 AND recipient_count + duplicate_count <= 100000
);
ALTER TABLE blasts DROP COLUMN opted_out_count;

DROP TABLE opt_outs;
DROP TABLE platform_opt_outs;
