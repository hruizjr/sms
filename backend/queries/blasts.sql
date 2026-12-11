-- SMS blasts (internal/messaging, Phase 4 Group 10). Every query runs inside the tenant's transaction-local
-- context (database.DB.InTenantTx) and also filters by tenant_id explicitly; row-level security is the second
-- line of defence. Times come from the database clock.

-- name: GetLiveBlastIdempotencyRecord :one
SELECT request_fingerprint, blast_id
FROM idempotency_keys
WHERE tenant_id = @tenant_id AND operation = 'create_blast' AND idempotency_key = @idempotency_key
  AND expires_at > now();

-- name: RecordBlastIdempotencyKey :one
-- As RecordIdempotencyKey: inserts the record or replaces an expired one, and returns no row if a live record exists.
INSERT INTO idempotency_keys (tenant_id, operation, idempotency_key, request_fingerprint, blast_id, expires_at)
VALUES (@tenant_id, @operation, @idempotency_key, @request_fingerprint, @blast_id,
        now() + make_interval(secs => @retention_seconds::double precision))
ON CONFLICT (tenant_id, operation, idempotency_key) DO UPDATE
SET request_fingerprint = EXCLUDED.request_fingerprint,
    blast_id = EXCLUDED.blast_id,
    created_at = now(),
    expires_at = EXCLUDED.expires_at
WHERE idempotency_keys.expires_at <= now()
RETURNING blast_id;

-- name: InsertBlast :one
INSERT INTO blasts (tenant_id, client_reference, sender_id, sender_id_generation, encoding, segment_count, recipient_count,
                    duplicate_count, opted_out_count, channel, api_key_id, portal_user_id, idempotency_reference, request_id)
VALUES (@tenant_id, @client_reference, @sender_id, @sender_id_generation, @encoding, @segment_count, @recipient_count, @duplicate_count,
        @opted_out_count, @channel, @api_key_id, @portal_user_id, @idempotency_reference, @request_id)
RETURNING id, accepted_at;

-- name: InsertBlastBody :exec
INSERT INTO blast_bodies (tenant_id, blast_id, body) VALUES (@tenant_id, @blast_id, @body);

-- name: InsertBlastRecipients :execrows
-- The distinct recipients, numbered from 1 in the order given, then the entries skipped because they are on an
-- opt-out list (G11-2), numbered after them and marked opted_out.
INSERT INTO blast_recipients (tenant_id, blast_id, position, destination, opted_out)
SELECT @tenant_id::uuid, @blast_id::uuid, r.position::integer, r.destination,
       r.position > cardinality(@destinations::text[])
FROM unnest(@destinations::text[] || @opted_out_destinations::text[]) WITH ORDINALITY AS r(destination, position);

-- name: GetBlast :one
SELECT id, client_reference, sender_id, encoding, segment_count, recipient_count, duplicate_count, opted_out_count,
       channel, accepted_at, messages_created, expanded_at
FROM blasts
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListBlasts :many
-- Newest acceptance first; keyset pagination on (accepted_at, id).
SELECT id, client_reference, sender_id, encoding, segment_count, recipient_count, duplicate_count, opted_out_count,
       channel, accepted_at, messages_created, expanded_at
FROM blasts
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(cursor_accepted_at)::timestamptz IS NULL
       OR (accepted_at, id) < (sqlc.narg(cursor_accepted_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY accepted_at DESC, id DESC
LIMIT @page_limit;

-- name: CountBlastMessagesByStatus :many
-- The blast's created messages per internal state (index ix_messages__tenant_id_blast_id_status).
SELECT status, count(*)::bigint AS message_count
FROM messages
WHERE tenant_id = @tenant_id AND blast_id = @blast_id
GROUP BY status;

-- name: HasBlastMessagesInStates :one
SELECT EXISTS (
    SELECT 1 FROM messages
    WHERE tenant_id = @tenant_id AND blast_id = @blast_id AND status = ANY (@states::text[])
) AS found;

-- name: ListBlastRecipients :many
-- The blast's recipients in request order from after_position, with their message when it exists. An
-- optional state filter (NULL: all) keeps only recipients whose message is in one of the states, also those
-- without a message yet when include_uncreated is true (they are shown as accepted), and the skipped opted-out
-- entries when include_opted_out is true (they are shown as rejected, G11-2).
SELECT r.position, r.destination, r.opted_out, m.id AS message_id, m.status, m.status_reason, m.status_updated_at
FROM blast_recipients r
LEFT JOIN messages m ON m.tenant_id = r.tenant_id AND m.id = r.message_id
WHERE r.tenant_id = @tenant_id AND r.blast_id = @blast_id AND r.position > @after_position
  AND (sqlc.narg(states)::text[] IS NULL OR m.status = ANY (sqlc.narg(states)::text[])
       OR (m.id IS NULL AND NOT r.opted_out AND @include_uncreated::boolean)
       OR (r.opted_out AND @include_opted_out::boolean))
ORDER BY r.position
LIMIT @page_limit;

-- name: ClaimExpandingBlast :one
-- The oldest blast whose messages are not all created, locked for one chunk. Its progress (messages_created)
-- is read under the lock, so two dispatchers never create the same chunk: a blast locked by another
-- dispatcher is skipped.
SELECT b.id, b.sender_id, b.sender_id_generation, b.encoding, b.segment_count, b.recipient_count, b.channel, b.api_key_id, b.portal_user_id,
       b.idempotency_reference, b.request_id, b.accepted_at, b.messages_created, bb.body
FROM blasts b
JOIN blast_bodies bb ON bb.tenant_id = b.tenant_id AND bb.blast_id = b.id
WHERE b.tenant_id = @tenant_id AND b.expanded_at IS NULL
ORDER BY b.accepted_at, b.id
LIMIT 1
FOR NO KEY UPDATE OF b SKIP LOCKED;

-- name: ExpandBlastChunk :one
-- Creates the messages of the recipients at positions first_position to last_position, with
-- their bodies, dispatch jobs, first status history entry and usage records, and links each recipient to its
-- message, in one statement. The usage records do not touch the counters: the whole blast was added to them
-- at acceptance (G10-4). Returns the number of messages created.
WITH chunk AS (
    SELECT r.position, r.destination
    FROM blast_recipients r
    WHERE r.tenant_id = @tenant_id::uuid AND r.blast_id = @blast_id::uuid
      AND r.position BETWEEN @first_position::integer AND @last_position::integer
),
created AS (
    INSERT INTO messages (tenant_id, destination, sender_id, sender_id_generation, encoding, segment_count, accepted_at, blast_id)
    SELECT @tenant_id::uuid, c.destination, @sender_id::text, @sender_id_generation::integer, @encoding::text, @segment_count::integer, @accepted_at::timestamptz, @blast_id::uuid
    FROM chunk c
    ORDER BY c.position
    RETURNING id, destination
),
bodies AS (
    INSERT INTO message_bodies (tenant_id, message_id, body)
    SELECT @tenant_id::uuid, created.id, @body::text FROM created
),
jobs AS (
    INSERT INTO dispatch_jobs (tenant_id, message_id, is_blast)
    SELECT @tenant_id::uuid, created.id, true FROM created
),
history AS (
    INSERT INTO message_status_history (tenant_id, message_id, to_status, source)
    SELECT @tenant_id::uuid, created.id, 'queued', 'api' FROM created
),
metered AS (
    INSERT INTO message_usage (tenant_id, message_id, channel, api_key_id, portal_user_id, accepted_at, usage_date,
                               encoding, segment_count, idempotency_reference, request_id)
    SELECT @tenant_id::uuid, created.id, @channel::text, @api_key_id::uuid, @portal_user_id::uuid,
           @accepted_at::timestamptz, @usage_date::date, @encoding::text, @segment_count::integer, @idempotency_reference::bytea, sqlc.narg(request_id)::text
    FROM created
),
linked AS (
    UPDATE blast_recipients r
    SET message_id = created.id
    FROM created
    WHERE r.tenant_id = @tenant_id::uuid AND r.blast_id = @blast_id::uuid AND r.destination = created.destination
)
SELECT count(*)::integer AS created FROM created;

-- name: AdvanceBlastExpansion :exec
UPDATE blasts
SET messages_created = messages_created + @created::integer,
    expanded_at = CASE WHEN messages_created + @created::integer = recipient_count THEN now() END,
    updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;
