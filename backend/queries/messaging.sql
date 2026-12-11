-- Messaging (internal/messaging, Phase 4 Group 2). Every query on tenant data runs inside the
-- tenant's transaction-local context (database.DB.InTenantTx) and also filters by tenant_id
-- explicitly; row-level security is the second line of defence. Times come from the database clock.

-- name: AcceptableSenderIDGeneration :one
-- The approval generation of an approved sender ID that is authorized now (closure specification §1); no row when
-- the sender ID is missing, suspended, revoked or past its authorization. The acceptance refusal is the same for all
-- of them (G8-62).
SELECT approval_generation
FROM sender_ids
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status = 'approved' AND authorized_until > clock_timestamp();

-- name: ListSenderIDs :many
-- The sender IDs the organization can send with now, in order (the compose and blast forms).
SELECT sender_id
FROM sender_ids
WHERE tenant_id = @tenant_id AND status = 'approved' AND authorized_until > clock_timestamp()
ORDER BY sender_id;

-- name: GetLiveIdempotencyRecord :one
SELECT request_fingerprint, message_id
FROM idempotency_keys
WHERE tenant_id = @tenant_id AND operation = @operation AND idempotency_key = @idempotency_key
  AND expires_at > now();

-- name: RecordIdempotencyKey :one
-- Inserts the record, or replaces an expired one (an expired key is treated as new, ADR-0018).
-- Returns no row if a live record exists (a concurrent request committed it first).
INSERT INTO idempotency_keys (tenant_id, operation, idempotency_key, request_fingerprint, message_id, expires_at)
VALUES (@tenant_id, @operation, @idempotency_key, @request_fingerprint, @message_id,
        now() + make_interval(secs => @retention_seconds::double precision))
ON CONFLICT (tenant_id, operation, idempotency_key) DO UPDATE
SET request_fingerprint = EXCLUDED.request_fingerprint,
    message_id = EXCLUDED.message_id,
    created_at = now(),
    expires_at = EXCLUDED.expires_at
WHERE idempotency_keys.expires_at <= now()
RETURNING message_id;

-- name: InsertMessage :one
INSERT INTO messages (tenant_id, client_reference, destination, sender_id, sender_id_generation, encoding, segment_count)
VALUES (@tenant_id, @client_reference, @destination, @sender_id, @sender_id_generation, @encoding, @segment_count)
RETURNING id, tenant_id, client_reference, destination, sender_id, encoding, segment_count, status,
          status_reason, accepted_at, status_updated_at;

-- name: InsertMessageBody :exec
INSERT INTO message_bodies (tenant_id, message_id, body) VALUES (@tenant_id, @message_id, @body);

-- name: InsertDispatchJob :exec
INSERT INTO dispatch_jobs (tenant_id, message_id) VALUES (@tenant_id, @message_id);

-- name: InsertStatusHistory :exec
INSERT INTO message_status_history (tenant_id, message_id, from_status, to_status, status_reason, source, attempt_id, receipt_id)
VALUES (@tenant_id, @message_id, @from_status, @to_status, @status_reason, @source, @attempt_id, @receipt_id);

-- name: GetMessage :one
SELECT id, tenant_id, client_reference, destination, sender_id, encoding, segment_count, status,
       status_reason, accepted_at, status_updated_at
FROM messages
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListMessages :many
-- Newest acceptance first; keyset pagination on (accepted_at, id). Optional filters are NULL when
-- not given.
SELECT id, tenant_id, client_reference, destination, sender_id, encoding, segment_count, status,
       status_reason, accepted_at, status_updated_at
FROM messages
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(client_reference)::text IS NULL OR client_reference = sqlc.narg(client_reference)::text)
  AND (sqlc.narg(states)::text[] IS NULL OR status = ANY (sqlc.narg(states)::text[]))
  AND (sqlc.narg(accepted_after)::timestamptz IS NULL OR accepted_at >= sqlc.narg(accepted_after)::timestamptz)
  AND (sqlc.narg(accepted_before)::timestamptz IS NULL OR accepted_at < sqlc.narg(accepted_before)::timestamptz)
  AND (sqlc.narg(cursor_accepted_at)::timestamptz IS NULL
       OR (accepted_at, id) < (sqlc.narg(cursor_accepted_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY accepted_at DESC, id DESC
LIMIT @page_limit;

-- name: ListStatusHistory :many
SELECT from_status, to_status, status_reason, source, attempt_id, receipt_id, occurred_at
FROM message_status_history
WHERE tenant_id = @tenant_id AND message_id = @message_id
ORDER BY occurred_at, id;

-- name: ListSubmissionAttempts :many
SELECT id, attempt_number, provider_id, state, provider_message_ref, provider_result_code, started_at, finished_at
FROM submission_attempts
WHERE tenant_id = @tenant_id AND message_id = @message_id
ORDER BY attempt_number;

-- name: ListMessageReceipts :many
SELECT provider_receipt_id, identity_key, receipt_status, effect, processed_at
FROM message_receipts
WHERE tenant_id = @tenant_id AND message_id = @message_id
ORDER BY processed_at, id;

-- Dispatcher -----------------------------------------------------------------------------------

-- name: CountDueDispatchJobs :one
-- How many of the tenant's jobs are due and unclaimed now, counting at most up_to (the demand of one dispatch
-- cycle, G14-4).
SELECT count(*)::integer AS due
FROM (
    SELECT 1
    FROM dispatch_jobs j
    WHERE j.tenant_id = @tenant_id AND j.completed_at IS NULL AND j.held_at IS NULL AND j.available_at <= now()
      AND (j.lease_expires_at IS NULL OR j.lease_expires_at <= now())
    LIMIT @up_to
) AS d;

-- name: ClaimDispatchJobs :many
-- Claims up to batch_size due jobs of the tenant with a lease: single messages before blast messages, then the oldest
-- due first (G14-3). SKIP LOCKED lets several dispatchers run at once; an expired lease (a crashed dispatcher) makes
-- a job claimable again. Held jobs (R6) are never claimed.
WITH due AS (
    SELECT j.message_id
    FROM dispatch_jobs j
    WHERE j.tenant_id = @tenant_id AND j.completed_at IS NULL AND j.held_at IS NULL AND j.available_at <= now()
      AND (j.lease_expires_at IS NULL OR j.lease_expires_at <= now())
    ORDER BY j.is_blast, j.available_at
    LIMIT @batch_size
    FOR UPDATE SKIP LOCKED
)
UPDATE dispatch_jobs AS j
SET lease_expires_at = now() + make_interval(secs => @lease_seconds::double precision), updated_at = now()
FROM due
WHERE j.tenant_id = @tenant_id AND j.message_id = due.message_id
RETURNING j.message_id;

-- name: LockMessageForDispatch :one
SELECT m.status, m.accepted_at, m.destination, m.sender_id, m.sender_id_generation, m.encoding, m.segment_count, b.body,
       (SELECT count(*) FROM submission_attempts a WHERE a.tenant_id = m.tenant_id AND a.message_id = m.id)::integer AS attempts
FROM messages m
JOIN message_bodies b ON b.tenant_id = m.tenant_id AND b.message_id = m.id
WHERE m.tenant_id = @tenant_id AND m.id = @id
FOR UPDATE OF m;

-- name: LockSenderIDForDispatch :one
-- The dispatch boundary's projection lock (closure specification §1, G8-73), taken after the message lock: a status
-- change waits for the attempt's transaction, and the attempt waits for a status change already under way.
SELECT status, approval_generation
FROM sender_ids
WHERE tenant_id = @tenant_id AND sender_id = @sender_id
FOR SHARE;

-- name: SenderIDBoundaryInstant :one
-- The boundary's instant T, read in a statement after the locks were granted, and whether T is at or past the sender
-- ID's authorization (authorized_until may be 'infinity', so it is compared here, not in Go).
SELECT t.now::timestamptz AS now, COALESCE(s.authorized_until <= t.now, false)::boolean AS past_authorization
FROM (SELECT clock_timestamp() AS now) AS t
LEFT JOIN sender_ids s ON s.tenant_id = @tenant_id AND s.sender_id = @sender_id;

-- name: HoldDispatchJob :exec
-- Marks the job held under its message's sender ID and generation (R6) and releases its lease. While held, the job
-- is never claimed; available_at is its message's expiry, when the expiry step releases it so that the boundary
-- fails it (no expiry: 'infinity').
UPDATE dispatch_jobs
SET held_at = now(), held_sender_id = sqlc.arg(sender_id)::text,
    held_sender_id_generation = sqlc.arg(sender_id_generation)::integer,
    available_at = COALESCE(sqlc.narg(expires_at)::timestamptz, 'infinity'), lease_expires_at = NULL, updated_at = now()
WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: ReleaseHeldDispatchJobs :execrows
-- The release step (R6): clears the held marks of up to batch_size jobs whose hold no longer applies, because their
-- sender ID is approved and authorized again, or it has a later generation (revoked and approved again), or it is
-- revoked. The boundary then decides each message again. The jobs become due at once.
WITH projection AS (
    SELECT s.sender_id,
           CASE WHEN s.status = 'suspended' OR s.authorized_until <= now() THEN s.approval_generation
                ELSE s.approval_generation + 1 END AS release_below
    FROM sender_ids s
    WHERE s.tenant_id = @tenant_id
),
releasable AS (
    SELECT j.message_id
    FROM dispatch_jobs j
    JOIN projection p ON j.held_sender_id = p.sender_id AND j.held_sender_id_generation < p.release_below
    WHERE j.tenant_id = @tenant_id AND j.held_at IS NOT NULL AND j.completed_at IS NULL
    LIMIT @batch_size
    FOR UPDATE OF j SKIP LOCKED
)
UPDATE dispatch_jobs AS j
SET held_at = NULL, held_sender_id = NULL, held_sender_id_generation = NULL, available_at = now(), updated_at = now()
FROM releasable
WHERE j.tenant_id = @tenant_id AND j.message_id = releasable.message_id;

-- name: ReleaseExpiredHeldDispatchJobs :execrows
-- The expiry step (R6): clears the held marks of up to batch_size jobs whose message expired while held, so that
-- the boundary fails them (expired_before_submission).
WITH expired AS (
    SELECT j.message_id
    FROM dispatch_jobs j
    WHERE j.tenant_id = @tenant_id AND j.held_at IS NOT NULL AND j.completed_at IS NULL AND j.available_at <= now()
    ORDER BY j.available_at
    LIMIT @batch_size
    FOR UPDATE OF j SKIP LOCKED
)
UPDATE dispatch_jobs AS j
SET held_at = NULL, held_sender_id = NULL, held_sender_id_generation = NULL, updated_at = now()
FROM expired
WHERE j.tenant_id = @tenant_id AND j.message_id = expired.message_id;

-- name: ListUnfinalizedRevokedGenerations :many
-- The revoked approval generations whose queued messages may still need finalizing (TD-5).
SELECT sender_id, approval_generation
FROM sender_id_generations
WHERE tenant_id = @tenant_id AND revoked_at IS NOT NULL AND finalized_at IS NULL
ORDER BY revoked_at, sender_id, approval_generation;

-- name: LockQueuedMessagesOfGeneration :many
-- One finalization batch (TD-5): queued messages of a revoked generation, skipping messages another dispatcher
-- holds (the boundary rejects those itself).
SELECT id
FROM messages
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND sender_id_generation = @sender_id_generation
  AND status = 'queued'
ORDER BY id
LIMIT @batch_size
FOR UPDATE SKIP LOCKED;

-- name: HasQueuedMessagesOfGeneration :one
SELECT EXISTS (
    SELECT 1 FROM messages
    WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND sender_id_generation = @sender_id_generation
      AND status = 'queued'
) AS found;

-- name: MarkGenerationFinalized :execrows
-- A progress marker only (TD-5): messages of the generation created later (a blast expanded after the revocation)
-- are still rejected at the boundary.
UPDATE sender_id_generations
SET finalized_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND approval_generation = @approval_generation
  AND revoked_at IS NOT NULL AND finalized_at IS NULL;

-- name: StartSubmissionAttempt :one
INSERT INTO submission_attempts (tenant_id, message_id, attempt_number, provider_id)
VALUES (@tenant_id, @message_id, @attempt_number, @provider_id)
RETURNING id;

-- name: FinishSubmissionAttempt :execrows
UPDATE submission_attempts
SET state = @state, provider_message_ref = @provider_message_ref, provider_result_code = @provider_result_code,
    finished_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND state = 'in_progress';

-- name: TransitionMessage :execrows
-- Changes the status only if the message is still in from_status (compare-and-set).
UPDATE messages
SET status = @to_status, status_reason = @status_reason, status_updated_at = now(), updated_at = now(),
    provider_id = COALESCE(sqlc.narg(provider_id)::text, provider_id)
WHERE tenant_id = @tenant_id AND id = @id AND status = @from_status;

-- name: CompleteDispatchJob :exec
UPDATE dispatch_jobs
SET completed_at = now(), lease_expires_at = NULL, updated_at = now()
WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: RescheduleDispatchJob :exec
UPDATE dispatch_jobs
SET available_at = now() + make_interval(secs => @delay_seconds::double precision), lease_expires_at = NULL,
    completed_at = NULL, updated_at = now()
WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: ClaimStaleAttempts :many
-- Attempts still in progress long after the submission timeout: their dispatcher crashed or lost
-- the result. They become uncertain; they are never resubmitted (messaging reliability §4).
SELECT id, message_id
FROM submission_attempts
WHERE tenant_id = @tenant_id AND state = 'in_progress'
  AND started_at < now() - make_interval(secs => @stale_after_seconds::double precision)
ORDER BY started_at
LIMIT @batch_size
FOR UPDATE SKIP LOCKED;

-- name: ClaimOverdueSubmitted :many
-- Submitted messages of a provider without a final report within its reporting window.
SELECT id
FROM messages
WHERE tenant_id = @tenant_id AND status = 'submitted' AND provider_id = @provider_id
  AND status_updated_at < now() - make_interval(secs => @window_seconds::double precision)
ORDER BY status_updated_at
LIMIT @batch_size
FOR UPDATE SKIP LOCKED;

-- Receipts -------------------------------------------------------------------------------------

-- name: InsertProviderReceipt :one
INSERT INTO provider_receipts (provider_id, provider_message_ref, identity_key, receipt_status,
                               provider_status_code, provider_reported_at, raw)
VALUES (@provider_id, @provider_message_ref, @identity_key, @receipt_status,
        @provider_status_code, @provider_reported_at, @raw)
RETURNING id;

-- name: ClaimMatchableReceipts :many
-- Unmatched receipts that correlate with THIS tenant's submission attempts. Row-level security on
-- submission_attempts restricts the join to the tenant in the transaction's context.
SELECT r.id, r.identity_key, r.receipt_status, a.message_id
FROM provider_receipts r
JOIN submission_attempts a
  ON a.tenant_id = @tenant_id AND a.provider_id = r.provider_id AND a.provider_message_ref = r.provider_message_ref
WHERE r.matched_at IS NULL
ORDER BY r.received_at, r.id
LIMIT @batch_size
FOR UPDATE OF r SKIP LOCKED;

-- name: MarkProviderReceiptMatched :exec
-- now() is the start of this transaction. A receipt committed after that moment has a later
-- received_at, so matched_at is never earlier than received_at (ck_provider_receipts__matched_at).
UPDATE provider_receipts SET matched_at = greatest(now(), received_at) WHERE id = @id;

-- name: LockMessageStatus :one
SELECT status FROM messages WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ReceiptIdentitySeen :one
SELECT EXISTS (
    SELECT 1 FROM message_receipts
    WHERE tenant_id = @tenant_id AND message_id = @message_id AND identity_key = @identity_key
) AS seen;

-- name: InsertMessageReceipt :exec
INSERT INTO message_receipts (tenant_id, message_id, provider_receipt_id, identity_key, receipt_status, effect)
VALUES (@tenant_id, @message_id, @provider_receipt_id, @identity_key, @receipt_status, @effect);

-- name: FlagConflictingReports :exec
UPDATE messages SET has_conflicting_reports = true, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;

-- Provider throughput limit (Phase 4 Group 14, G14-2, G14-4). One token bucket per provider in
-- provider_rate_buckets (platform-owned, no tenant data), shared by every dispatcher. The caller locks the row,
-- computes the refill from the database clock and writes the result, in one short transaction.

-- name: SetProviderBucketTxSettings :exec
-- Transaction-local: a database crash can lose at most a fraction of a second of token use (under-use only, the
-- tokens are taken before the hand-off), and a lock wait is bounded.
SELECT set_config('synchronous_commit', 'off', true), set_config('lock_timeout', @lock_timeout::text, true);

-- name: EnsureProviderBucket :exec
INSERT INTO provider_rate_buckets (provider, tokens) VALUES (@provider, @capacity::float8)
ON CONFLICT (provider) DO NOTHING;

-- name: LockProviderBucket :one
SELECT tokens, refilled_at, clock_timestamp()::timestamptz AS now
FROM provider_rate_buckets
WHERE provider = @provider
FOR UPDATE;

-- name: SetProviderBucket :exec
UPDATE provider_rate_buckets
SET tokens = @tokens::float8, refilled_at = @refilled_at, updated_at = now()
WHERE provider = @provider;

-- name: ReturnProviderTokens :exec
-- Returns tokens taken for jobs that another dispatcher claimed first (never above the capacity).
UPDATE provider_rate_buckets
SET tokens = LEAST(@capacity::float8, tokens + @returned::float8), updated_at = now()
WHERE provider = @provider;
