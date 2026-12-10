-- Prepaid credits (internal/billing, Phase 4 Group 13). Every query runs inside the tenant's transaction-local
-- context (database.DB.InTenantTx) and also filters by tenant_id explicitly; row-level security is the second line
-- of defence. Amounts and rates are whole numbers of ₱0.0001 (G13-1). Times come from the database clock.

-- Rates ---------------------------------------------------------------------------------------------------------

-- name: GetCurrentBillingRate :one
-- The organization's current rate: its newest version (G13-3).
SELECT id, rate_units, created_at
FROM billing_rates
WHERE tenant_id = @tenant_id
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: InsertBillingRate :one
INSERT INTO billing_rates (tenant_id, rate_units)
VALUES (@tenant_id, @rate_units)
RETURNING id, rate_units, created_at;

-- Balance -------------------------------------------------------------------------------------------------------

-- name: EnsureBillingBalance :exec
-- Creates the organization's balance (zero) if it has none yet.
INSERT INTO billing_balances (tenant_id) VALUES (@tenant_id)
ON CONFLICT (tenant_id) DO NOTHING;

-- name: GetBillingBalance :one
SELECT available_units, reserved_units, updated_at
FROM billing_balances
WHERE tenant_id = @tenant_id;

-- name: AddAvailableBalance :one
-- A top-up (positive) or an adjustment (positive or negative). No row when the result would be negative.
UPDATE billing_balances
SET available_units = available_units + @amount_units, updated_at = now()
WHERE tenant_id = @tenant_id AND available_units + @amount_units >= 0
RETURNING available_units, reserved_units;

-- name: ReserveBalance :one
-- Moves amount_units from available to reserved (G13-4). No row when the available balance is lower (G13-5), or
-- when the organization has no balance. The row lock serializes concurrent reservations.
UPDATE billing_balances
SET available_units = available_units - @amount_units, reserved_units = reserved_units + @amount_units, updated_at = now()
WHERE tenant_id = @tenant_id AND available_units >= @amount_units
RETURNING available_units, reserved_units;

-- name: ChargeReservedBalance :one
-- A reserved amount is paid for: it leaves the reserved balance (G13-4).
UPDATE billing_balances
SET reserved_units = reserved_units - @amount_units, updated_at = now()
WHERE tenant_id = @tenant_id
RETURNING available_units, reserved_units;

-- name: ReleaseReservedBalance :one
-- A reserved amount returns to the available balance (G13-4).
UPDATE billing_balances
SET reserved_units = reserved_units - @amount_units, available_units = available_units + @amount_units, updated_at = now()
WHERE tenant_id = @tenant_id
RETURNING available_units, reserved_units;

-- Ledger --------------------------------------------------------------------------------------------------------

-- name: InsertBillingLedgerEntry :one
INSERT INTO billing_ledger_entries (tenant_id, entry_type, amount_units, available_after, reserved_after, message_id,
                                    blast_id, rate_id, reference, reason)
VALUES (@tenant_id, @entry_type, @amount_units, @available_after, @reserved_after, sqlc.narg(message_id),
        sqlc.narg(blast_id), sqlc.narg(rate_id), sqlc.narg(reference), sqlc.narg(reason))
RETURNING id, created_at;

-- name: TopUpReferenceExists :one
SELECT EXISTS (
    SELECT 1 FROM billing_ledger_entries
    WHERE tenant_id = @tenant_id AND entry_type = 'top_up' AND reference = @reference
) AS used;

-- name: ListBillingLedgerEntries :many
-- The ledger history, newest first; keyset pagination on (created_at, id).
SELECT id, entry_type, amount_units, available_after, reserved_after, message_id, blast_id, reference, reason, created_at
FROM billing_ledger_entries
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(cursor_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;

-- name: SumBillingLedger :one
-- The balance that the ledger entries add up to (G13-2), to check the balance row against.
SELECT
    coalesce(sum(CASE entry_type WHEN 'top_up' THEN amount_units WHEN 'adjustment' THEN amount_units
                                 WHEN 'reservation' THEN -amount_units WHEN 'release' THEN amount_units ELSE 0 END), 0)::bigint AS available_units,
    coalesce(sum(CASE entry_type WHEN 'reservation' THEN amount_units WHEN 'charge' THEN -amount_units
                                 WHEN 'release' THEN -amount_units ELSE 0 END), 0)::bigint AS reserved_units,
    count(*)::bigint AS entry_count
FROM billing_ledger_entries
WHERE tenant_id = @tenant_id;

-- Message charges -----------------------------------------------------------------------------------------------

-- name: InsertMessageCharge :exec
INSERT INTO message_charges (tenant_id, message_id, rate_id, amount_units, blast_id)
VALUES (@tenant_id, @message_id, @rate_id, @amount_units, sqlc.narg(blast_id));

-- name: InsertBlastMessageCharges :one
-- The reservations of a blast's messages at positions first_position to last_position, once they exist: each one's
-- price at the blast's rate version. Their amounts were reserved together by the blast's reservation entry, so no
-- ledger entry is written here. A blast accepted before prepaid credits has no reservation entry and gets none.
-- Returns the number of reservations created.
WITH created AS (
    INSERT INTO message_charges (tenant_id, message_id, rate_id, amount_units, blast_id)
    SELECT r.tenant_id, r.message_id, e.rate_id, rate.rate_units * m.segment_count, r.blast_id
    FROM blast_recipients r
    JOIN messages m ON m.tenant_id = r.tenant_id AND m.id = r.message_id
    JOIN billing_ledger_entries e ON e.tenant_id = r.tenant_id AND e.blast_id = r.blast_id AND e.entry_type = 'reservation'
    JOIN billing_rates rate ON rate.tenant_id = e.tenant_id AND rate.id = e.rate_id
    WHERE r.tenant_id = @tenant_id AND r.blast_id = @blast_id
      AND r.position BETWEEN @first_position::integer AND @last_position::integer
      AND r.message_id IS NOT NULL
    ON CONFLICT (tenant_id, message_id) DO NOTHING
    RETURNING 1
)
SELECT count(*)::integer AS created FROM created;

-- name: SettleMessageCharge :one
-- Marks a reserved message as charged or released, once (G13-4). No row when it has no reservation (accepted before
-- prepaid credits) or was already settled, so a duplicate or late receipt changes nothing.
UPDATE message_charges
SET state = @state, settled_at = now()
WHERE tenant_id = @tenant_id AND message_id = @message_id AND state = 'reserved'
RETURNING amount_units;
