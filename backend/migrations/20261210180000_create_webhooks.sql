-- Status callbacks (webhooks) (Phase 4 Group 12, decision log §30).
--
-- Tables (all tenant-owned, forced row-level security with the standard tenant policy, RLS-2):
--   webhook_endpoints   an organization's callback endpoints (at most 5, enforced by the application under an
--                       advisory lock). Owners manage them in the portal (G12-1, G12-4). The signing secret is
--                       stored encrypted (AES-256-GCM under WEBHOOK_SECRET_KEY, G12-7): it must be readable to sign
--                       callbacks, so it cannot be hashed like an API key.
--   webhook_events      one row per event: a change of a message's customer-visible status (recorded in the same
--                       transaction as the change, transactional outbox, G12-2) or a test event. Its id is the
--                       event ID that receivers use to deduplicate (webhook-id, G12-5).
--   webhook_deliveries  one row per event and endpoint: the delivery state, attempts and last outcome (the delivery
--                       log, G12-4). Deleted with their endpoint.
--
-- Changes to existing tables:
--   security_audit_events  new actions webhook_endpoint.create, .update, .delete and .rotate_secret and the new
--                          target type webhook_endpoint (G12-9).
--
-- Retention classes (AGENTS.md §10.8; periods NOT defined, nothing expires yet, G12-10):
--   webhook_endpoints                    account configuration
--   webhook_events, webhook_deliveries   message metadata
--
-- Locks (AGENTS.md §10.1): replacing the audit action and target checks takes a brief exclusive lock; lock_timeout
-- makes the migration fail instead of queueing behind a long transaction. The new checks are added NOT VALID and
-- validated separately (existing rows satisfy them).
--
-- Rollback: Down removes the three tables and keeps the audit events and the audit table's wider checks (local
-- development and tests only; production migrations are forward-only, AGENTS.md §10.1).

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE webhook_endpoints (
    id                uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id         uuid        NOT NULL,
    url               text        NOT NULL,
    description       text,
    is_enabled        boolean     NOT NULL DEFAULT true,
    -- AES-256-GCM: a version byte, the nonce and the sealed secret (internal/webhook).
    secret_ciphertext bytea       NOT NULL,
    created_by        uuid        NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    secret_rotated_at timestamptz,
    CONSTRAINT pk_webhook_endpoints PRIMARY KEY (id),
    CONSTRAINT ux_webhook_endpoints__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT fk_webhook_endpoints__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_webhook_endpoints__created_by FOREIGN KEY (tenant_id, created_by) REFERENCES portal_users (tenant_id, id),
    CONSTRAINT ck_webhook_endpoints__url CHECK (char_length(url) BETWEEN 1 AND 2048 AND url ~ '^https?://' AND url !~ '[[:cntrl:][:space:]]'),
    CONSTRAINT ck_webhook_endpoints__description CHECK (char_length(description) BETWEEN 1 AND 100 AND description !~ '[[:cntrl:]]'),
    CONSTRAINT ck_webhook_endpoints__secret_ciphertext CHECK (octet_length(secret_ciphertext) BETWEEN 29 AND 256)
);
CREATE INDEX ix_webhook_endpoints__created_by ON webhook_endpoints (tenant_id, created_by);

CREATE TABLE webhook_events (
    id                uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id         uuid        NOT NULL,
    event_type        text        NOT NULL,
    -- message.status_changed: the message and its customer-visible status after the change.
    message_id        uuid,
    status            text,
    status_reason     text,
    status_updated_at timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_webhook_events PRIMARY KEY (id),
    CONSTRAINT ux_webhook_events__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT fk_webhook_events__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_webhook_events__message FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id),
    CONSTRAINT ck_webhook_events__event_type CHECK (
        (event_type = 'message.status_changed' AND message_id IS NOT NULL AND status IS NOT NULL AND status_updated_at IS NOT NULL)
        OR (event_type = 'webhook.test' AND message_id IS NULL AND status IS NULL AND status_reason IS NULL AND status_updated_at IS NULL)
    ),
    -- The customer-visible statuses that follow acceptance (G12-2).
    CONSTRAINT ck_webhook_events__status CHECK (status IN (
        'provider_accepted', 'submission_uncertain', 'delivered', 'undelivered', 'unknown', 'rejected', 'failed'
    ))
);
CREATE INDEX ix_webhook_events__message ON webhook_events (tenant_id, message_id) WHERE message_id IS NOT NULL;

CREATE TABLE webhook_deliveries (
    id                   uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id            uuid        NOT NULL,
    event_id             uuid        NOT NULL,
    endpoint_id          uuid        NOT NULL,
    state                text        NOT NULL DEFAULT 'pending',
    attempt_count        integer     NOT NULL DEFAULT 0,
    -- While pending: when the next attempt is due. A claimed delivery's time is moved past its lease.
    next_attempt_at      timestamptz NOT NULL DEFAULT now(),
    last_attempt_at      timestamptz,
    last_response_status integer,
    last_error           text,
    completed_at         timestamptz,
    -- Retries stop here: 24 hours after the event was recorded (G12-3).
    expires_at           timestamptz NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_webhook_deliveries PRIMARY KEY (id),
    CONSTRAINT ux_webhook_deliveries__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT ux_webhook_deliveries__event_endpoint UNIQUE (tenant_id, event_id, endpoint_id),
    CONSTRAINT fk_webhook_deliveries__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_webhook_deliveries__event FOREIGN KEY (tenant_id, event_id) REFERENCES webhook_events (tenant_id, id),
    CONSTRAINT fk_webhook_deliveries__endpoint FOREIGN KEY (tenant_id, endpoint_id) REFERENCES webhook_endpoints (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT ck_webhook_deliveries__state CHECK (
        (state = 'pending' AND completed_at IS NULL)
        OR (state IN ('delivered', 'failed') AND completed_at IS NOT NULL)
    ),
    CONSTRAINT ck_webhook_deliveries__attempt_count CHECK (attempt_count >= 0),
    CONSTRAINT ck_webhook_deliveries__last_response_status CHECK (last_response_status BETWEEN 100 AND 599),
    CONSTRAINT ck_webhook_deliveries__last_error CHECK (last_error IN (
        'timeout', 'connection_error', 'tls_error', 'blocked_destination', 'redirect', 'http_status',
        'endpoint_disabled', 'internal_error'
    )),
    CONSTRAINT ck_webhook_deliveries__expires_at CHECK (expires_at > created_at)
);
-- Claiming due deliveries.
CREATE INDEX ix_webhook_deliveries__due ON webhook_deliveries (tenant_id, next_attempt_at) WHERE state = 'pending';
-- The delivery log of one endpoint: newest first, keyset pagination.
CREATE INDEX ix_webhook_deliveries__endpoint_log ON webhook_deliveries (tenant_id, endpoint_id, created_at DESC, id DESC);

ALTER TABLE webhook_endpoints ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_endpoints FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhook_endpoints
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE webhook_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhook_events
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE webhook_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhook_deliveries
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Audit (G12-9).
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'opt_out.add', 'opt_out.remove',
    'webhook_endpoint.create', 'webhook_endpoint.update', 'webhook_endpoint.delete', 'webhook_endpoint.rotate_secret'
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__target;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('portal_user', 'portal_session', 'api_key', 'webhook_endpoint') AND target_id IS NOT NULL)
) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__target;

-- The application role: the API manages endpoints and records test events; the API and the dispatcher record
-- status events (both change message statuses); the dispatcher delivers. It cannot choose an ID or a creation time.
GRANT SELECT, DELETE ON webhook_endpoints TO sms_app;
GRANT INSERT (tenant_id, url, description, secret_ciphertext, created_by) ON webhook_endpoints TO sms_app;
GRANT UPDATE (description, is_enabled, secret_ciphertext, secret_rotated_at, updated_at) ON webhook_endpoints TO sms_app;
GRANT SELECT ON webhook_events TO sms_app;
GRANT INSERT (tenant_id, event_type, message_id, status, status_reason, status_updated_at) ON webhook_events TO sms_app;
GRANT SELECT ON webhook_deliveries TO sms_app;
GRANT INSERT (tenant_id, event_id, endpoint_id, expires_at) ON webhook_deliveries TO sms_app;
GRANT UPDATE (state, attempt_count, next_attempt_at, last_attempt_at, last_response_status, last_error, completed_at)
    ON webhook_deliveries TO sms_app;

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- The audit table keeps its wider check: audit records are never deleted (AGENTS.md §10.9), so endpoint events
-- recorded before the rollback stay, and the next Up replaces the check again.

DROP TABLE webhook_deliveries;
DROP TABLE webhook_events;
DROP TABLE webhook_endpoints;
