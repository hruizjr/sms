-- Fair sending (Phase 4 Group 14, decision log §32).
--
-- Changes to existing tables:
--   dispatch_jobs          new column is_blast: true for a job of a message created by a blast (G14-3, G14-5). Waiting
--                          jobs of existing blast messages are backfilled. The due-job index now leads with is_blast so
--                          an organization's single messages are claimed before its blast messages, oldest first.
--
-- New table (platform-owned, no tenant data, outside row-level security like tenants):
--   provider_rate_buckets  one token bucket per provider, shared by every dispatcher: the throughput limit on hand-offs
--                          to the provider (DISPATCH_MAX_RATE, G14-2, G14-4). Refilled from the database clock.
--
-- Retention class (AGENTS.md §10.8): operational (one row per provider).
--
-- Locks (AGENTS.md §10.1): adding a column with a constant default and replacing an index take brief locks on
-- dispatch_jobs; lock_timeout makes the migration fail instead of queueing behind a long transaction. The table holds
-- one row per message; before production it is small (no production data exists), so the index is not built
-- CONCURRENTLY.
--
-- Rollback: Down drops the bucket table, restores the previous index and drops the column (local development and
-- tests only; production migrations are forward-only, AGENTS.md §10.1).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE dispatch_jobs ADD COLUMN is_blast boolean NOT NULL DEFAULT false;

UPDATE dispatch_jobs AS j
SET is_blast = true
FROM messages AS m
WHERE m.tenant_id = j.tenant_id AND m.id = j.message_id AND m.blast_id IS NOT NULL AND j.completed_at IS NULL;

DROP INDEX ix_dispatch_jobs__tenant_id_available_at;
CREATE INDEX ix_dispatch_jobs__tenant_id_is_blast_available_at ON dispatch_jobs (tenant_id, is_blast, available_at)
    WHERE completed_at IS NULL;

GRANT INSERT (is_blast) ON dispatch_jobs TO sms_app;

CREATE TABLE provider_rate_buckets (
    provider    text             NOT NULL,
    -- Tokens left at refilled_at; at most the bucket's capacity (DISPATCH_RATE_BURST). Not money.
    tokens      double precision NOT NULL,
    refilled_at timestamptz      NOT NULL DEFAULT now(),
    created_at  timestamptz      NOT NULL DEFAULT now(),
    updated_at  timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT pk_provider_rate_buckets PRIMARY KEY (provider),
    CONSTRAINT ck_provider_rate_buckets__provider CHECK (provider ~ '^[a-z0-9_-]{1,32}$'),
    CONSTRAINT ck_provider_rate_buckets__tokens CHECK (tokens >= 0)
);

GRANT SELECT ON provider_rate_buckets TO sms_app;
GRANT INSERT (provider, tokens, refilled_at) ON provider_rate_buckets TO sms_app;
GRANT UPDATE (tokens, refilled_at, updated_at) ON provider_rate_buckets TO sms_app;

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP TABLE provider_rate_buckets;
REVOKE INSERT (is_blast) ON dispatch_jobs FROM sms_app;
DROP INDEX ix_dispatch_jobs__tenant_id_is_blast_available_at;
CREATE INDEX ix_dispatch_jobs__tenant_id_available_at ON dispatch_jobs (tenant_id, available_at)
    WHERE completed_at IS NULL;
ALTER TABLE dispatch_jobs DROP COLUMN is_blast;
