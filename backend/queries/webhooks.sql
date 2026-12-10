-- Status callbacks (internal/webhook, Phase 4 Group 12). Every query runs inside the tenant's transaction-local
-- context (database.DB.InTenantTx) and also filters by tenant_id explicitly; row-level security is the second line
-- of defence. Times come from the database clock.

-- Endpoints -----------------------------------------------------------------------------------------------------

-- name: LockWebhookEndpoints :exec
-- Serializes changes to the organization's endpoint list for the rest of the transaction (the limit of 5, G12-1).
-- tenant_key is the tenant ID in its text form.
SELECT pg_advisory_xact_lock(hashtextextended('webhook_endpoints:' || @tenant_key::text, 0));

-- name: CountWebhookEndpoints :one
SELECT count(*)::int AS endpoint_count FROM webhook_endpoints WHERE tenant_id = @tenant_id;

-- name: InsertWebhookEndpoint :one
INSERT INTO webhook_endpoints (tenant_id, url, description, secret_ciphertext, created_by)
VALUES (@tenant_id, @url, sqlc.narg(description), @secret_ciphertext, @created_by)
RETURNING id, url, description, is_enabled, created_at, updated_at, secret_rotated_at;

-- name: ListWebhookEndpoints :many
-- The organization's endpoints, oldest first.
SELECT id, url, description, is_enabled, created_at, updated_at, secret_rotated_at
FROM webhook_endpoints
WHERE tenant_id = @tenant_id
ORDER BY created_at, id;

-- name: GetWebhookEndpointForUpdate :one
SELECT id, url, description, is_enabled, created_at, updated_at, secret_rotated_at
FROM webhook_endpoints
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: UpdateWebhookEndpoint :one
UPDATE webhook_endpoints
SET description = sqlc.narg(description), is_enabled = @is_enabled, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING id, url, description, is_enabled, created_at, updated_at, secret_rotated_at;

-- name: RotateWebhookEndpointSecret :one
UPDATE webhook_endpoints
SET secret_ciphertext = @secret_ciphertext, secret_rotated_at = now(), updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
RETURNING id, url, description, is_enabled, created_at, updated_at, secret_rotated_at;

-- name: DeleteWebhookEndpoint :one
-- Deletes the endpoint; its deliveries are deleted with it (ON DELETE CASCADE).
DELETE FROM webhook_endpoints
WHERE tenant_id = @tenant_id AND id = @id
RETURNING url;

-- name: FailPendingWebhookDeliveriesOfDisabledEndpoints :execrows
-- Pending deliveries of disabled endpoints are not sent (G12-8). Run when an endpoint is disabled and by the
-- delivery worker, which also catches an event recorded concurrently with the disabling.
UPDATE webhook_deliveries d
SET state = 'failed', last_error = 'endpoint_disabled', completed_at = now()
FROM webhook_endpoints e
WHERE d.tenant_id = @tenant_id AND e.tenant_id = d.tenant_id AND e.id = d.endpoint_id
  AND d.state = 'pending' AND NOT e.is_enabled;

-- Events --------------------------------------------------------------------------------------------------------

-- name: RecordMessageStatusEvent :exec
-- Records a change of a message's customer-visible status (G12-2), in the caller's transaction, with one pending
-- delivery for each enabled endpoint of the organization. Nothing is recorded when there is none.
WITH endpoints AS (
    SELECT e.id FROM webhook_endpoints e WHERE e.tenant_id = @tenant_id::uuid AND e.is_enabled
), event AS (
    INSERT INTO webhook_events (tenant_id, event_type, message_id, status, status_reason, status_updated_at)
    SELECT @tenant_id::uuid, 'message.status_changed', @message_id::uuid, @status::text, sqlc.narg(status_reason)::text, now()
    WHERE EXISTS (SELECT 1 FROM endpoints)
    RETURNING id, created_at
)
INSERT INTO webhook_deliveries (tenant_id, event_id, endpoint_id, expires_at)
SELECT @tenant_id::uuid, event.id, endpoints.id, event.created_at + make_interval(secs => @retry_window_seconds::double precision)
FROM event CROSS JOIN endpoints;

-- name: RecordWebhookTestEvent :one
-- Records a test event for one endpoint and its pending delivery.
WITH event AS (
    INSERT INTO webhook_events (tenant_id, event_type)
    VALUES (@tenant_id::uuid, 'webhook.test')
    RETURNING id, created_at
)
INSERT INTO webhook_deliveries (tenant_id, event_id, endpoint_id, expires_at)
SELECT @tenant_id::uuid, event.id, @endpoint_id::uuid, event.created_at + make_interval(secs => @retry_window_seconds::double precision)
FROM event
RETURNING event_id;

-- Delivery ------------------------------------------------------------------------------------------------------

-- name: ClaimDueWebhookDeliveries :many
-- Claims the organization's due deliveries of enabled endpoints: each claimed delivery counts one more attempt and
-- is not due again until its lease ends, so a crash before the outcome is recorded causes a retry (at-least-once,
-- G12-3, G12-8).
WITH due AS (
    SELECT d.id
    FROM webhook_deliveries d
    JOIN webhook_endpoints e ON e.tenant_id = d.tenant_id AND e.id = d.endpoint_id
    WHERE d.tenant_id = @tenant_id AND d.state = 'pending' AND d.next_attempt_at <= now() AND e.is_enabled
    ORDER BY d.next_attempt_at
    LIMIT @batch_size
    FOR UPDATE OF d SKIP LOCKED
)
UPDATE webhook_deliveries d
SET attempt_count = d.attempt_count + 1, last_attempt_at = now(),
    next_attempt_at = now() + make_interval(secs => @lease_seconds::double precision)
FROM due
WHERE d.tenant_id = @tenant_id AND d.id = due.id
RETURNING d.id;

-- name: GetWebhookDeliveryRequests :many
-- What is needed to send the claimed deliveries: the endpoint and its sealed secret, the event and, for a status
-- event, the message's identifying fields (never its text).
SELECT d.id, d.attempt_count, d.expires_at, e.url, e.secret_ciphertext,
       ev.id AS event_id, ev.event_type, ev.created_at AS event_created_at,
       ev.status, ev.status_reason, ev.status_updated_at,
       ev.message_id, m.client_reference, m.destination, m.sender_id, m.blast_id
FROM webhook_deliveries d
JOIN webhook_endpoints e ON e.tenant_id = d.tenant_id AND e.id = d.endpoint_id
JOIN webhook_events ev ON ev.tenant_id = d.tenant_id AND ev.id = d.event_id
LEFT JOIN messages m ON m.tenant_id = ev.tenant_id AND m.id = ev.message_id
WHERE d.tenant_id = @tenant_id AND d.id = ANY(@ids::uuid[]);

-- name: MarkWebhookDeliveryDelivered :execrows
-- Records a successful attempt. attempt_count fences a stale outcome: a delivery claimed again after its lease
-- ended belongs to the newer attempt.
UPDATE webhook_deliveries
SET state = 'delivered', completed_at = now(), last_response_status = @last_response_status, last_error = NULL
WHERE tenant_id = @tenant_id AND id = @id AND state = 'pending' AND attempt_count = @attempt_count;

-- name: ScheduleWebhookDeliveryRetry :execrows
-- Records a failed attempt and when to try again; the delivery fails for good once the next attempt would be at or
-- after expires_at.
UPDATE webhook_deliveries
SET last_response_status = sqlc.narg(last_response_status), last_error = @last_error,
    state = CASE WHEN now() + make_interval(secs => @retry_after_seconds::double precision) >= expires_at THEN 'failed' ELSE 'pending' END,
    completed_at = CASE WHEN now() + make_interval(secs => @retry_after_seconds::double precision) >= expires_at THEN now() END,
    next_attempt_at = now() + make_interval(secs => @retry_after_seconds::double precision)
WHERE tenant_id = @tenant_id AND id = @id AND state = 'pending' AND attempt_count = @attempt_count;

-- Delivery log --------------------------------------------------------------------------------------------------

-- name: ListWebhookDeliveries :many
-- One endpoint's deliveries, newest first; keyset pagination on (created_at, id).
SELECT d.id, d.state, d.attempt_count, d.next_attempt_at, d.last_attempt_at, d.last_response_status, d.last_error,
       d.completed_at, d.created_at, ev.id AS event_id, ev.event_type, ev.message_id, ev.status
FROM webhook_deliveries d
JOIN webhook_events ev ON ev.tenant_id = d.tenant_id AND ev.id = d.event_id
WHERE d.tenant_id = @tenant_id AND d.endpoint_id = @endpoint_id
  AND (sqlc.narg(cursor_created_at)::timestamptz IS NULL
       OR (d.created_at, d.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY d.created_at DESC, d.id DESC
LIMIT @page_limit;
