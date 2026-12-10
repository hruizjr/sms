-- SMS blasts (Phase 4 Group 10, decision log §28): one message to many recipients, submitted through the
-- public API (POST /v1/blasts) or the client portal.
--
-- A blast is accepted in ONE transaction: the blast, its text, its distinct recipients, its idempotency record
-- and the reservation of the whole blast in the organization's usage counters (G10-4). If any quota would be
-- exceeded, the transaction is rolled back and nothing is stored. The dispatcher then creates the blast's
-- messages in chunks (G10-8): every chunk creates, in one transaction, the messages, their bodies, dispatch
-- jobs, status history and usage records, and links each recipient to its message. A chunk is all or nothing
-- and the next chunk starts after the last created position, so expansion resumes after a crash without
-- creating a message twice. Every blast message is an ordinary message (same states, dispatch and receipts).
--
-- Tenant isolation (ADR-0010, AGENTS.md §10.7): every new table has tenant_id, row-level security ENABLED and
-- FORCED and the one approved policy (RLS-2). Children reference blasts through (tenant_id, blast_id). The
-- application role gets only the column privileges it needs; never DELETE or TRUNCATE.
--
-- Changes to existing tables:
--   messages          new nullable column blast_id (the blast that created the message); sms_app may also set
--                     accepted_at on insert, so that a blast's messages carry the blast's acceptance time and
--                     usage date (the time the platform accepted them).
--   idempotency_keys  a record now names a message (operation create_message) or a blast (operation
--                     create_blast); message_id becomes nullable and blast_id is added (G10-7).
--
-- Retention classes (AGENTS.md §10.8; periods NOT defined):
--   blasts            message metadata
--   blast_bodies      message content (personal data; never logged)
--   blast_recipients  message metadata (phone numbers: personal data)
--
-- Rollback: Down removes the blast tables and columns and every blast idempotency record (local development
-- and tests only; production migrations are forward-only, AGENTS.md §10.1).

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE blasts (
    id                    uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id             uuid        NOT NULL,
    client_reference      text,
    sender_id             text        NOT NULL,
    encoding              text        NOT NULL,
    -- Segments of the one message text, so of every message of the blast.
    segment_count         integer     NOT NULL,
    -- Distinct recipients, so the number of messages the blast creates.
    recipient_count       integer     NOT NULL,
    -- Entries of the request removed because they repeated an earlier recipient.
    duplicate_count       integer     NOT NULL,
    channel               text        NOT NULL,
    api_key_id            uuid,
    portal_user_id        uuid,
    -- SHA-256 of the idempotency scope and key (never the key), copied to every message's usage record.
    idempotency_reference bytea       NOT NULL,
    request_id            text,
    accepted_at           timestamptz NOT NULL DEFAULT now(),
    -- Messages created so far: recipients at positions 1 to messages_created have their message.
    messages_created      integer     NOT NULL DEFAULT 0,
    -- When the last message was created.
    expanded_at           timestamptz,
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_blasts PRIMARY KEY (id),
    CONSTRAINT ux_blasts__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT fk_blasts__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_blasts__api_key FOREIGN KEY (tenant_id, api_key_id) REFERENCES api_keys (tenant_id, id),
    CONSTRAINT fk_blasts__portal_user FOREIGN KEY (tenant_id, portal_user_id) REFERENCES portal_users (tenant_id, id),
    CONSTRAINT ck_blasts__client_reference CHECK (client_reference ~ '^[A-Za-z0-9._:-]{1,64}$'),
    CONSTRAINT ck_blasts__sender_id CHECK (char_length(sender_id) BETWEEN 1 AND 32),
    CONSTRAINT ck_blasts__encoding CHECK (encoding IN ('gsm7', 'ucs2')),
    CONSTRAINT ck_blasts__segment_count CHECK (segment_count >= 1),
    -- At most 100,000 entries per request (owner decision G10-3), duplicates included.
    CONSTRAINT ck_blasts__counts CHECK (
        recipient_count >= 1 AND duplicate_count >= 0 AND recipient_count + duplicate_count <= 100000
    ),
    CONSTRAINT ck_blasts__channel CHECK (
        (channel = 'api' AND api_key_id IS NOT NULL AND portal_user_id IS NULL)
        OR (channel = 'portal' AND portal_user_id IS NOT NULL AND api_key_id IS NULL)
    ),
    CONSTRAINT ck_blasts__idempotency_reference CHECK (octet_length(idempotency_reference) = 32),
    CONSTRAINT ck_blasts__request_id CHECK (request_id ~ '^[A-Za-z0-9._-]{1,128}$'),
    CONSTRAINT ck_blasts__messages_created CHECK (messages_created BETWEEN 0 AND recipient_count),
    CONSTRAINT ck_blasts__expanded_at CHECK (
        (expanded_at IS NOT NULL) = (messages_created = recipient_count)
        AND (expanded_at IS NULL OR expanded_at >= accepted_at)
    )
);

-- Blast lists: newest acceptance first, keyset pagination.
CREATE INDEX ix_blasts__tenant_id_accepted_at_id ON blasts (tenant_id, accepted_at DESC, id DESC);
-- The dispatcher's search for blasts whose messages are not all created yet.
CREATE INDEX ix_blasts__tenant_id_expanding ON blasts (tenant_id, accepted_at) WHERE expanded_at IS NULL;
CREATE INDEX ix_blasts__api_key ON blasts (tenant_id, api_key_id) WHERE api_key_id IS NOT NULL;
CREATE INDEX ix_blasts__portal_user ON blasts (tenant_id, portal_user_id) WHERE portal_user_id IS NOT NULL;

-- The message text, kept apart from the metadata like message_bodies.
CREATE TABLE blast_bodies (
    tenant_id uuid NOT NULL,
    blast_id  uuid NOT NULL,
    body      text NOT NULL,
    CONSTRAINT pk_blast_bodies PRIMARY KEY (tenant_id, blast_id),
    CONSTRAINT fk_blast_bodies__blast FOREIGN KEY (tenant_id, blast_id) REFERENCES blasts (tenant_id, id),
    CONSTRAINT ck_blast_bodies__body CHECK (char_length(body) BETWEEN 1 AND 1600)
);

-- The distinct recipients in the order of the request (position 1 is the first distinct entry).
CREATE TABLE blast_recipients (
    tenant_id   uuid    NOT NULL,
    blast_id    uuid    NOT NULL,
    position    integer NOT NULL,
    destination text    NOT NULL,
    message_id  uuid,
    CONSTRAINT pk_blast_recipients PRIMARY KEY (tenant_id, blast_id, position),
    -- One message per number and blast: duplicates are removed at acceptance (G10-6).
    CONSTRAINT ux_blast_recipients__destination UNIQUE (tenant_id, blast_id, destination),
    CONSTRAINT fk_blast_recipients__blast FOREIGN KEY (tenant_id, blast_id) REFERENCES blasts (tenant_id, id),
    CONSTRAINT fk_blast_recipients__message FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id),
    CONSTRAINT ck_blast_recipients__position CHECK (position BETWEEN 1 AND 100000),
    CONSTRAINT ck_blast_recipients__destination CHECK (destination ~ '^\+[1-9][0-9]{6,14}$')
);

CREATE INDEX ix_blast_recipients__message ON blast_recipients (tenant_id, message_id) WHERE message_id IS NOT NULL;

-- The blast that created a message. Status counts of a blast read this index only.
ALTER TABLE messages ADD COLUMN blast_id uuid;
ALTER TABLE messages ADD CONSTRAINT fk_messages__blast FOREIGN KEY (tenant_id, blast_id) REFERENCES blasts (tenant_id, id);
CREATE INDEX ix_messages__tenant_id_blast_id_status ON messages (tenant_id, blast_id, status) WHERE blast_id IS NOT NULL;

-- Idempotency records of blasts (G10-7): the same table, scope, retention and replacement rule as messages.
ALTER TABLE idempotency_keys ALTER COLUMN message_id DROP NOT NULL;
ALTER TABLE idempotency_keys ADD COLUMN blast_id uuid;
ALTER TABLE idempotency_keys ADD CONSTRAINT fk_idempotency_keys__blast
    FOREIGN KEY (tenant_id, blast_id) REFERENCES blasts (tenant_id, id);
ALTER TABLE idempotency_keys DROP CONSTRAINT ck_idempotency_keys__operation;
ALTER TABLE idempotency_keys ADD CONSTRAINT ck_idempotency_keys__operation CHECK (
    (operation = 'create_message' AND message_id IS NOT NULL AND blast_id IS NULL)
    OR (operation = 'create_blast' AND blast_id IS NOT NULL AND message_id IS NULL)
) NOT VALID;
ALTER TABLE idempotency_keys VALIDATE CONSTRAINT ck_idempotency_keys__operation;
CREATE INDEX ix_idempotency_keys__blast ON idempotency_keys (tenant_id, blast_id) WHERE blast_id IS NOT NULL;

-- Row-level security: enabled, forced, and the approved tenant policy (RLS-2).
ALTER TABLE blasts ENABLE ROW LEVEL SECURITY;
ALTER TABLE blasts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON blasts
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE blast_bodies ENABLE ROW LEVEL SECURITY;
ALTER TABLE blast_bodies FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON blast_bodies
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE blast_recipients ENABLE ROW LEVEL SECURITY;
ALTER TABLE blast_recipients FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON blast_recipients
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

GRANT SELECT ON blasts TO sms_app;
GRANT INSERT (tenant_id, client_reference, sender_id, encoding, segment_count, recipient_count, duplicate_count,
              channel, api_key_id, portal_user_id, idempotency_reference, request_id) ON blasts TO sms_app;
GRANT UPDATE (messages_created, expanded_at, updated_at) ON blasts TO sms_app;
GRANT SELECT, INSERT ON blast_bodies TO sms_app;
GRANT SELECT ON blast_recipients TO sms_app;
GRANT INSERT (tenant_id, blast_id, position, destination) ON blast_recipients TO sms_app;
GRANT UPDATE (message_id) ON blast_recipients TO sms_app;
GRANT INSERT (accepted_at, blast_id) ON messages TO sms_app;
GRANT INSERT (blast_id) ON idempotency_keys TO sms_app;
GRANT UPDATE (blast_id) ON idempotency_keys TO sms_app;

-- +goose Down
SET LOCAL lock_timeout = '5s';

REVOKE INSERT (accepted_at, blast_id) ON messages FROM sms_app;
REVOKE INSERT (blast_id), UPDATE (blast_id) ON idempotency_keys FROM sms_app;

-- The blast idempotency records go with the blasts. The table owner is subject to row-level security while it
-- is forced, so it is lifted for this one statement.
ALTER TABLE idempotency_keys NO FORCE ROW LEVEL SECURITY;
DELETE FROM idempotency_keys WHERE operation = 'create_blast';
ALTER TABLE idempotency_keys FORCE ROW LEVEL SECURITY;
DROP INDEX ix_idempotency_keys__blast;
ALTER TABLE idempotency_keys DROP CONSTRAINT ck_idempotency_keys__operation;
ALTER TABLE idempotency_keys DROP CONSTRAINT fk_idempotency_keys__blast;
ALTER TABLE idempotency_keys DROP COLUMN blast_id;
ALTER TABLE idempotency_keys ALTER COLUMN message_id SET NOT NULL;
ALTER TABLE idempotency_keys ADD CONSTRAINT ck_idempotency_keys__operation CHECK (operation IN ('create_message'));

DROP INDEX ix_messages__tenant_id_blast_id_status;
ALTER TABLE messages DROP CONSTRAINT fk_messages__blast;
ALTER TABLE messages DROP COLUMN blast_id;

DROP TABLE blast_recipients;
DROP TABLE blast_bodies;
DROP TABLE blasts;
