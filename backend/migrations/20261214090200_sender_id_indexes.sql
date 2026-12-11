-- Sender ID lifecycle, indexes (Phase 4 Group 8, pull request 8.5a; decision log §25: G8-82 item 2a; closure
-- specification §10 R5, R6).
--
-- Created CONCURRENTLY, each in its own statement outside a transaction, so that writers to the hot tables
-- messages, blasts and dispatch_jobs are not blocked (AGENTS.md §10.1):
--   ix_messages__tenant_id_sender_id_sender_id_generation   the columns of fk_messages__sender_id_generation
--       (G8-82 item 2a: every foreign key is indexed, AGENTS.md §10.5); it also serves the revocation
--       finalization sweep (TD-5), which finds the queued messages of one revoked generation;
--   ix_blasts__tenant_id_sender_id_sender_id_generation     the columns of fk_blasts__sender_id_generation (R5);
--   ix_dispatch_jobs__tenant_id_held_sender_id_held_sender_id_generation   the held jobs of an organization by
--       sender ID and generation (R6), read by the dispatcher's release step;
--   ix_dispatch_jobs__tenant_id_available_at__held           the held jobs of an organization by expiry (R6), read
--       by the dispatcher's expiry step.
--
-- If a CREATE INDEX CONCURRENTLY fails, it leaves an INVALID index behind; the IF NOT EXISTS below would then
-- skip it, so drop the invalid index before running the migration again.
--
-- Rollback: Down drops the indexes concurrently.

-- +goose NO TRANSACTION

-- +goose Up
CREATE INDEX CONCURRENTLY IF NOT EXISTS ix_messages__tenant_id_sender_id_sender_id_generation
    ON messages (tenant_id, sender_id, sender_id_generation);

CREATE INDEX CONCURRENTLY IF NOT EXISTS ix_blasts__tenant_id_sender_id_sender_id_generation
    ON blasts (tenant_id, sender_id, sender_id_generation);

CREATE INDEX CONCURRENTLY IF NOT EXISTS ix_dispatch_jobs__tenant_id_held_sender_id_held_sender_id_generation
    ON dispatch_jobs (tenant_id, held_sender_id, held_sender_id_generation) WHERE held_at IS NOT NULL AND completed_at IS NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS ix_dispatch_jobs__tenant_id_available_at__held
    ON dispatch_jobs (tenant_id, available_at) WHERE held_at IS NOT NULL AND completed_at IS NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS ix_dispatch_jobs__tenant_id_available_at__held;

DROP INDEX CONCURRENTLY IF EXISTS ix_dispatch_jobs__tenant_id_held_sender_id_held_sender_id_generation;

DROP INDEX CONCURRENTLY IF EXISTS ix_blasts__tenant_id_sender_id_sender_id_generation;

DROP INDEX CONCURRENTLY IF EXISTS ix_messages__tenant_id_sender_id_sender_id_generation;
