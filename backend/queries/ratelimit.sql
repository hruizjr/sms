-- Request-rate limits of the public API (internal/ratelimit, Phase 4 Group 7; decision log §24). Every query
-- runs inside the tenant's transaction-local context (database.DB.InTenantTx) and also filters by tenant_id
-- explicitly. The buckets of a request are locked (key, then organization) and changed by one function call,
-- so concurrent requests on any number of API instances are serialized on the rows and never take more tokens
-- than a bucket holds. A refill is computed from the elapsed time at the policy in effect (the override row,
-- or the default passed in); an instance whose clock is behind the row's adds none, and refilled_at never moves
-- backwards.

-- name: TakeRateTokens :one
-- One token of the API key's bucket (api_key_id NULL: none, for portal submissions) and of the organization's
-- bucket, both or neither (function take_rate_tokens in the Group 7 migration: lock order key, then
-- organization; lock_timeout and synchronous_commit set for the transaction).
-- Without a key, key_available is +Infinity and key_rate 0.
SELECT t.allowed::boolean AS allowed, COALESCE(t.key_available, 'Infinity')::float8 AS key_available,
       COALESCE(t.key_rate, 0)::integer AS key_rate,
       t.org_available::float8 AS org_available, t.org_rate::integer AS org_rate
FROM take_rate_tokens(@tenant_id::uuid, sqlc.narg(api_key_id)::uuid, @operation::text, @now::timestamptz,
                      @lock_timeout::text, @key_default_rate::integer, @key_default_capacity::integer,
                      @org_default_rate::integer, @org_default_capacity::integer) AS t;

-- Policies (smsctl). -------------------------------------------------------------------------------------

-- name: IsAPIKeyActive :one
SELECT EXISTS (
    SELECT 1 FROM api_keys WHERE tenant_id = @tenant_id AND id = @id AND revoked_at IS NULL
) AS active;

-- name: ListOrganizationRateLimits :many
SELECT operation, requests_per_second, capacity, updated_at
FROM organization_rate_limits
WHERE tenant_id = @tenant_id
ORDER BY operation
FOR UPDATE;

-- name: ListAPIKeyRateLimits :many
SELECT operation, requests_per_second, capacity, updated_at
FROM api_key_rate_limits
WHERE tenant_id = @tenant_id AND api_key_id = @api_key_id
ORDER BY operation
FOR UPDATE;

-- name: UpsertOrganizationRateLimit :exec
INSERT INTO organization_rate_limits (tenant_id, operation, requests_per_second, capacity)
VALUES (@tenant_id, @operation, @requests_per_second, @capacity)
ON CONFLICT (tenant_id, operation) DO UPDATE
SET requests_per_second = EXCLUDED.requests_per_second, capacity = EXCLUDED.capacity, updated_at = now();

-- name: UpsertAPIKeyRateLimit :exec
INSERT INTO api_key_rate_limits (tenant_id, api_key_id, operation, requests_per_second, capacity)
VALUES (@tenant_id, @api_key_id, @operation, @requests_per_second, @capacity)
ON CONFLICT (tenant_id, api_key_id, operation) DO UPDATE
SET requests_per_second = EXCLUDED.requests_per_second, capacity = EXCLUDED.capacity, updated_at = now();

-- name: DeleteOrganizationRateLimit :execrows
DELETE FROM organization_rate_limits WHERE tenant_id = @tenant_id AND operation = @operation;

-- name: DeleteAPIKeyRateLimit :execrows
DELETE FROM api_key_rate_limits WHERE tenant_id = @tenant_id AND api_key_id = @api_key_id AND operation = @operation;

-- Cleanup (ratelimit.Limiter.Cleanup), per tenant. Each statement deletes one bounded batch and commits on its
-- own. The rows of a batch are chosen with FOR UPDATE SKIP LOCKED, so cleanup never waits for a bucket that a
-- request holds (or another instance's cleanup): it skips the row and a later cycle takes it. A request may
-- wait for the milliseconds of one batch, but cleanup never waits for a request, so the two cannot deadlock.
-- The DELETE repeats the predicate on the locked row as a second check. ctid identifies a row locked by the
-- batch's own statement, which no other transaction can move until the statement ends.

-- name: DeleteFullOrganizationRateBuckets :execrows
-- Buckets that have refilled completely under the policy they last used (an absent bucket is a full one).
DELETE FROM organization_rate_buckets AS b
WHERE b.ctid = ANY (ARRAY(
        SELECT c.ctid
        FROM organization_rate_buckets AS c
        WHERE c.tenant_id = @tenant_id
          AND c.refilled_at + make_interval(secs => (c.capacity - c.tokens) / c.requests_per_second) <= @now::timestamptz
        LIMIT @batch_size
        FOR UPDATE SKIP LOCKED
    ))
  AND b.tenant_id = @tenant_id
  AND b.refilled_at + make_interval(secs => (b.capacity - b.tokens) / b.requests_per_second) <= @now::timestamptz;

-- name: DeleteIdleAPIKeyRateBuckets :execrows
-- Buckets that are full again, and every bucket of a revoked key (it can never be used again).
DELETE FROM api_key_rate_buckets AS b
WHERE b.ctid = ANY (ARRAY(
        SELECT c.ctid
        FROM api_key_rate_buckets AS c
        WHERE c.tenant_id = @tenant_id
          AND (c.refilled_at + make_interval(secs => (c.capacity - c.tokens) / c.requests_per_second) <= @now::timestamptz
               OR EXISTS (SELECT 1 FROM api_keys k
                          WHERE k.tenant_id = c.tenant_id AND k.id = c.api_key_id AND k.revoked_at IS NOT NULL))
        LIMIT @batch_size
        FOR UPDATE OF c SKIP LOCKED
    ))
  AND b.tenant_id = @tenant_id
  AND (b.refilled_at + make_interval(secs => (b.capacity - b.tokens) / b.requests_per_second) <= @now::timestamptz
       OR EXISTS (SELECT 1 FROM api_keys k
                  WHERE k.tenant_id = b.tenant_id AND k.id = b.api_key_id AND k.revoked_at IS NOT NULL));
