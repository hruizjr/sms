-- Sender ID lifecycle (internal/senderid, Phase 4 Group 8, pull request 8.5a; closure specification §1 to §3,
-- decision log §25: G8-62 to G8-74).
--
-- Organization-owned rows (sender_ids, sender_id_generations, sender_id_requests, sender_id_lifecycle_events) are
-- read and written inside the organization's transaction-local context (database.DB.InTenantTx) and also filtered
-- by tenant_id explicitly. The platform-owned registry (sender_id_keys, sender_id_holders) has no tenant_id; its
-- rows name the organization as target_tenant_id (G8-52). A transaction writes the rows of one organization only,
-- with that organization's holder and the lock row of the same sender ID (closure specification §1).
--
-- Decisions run as sms_admin; requests and withdrawals as sms_app. Times come from the database clock.

-- Registry (sms_admin) -------------------------------------------------------------------------------------------

-- name: EnsureSenderIDKey :exec
-- Creates the lock row of a comparison key the first time it is used; it is never deleted.
INSERT INTO sender_id_keys (comparison_key, comparison_rule_version)
VALUES (@comparison_key, @comparison_rule_version)
ON CONFLICT (comparison_key) DO NOTHING;

-- name: LockSenderIDKey :one
-- The lock row serializes every change of one sender ID across organizations (restrict-first ordering, §1).
SELECT mode FROM sender_id_keys WHERE comparison_key = @comparison_key FOR UPDATE;

-- name: ListSenderIDKeyHolders :many
SELECT target_tenant_id, original_value, approval_generation, status, mode
FROM sender_id_holders
WHERE comparison_key = @comparison_key
ORDER BY target_tenant_id;

-- name: InsertExclusiveSenderIDHolder :exec
INSERT INTO sender_id_holders (comparison_key, target_tenant_id, original_value, approval_generation, status,
                               dispatch_ref, mode)
VALUES (@comparison_key, @target_tenant_id, @original_value, @approval_generation, 'approved', 'approved', 'exclusive');

-- name: SetSenderIDHolderStatus :execrows
-- Suspends ('suspended', no dispatch reference) or reinstates ('approved') one organization's holder.
UPDATE sender_id_holders
SET status = @status, dispatch_ref = sqlc.narg(dispatch_ref)::text, updated_at = now()
WHERE comparison_key = @comparison_key AND target_tenant_id = @target_tenant_id;

-- name: DeleteSenderIDHolder :execrows
DELETE FROM sender_id_holders WHERE comparison_key = @comparison_key AND target_tenant_id = @target_tenant_id;

-- Projection and generations (sms_admin, in the organization's context) --------------------------------------

-- name: LockSenderIDProjection :one
SELECT status, approval_generation, comparison_key
FROM sender_ids
WHERE tenant_id = @tenant_id AND sender_id = @sender_id
FOR UPDATE;

-- name: InsertSenderIDGeneration :exec
INSERT INTO sender_id_generations (tenant_id, sender_id, approval_generation)
VALUES (@tenant_id, @sender_id, @approval_generation);

-- name: RevokeSenderIDGeneration :execrows
UPDATE sender_id_generations
SET state_ref = 'revoked', revoked_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND approval_generation = @approval_generation
  AND state_ref = 'open';

-- name: InsertApprovedSenderID :exec
INSERT INTO sender_ids (tenant_id, sender_id, status, dispatch_ref, approval_generation, generation_ref, comparison_key,
                        authorized_until)
VALUES (@tenant_id, @sender_id, 'approved', 'approved', @approval_generation, 'open', @comparison_key, 'infinity');

-- name: ReapproveSenderID :execrows
-- A new approval generation of a revoked sender ID (G8-62: revoked is terminal for one generation).
UPDATE sender_ids
SET status = 'approved', dispatch_ref = 'approved', approval_generation = @approval_generation, generation_ref = 'open',
    comparison_key = @comparison_key, authorized_until = 'infinity', status_changed_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status = 'revoked';

-- name: SetSenderIDStatus :execrows
-- Suspends or reinstates the projection, compare-and-set on its status.
UPDATE sender_ids
SET status = @to_status, dispatch_ref = sqlc.narg(dispatch_ref)::text, status_changed_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status = @from_status;

-- name: RevokeSenderIDProjection :execrows
UPDATE sender_ids
SET status = 'revoked', dispatch_ref = NULL, generation_ref = 'revoked', comparison_key = NULL, status_changed_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status IN ('approved', 'suspended');

-- Requests ------------------------------------------------------------------------------------------------------

-- name: InsertSenderIDRequest :one
-- A customer's request (sms_app; source 'portal').
INSERT INTO sender_id_requests (tenant_id, sender_id, comparison_key, comparison_rule_version, purpose, customer_reference,
                                source, requested_by)
VALUES (@tenant_id, @sender_id, @comparison_key, @comparison_rule_version, @purpose, sqlc.narg(customer_reference)::text,
        'portal', @requested_by)
RETURNING id, created_at;

-- name: InsertFixtureSenderIDRequest :one
-- The smsctl development fixture's request (sms_admin; source 'fixture', G8-67), decided at once.
INSERT INTO sender_id_requests (tenant_id, sender_id, comparison_key, comparison_rule_version, purpose, source)
VALUES (@tenant_id, @sender_id, @comparison_key, @comparison_rule_version, @purpose, 'fixture')
RETURNING id;

-- name: DecideSenderIDRequest :one
-- Approves or rejects a pending request (sms_admin), compare-and-set: a second decision finds no pending request.
UPDATE sender_id_requests
SET status = @status, decided_at = clock_timestamp(), customer_reason = sqlc.narg(customer_reason)::text,
    updated_at = clock_timestamp()
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending'
RETURNING sender_id;

-- name: WithdrawSenderIDRequest :one
-- The customer withdraws a pending request (sms_app).
UPDATE sender_id_requests
SET status = 'withdrawn', decided_at = clock_timestamp(), updated_at = clock_timestamp()
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending'
RETURNING sender_id;

-- name: GetSenderIDRequest :one
SELECT id, sender_id, comparison_key, purpose, customer_reference, status, source, customer_reason, created_at,
       decided_at
FROM sender_id_requests
WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountPendingSenderIDRequests :one
SELECT count(*)::integer AS pending FROM sender_id_requests WHERE tenant_id = @tenant_id AND status = 'pending';

-- name: LockSenderIDRequestsOfTenant :exec
-- Serializes the organization's request submissions, so the pending limit holds under concurrency.
SELECT pg_advisory_xact_lock(hashtextextended('sender_id_requests:' || sqlc.arg(tenant_id)::text, 0));

-- name: HoldsSenderIDComparisonKey :one
-- Whether the organization already holds a sender ID with this comparison key (approved or suspended).
SELECT EXISTS (
    SELECT 1 FROM sender_ids
    WHERE tenant_id = @tenant_id AND comparison_key = @comparison_key AND status <> 'revoked'
) AS held;

-- name: ListSenderIDRequests :many
-- The organization's requests, newest first; keyset pagination on (created_at, id).
SELECT id, sender_id, purpose, customer_reference, status, source, customer_reason, created_at, decided_at
FROM sender_id_requests
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(cursor_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;

-- name: ListTenantSenderIDs :many
-- The organization's sender IDs with their status (the portal and admin lists), whether messages can be sent
-- with each now (approved and within its authorization), and the reason for the customer of its latest status
-- change ('' when the operator gave none, G8-70).
SELECT s.sender_id, s.status, s.approval_generation, s.status_changed_at,
       (s.status = 'approved' AND s.authorized_until > clock_timestamp())::boolean AS dispatchable,
       COALESCE((SELECT e.customer_reason
                 FROM sender_id_lifecycle_events e
                 WHERE e.tenant_id = s.tenant_id AND e.sender_id = s.sender_id AND e.status_after IS NOT NULL
                 ORDER BY e.occurred_at DESC, e.id DESC
                 LIMIT 1), '')::text AS customer_reason
FROM sender_ids s
WHERE s.tenant_id = @tenant_id
ORDER BY s.sender_id;

-- History -------------------------------------------------------------------------------------------------------

-- name: InsertSenderIDLifecycleEvent :exec
-- An administrator's or the fixture's transition (sms_admin; no actor ID, G8-70).
INSERT INTO sender_id_lifecycle_events (tenant_id, sender_id, request_id, event, status_before, status_after,
                                        approval_generation, actor_type, source, customer_reason, provisioning_reference)
VALUES (@tenant_id, @sender_id, sqlc.narg(request_id)::uuid, @event, sqlc.narg(status_before)::text,
        sqlc.narg(status_after)::text, sqlc.narg(approval_generation)::integer, @actor_type, @source,
        sqlc.narg(customer_reason)::text, sqlc.narg(provisioning_reference)::text);

-- name: InsertCustomerSenderIDLifecycleEvent :exec
-- A customer's request or withdrawal (sms_app).
INSERT INTO sender_id_lifecycle_events (tenant_id, sender_id, request_id, event, actor_type, actor_id, source)
VALUES (@tenant_id, @sender_id, @request_id, @event, 'portal_user', @actor_id, 'portal');

-- name: ListSenderIDLifecycleEvents :many
-- The organization's most recent lifecycle history, newest first (the admin view, sms_admin in the organization's
-- context; customers see their audit log instead, which never holds the provisioning reference).
SELECT id, sender_id, request_id, event, status_before, status_after, approval_generation, actor_type, source,
       customer_reason, provisioning_reference, occurred_at
FROM sender_id_lifecycle_events
WHERE tenant_id = @tenant_id
ORDER BY occurred_at DESC, id DESC
LIMIT @page_limit;

-- Review queue (sms_admin_review, no organization context; G8-59, G8-74) ----------------------------------------

-- name: ListPendingSenderIDRequestsForReview :many
-- Pending requests of every organization, oldest first, with the organization's name and its current status of
-- the same sender ID ('' when it has none; revoked after an earlier approval, for example); keyset pagination on (created_at, id). Only
-- the columns granted to sms_admin_review are read.
SELECT r.id, r.tenant_id, t.display_name, t.status AS organization_status, r.sender_id, r.comparison_key, r.purpose,
       r.customer_reference, r.created_at,
       COALESCE((SELECT s.status FROM sender_ids s WHERE s.tenant_id = r.tenant_id AND s.sender_id = r.sender_id), '')::text
           AS current_status
FROM sender_id_requests r
JOIN tenants t ON t.id = r.tenant_id
WHERE r.status = 'pending'
  AND (sqlc.narg(cursor_created_at)::timestamptz IS NULL
       OR (r.created_at, r.id) > (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY r.created_at, r.id
LIMIT @page_limit;

-- name: ListSenderIDConflictsForReview :many
-- The conflict indicator (DG-10.7): the current holders (approved or suspended) and the pending requests of the
-- given comparison keys, in every organization, with the organization names (G8-61).
SELECT h.comparison_key, h.target_tenant_id AS tenant_id, t.display_name, h.original_value AS sender_id,
       h.status, NULL::uuid AS request_id
FROM sender_id_holders h
JOIN tenants t ON t.id = h.target_tenant_id
WHERE h.comparison_key = ANY (@comparison_keys::text[])
UNION ALL
SELECT r.comparison_key, r.tenant_id, t.display_name, r.sender_id, 'pending'::text, r.id
FROM sender_id_requests r
JOIN tenants t ON t.id = r.tenant_id
WHERE r.status = 'pending' AND r.comparison_key = ANY (@comparison_keys::text[])
ORDER BY 1, 3, 4;
