-- Public API protection, quota enforcement and usage metering (Phase 4 Group 7; owner decisions G7-1 to
-- G7-14 and engineering decisions G7-15 to G7-24, decision log §24).
--
-- Tables (all tenant-owned; row-level security ENABLED and FORCED with the one approved policy, RLS-2):
--   organization_rate_limits   an organization's override of a default request-rate policy, per operation
--                              (submit or read). No row: the approved default applies (G7-1, G7-15).
--   api_key_rate_limits        an API key's override, per operation.
--   organization_rate_buckets  the organization's token bucket per operation, shared by all of its API keys
--                              and (for submit) by portal message submissions (G7-3).
--   api_key_rate_buckets       each API key's token bucket per operation.
--   usage_quotas               an organization's optional daily and monthly quotas on accepted messages and
--                              accepted segments. No row, or a NULL limit: no quota (G7-8).
--   usage_counters             accepted messages and segments per organization and Asia/Manila calendar day
--                              or month, updated in the acceptance transaction and checked against the
--                              quotas (G7-9, G7-19).
--   message_usage              one durable usage record per accepted message (G7-6, G7-7): operational
--                              metering, not a financial record. Append-only.
--
-- Bucket rows store the rate and capacity of the policy they last used, so a refill is computed without a
-- policy lookup and cleanup can tell when a bucket is full again (G7-23). Buckets and counters are bounded by
-- the number of organizations, API keys and retained periods, never by client-controlled values.
--
-- Retention classes (AGENTS.md §10.8):
--   organization_rate_limits, api_key_rate_limits, usage_quotas   account (configuration)
--   organization_rate_buckets, api_key_rate_buckets                operational: deleted when full again or
--                                                                  when the key is revoked (G7-23)
--   usage_counters                                                 operational: day rows kept 92 days, month
--                                                                  rows 13 months (G7-22)
--   message_usage                                                  usage metering: no automatic deletion until
--                                                                  a retention period is approved (G7-13, S-4)
--
-- Locks (AGENTS.md §10.1): replacing the action check of security_audit_events takes a brief exclusive lock
-- and one validating scan; the unique constraint on api_keys (tenant_id, id), which the new foreign keys
-- reference, builds an index on the small api_keys table under a brief exclusive lock. lock_timeout makes the
-- migration fail (and roll back) instead of queueing behind a long transaction.
--
-- Rollback: Down drops the new tables, function and constraint with all their rows (local development and
-- tests only; production migrations are forward-only, AGENTS.md §10.1).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE api_keys ADD CONSTRAINT ux_api_keys__tenant_id_id UNIQUE (tenant_id, id);

-- Audit actions of policy changes (G7-14): the action check of security_audit_events gains them. The new
-- constraint is added NOT VALID and validated separately (existing rows all satisfy it).
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update'
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;

CREATE TABLE organization_rate_limits (
    tenant_id           uuid        NOT NULL,
    operation           text        NOT NULL,
    requests_per_second integer     NOT NULL,
    capacity            integer     NOT NULL,
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_organization_rate_limits PRIMARY KEY (tenant_id, operation),
    CONSTRAINT fk_organization_rate_limits__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_organization_rate_limits__operation CHECK (operation IN ('submit', 'read')),
    -- Validation bounds (G7-16); there is no unlimited value.
    CONSTRAINT ck_organization_rate_limits__requests_per_second CHECK (requests_per_second BETWEEN 1 AND 10000),
    CONSTRAINT ck_organization_rate_limits__capacity CHECK (capacity BETWEEN 1 AND 100000)
);

CREATE TABLE api_key_rate_limits (
    tenant_id           uuid        NOT NULL,
    api_key_id          uuid        NOT NULL,
    operation           text        NOT NULL,
    requests_per_second integer     NOT NULL,
    capacity            integer     NOT NULL,
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_api_key_rate_limits PRIMARY KEY (tenant_id, api_key_id, operation),
    CONSTRAINT fk_api_key_rate_limits__api_key FOREIGN KEY (tenant_id, api_key_id) REFERENCES api_keys (tenant_id, id),
    CONSTRAINT ck_api_key_rate_limits__operation CHECK (operation IN ('submit', 'read')),
    CONSTRAINT ck_api_key_rate_limits__requests_per_second CHECK (requests_per_second BETWEEN 1 AND 10000),
    CONSTRAINT ck_api_key_rate_limits__capacity CHECK (capacity BETWEEN 1 AND 100000)
);

-- Token buckets: tokens left at refilled_at under the policy (requests_per_second, capacity) last used.
CREATE TABLE organization_rate_buckets (
    tenant_id           uuid             NOT NULL,
    operation           text             NOT NULL,
    tokens              double precision NOT NULL,
    refilled_at         timestamptz      NOT NULL,
    requests_per_second integer          NOT NULL,
    capacity            integer          NOT NULL,
    CONSTRAINT pk_organization_rate_buckets PRIMARY KEY (tenant_id, operation),
    CONSTRAINT fk_organization_rate_buckets__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_organization_rate_buckets__operation CHECK (operation IN ('submit', 'read')),
    CONSTRAINT ck_organization_rate_buckets__policy CHECK (
        requests_per_second BETWEEN 1 AND 10000 AND capacity BETWEEN 1 AND 100000
    ),
    CONSTRAINT ck_organization_rate_buckets__tokens CHECK (tokens >= 0 AND tokens <= capacity)
);

CREATE TABLE api_key_rate_buckets (
    tenant_id           uuid             NOT NULL,
    api_key_id          uuid             NOT NULL,
    operation           text             NOT NULL,
    tokens              double precision NOT NULL,
    refilled_at         timestamptz      NOT NULL,
    requests_per_second integer          NOT NULL,
    capacity            integer          NOT NULL,
    CONSTRAINT pk_api_key_rate_buckets PRIMARY KEY (tenant_id, api_key_id, operation),
    CONSTRAINT fk_api_key_rate_buckets__api_key FOREIGN KEY (tenant_id, api_key_id) REFERENCES api_keys (tenant_id, id),
    CONSTRAINT ck_api_key_rate_buckets__operation CHECK (operation IN ('submit', 'read')),
    CONSTRAINT ck_api_key_rate_buckets__policy CHECK (
        requests_per_second BETWEEN 1 AND 10000 AND capacity BETWEEN 1 AND 100000
    ),
    CONSTRAINT ck_api_key_rate_buckets__tokens CHECK (tokens >= 0 AND tokens <= capacity)
);

-- Quotas: NULL means no quota for that metric and period (G7-8).
CREATE TABLE usage_quotas (
    tenant_id        uuid        NOT NULL,
    daily_messages   bigint,
    monthly_messages bigint,
    daily_segments   bigint,
    monthly_segments bigint,
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_usage_quotas PRIMARY KEY (tenant_id),
    CONSTRAINT fk_usage_quotas__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_usage_quotas__limits CHECK (
        (daily_messages IS NULL OR daily_messages BETWEEN 1 AND 1000000000000)
        AND (monthly_messages IS NULL OR monthly_messages BETWEEN 1 AND 1000000000000)
        AND (daily_segments IS NULL OR daily_segments BETWEEN 1 AND 1000000000000)
        AND (monthly_segments IS NULL OR monthly_segments BETWEEN 1 AND 1000000000000)
    )
);

-- Counters per Asia/Manila calendar day (period_start = the date) and month (period_start = the first day).
CREATE TABLE usage_counters (
    tenant_id     uuid        NOT NULL,
    period        text        NOT NULL,
    period_start  date        NOT NULL,
    message_count bigint      NOT NULL,
    segment_count bigint      NOT NULL,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_usage_counters PRIMARY KEY (tenant_id, period, period_start),
    CONSTRAINT fk_usage_counters__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_usage_counters__period CHECK (period IN ('day', 'month')),
    CONSTRAINT ck_usage_counters__month_start CHECK (period = 'day' OR extract(day FROM period_start) = 1),
    CONSTRAINT ck_usage_counters__counts CHECK (message_count >= 0 AND segment_count >= message_count)
);

-- One usage record per accepted message (G7-6). The channel names who accepted it: an API key (api) or a
-- portal user (portal). idempotency_reference is the SHA-256 of the idempotency scope and key, never the key.
CREATE TABLE message_usage (
    tenant_id             uuid        NOT NULL,
    message_id            uuid        NOT NULL,
    channel               text        NOT NULL,
    api_key_id            uuid,
    portal_user_id        uuid,
    accepted_at           timestamptz NOT NULL,
    usage_date            date        NOT NULL,
    encoding              text        NOT NULL,
    segment_count         integer     NOT NULL,
    idempotency_reference bytea       NOT NULL,
    request_id            text,
    recorded_at           timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_message_usage PRIMARY KEY (tenant_id, message_id),
    CONSTRAINT fk_message_usage__message FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id),
    CONSTRAINT fk_message_usage__api_key FOREIGN KEY (tenant_id, api_key_id) REFERENCES api_keys (tenant_id, id),
    CONSTRAINT fk_message_usage__portal_user FOREIGN KEY (tenant_id, portal_user_id) REFERENCES portal_users (tenant_id, id),
    CONSTRAINT ck_message_usage__channel CHECK (
        (channel = 'api' AND api_key_id IS NOT NULL AND portal_user_id IS NULL)
        OR (channel = 'portal' AND portal_user_id IS NOT NULL AND api_key_id IS NULL)
    ),
    CONSTRAINT ck_message_usage__encoding CHECK (encoding IN ('gsm7', 'ucs2')),
    CONSTRAINT ck_message_usage__segment_count CHECK (segment_count >= 1),
    CONSTRAINT ck_message_usage__idempotency_reference CHECK (octet_length(idempotency_reference) = 32),
    CONSTRAINT ck_message_usage__request_id CHECK (request_id ~ '^[A-Za-z0-9._-]{1,128}$')
);
-- Reconciliation with the counters and usage history by day.
CREATE INDEX ix_message_usage__tenant_id_usage_date ON message_usage (tenant_id, usage_date);
CREATE INDEX ix_message_usage__api_key ON message_usage (tenant_id, api_key_id) WHERE api_key_id IS NOT NULL;
CREATE INDEX ix_message_usage__portal_user ON message_usage (tenant_id, portal_user_id) WHERE portal_user_id IS NOT NULL;

-- Usage records are append-only (as the audit tables): no UPDATE or DELETE privilege for the application,
-- and triggers reject those statements by any role, including the table owner. Not tamper-proof against a
-- superuser.
-- +goose StatementBegin
CREATE FUNCTION reject_usage_record_change() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog
AS $$
BEGIN
    RAISE EXCEPTION 'usage records are append-only: % on % is not allowed', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER message_usage_append_only
    BEFORE UPDATE OR DELETE ON message_usage
    FOR EACH ROW EXECUTE FUNCTION reject_usage_record_change();
CREATE TRIGGER message_usage_no_truncate
    BEFORE TRUNCATE ON message_usage
    FOR EACH STATEMENT EXECUTE FUNCTION reject_usage_record_change();

-- One database round trip for each hot path (measured in the Group 7 load test): taking the request-rate
-- tokens of a request, and metering an accepted message. Both functions are SECURITY INVOKER (the default):
-- they run with the caller's privileges, so row-level security and the column privileges above apply to
-- every statement inside them, exactly as for the same statements sent one by one. They make no policy
-- decision the application does not see: take_rate_tokens returns both buckets' state; record_message_usage
-- returns the new totals and the configured quotas, and the application decides (and rolls back).

-- take_rate_tokens: within the caller's transaction, sets lock_timeout and synchronous_commit for it, then
-- locks the API key bucket (when p_api_key_id is not NULL) and then the organization bucket of p_operation
-- (always in this order, so concurrent calls cannot deadlock), creating a missing bucket full. Each bucket is
-- refilled to p_now under its policy (the override row, or the default passed in). Only if every bucket has a
-- token is one taken from each; otherwise nothing is changed. Returns, per bucket, the tokens available
-- before taking (key_available is NULL without a key), the bucket's rate, and whether all were allowed.
-- +goose StatementBegin
CREATE FUNCTION take_rate_tokens(
    p_tenant_id uuid, p_api_key_id uuid, p_operation text, p_now timestamptz, p_lock_timeout text,
    p_key_default_rate integer, p_key_default_capacity integer,
    p_org_default_rate integer, p_org_default_capacity integer,
    OUT allowed boolean, OUT key_available double precision, OUT key_rate integer,
    OUT org_available double precision, OUT org_rate integer)
    LANGUAGE plpgsql
    SECURITY INVOKER
    SET search_path = pg_catalog, public
AS $$
DECLARE
    key_capacity integer;
    key_tokens   double precision;
    key_refilled timestamptz;
    org_capacity integer;
    org_tokens   double precision;
    org_refilled timestamptz;
BEGIN
    PERFORM set_config('lock_timeout', p_lock_timeout, true);
    PERFORM set_config('synchronous_commit', 'off', true);
    IF p_api_key_id IS NOT NULL THEN
        SELECT COALESCE(l.requests_per_second, p_key_default_rate), COALESCE(l.capacity, p_key_default_capacity)
          INTO key_rate, key_capacity
          FROM (SELECT 1) AS one
          LEFT JOIN api_key_rate_limits l
            ON l.tenant_id = p_tenant_id AND l.api_key_id = p_api_key_id AND l.operation = p_operation;
        INSERT INTO api_key_rate_buckets (tenant_id, api_key_id, operation, tokens, refilled_at, requests_per_second, capacity)
        VALUES (p_tenant_id, p_api_key_id, p_operation, key_capacity, p_now, key_rate, key_capacity)
        ON CONFLICT (tenant_id, api_key_id, operation) DO NOTHING;
        SELECT b.tokens, b.refilled_at INTO key_tokens, key_refilled
          FROM api_key_rate_buckets b
         WHERE b.tenant_id = p_tenant_id AND b.api_key_id = p_api_key_id AND b.operation = p_operation
           FOR UPDATE;
        key_available := LEAST(key_capacity::double precision,
                               key_tokens + GREATEST(0, date_part('epoch', p_now - key_refilled)) * key_rate);
    END IF;
    SELECT COALESCE(l.requests_per_second, p_org_default_rate), COALESCE(l.capacity, p_org_default_capacity)
      INTO org_rate, org_capacity
      FROM (SELECT 1) AS one
      LEFT JOIN organization_rate_limits l ON l.tenant_id = p_tenant_id AND l.operation = p_operation;
    INSERT INTO organization_rate_buckets (tenant_id, operation, tokens, refilled_at, requests_per_second, capacity)
    VALUES (p_tenant_id, p_operation, org_capacity, p_now, org_rate, org_capacity)
    ON CONFLICT (tenant_id, operation) DO NOTHING;
    SELECT b.tokens, b.refilled_at INTO org_tokens, org_refilled
      FROM organization_rate_buckets b
     WHERE b.tenant_id = p_tenant_id AND b.operation = p_operation
       FOR UPDATE;
    org_available := LEAST(org_capacity::double precision,
                           org_tokens + GREATEST(0, date_part('epoch', p_now - org_refilled)) * org_rate);

    allowed := org_available >= 1 AND (p_api_key_id IS NULL OR key_available >= 1);
    IF allowed THEN
        IF p_api_key_id IS NOT NULL THEN
            UPDATE api_key_rate_buckets
               SET tokens = key_available - 1, refilled_at = GREATEST(key_refilled, p_now),
                   requests_per_second = key_rate, capacity = key_capacity
             WHERE tenant_id = p_tenant_id AND api_key_id = p_api_key_id AND operation = p_operation;
        END IF;
        UPDATE organization_rate_buckets
           SET tokens = org_available - 1, refilled_at = GREATEST(org_refilled, p_now),
               requests_per_second = org_rate, capacity = org_capacity
         WHERE tenant_id = p_tenant_id AND operation = p_operation;
    END IF;
END;
$$;
-- +goose StatementEnd

-- record_message_usage: within the acceptance transaction, inserts the usage record, then adds the message
-- to the organization's day counter and then its month counter (always in this order), and returns the new
-- totals with the organization's quotas (NULL: no quota). The counter rows stay locked until the transaction
-- ends; the caller rolls the transaction back when a total exceeds a quota.
-- +goose StatementBegin
CREATE FUNCTION record_message_usage(
    p_tenant_id uuid, p_message_id uuid, p_channel text, p_api_key_id uuid, p_portal_user_id uuid,
    p_accepted_at timestamptz, p_usage_date date, p_month_start date, p_encoding text, p_segment_count integer,
    p_idempotency_reference bytea, p_request_id text,
    OUT day_messages bigint, OUT day_segments bigint, OUT month_messages bigint, OUT month_segments bigint,
    OUT daily_messages bigint, OUT monthly_messages bigint, OUT daily_segments bigint, OUT monthly_segments bigint)
    LANGUAGE plpgsql
    SECURITY INVOKER
    SET search_path = pg_catalog, public
AS $$
BEGIN
    INSERT INTO message_usage (tenant_id, message_id, channel, api_key_id, portal_user_id, accepted_at, usage_date,
                               encoding, segment_count, idempotency_reference, request_id)
    VALUES (p_tenant_id, p_message_id, p_channel, p_api_key_id, p_portal_user_id, p_accepted_at, p_usage_date,
            p_encoding, p_segment_count, p_idempotency_reference, p_request_id);
    INSERT INTO usage_counters AS c (tenant_id, period, period_start, message_count, segment_count)
    VALUES (p_tenant_id, 'day', p_usage_date, 1, p_segment_count)
    ON CONFLICT (tenant_id, period, period_start) DO UPDATE
    SET message_count = c.message_count + 1, segment_count = c.segment_count + EXCLUDED.segment_count, updated_at = now()
    RETURNING c.message_count, c.segment_count INTO day_messages, day_segments;
    INSERT INTO usage_counters AS c (tenant_id, period, period_start, message_count, segment_count)
    VALUES (p_tenant_id, 'month', p_month_start, 1, p_segment_count)
    ON CONFLICT (tenant_id, period, period_start) DO UPDATE
    SET message_count = c.message_count + 1, segment_count = c.segment_count + EXCLUDED.segment_count, updated_at = now()
    RETURNING c.message_count, c.segment_count INTO month_messages, month_segments;
    SELECT q.daily_messages, q.monthly_messages, q.daily_segments, q.monthly_segments
      INTO daily_messages, monthly_messages, daily_segments, monthly_segments
      FROM usage_quotas q
     WHERE q.tenant_id = p_tenant_id;
END;
$$;
-- +goose StatementEnd

-- Both are SECURITY INVOKER (owner decision G7-25): they run with the caller's privileges, under its
-- transaction-local tenant context and the forced row-level security policies; nothing bypasses RLS.
-- Only the application role may call them (they act with its privileges and under its tenant context).
REVOKE ALL ON FUNCTION take_rate_tokens(uuid, uuid, text, timestamptz, text, integer, integer, integer, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION record_message_usage(uuid, uuid, text, uuid, uuid, timestamptz, date, date, text, integer, bytea, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION take_rate_tokens(uuid, uuid, text, timestamptz, text, integer, integer, integer, integer) TO sms_app;
GRANT EXECUTE ON FUNCTION record_message_usage(uuid, uuid, text, uuid, uuid, timestamptz, date, date, text, integer, bytea, text) TO sms_app;

-- Row-level security: enabled, forced, and the approved tenant policy (RLS-2) on every new table.
ALTER TABLE organization_rate_limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE organization_rate_limits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON organization_rate_limits
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE api_key_rate_limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_key_rate_limits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_key_rate_limits
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE organization_rate_buckets ENABLE ROW LEVEL SECURITY;
ALTER TABLE organization_rate_buckets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON organization_rate_buckets
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE api_key_rate_buckets ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_key_rate_buckets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_key_rate_buckets
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE usage_quotas ENABLE ROW LEVEL SECURITY;
ALTER TABLE usage_quotas FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON usage_quotas
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE usage_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE usage_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON usage_counters
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE message_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_usage FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_usage
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Application role privileges (least privilege). No TRUNCATE anywhere.
GRANT SELECT, DELETE ON organization_rate_limits TO sms_app;
GRANT INSERT (tenant_id, operation, requests_per_second, capacity) ON organization_rate_limits TO sms_app;
GRANT UPDATE (requests_per_second, capacity, updated_at) ON organization_rate_limits TO sms_app;
GRANT SELECT, DELETE ON api_key_rate_limits TO sms_app;
GRANT INSERT (tenant_id, api_key_id, operation, requests_per_second, capacity) ON api_key_rate_limits TO sms_app;
GRANT UPDATE (requests_per_second, capacity, updated_at) ON api_key_rate_limits TO sms_app;

GRANT SELECT, DELETE ON organization_rate_buckets TO sms_app;
GRANT INSERT (tenant_id, operation, tokens, refilled_at, requests_per_second, capacity) ON organization_rate_buckets TO sms_app;
GRANT UPDATE (tokens, refilled_at, requests_per_second, capacity) ON organization_rate_buckets TO sms_app;
GRANT SELECT, DELETE ON api_key_rate_buckets TO sms_app;
GRANT INSERT (tenant_id, api_key_id, operation, tokens, refilled_at, requests_per_second, capacity) ON api_key_rate_buckets TO sms_app;
GRANT UPDATE (tokens, refilled_at, requests_per_second, capacity) ON api_key_rate_buckets TO sms_app;

GRANT SELECT ON usage_quotas TO sms_app;
GRANT INSERT (tenant_id, daily_messages, monthly_messages, daily_segments, monthly_segments) ON usage_quotas TO sms_app;
GRANT UPDATE (daily_messages, monthly_messages, daily_segments, monthly_segments, updated_at) ON usage_quotas TO sms_app;

GRANT SELECT, DELETE ON usage_counters TO sms_app;
GRANT INSERT (tenant_id, period, period_start, message_count, segment_count) ON usage_counters TO sms_app;
GRANT UPDATE (message_count, segment_count, updated_at) ON usage_counters TO sms_app;

-- Usage records: insert and read only; the record time is assigned by the database.
GRANT SELECT ON message_usage TO sms_app;
GRANT INSERT (tenant_id, message_id, channel, api_key_id, portal_user_id, accepted_at, usage_date, encoding,
              segment_count, idempotency_reference, request_id) ON message_usage TO sms_app;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP FUNCTION record_message_usage(uuid, uuid, text, uuid, uuid, timestamptz, date, date, text, integer, bytea, text);
DROP FUNCTION take_rate_tokens(uuid, uuid, text, timestamptz, text, integer, integer, integer, integer);
DROP TABLE message_usage;
DROP FUNCTION reject_usage_record_change();
DROP TABLE usage_counters;
DROP TABLE usage_quotas;
DROP TABLE api_key_rate_buckets;
DROP TABLE organization_rate_buckets;
DROP TABLE api_key_rate_limits;
DROP TABLE organization_rate_limits;
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve'
));
ALTER TABLE api_keys DROP CONSTRAINT ux_api_keys__tenant_id_id;
