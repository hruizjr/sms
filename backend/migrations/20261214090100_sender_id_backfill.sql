-- Sender ID lifecycle, back-fill step (Phase 4 Group 8, pull request 8.5a; closure specification §4 step 2;
-- decision log §25: G8-78, G8-82).
--
-- For every organization, in its own transaction (one organization per transaction, G8-19) and with its
-- transaction-local tenant context (the migration role is subject to forced row-level security):
--   1. stop if any message or blast names a sender ID the organization has no sender_ids row for;
--   2. record approval generation 1 of every existing sender ID (all existing rows are approved);
--   3. upsert the lock row of its comparison key (rule version 1);
--   4. stop on a collision: the comparison key already has a holder (another organization, or another sender ID
--      of the same organization with the same key). Collisions are reported for review, never merged (G8-78);
--   5. insert the exclusive holder and set the projection's comparison key.
-- Step 2a (every sender ID has generation 1) is checked at the end.
--
-- Comparison rule version 1 (TD-2, provisional; G8-78): remove leading and trailing spaces (U+0020), then fold
-- the ASCII letters A to Z to lower case. Every other character is kept as it is, so look-alike characters stay
-- distinct (DG-10.7). It is implemented twice, here as the immutable function sender_id_comparison_key_v1 and in
-- Go (internal/senderid.ComparisonKey); a test checks that both agree. The rule is usable only outside
-- production until the carrier rules are confirmed (TODO(telco-confirm): carrier sender ID case and format
-- rules; telco discovery checklist §9). Changing it later recomputes the keys in a migration and stops on
-- collisions.
--
-- The migration runs without a surrounding transaction so that the procedure can commit after each
-- organization; each organization's transaction sets its own lock_timeout. The procedure has no SET clause
-- (PostgreSQL refuses transaction control in a procedure that has one), so every name is schema-qualified. Running it again after a failure is
-- safe: organizations already back-filled are skipped.
--
-- Rollback: Down drops the procedure and the function. The back-filled rows are removed by rolling back
-- 20261214090000, which drops the tables (local development and tests only, AGENTS.md §10.1).

-- +goose NO TRANSACTION

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION sender_id_comparison_key_v1(value text) RETURNS text
    LANGUAGE sql
    IMMUTABLE
    STRICT
    PARALLEL SAFE
    SET search_path = pg_catalog
RETURN translate(btrim(value, ' '), 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz');
-- +goose StatementEnd

-- +goose StatementBegin
CREATE PROCEDURE sender_id_backfill_v1()
    LANGUAGE plpgsql
AS $$
DECLARE
    t       uuid;
    problem text;
BEGIN
    FOR t IN SELECT id FROM public.tenants ORDER BY id LOOP
        PERFORM set_config('lock_timeout', '5s', true);
        PERFORM set_config('app.tenant_id', t::text, true);

        SELECT string_agg(DISTINCT m.sender_id, ', ') INTO problem
        FROM public.messages m
        WHERE m.tenant_id = t
          AND NOT EXISTS (SELECT 1 FROM public.sender_ids s WHERE s.tenant_id = m.tenant_id AND s.sender_id = m.sender_id);
        IF problem IS NOT NULL THEN
            RAISE EXCEPTION 'organization %: messages name sender IDs without a sender_ids row: %', t, problem;
        END IF;
        SELECT string_agg(DISTINCT b.sender_id, ', ') INTO problem
        FROM public.blasts b
        WHERE b.tenant_id = t
          AND NOT EXISTS (SELECT 1 FROM public.sender_ids s WHERE s.tenant_id = b.tenant_id AND s.sender_id = b.sender_id);
        IF problem IS NOT NULL THEN
            RAISE EXCEPTION 'organization %: blasts name sender IDs without a sender_ids row: %', t, problem;
        END IF;

        INSERT INTO public.sender_id_generations (tenant_id, sender_id, approval_generation, approved_at)
        SELECT s.tenant_id, s.sender_id, 1, s.approved_at
        FROM public.sender_ids s
        WHERE s.tenant_id = t AND s.comparison_key IS NULL AND s.status = 'approved'
        ON CONFLICT DO NOTHING;

        IF EXISTS (SELECT 1 FROM public.sender_ids s
                   WHERE s.tenant_id = t AND s.comparison_key IS NULL AND s.status = 'approved'
                     AND public.sender_id_comparison_key_v1(s.sender_id) = '') THEN
            RAISE EXCEPTION 'organization %: a sender ID has an empty comparison key', t;
        END IF;

        INSERT INTO public.sender_id_keys (comparison_key, comparison_rule_version)
        SELECT DISTINCT public.sender_id_comparison_key_v1(s.sender_id), 1
        FROM public.sender_ids s
        WHERE s.tenant_id = t AND s.comparison_key IS NULL AND s.status = 'approved'
        ON CONFLICT DO NOTHING;

        SELECT string_agg(format('%s (%s)', s.sender_id, public.sender_id_comparison_key_v1(s.sender_id)), ', ') INTO problem
        FROM public.sender_ids s
        WHERE s.tenant_id = t AND s.comparison_key IS NULL AND s.status = 'approved'
          AND (EXISTS (SELECT 1 FROM public.sender_id_holders h WHERE h.comparison_key = public.sender_id_comparison_key_v1(s.sender_id))
               OR EXISTS (SELECT 1 FROM public.sender_ids o
                          WHERE o.tenant_id = t AND o.sender_id <> s.sender_id AND o.status = 'approved'
                            AND public.sender_id_comparison_key_v1(o.sender_id) = public.sender_id_comparison_key_v1(s.sender_id)));
        IF problem IS NOT NULL THEN
            RAISE EXCEPTION 'organization %: sender IDs collide with an existing holder under comparison rule 1: %. '
                            'Review them; they are never merged automatically (G8-78)', t, problem;
        END IF;

        INSERT INTO public.sender_id_holders (comparison_key, target_tenant_id, original_value, approval_generation, status,
                                       dispatch_ref, mode)
        SELECT public.sender_id_comparison_key_v1(s.sender_id), s.tenant_id, s.sender_id, 1, 'approved', 'approved', 'exclusive'
        FROM public.sender_ids s
        WHERE s.tenant_id = t AND s.comparison_key IS NULL AND s.status = 'approved';

        UPDATE public.sender_ids SET comparison_key = public.sender_id_comparison_key_v1(sender_id)
        WHERE tenant_id = t AND comparison_key IS NULL AND status = 'approved';

        COMMIT;
    END LOOP;

    -- Step 2a: every sender ID has its generation and its comparison key.
    FOR t IN SELECT id FROM public.tenants ORDER BY id LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        IF EXISTS (SELECT 1 FROM public.sender_ids s
                   WHERE s.tenant_id = t
                     AND (s.comparison_key IS NULL
                          OR NOT EXISTS (SELECT 1 FROM public.sender_id_generations g
                                         WHERE g.tenant_id = s.tenant_id AND g.sender_id = s.sender_id
                                           AND g.approval_generation = 1))) THEN
            RAISE EXCEPTION 'organization %: a sender ID was not back-filled', t;
        END IF;
        COMMIT;
    END LOOP;
END;
$$;
-- +goose StatementEnd

CALL sender_id_backfill_v1();

DROP PROCEDURE sender_id_backfill_v1();

-- +goose Down
DROP FUNCTION sender_id_comparison_key_v1(text);
