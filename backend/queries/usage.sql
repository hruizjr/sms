-- Usage metering and quotas (internal/usage, Phase 4 Group 7; decision log §24). Every query runs inside the
-- tenant's transaction-local context (database.DB.InTenantTx) and also filters by tenant_id explicitly.
-- Usage records and counters are written in the message-acceptance transaction (internal/messaging), so they
-- exist exactly when the message does.

-- name: RecordMessageUsage :one
-- The usage record, the day and month counters (in this order; locked until the transaction ends) and the
-- quotas, in one call (function record_message_usage in the Group 7 migration). NULL quota: none.
SELECT r.day_messages::bigint AS day_messages, r.day_segments::bigint AS day_segments,
       r.month_messages::bigint AS month_messages, r.month_segments::bigint AS month_segments,
       r.daily_messages AS daily_messages, r.monthly_messages AS monthly_messages,
       r.daily_segments AS daily_segments, r.monthly_segments AS monthly_segments
FROM record_message_usage(@tenant_id::uuid, @message_id::uuid, @channel::text, sqlc.narg(api_key_id)::uuid,
                          sqlc.narg(portal_user_id)::uuid, @accepted_at::timestamptz, @usage_date::date,
                          @month_start::date, @encoding::text, @segment_count::integer,
                          @idempotency_reference::bytea, sqlc.narg(request_id)::text) AS r;

-- name: GetUsageQuota :one
SELECT daily_messages, monthly_messages, daily_segments, monthly_segments, updated_at
FROM usage_quotas
WHERE tenant_id = @tenant_id;

-- name: LockUsageQuota :one
SELECT daily_messages, monthly_messages, daily_segments, monthly_segments, updated_at
FROM usage_quotas
WHERE tenant_id = @tenant_id
FOR UPDATE;

-- name: UpsertUsageQuota :exec
INSERT INTO usage_quotas (tenant_id, daily_messages, monthly_messages, daily_segments, monthly_segments)
VALUES (@tenant_id, @daily_messages, @monthly_messages, @daily_segments, @monthly_segments)
ON CONFLICT (tenant_id) DO UPDATE
SET daily_messages = EXCLUDED.daily_messages, monthly_messages = EXCLUDED.monthly_messages,
    daily_segments = EXCLUDED.daily_segments, monthly_segments = EXCLUDED.monthly_segments, updated_at = now();

-- name: ListUsageCounters :many
-- The day counters from day_from and the month counters from month_from, oldest first.
SELECT period, period_start, message_count, segment_count
FROM usage_counters
WHERE tenant_id = @tenant_id
  AND ((period = 'day' AND period_start >= @day_from::date) OR (period = 'month' AND period_start >= @month_from::date))
ORDER BY period, period_start;

-- name: SummarizeMessageUsage :many
-- Usage records per Asia/Manila date from day_from (reconciliation with the counters).
SELECT usage_date, count(*)::bigint AS message_count, sum(segment_count)::bigint AS segment_count
FROM message_usage
WHERE tenant_id = @tenant_id AND usage_date >= @day_from::date
GROUP BY usage_date
ORDER BY usage_date;

-- name: DeleteExpiredUsageCounters :execrows
-- Deletes up to batch_size counters of periods that are no longer retained (G7-22), oldest first. As the
-- rate-limit cleanup: rows chosen with FOR UPDATE SKIP LOCKED (an acceptance holding a counter is skipped,
-- never waited for), the predicate checked again on the locked row. An acceptance only ever touches the
-- current day and month, which are never expired.
DELETE FROM usage_counters AS b
WHERE b.ctid = ANY (ARRAY(
        SELECT c.ctid
        FROM usage_counters AS c
        WHERE c.tenant_id = @tenant_id
          AND ((c.period = 'day' AND c.period_start < @day_before::date)
               OR (c.period = 'month' AND c.period_start < @month_before::date))
        ORDER BY c.period_start
        LIMIT @batch_size
        FOR UPDATE SKIP LOCKED
    ))
  AND b.tenant_id = @tenant_id
  AND ((b.period = 'day' AND b.period_start < @day_before::date)
       OR (b.period = 'month' AND b.period_start < @month_before::date));

-- name: AddToUsageCounter :one
-- Adds a whole blast to one day or month counter (G10-4: the caller adds to the day before the month, the
-- order of record_message_usage) and returns the new totals. The row stays locked until the transaction ends.
INSERT INTO usage_counters AS c (tenant_id, period, period_start, message_count, segment_count)
VALUES (@tenant_id, @period, @period_start, @messages::bigint, @segments::bigint)
ON CONFLICT (tenant_id, period, period_start) DO UPDATE
SET message_count = c.message_count + EXCLUDED.message_count,
    segment_count = c.segment_count + EXCLUDED.segment_count,
    updated_at = now()
RETURNING c.message_count, c.segment_count;
