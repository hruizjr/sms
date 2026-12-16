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
-- The lock row serializes every change of one sender ID across organizations (restrict-first ordering, §1). A
-- shared sender ID names its active authorization (8.5b).
SELECT mode, active_authorization_id FROM sender_id_keys WHERE comparison_key = @comparison_key FOR UPDATE;

-- name: ListSenderIDKeyHolders :many
-- authorized_until and expires_at are pgtype.Timestamptz: they may be 'infinity' (sqlc.yaml).
SELECT target_tenant_id, original_value, approval_generation, status, mode, authorization_id, terms_id,
       authorized_until, (authorized_until <= clock_timestamp())::boolean AS expired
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
SELECT status, approval_generation, comparison_key, is_shared,
       authorized_until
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
-- authorized_until is 'infinity' for an exclusive holder and the terms' expiry for a shared one (8.5b).
INSERT INTO sender_ids (tenant_id, sender_id, status, dispatch_ref, approval_generation, generation_ref, comparison_key,
                        authorized_until, is_shared)
VALUES (@tenant_id, @sender_id, 'approved', 'approved', @approval_generation, 'open', @comparison_key,
        COALESCE(sqlc.narg(authorized_until)::timestamptz, 'infinity'), @is_shared);

-- name: ReapproveSenderID :execrows
-- A new approval generation of a revoked sender ID (G8-62: revoked is terminal for one generation).
UPDATE sender_ids
SET status = 'approved', dispatch_ref = 'approved', approval_generation = @approval_generation, generation_ref = 'open',
    comparison_key = @comparison_key, authorized_until = COALESCE(sqlc.narg(authorized_until)::timestamptz, 'infinity'),
    is_shared = @is_shared, status_changed_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status = 'revoked';

-- name: SetSenderIDStatus :execrows
-- Suspends or reinstates the projection, compare-and-set on its status.
UPDATE sender_ids
SET status = @to_status, dispatch_ref = sqlc.narg(dispatch_ref)::text, status_changed_at = now()
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status = @from_status;

-- name: RevokeSenderIDProjection :execrows
UPDATE sender_ids
SET status = 'revoked', dispatch_ref = NULL, generation_ref = 'revoked', comparison_key = NULL, is_shared = false,
    status_changed_at = now()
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
SELECT s.sender_id, s.status, s.approval_generation, s.status_changed_at, s.is_shared,
       s.authorized_until,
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

-- Sharing authorizations (sms_admin; pull request 8.5b; closure specification §1.1, TD-3, TD-17) ----------------
-- The authorization, its terms and members, the registry operations and their steps are platform records. Each
-- step of an operation runs in one organization's transaction (database.DB.InTenantTx) and changes only that
-- organization's holder and rows, with the shared platform records of the same sender ID.

-- name: InsertSenderIDSharingAuthorization :one
INSERT INTO sender_id_sharing_authorizations (comparison_key) VALUES (@comparison_key) RETURNING id;

-- name: GetSenderIDSharingAuthorization :one
SELECT id, comparison_key, state FROM sender_id_sharing_authorizations WHERE id = @id;

-- name: ActivateSenderIDSharingAuthorization :execrows
UPDATE sender_id_sharing_authorizations SET state = 'active', activated_at = now() WHERE id = @id AND state = 'preparing';

-- name: EndSenderIDSharingAuthorization :execrows
UPDATE sender_id_sharing_authorizations SET state = 'ended', ended_at = now() WHERE id = @id AND state = 'active';

-- name: AbandonSenderIDSharingAuthorization :execrows
UPDATE sender_id_sharing_authorizations SET state = 'abandoned', abandoned_at = now() WHERE id = @id AND state = 'preparing';

-- name: SetSenderIDKeyShared :execrows
UPDATE sender_id_keys
SET mode = 'shared', active_authorization_id = @authorization_id, active_authorization_state = 'active', updated_at = now()
WHERE comparison_key = @comparison_key;

-- name: SetSenderIDKeyExclusive :execrows
UPDATE sender_id_keys
SET mode = 'exclusive', active_authorization_id = NULL, active_authorization_state = NULL, updated_at = now()
WHERE comparison_key = @comparison_key;

-- name: InsertSenderIDSharingTerms :one
-- The database trigger serializes on the lock row, requires an active authorization for a renewal and refuses
-- terms shorter than any earlier ones.
INSERT INTO sender_id_sharing_terms (authorization_id, comparison_key, document_reference, document_description,
                                     document_date, approval_party, approval_reference, approval_date, customer_note,
                                     expires_at, recorded_by_admin_id)
VALUES (@authorization_id, @comparison_key, @document_reference, @document_description, @document_date, @approval_party,
        @approval_reference, @approval_date, @customer_note, COALESCE(sqlc.narg(expires_at)::timestamptz, 'infinity'),
        @recorded_by_admin_id)
RETURNING id;

-- name: SupersedeSenderIDSharingTerms :execrows
UPDATE sender_id_sharing_terms SET superseded_at = now() WHERE authorization_id = @authorization_id AND superseded_at IS NULL;

-- name: GetCurrentSenderIDSharingTerms :one
SELECT id, customer_note, expires_at, (expires_at <= clock_timestamp())::boolean AS expired
FROM sender_id_sharing_terms
WHERE authorization_id = @authorization_id AND superseded_at IS NULL;

-- name: InsertSenderIDSharingMember :exec
INSERT INTO sender_id_sharing_members (terms_id, authorization_id, comparison_key, target_tenant_id)
VALUES (@terms_id, @authorization_id, @comparison_key, @target_tenant_id);

-- name: GetSenderIDSharingMember :one
SELECT id FROM sender_id_sharing_members WHERE terms_id = @terms_id AND target_tenant_id = @target_tenant_id;

-- name: InsertSharedSenderIDHolder :exec
INSERT INTO sender_id_holders (comparison_key, target_tenant_id, original_value, approval_generation, status,
                               dispatch_ref, mode, authorization_id, terms_id, member_id, authorized_until)
VALUES (@comparison_key, @target_tenant_id, @original_value, @approval_generation, 'approved', 'approved', 'shared',
        @authorization_id, @terms_id, @member_id, COALESCE(sqlc.narg(authorized_until)::timestamptz, 'infinity'));

-- name: LinkSenderIDHolder :execrows
-- Links one organization's holder to an authorization's terms (linking at activation, or re-linking to renewed
-- terms); its status is kept.
UPDATE sender_id_holders
SET mode = 'shared', authorization_id = @authorization_id, terms_id = @terms_id, member_id = @member_id,
    authorized_until = COALESCE(sqlc.narg(authorized_until)::timestamptz, 'infinity'), updated_at = now()
WHERE comparison_key = @comparison_key AND target_tenant_id = @target_tenant_id;

-- name: ConvertSenderIDHolderToExclusive :execrows
UPDATE sender_id_holders
SET mode = 'exclusive', authorization_id = NULL, terms_id = NULL, member_id = NULL, authorized_until = 'infinity',
    updated_at = now()
WHERE comparison_key = @comparison_key AND target_tenant_id = @target_tenant_id;

-- name: SetSenderIDAuthorization :execrows
-- The projection follows its holder's authorization in the same transaction (P2).
UPDATE sender_ids SET authorized_until = COALESCE(sqlc.narg(authorized_until)::timestamptz, 'infinity'), is_shared = @is_shared
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status <> 'revoked';

-- name: InsertSenderIDRegistryOperation :one
INSERT INTO sender_id_registry_operations (comparison_key, authorization_id, kind, initiated_by_actor_type,
                                           initiated_by_admin_id, initiating_audit_event_id, customer_reason,
                                           provisioning_reference)
VALUES (@comparison_key, @authorization_id, @kind, @initiated_by_actor_type, sqlc.narg(initiated_by_admin_id)::uuid,
        @initiating_audit_event_id, sqlc.narg(customer_reason)::text, sqlc.narg(provisioning_reference)::text)
RETURNING id;

-- name: InsertSenderIDRegistryOperationStep :exec
INSERT INTO sender_id_registry_operation_steps (operation_id, step_number, target_tenant_id, action)
VALUES (@operation_id, @step_number, @target_tenant_id, @action);

-- name: HasSenderIDOperationInProgress :one
SELECT EXISTS (SELECT 1 FROM sender_id_registry_operations WHERE comparison_key = @comparison_key AND state = 'in_progress')
    AS in_progress;

-- name: ListSenderIDOperationsInProgress :many
SELECT id FROM sender_id_registry_operations WHERE state = 'in_progress' ORDER BY created_at, id LIMIT @page_limit;

-- name: LockSenderIDOperation :one
-- One runner at a time per operation; another runner skips it.
SELECT id, comparison_key, authorization_id, kind, state, customer_reason, provisioning_reference
FROM sender_id_registry_operations
WHERE id = @id
FOR UPDATE SKIP LOCKED;

-- name: NextSenderIDOperationStep :one
SELECT step_number, target_tenant_id, action
FROM sender_id_registry_operation_steps
WHERE operation_id = @operation_id AND completed_at IS NULL
ORDER BY step_number
LIMIT 1;

-- name: CompleteSenderIDOperationStep :execrows
UPDATE sender_id_registry_operation_steps SET completed_at = now()
WHERE operation_id = @operation_id AND step_number = @step_number AND completed_at IS NULL;

-- name: FinishSenderIDOperation :execrows
-- Completes or abandons an operation in progress.
UPDATE sender_id_registry_operations SET state = @state, completed_at = now()
WHERE id = @id AND state = 'in_progress';

-- name: GetSenderIDOperationInProgress :one
SELECT id, kind, authorization_id FROM sender_id_registry_operations
WHERE comparison_key = @comparison_key AND state = 'in_progress'
FOR UPDATE;

-- name: ListExpiredSharedSenderIDHolders :many
-- Approved shared holders past their authorization (the expiry sweep, TD-3), of sender IDs without an operation in
-- progress.
SELECT h.comparison_key, h.authorization_id, h.target_tenant_id
FROM sender_id_holders h
WHERE h.mode = 'shared' AND h.status = 'approved' AND h.authorized_until <= clock_timestamp()
  AND NOT EXISTS (SELECT 1 FROM sender_id_registry_operations o
                  WHERE o.comparison_key = h.comparison_key AND o.state = 'in_progress')
ORDER BY h.comparison_key, h.target_tenant_id
LIMIT @page_limit;

-- name: CountStalledSenderIDOperations :one
-- Operations in progress without progress since @before (the alert after 1 hour, closure §1.1).
SELECT count(*)::bigint AS stalled
FROM sender_id_registry_operations o
WHERE o.state = 'in_progress'
  AND GREATEST(o.created_at, COALESCE((SELECT max(s.completed_at) FROM sender_id_registry_operation_steps s
                                       WHERE s.operation_id = o.id), o.created_at)) < @before;

-- name: CountSenderIDSharingAuthorizationsExpiringSoon :one
-- Active authorizations whose current terms end within the alert window (14 days, TD-3) and have not ended yet.
SELECT count(*)::bigint AS expiring
FROM sender_id_sharing_authorizations a
JOIN sender_id_sharing_terms t ON t.authorization_id = a.id AND t.superseded_at IS NULL
WHERE a.state = 'active' AND t.expires_at > clock_timestamp() AND t.expires_at <= @until::timestamptz;

-- name: ListSenderIDSharingAuthorizations :many
-- The authorizations, newest first, with their current (or last) terms.
SELECT a.id, a.comparison_key, a.state, a.created_at, a.activated_at, a.ended_at, a.abandoned_at,
       t.id AS terms_id, t.document_reference, t.document_description, t.document_date, t.approval_party,
       t.approval_reference, t.approval_date, t.customer_note,
       t.expires_at, t.created_at AS terms_recorded_at
FROM sender_id_sharing_authorizations a
JOIN LATERAL (SELECT * FROM sender_id_sharing_terms st WHERE st.authorization_id = a.id
              ORDER BY st.created_at DESC, st.id DESC LIMIT 1) t ON true
ORDER BY a.created_at DESC, a.id DESC
LIMIT @page_limit;

-- name: ListSenderIDSharingMembers :many
SELECT m.terms_id, m.target_tenant_id, tn.display_name
FROM sender_id_sharing_members m
JOIN tenants tn ON tn.id = m.target_tenant_id
WHERE m.terms_id = ANY (@terms_ids::uuid[])
ORDER BY m.terms_id, tn.display_name, m.target_tenant_id;

-- name: ListSenderIDHoldersOfKeys :many
SELECT h.comparison_key, h.target_tenant_id, tn.display_name, h.original_value, h.status, h.mode, h.authorization_id,
       h.authorized_until
FROM sender_id_holders h
JOIN tenants tn ON tn.id = h.target_tenant_id
WHERE h.comparison_key = ANY (@comparison_keys::text[])
ORDER BY h.comparison_key, tn.display_name, h.target_tenant_id;

-- name: ListSenderIDOperationsOfAuthorizations :many
SELECT o.id, o.authorization_id, o.kind, o.state, o.initiated_by_actor_type, o.created_at, o.completed_at,
       (SELECT count(*) FROM sender_id_registry_operation_steps s WHERE s.operation_id = o.id)::integer AS steps,
       (SELECT count(*) FROM sender_id_registry_operation_steps s
        WHERE s.operation_id = o.id AND s.completed_at IS NOT NULL)::integer AS steps_completed
FROM sender_id_registry_operations o
WHERE o.authorization_id = ANY (@authorization_ids::uuid[])
ORDER BY o.created_at DESC, o.id DESC;

-- name: FindPendingSenderIDRequestByKey :one
-- An organization's pending request of a sender ID, compared by key (sms_admin in the organization's context).
SELECT id FROM sender_id_requests
WHERE tenant_id = @tenant_id AND comparison_key = @comparison_key AND status = 'pending';

-- name: LatestSenderIDStatusEvent :one
-- The latest status change of an organization's sender ID: whether a suspension was the expiry sweep's.
SELECT event, actor_type, source
FROM sender_id_lifecycle_events
WHERE tenant_id = @tenant_id AND sender_id = @sender_id AND status_after IS NOT NULL
ORDER BY occurred_at DESC, id DESC
LIMIT 1;
