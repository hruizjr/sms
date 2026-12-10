-- Prepaid credits (Phase 4 Group 13, decision log §31).
--
-- Money (G13-1): every amount and rate is in Philippine pesos, stored as a whole number of ₱0.0001 (bigint, column
-- suffix _units): ₱1 = 10,000 units. A message's price is rate × segments, so nothing is rounded.
--
-- Tables (all tenant-owned, forced row-level security with the standard tenant policy, RLS-2):
--   billing_rates           an organization's rate versions (per segment). Never edited: a new rate is a new
--                           version, effective for messages and blasts accepted afterwards (G13-3).
--   billing_balances        one row per organization: the available and the reserved balance (G13-2). Changed only
--                           together with a ledger entry, in the same transaction.
--   billing_ledger_entries  the append-only ledger: top-ups, adjustments, reservations, charges and releases, each
--                           with the balance after it (G13-2). The application role may only insert and read.
--   message_charges         each reserved message: its rate version, its price and whether it is still reserved,
--                           charged or released (G13-4). One row per message; a charge or release happens once.
--
-- Changes to existing tables:
--   security_audit_events  new actions billing.rate_set, billing.top_up and billing.adjust (G13-6).
--
-- Retention class (AGENTS.md §10.8): financial, for all four tables. Never deleted (AGENTS.md §10.9); periods are not
-- defined.
--
-- Locks (AGENTS.md §10.1): replacing the audit action check takes a brief exclusive lock; lock_timeout makes the
-- migration fail instead of queueing behind a long transaction. The new check is added NOT VALID and validated
-- separately (existing rows satisfy it).
--
-- Rollback: Down removes the four tables and keeps the audit events and the audit table's wider check (local
-- development and tests only; production migrations are forward-only, AGENTS.md §10.1).

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE billing_rates (
    id         uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id  uuid        NOT NULL,
    -- Price of one segment, in ₱0.0001: more than zero, at most ₱100.0000 (G13-1).
    rate_units bigint      NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_billing_rates PRIMARY KEY (id),
    CONSTRAINT ux_billing_rates__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT fk_billing_rates__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_billing_rates__rate_units CHECK (rate_units BETWEEN 1 AND 1000000)
);
-- The current rate: the newest version.
CREATE INDEX ix_billing_rates__tenant_id_created_at ON billing_rates (tenant_id, created_at DESC, id DESC);

CREATE TABLE billing_balances (
    tenant_id       uuid        NOT NULL,
    available_units bigint      NOT NULL DEFAULT 0,
    reserved_units  bigint      NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_billing_balances PRIMARY KEY (tenant_id),
    CONSTRAINT fk_billing_balances__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_billing_balances__available_units CHECK (available_units >= 0),
    CONSTRAINT ck_billing_balances__reserved_units CHECK (reserved_units >= 0)
);

CREATE TABLE billing_ledger_entries (
    id              uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id       uuid        NOT NULL,
    entry_type      text        NOT NULL,
    -- Positive, except an adjustment, which is positive or negative (G13-2).
    amount_units    bigint      NOT NULL,
    -- The balance after this entry.
    available_after bigint      NOT NULL,
    reserved_after  bigint      NOT NULL,
    -- A reservation is for one message or one whole blast; a charge or release is for one message.
    message_id      uuid,
    blast_id        uuid,
    -- The rate version a reservation used.
    rate_id         uuid,
    -- A top-up's reference (unique per organization), or an adjustment's reason.
    reference       text,
    reason          text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_billing_ledger_entries PRIMARY KEY (id),
    CONSTRAINT ux_billing_ledger_entries__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT fk_billing_ledger_entries__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_billing_ledger_entries__message FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id),
    CONSTRAINT fk_billing_ledger_entries__blast FOREIGN KEY (tenant_id, blast_id) REFERENCES blasts (tenant_id, id),
    CONSTRAINT fk_billing_ledger_entries__rate FOREIGN KEY (tenant_id, rate_id) REFERENCES billing_rates (tenant_id, id),
    CONSTRAINT ck_billing_ledger_entries__entry_type CHECK (
        (entry_type = 'top_up' AND amount_units > 0 AND reference IS NOT NULL
            AND message_id IS NULL AND blast_id IS NULL AND rate_id IS NULL AND reason IS NULL)
        OR (entry_type = 'adjustment' AND amount_units <> 0 AND reason IS NOT NULL
            AND message_id IS NULL AND blast_id IS NULL AND rate_id IS NULL AND reference IS NULL)
        OR (entry_type = 'reservation' AND amount_units > 0 AND rate_id IS NOT NULL AND (message_id IS NULL) <> (blast_id IS NULL)
            AND reference IS NULL AND reason IS NULL)
        OR (entry_type IN ('charge', 'release') AND amount_units > 0 AND message_id IS NOT NULL
            AND blast_id IS NULL AND rate_id IS NULL AND reference IS NULL AND reason IS NULL)
    ),
    CONSTRAINT ck_billing_ledger_entries__balance_after CHECK (available_after >= 0 AND reserved_after >= 0),
    CONSTRAINT ck_billing_ledger_entries__reference CHECK (char_length(reference) BETWEEN 1 AND 100 AND reference !~ '[[:cntrl:]]'),
    CONSTRAINT ck_billing_ledger_entries__reason CHECK (char_length(reason) BETWEEN 1 AND 200 AND reason !~ '[[:cntrl:]]')
);
-- The ledger history, newest first (keyset pagination).
CREATE INDEX ix_billing_ledger_entries__history ON billing_ledger_entries (tenant_id, created_at DESC, id DESC);
-- At most one reservation, one charge and one release per message (G13-4); also the message foreign key's index.
CREATE UNIQUE INDEX ux_billing_ledger_entries__message ON billing_ledger_entries (tenant_id, message_id, entry_type)
    WHERE message_id IS NOT NULL;
-- At most one reservation per blast; also the blast foreign key's index.
CREATE UNIQUE INDEX ux_billing_ledger_entries__blast ON billing_ledger_entries (tenant_id, blast_id)
    WHERE blast_id IS NOT NULL;
-- A top-up reference is used once per organization, so a repeated top-up never credits twice (G13-6).
CREATE UNIQUE INDEX ux_billing_ledger_entries__top_up_reference ON billing_ledger_entries (tenant_id, reference)
    WHERE entry_type = 'top_up';
CREATE INDEX ix_billing_ledger_entries__rate ON billing_ledger_entries (tenant_id, rate_id) WHERE rate_id IS NOT NULL;

CREATE TABLE message_charges (
    tenant_id    uuid        NOT NULL,
    message_id   uuid        NOT NULL,
    rate_id      uuid        NOT NULL,
    -- rate × the message's segment count, in ₱0.0001.
    amount_units bigint      NOT NULL,
    -- Set for a blast's message: its reservation is the blast's ledger entry.
    blast_id     uuid,
    state        text        NOT NULL DEFAULT 'reserved',
    created_at   timestamptz NOT NULL DEFAULT now(),
    settled_at   timestamptz,
    CONSTRAINT pk_message_charges PRIMARY KEY (tenant_id, message_id),
    CONSTRAINT fk_message_charges__message FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id),
    CONSTRAINT fk_message_charges__rate FOREIGN KEY (tenant_id, rate_id) REFERENCES billing_rates (tenant_id, id),
    CONSTRAINT fk_message_charges__blast FOREIGN KEY (tenant_id, blast_id) REFERENCES blasts (tenant_id, id),
    CONSTRAINT ck_message_charges__amount_units CHECK (amount_units > 0),
    CONSTRAINT ck_message_charges__state CHECK (
        (state = 'reserved' AND settled_at IS NULL) OR (state IN ('charged', 'released') AND settled_at IS NOT NULL)
    )
);
CREATE INDEX ix_message_charges__rate ON message_charges (tenant_id, rate_id);
CREATE INDEX ix_message_charges__blast ON message_charges (tenant_id, blast_id) WHERE blast_id IS NOT NULL;

ALTER TABLE billing_rates ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing_rates FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON billing_rates
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE billing_balances ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing_balances FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON billing_balances
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE billing_ledger_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing_ledger_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON billing_ledger_entries
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE message_charges ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_charges FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_charges
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Audit (G13-6).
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
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;

-- The application role: it reads everything, adds rate versions and ledger entries, creates and changes balances
-- and settles message charges. It cannot edit or delete a rate or a ledger entry, or choose an ID or a time.
GRANT SELECT ON billing_rates TO sms_app;
GRANT INSERT (tenant_id, rate_units) ON billing_rates TO sms_app;
GRANT SELECT ON billing_balances TO sms_app;
GRANT INSERT (tenant_id, available_units, reserved_units) ON billing_balances TO sms_app;
GRANT UPDATE (available_units, reserved_units, updated_at) ON billing_balances TO sms_app;
GRANT SELECT ON billing_ledger_entries TO sms_app;
GRANT INSERT (tenant_id, entry_type, amount_units, available_after, reserved_after, message_id, blast_id, rate_id,
              reference, reason) ON billing_ledger_entries TO sms_app;
GRANT SELECT ON message_charges TO sms_app;
GRANT INSERT (tenant_id, message_id, rate_id, amount_units, blast_id) ON message_charges TO sms_app;
GRANT UPDATE (state, settled_at) ON message_charges TO sms_app;

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- The audit table keeps its wider check: audit records are never deleted (AGENTS.md §10.9), so billing events
-- recorded before the rollback stay, and the next Up replaces the check again.

DROP TABLE message_charges;
DROP TABLE billing_ledger_entries;
DROP TABLE billing_balances;
DROP TABLE billing_rates;
