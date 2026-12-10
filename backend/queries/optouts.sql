-- Opt-out lists (internal/optout and internal/messaging, Phase 4 Group 11). Queries on an organization's list
-- run inside the tenant's transaction-local context (database.DB.InTenantTx) and also filter by tenant_id
-- explicitly; row-level security is the second line of defence. The platform-wide list belongs to no
-- organization. Times come from the database clock.

-- name: IsOptedOut :one
-- Whether the number is on the platform-wide list or on the organization's list.
SELECT EXISTS (
    SELECT 1 FROM platform_opt_outs p WHERE p.phone_number = @phone_number::text
    UNION ALL
    SELECT 1 FROM opt_outs o WHERE o.tenant_id = @tenant_id::uuid AND o.phone_number = @phone_number::text
) AS opted_out;

-- name: FilterOptedOut :many
-- The numbers among phone_numbers that are on the platform-wide list or on the organization's list.
SELECT n.phone_number::text AS phone_number
FROM unnest(@phone_numbers::text[]) AS n(phone_number)
WHERE EXISTS (SELECT 1 FROM platform_opt_outs p WHERE p.phone_number = n.phone_number)
   OR EXISTS (SELECT 1 FROM opt_outs o WHERE o.tenant_id = @tenant_id::uuid AND o.phone_number = n.phone_number);

-- name: AddOptOuts :execrows
-- Adds the numbers to the organization's list; numbers already on it are left as they are. Returns how many
-- were added.
INSERT INTO opt_outs (tenant_id, phone_number, channel, portal_user_id, api_key_id)
SELECT @tenant_id::uuid, n.phone_number, @channel::text, sqlc.narg(portal_user_id)::uuid, sqlc.narg(api_key_id)::uuid
FROM unnest(@phone_numbers::text[]) AS n(phone_number)
ON CONFLICT (tenant_id, phone_number) DO NOTHING;

-- name: ListOptOuts :many
-- The organization's list, newest first; keyset pagination on (created_at, id). An optional exact number
-- filter (NULL: all). A number added in the portal carries the adding user's email address.
SELECT o.id, o.phone_number, o.channel, o.portal_user_id, o.api_key_id, o.created_at, u.email AS portal_user_email
FROM opt_outs o
LEFT JOIN portal_users u ON u.tenant_id = o.tenant_id AND u.id = o.portal_user_id
WHERE o.tenant_id = @tenant_id
  AND (sqlc.narg(phone_number)::text IS NULL OR o.phone_number = sqlc.narg(phone_number)::text)
  AND (sqlc.narg(cursor_created_at)::timestamptz IS NULL
       OR (o.created_at, o.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY o.created_at DESC, o.id DESC
LIMIT @page_limit;

-- name: DeleteOptOut :one
-- Removes one entry of the organization's list and returns its number.
DELETE FROM opt_outs
WHERE tenant_id = @tenant_id AND id = @id
RETURNING phone_number;

-- name: AddPlatformOptOuts :execrows
INSERT INTO platform_opt_outs (phone_number)
SELECT n.phone_number FROM unnest(@phone_numbers::text[]) AS n(phone_number)
ON CONFLICT (phone_number) DO NOTHING;

-- name: DeletePlatformOptOut :execrows
DELETE FROM platform_opt_outs WHERE phone_number = @phone_number;

-- name: ListPlatformOptOuts :many
-- The platform-wide list in number order, from after the given number ('' for the first page).
SELECT phone_number, created_at
FROM platform_opt_outs
WHERE phone_number > @after_phone_number
ORDER BY phone_number
LIMIT @page_limit;
