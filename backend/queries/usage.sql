-- Usage metering and quotas (internal/usage, Phase 4 Group 7; decision log §24). Every query runs inside the
-- tenant's transaction-local context (database.DB.InTenantTx) and also filters by tenant_id explicitly.
-- Usage records and counters are written in the message-acceptance transaction (internal/messaging), so they
-- exist exactly when the message does.

-- name: InsertMessageUsage :exec
INSERT INTO message_usage (tenant_id, message_id, channel, api_key_id, portal_user_id, accepted_at, usage_date,
                           encoding, segment_count, idempotency_reference, request_id)
VALUES (@tenant_id, @message_id, @channel, @api_key_id, @portal_user_id, @accepted_at, @usage_date,
        @encoding, @segment_count, @idempotency_reference, @request_id);

-- name: AddUsageCounter :one
-- Adds one message of segment_count segments to the counter of the period, creating it at zero first, and
-- returns the new totals. The row stays locked until the acceptance transaction ends, so concurrent
-- acceptances of the organization are counted one after another and each sees every committed one.
INSERT INTO usage_counters AS c (tenant_id, period, period_start, message_count, segment_count)
VALUES (@tenant_id, @period, @period_start, 1, @segment_count)
ON CONFLICT (tenant_id, period, period_start) DO UPDATE
SET message_count = c.message_count + 1,
    segment_count = c.segment_count + EXCLUDED.segment_count,
    updated_at = now()
RETURNING message_count, segment_count;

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
