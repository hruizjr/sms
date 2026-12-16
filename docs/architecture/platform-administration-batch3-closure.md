# Platform Administration — Group 8 Batch 3 Closure Specification

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| **Approved by the owner on 2026-12-10** (G8-82, G8-83; [decision log §25.10](../engineering/decision-log.md#2510-batch-3-closure-batch-4-and-the-implementation-plan-2026-12-10)): the checklist of §9 and the amendments of §10 (review against Groups 9 to 14). Amendment packets of 2026-11-29 to 2026-12-09, reviewed in chat and recorded here so that nothing is lost. Implemented in pull requests 8.5a and 8.5b except the attestation of §7 (S-8, outside Group 8); implementation notes of 8.5b in §11 | Project owner | 2026-12-16 |

This document consolidates the Batch 3 closure packet and its amendments for Phase 4 Group 8. It resolves the
technical decisions TD-1, TD-3 to TD-5, TD-7, TD-8 and TD-11 to TD-17 left open by the
[platform administration design](platform-administration-design.md) (§10). TD-2, TD-6 and TD-9 stay open pending
carrier evidence or measurement. Where this document and the design document differ, this document is the newer
proposal; the decision log ([§25](../engineering/decision-log.md#25-phase-4-group-8--platform-administration-foundation-2026-11-29))
records what the owner has approved.

**Upstream provider.** On 2026-12-09 the owner decided to use M360 as the upstream aggregator
([decision log §26](../engineering/decision-log.md#26-owner-decisions--m360-upstream-provider-sms-blasts-and-the-m360-compatible-simulator-2026-12-09)).
"Carrier or partner approval" below includes M360's sender ID provisioning, and M360's documented rules
(sender ID at most 11 characters) settle part of TD-9.

## 1. Architecture: single-organization steps over a platform-owned registry (approach 1)

- **Registry.** Platform-owned tables (no `tenant_id`, no RLS; organizations named `target_tenant_id`, G8-52) hold
  the sender ID sharing invariant.
- **Projection.** Each organization's `sender_ids` row is a dispatch projection, read by the dispatcher.
- **Transactions.** Every transaction writes the tenant-owned rows of at most **one** organization, that
  organization's holder row, and the shared platform records of the same sender ID (lock row, authorization, terms,
  members); or platform records only. It never writes another organization's holder or tenant-owned rows.
  Proposed reading of G8-58 (owner confirmation pending, §9 item 1b): platform registry records naming several
  organizations are platform records, like `tenants` and the platform audit.
- **P1, the invariant.** For each sender ID with holders: either exactly one holder with no sharing authorization
  (exclusive), or every holder linked to the same active authorization (shared).
- **P2, projection never more permissive.** A dispatchable projection equals an approved holder (organization,
  sender ID, generation, `dispatch_ref`, `authorized_until`); the holder and projection of one organization always
  change in the same transaction. Restrict-first ordering between organizations is enforced through the lock row and
  the authorization.
- **Operations.** Changes involving several organizations (share, renew terms, end, expire) run as a durable
  operation of ordered single-organization steps, run and resumed by `cmd/admin`; one open operation per sender ID;
  every commit satisfies P1 and P2. Single-organization changes run as one transaction.

**Dispatcher boundary** (`startAttempt`, G8-73): lock the message (`FOR UPDATE OF m`), lock the projection
(`SELECT status, approval_generation, authorized_until, dispatch_ref FROM sender_ids … FOR SHARE`), then in one later
statement take one database-clock instant T (`clock_timestamp()`):

1. missing row, `revoked`, or `messages.sender_id_generation <> approval_generation` → `queued → rejected /
   policy_violation`;
2. `suspended`, or `T >= authorized_until` → hold (TD-4), or past `MaxMessageAge` `failed /
   expired_before_submission`;
3. otherwise the age check, then the attempt with `started_at = T`, then `queued → submitting`.

Tested invariant: no attempt has `started_at >= authorized_until` of the projection it locked. An attempt authorized
before expiry proceeds (G8-73 guarantees 2 to 4); a retry is a new attempt; expiry holds, it does not reject.
Acceptance requires `status = 'approved' AND authorized_until > clock_timestamp()` and stores
`sender_id_generation`.

### 1.1 Transitions

- **Exclusive to shared** (A exclusive; A and B authorized): platform transaction (Super Admin, fresh MFA) records the
  authorization (`preparing`), its terms and members {A, B} and opens operation `share`. Step A (A's transaction):
  lock the lock row; activate the authorization (`preparing → active`); link A's holder (`shared`, terms, member,
  `authorized_until = expires_at`) and A's projection together; the lock row becomes `shared`. Step B (B's
  transaction): insert B's holder and approve B's projection (generation row, `dispatch_ref = 'approved'`).
- **Ending** (B revoked, A exclusive): step B revokes B's projection and generation and deletes B's holder; step A
  converts A to exclusive, sets the lock row `exclusive`, ends the authorization. `revoke_holder` of the last holder
  also sets the lock row `exclusive` and ends the authorization.
- **Expiry:** at `expires_at` nothing is written; the boundary holds and acceptance refuses. The expiry sweep
  (actor `system`) suspends each holder and its projection, one organization per transaction. Renewal adds terms to
  the same authorization (never shortening), re-links each holder, then reinstates.
- **Abandonment:** before activation, the operation and the authorization become `abandoned` (Super Admin, or
  `system` when a step can no longer succeed). After activation nothing is undone; recovery is a new operation.
  Alert after 1 hour without progress.

## 2. Consolidated DDL (proposed)

Names follow `AGENTS.md` §10.2. `admin_users (id)` and `platform_admin_audit_events (id)` are assumed names from the
design. Every migration sets `lock_timeout`.

```sql
-- ===== Platform-owned registry (owner sms_migrator; no tenant_id column, no RLS) =====
CREATE TABLE sender_id_keys (
    comparison_key             text        NOT NULL,
    comparison_rule_version    integer     NOT NULL,
    mode                       text        NOT NULL DEFAULT 'exclusive',
    active_authorization_id    uuid,
    active_authorization_state text,
    created_at                 timestamptz NOT NULL DEFAULT now(),
    updated_at                 timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_sender_id_keys PRIMARY KEY (comparison_key),
    CONSTRAINT ux_sender_id_keys__comparison_key_mode UNIQUE (comparison_key, mode),
    CONSTRAINT ux_sender_id_keys__comparison_key_active_authorization_id UNIQUE (comparison_key, active_authorization_id),
    CONSTRAINT ck_sender_id_keys__comparison_key CHECK (char_length(comparison_key) BETWEEN 1 AND 128),
    CONSTRAINT ck_sender_id_keys__comparison_rule_version CHECK (comparison_rule_version >= 1),
    CONSTRAINT ck_sender_id_keys__mode CHECK (
           (mode = 'exclusive' AND active_authorization_id IS NULL AND active_authorization_state IS NULL)
        OR (mode = 'shared' AND active_authorization_id IS NOT NULL AND active_authorization_state = 'active'))
);

CREATE TABLE sender_id_sharing_authorizations (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    comparison_key text        NOT NULL,
    state          text        NOT NULL DEFAULT 'preparing',
    created_at     timestamptz NOT NULL DEFAULT now(),
    activated_at   timestamptz,
    ended_at       timestamptz,
    abandoned_at   timestamptz,
    CONSTRAINT pk_sender_id_sharing_authorizations PRIMARY KEY (id),
    CONSTRAINT ux_sender_id_sharing_authorizations__id_comparison_key UNIQUE (id, comparison_key),
    CONSTRAINT ux_sender_id_sharing_authorizations__id_comparison_key_state UNIQUE (id, comparison_key, state),
    CONSTRAINT fk_sender_id_sharing_authorizations__comparison_key FOREIGN KEY (comparison_key)
        REFERENCES sender_id_keys (comparison_key),                                  -- not deferrable
    CONSTRAINT ck_sender_id_sharing_authorizations__state
        CHECK (state IN ('preparing', 'active', 'ended', 'abandoned')),
    CONSTRAINT ck_sender_id_sharing_authorizations__state_times CHECK (
           (state = 'preparing' AND activated_at IS NULL     AND ended_at IS NULL     AND abandoned_at IS NULL)
        OR (state = 'active'    AND activated_at IS NOT NULL AND ended_at IS NULL     AND abandoned_at IS NULL)
        OR (state = 'ended'     AND activated_at IS NOT NULL AND ended_at IS NOT NULL AND abandoned_at IS NULL)
        OR (state = 'abandoned' AND activated_at IS NULL     AND ended_at IS NULL     AND abandoned_at IS NOT NULL))
);
CREATE UNIQUE INDEX ux_sender_id_sharing_authorizations__comparison_key__open
    ON sender_id_sharing_authorizations (comparison_key) WHERE state IN ('preparing', 'active');
CREATE INDEX ix_sender_id_sharing_authorizations__comparison_key ON sender_id_sharing_authorizations (comparison_key);

ALTER TABLE sender_id_keys ADD CONSTRAINT fk_sender_id_keys__active_authorization
    FOREIGN KEY (active_authorization_id, comparison_key, active_authorization_state)
    REFERENCES sender_id_sharing_authorizations (id, comparison_key, state) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE sender_id_sharing_terms (
    id                   uuid        NOT NULL DEFAULT uuidv7(),
    authorization_id     uuid        NOT NULL,
    comparison_key       text        NOT NULL,
    document_reference   text        NOT NULL,
    document_description text        NOT NULL,
    document_date        date        NOT NULL,
    approval_party       text        NOT NULL,
    approval_reference   text        NOT NULL,
    approval_date        date        NOT NULL,
    customer_note        text        NOT NULL,
    expires_at           timestamptz NOT NULL DEFAULT 'infinity',
    recorded_by_admin_id uuid        NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    superseded_at        timestamptz,
    CONSTRAINT pk_sender_id_sharing_terms PRIMARY KEY (id),
    CONSTRAINT ux_sender_id_sharing_terms__id_authorization_id_comparison_key UNIQUE (id, authorization_id, comparison_key),
    CONSTRAINT ux_sender_id_sharing_terms__id_expires_at UNIQUE (id, expires_at),
    CONSTRAINT fk_sender_id_sharing_terms__authorization FOREIGN KEY (authorization_id, comparison_key)
        REFERENCES sender_id_sharing_authorizations (id, comparison_key),
    CONSTRAINT fk_sender_id_sharing_terms__recorded_by_admin_id FOREIGN KEY (recorded_by_admin_id) REFERENCES admin_users (id),
    CONSTRAINT ck_sender_id_sharing_terms__document_reference CHECK (char_length(document_reference) BETWEEN 1 AND 128),
    CONSTRAINT ck_sender_id_sharing_terms__document_description CHECK (char_length(document_description) BETWEEN 1 AND 500),
    CONSTRAINT ck_sender_id_sharing_terms__approval_party CHECK (char_length(approval_party) BETWEEN 1 AND 128),
    CONSTRAINT ck_sender_id_sharing_terms__approval_reference CHECK (char_length(approval_reference) BETWEEN 1 AND 128),
    CONSTRAINT ck_sender_id_sharing_terms__customer_note CHECK (char_length(customer_note) BETWEEN 10 AND 500),
    CONSTRAINT ck_sender_id_sharing_terms__expires_at CHECK (expires_at > created_at),
    CONSTRAINT ck_sender_id_sharing_terms__superseded_at CHECK (superseded_at IS NULL OR superseded_at >= created_at)
);
CREATE UNIQUE INDEX ux_sender_id_sharing_terms__authorization_id__current
    ON sender_id_sharing_terms (authorization_id) WHERE superseded_at IS NULL;
CREATE INDEX ix_sender_id_sharing_terms__authorization_id ON sender_id_sharing_terms (authorization_id);

CREATE TABLE sender_id_sharing_members (
    id               uuid        NOT NULL DEFAULT uuidv7(),
    terms_id         uuid        NOT NULL,
    authorization_id uuid        NOT NULL,
    comparison_key   text        NOT NULL,
    target_tenant_id uuid        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_sender_id_sharing_members PRIMARY KEY (id),
    CONSTRAINT ux_sender_id_sharing_members__terms_id_target_tenant_id UNIQUE (terms_id, target_tenant_id),
    CONSTRAINT ux_sender_id_sharing_members__holder_reference
        UNIQUE (id, terms_id, authorization_id, comparison_key, target_tenant_id),
    CONSTRAINT fk_sender_id_sharing_members__terms FOREIGN KEY (terms_id, authorization_id, comparison_key)
        REFERENCES sender_id_sharing_terms (id, authorization_id, comparison_key),
    CONSTRAINT fk_sender_id_sharing_members__target_tenant_id FOREIGN KEY (target_tenant_id) REFERENCES tenants (id)
);
CREATE INDEX ix_sender_id_sharing_members__target_tenant_id ON sender_id_sharing_members (target_tenant_id);

CREATE TABLE sender_id_holders (
    comparison_key      text        NOT NULL,
    target_tenant_id    uuid        NOT NULL,
    original_value      text        NOT NULL,
    approval_generation integer     NOT NULL,
    status              text        NOT NULL,
    dispatch_ref        text,
    mode                text        NOT NULL,
    authorization_id    uuid,
    terms_id            uuid,
    member_id           uuid,
    authorized_until    timestamptz NOT NULL DEFAULT 'infinity',
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_sender_id_holders PRIMARY KEY (comparison_key, target_tenant_id),
    CONSTRAINT ux_sender_id_holders__target_tenant_id_original_value UNIQUE (target_tenant_id, original_value),
    CONSTRAINT ux_sender_id_holders__projection_reference
        UNIQUE (target_tenant_id, original_value, comparison_key, approval_generation, status, authorized_until),
    CONSTRAINT ux_sender_id_holders__dispatch_reference
        UNIQUE (target_tenant_id, comparison_key, approval_generation, dispatch_ref, authorized_until),
    CONSTRAINT ck_sender_id_holders__status CHECK (status IN ('approved', 'suspended')),
    CONSTRAINT ck_sender_id_holders__dispatch_ref CHECK (
           (status = 'approved' AND dispatch_ref = 'approved') OR (status = 'suspended' AND dispatch_ref IS NULL)),
    CONSTRAINT ck_sender_id_holders__approval_generation CHECK (approval_generation >= 1),
    CONSTRAINT ck_sender_id_holders__original_value CHECK (
        char_length(original_value) BETWEEN 1 AND 32 AND original_value !~ '[[:cntrl:]]'),
    CONSTRAINT ck_sender_id_holders__mode CHECK (
           (mode = 'exclusive' AND authorization_id IS NULL AND terms_id IS NULL AND member_id IS NULL
                               AND authorized_until = 'infinity')
        OR (mode = 'shared' AND authorization_id IS NOT NULL AND terms_id IS NOT NULL AND member_id IS NOT NULL)),
    CONSTRAINT fk_sender_id_holders__key_mode FOREIGN KEY (comparison_key, mode)                       -- FK1
        REFERENCES sender_id_keys (comparison_key, mode) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_sender_id_holders__key_active_authorization FOREIGN KEY (comparison_key, authorization_id)  -- FK2
        REFERENCES sender_id_keys (comparison_key, active_authorization_id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_sender_id_holders__member                                                            -- FK3
        FOREIGN KEY (member_id, terms_id, authorization_id, comparison_key, target_tenant_id)
        REFERENCES sender_id_sharing_members (id, terms_id, authorization_id, comparison_key, target_tenant_id),
    CONSTRAINT fk_sender_id_holders__terms_expiry FOREIGN KEY (terms_id, authorized_until)            -- FK4
        REFERENCES sender_id_sharing_terms (id, expires_at),
    CONSTRAINT fk_sender_id_holders__target_tenant_id FOREIGN KEY (target_tenant_id) REFERENCES tenants (id)
);
CREATE UNIQUE INDEX ux_sender_id_holders__comparison_key__exclusive ON sender_id_holders (comparison_key) WHERE mode = 'exclusive';
CREATE INDEX ix_sender_id_holders__member_id ON sender_id_holders (member_id);
CREATE INDEX ix_sender_id_holders__terms_id ON sender_id_holders (terms_id);

CREATE TABLE sender_id_registry_operations (
    id                        uuid        NOT NULL DEFAULT uuidv7(),
    comparison_key            text        NOT NULL,
    authorization_id          uuid        NOT NULL,
    kind                      text        NOT NULL,
    state                     text        NOT NULL DEFAULT 'in_progress',
    initiated_by_actor_type   text        NOT NULL,
    initiated_by_admin_id     uuid,
    initiating_audit_event_id uuid        NOT NULL,
    created_at                timestamptz NOT NULL DEFAULT now(),
    completed_at              timestamptz,
    CONSTRAINT pk_sender_id_registry_operations PRIMARY KEY (id),
    CONSTRAINT fk_sender_id_registry_operations__comparison_key FOREIGN KEY (comparison_key) REFERENCES sender_id_keys (comparison_key),
    CONSTRAINT fk_sender_id_registry_operations__authorization FOREIGN KEY (authorization_id, comparison_key)
        REFERENCES sender_id_sharing_authorizations (id, comparison_key),
    CONSTRAINT fk_sender_id_registry_operations__initiated_by_admin_id FOREIGN KEY (initiated_by_admin_id) REFERENCES admin_users (id),
    CONSTRAINT fk_sender_id_registry_operations__initiating_audit_event_id FOREIGN KEY (initiating_audit_event_id)
        REFERENCES platform_admin_audit_events (id),
    CONSTRAINT ck_sender_id_registry_operations__kind CHECK (kind IN ('share', 'renew_terms', 'end_authorization', 'expire')),
    CONSTRAINT ck_sender_id_registry_operations__state CHECK (state IN ('in_progress', 'completed', 'abandoned')),
    CONSTRAINT ck_sender_id_registry_operations__completed_at CHECK ((state = 'in_progress') = (completed_at IS NULL)),
    CONSTRAINT ck_sender_id_registry_operations__actor CHECK (
           (initiated_by_actor_type = 'admin' AND initiated_by_admin_id IS NOT NULL)
        OR (initiated_by_actor_type = 'system' AND initiated_by_admin_id IS NULL))
);
CREATE UNIQUE INDEX ux_sender_id_registry_operations__comparison_key__in_progress
    ON sender_id_registry_operations (comparison_key) WHERE state = 'in_progress';
CREATE INDEX ix_sender_id_registry_operations__comparison_key ON sender_id_registry_operations (comparison_key);

CREATE TABLE sender_id_registry_operation_steps (
    operation_id     uuid        NOT NULL,
    step_number      integer     NOT NULL,
    target_tenant_id uuid        NOT NULL,
    action           text        NOT NULL,
    completed_at     timestamptz,
    CONSTRAINT pk_sender_id_registry_operation_steps PRIMARY KEY (operation_id, step_number),
    CONSTRAINT ux_sender_id_registry_operation_steps__operation_id_target_tenant_id_action UNIQUE (operation_id, target_tenant_id, action),
    CONSTRAINT fk_sender_id_registry_operation_steps__operation_id FOREIGN KEY (operation_id) REFERENCES sender_id_registry_operations (id),
    CONSTRAINT fk_sender_id_registry_operation_steps__target_tenant_id FOREIGN KEY (target_tenant_id) REFERENCES tenants (id),
    CONSTRAINT ck_sender_id_registry_operation_steps__step_number CHECK (step_number >= 1),
    CONSTRAINT ck_sender_id_registry_operation_steps__action CHECK (action IN (
        'link_to_authorization', 'add_holder', 'relink_to_terms', 'reinstate_holder',
        'suspend_holder', 'revoke_holder', 'convert_to_exclusive'))
);
CREATE INDEX ix_sender_id_registry_operation_steps__target_tenant_id ON sender_id_registry_operation_steps (target_tenant_id);

-- ===== Organization-owned (forced RLS) =====
CREATE TABLE sender_id_generations (
    tenant_id           uuid        NOT NULL,
    sender_id           text        NOT NULL,
    approval_generation integer     NOT NULL,
    state_ref           text        NOT NULL DEFAULT 'open',
    approved_at         timestamptz NOT NULL DEFAULT now(),
    revoked_at          timestamptz,
    finalized_at        timestamptz,
    CONSTRAINT pk_sender_id_generations PRIMARY KEY (tenant_id, sender_id, approval_generation),
    CONSTRAINT ux_sender_id_generations__state_reference UNIQUE (tenant_id, sender_id, approval_generation, state_ref),
    CONSTRAINT fk_sender_id_generations__sender_id FOREIGN KEY (tenant_id, sender_id)
        REFERENCES sender_ids (tenant_id, sender_id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_sender_id_generations__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),   -- optional (fix 9)
    CONSTRAINT ck_sender_id_generations__approval_generation CHECK (approval_generation >= 1),
    CONSTRAINT ck_sender_id_generations__state_ref CHECK (
        state_ref IN ('open', 'revoked') AND (revoked_at IS NULL) = (state_ref = 'open')),
    CONSTRAINT ck_sender_id_generations__finalized_at CHECK (
        finalized_at IS NULL OR (revoked_at IS NOT NULL AND finalized_at >= revoked_at))
);
CREATE UNIQUE INDEX ux_sender_id_generations__tenant_id_sender_id__open
    ON sender_id_generations (tenant_id, sender_id) WHERE revoked_at IS NULL;
CREATE INDEX ix_sender_id_generations__tenant_id__unfinalized
    ON sender_id_generations (tenant_id) WHERE revoked_at IS NOT NULL AND finalized_at IS NULL;
ALTER TABLE sender_id_generations ENABLE ROW LEVEL SECURITY;
ALTER TABLE sender_id_generations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sender_id_generations
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- sender_ids (existing; RLS and its policy unchanged). Existing rows read the added defaults; the defaults of
-- status and dispatch_ref are dropped at once, so every new row must state them.
ALTER TABLE sender_ids ADD COLUMN status text NOT NULL DEFAULT 'approved';
ALTER TABLE sender_ids ALTER COLUMN status DROP DEFAULT;
ALTER TABLE sender_ids ADD COLUMN dispatch_ref text DEFAULT 'approved';
ALTER TABLE sender_ids ALTER COLUMN dispatch_ref DROP DEFAULT;
ALTER TABLE sender_ids
    ADD COLUMN status_changed_at   timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN approval_generation integer     NOT NULL DEFAULT 1,
    ADD COLUMN generation_ref      text        NOT NULL DEFAULT 'open',
    ADD COLUMN comparison_key      text,
    ADD COLUMN authorized_until    timestamptz NOT NULL DEFAULT 'infinity';
ALTER TABLE sender_ids
    ADD CONSTRAINT ck_sender_ids__status CHECK (status IN ('approved', 'suspended', 'revoked')),
    ADD CONSTRAINT ck_sender_ids__approval_generation CHECK (approval_generation >= 1),
    ADD CONSTRAINT ck_sender_ids__generation_ref CHECK (
        generation_ref IN ('open', 'revoked') AND (status = 'revoked') = (generation_ref = 'revoked')),
    ADD CONSTRAINT ck_sender_ids__dispatch_ref CHECK (
        (status = 'approved') = (dispatch_ref IS NOT NULL) AND (dispatch_ref IS NULL OR dispatch_ref = 'approved')),
    ADD CONSTRAINT ck_sender_ids__comparison_key CHECK ((status = 'revoked') = (comparison_key IS NULL)) NOT VALID,
    ADD CONSTRAINT ux_sender_ids__holder_projection_reference
        UNIQUE (tenant_id, sender_id, comparison_key, approval_generation, status, authorized_until);
CREATE INDEX ix_sender_ids__tenant_id_comparison_key ON sender_ids (tenant_id, comparison_key);

-- cross-scope keys, added after the unique keys they reference
ALTER TABLE sender_id_holders ADD CONSTRAINT fk_sender_id_holders__projection             -- reverse
    FOREIGN KEY (target_tenant_id, original_value, comparison_key, approval_generation, status, authorized_until)
    REFERENCES sender_ids (tenant_id, sender_id, comparison_key, approval_generation, status, authorized_until)
    DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE sender_ids
    ADD CONSTRAINT fk_sender_ids__approval_generation FOREIGN KEY (tenant_id, sender_id, approval_generation)
        REFERENCES sender_id_generations (tenant_id, sender_id, approval_generation) DEFERRABLE INITIALLY DEFERRED NOT VALID,
    ADD CONSTRAINT fk_sender_ids__generation_state FOREIGN KEY (tenant_id, sender_id, approval_generation, generation_ref)
        REFERENCES sender_id_generations (tenant_id, sender_id, approval_generation, state_ref) DEFERRABLE INITIALLY DEFERRED NOT VALID,
    ADD CONSTRAINT fk_sender_ids__holder                                                  -- presence
        FOREIGN KEY (tenant_id, sender_id, comparison_key, approval_generation, status, authorized_until)
        REFERENCES sender_id_holders (target_tenant_id, original_value, comparison_key, approval_generation, status, authorized_until)
        DEFERRABLE INITIALLY DEFERRED NOT VALID,
    ADD CONSTRAINT fk_sender_ids__dispatch_authorization                                  -- P2
        FOREIGN KEY (tenant_id, comparison_key, approval_generation, dispatch_ref, authorized_until)
        REFERENCES sender_id_holders (target_tenant_id, comparison_key, approval_generation, dispatch_ref, authorized_until)
        DEFERRABLE INITIALLY DEFERRED NOT VALID;

-- messages: phase 1 keeps the default; the foreign key comes after the back-fill (§4)
ALTER TABLE messages ADD COLUMN sender_id_generation integer NOT NULL DEFAULT 1;
ALTER TABLE messages ADD CONSTRAINT ck_messages__sender_id_generation CHECK (sender_id_generation >= 1) NOT VALID;
```

**Why the schema enforces P1 and P2.** Lock row `exclusive`: FK1 forces every holder to `exclusive` and the partial
unique index allows one. Lock row `shared`: every holder is `shared` (FK1), has an authorization, terms and member
(CHECK), uses the lock row's active authorization (FK2), which is `active` (the lock row's key includes the state),
is a named member (FK3), and has its terms' expiry (FK4). A holder and its projection correspond one to one with
equal status, generation and expiry (reverse and presence keys); an approved projection is dispatchable and equals an
approved holder (tightened CHECK and the dispatch-authorization key, kept as an explicit, redundant P2 guarantee).
Every NULL that makes MATCH SIMPLE skip a check is tied by a CHECK to the state where skipping is intended.
Foreign-key checks run as the owner and are not filtered by row-level security, so platform changes are checked
against every projection.

## 3. Deferral, grants and triggers

**Deferred** (`DEFERRABLE INITIALLY DEFERRED`; part of a cycle or changed together in one transaction):
`fk_sender_id_keys__active_authorization`, FK1, FK2, `fk_sender_id_holders__projection`,
`fk_sender_id_generations__sender_id`, `fk_sender_ids__approval_generation`, `fk_sender_ids__generation_state`,
`fk_sender_ids__holder`, `fk_sender_ids__dispatch_authorization`. **Every other foreign key is not deferrable**,
including FK3, FK4, `fk_sender_id_sharing_authorizations__comparison_key` and `fk_messages__sender_id_generation`.
All use `NO ACTION`; referenced unique keys are non-deferrable.

**Grants.** `sms_admin`: the registry with column-limited updates, `DELETE` only on holders; in a tenant's context,
`sender_ids` (insert and column-limited update) and `sender_id_generations` (`INSERT`, `UPDATE (state_ref,
revoked_at)`). `sms_app`: `SELECT` on `sender_ids` plus `UPDATE (status_changed_at)` only so that `FOR SHARE` is
permitted (PostgreSQL requires an `UPDATE` privilege to lock), with a trigger refusing every update as `sms_app`;
`INSERT` on `sender_ids` revoked; `SELECT, UPDATE (finalized_at)` on generations; `sender_id_generation` added to
its `messages` insert columns; no registry privilege. `sms_admin_review`: column-limited `SELECT` on the registry
(G8-59). No `BYPASSRLS`, no `SECURITY DEFINER`.

**Triggers.** Authorization state transitions (`preparing → active | abandoned`, `active → ended`); terms immutable
except `superseded_at` once, and a renewal trigger that locks the lock row `FOR UPDATE`, requires an `active`
authorization when terms exist, and requires `expires_at >= max(expires_at)` over **all** earlier terms; members
immutable; holders refuse `status = 'approved'` when `authorized_until <= clock_timestamp()`; lock rows never
deleted; generations: `state_ref` only `open → revoked` with `revoked_at`, `finalized_at` once, primary key
immutable, never deleted; `sender_ids` refuses updates as `sms_app` and deletes.

## 4. Migration sequence (expand, back-fill, validate, deploy, contract)

1. **Expand** (one transaction, `lock_timeout`): the tables, the `sender_ids` columns and constraints above (VALID
   where existing rows satisfy them, `NOT VALID` otherwise), the `messages` column with its default and `NOT VALID`
   CHECK, `REVOKE INSERT ON sender_ids FROM sms_app`. Existing sender IDs read `approved` and dispatchable; new rows
   must state their status and can become dispatchable only with a matching registry holder.
2. **Back-fill** (one organization per transaction, as `sms_migrator` with the tenant context): generation 1, the
   lock row, the exclusive holder and the projection's comparison key, using the versioned comparison function
   (TD-2 provisional rule). Stops on collisions and on any message without a `sender_ids` row.
   **2a.** Check that every sender ID has generation 1. **2b.** Add `fk_messages__sender_id_generation … NOT VALID`.
3. **Validate** every `NOT VALID` constraint.
4. **Deploy** every API instance and dispatcher first, then `cmd/admin`; no lifecycle change before that.
5. **Contract:** drop the `messages` default only when `InsertMessage` and every other writer (tests, tools) name the
   column, no old instance runs, and only `sms_app` can insert messages.

## 5. Resolutions of the open technical decisions

| TD | Proposed resolution |
| -- | ------------------- |
| TD-1 | §1 and §2 |
| TD-3 | Super Admin only, new permission `sender_ids:authorize_sharing` (amends G8-12), fresh MFA, reason; required document and carrier or partner (including M360) references, at least two organizations, customer note; optional `expires_at` from the external authorization only (`infinity` when absent); renewal only extends; automatic suspension at expiry by actor `system`; pre-expiry alert 14 days |
| TD-4 | Hold interval 60 s, capped at the message's expiry, configurable from 10 s to 15 min; held-backlog fairness gate G8-H1 (§6) |
| TD-5 / TD-5a | Generation-scoped finalization (`sender_id_generations`, key `(tenant_id, sender_id, approval_generation)`); dispatcher sweep, batches of 1,000, at most 10 per cycle, `FOR UPDATE SKIP LOCKED`; `finalized_at` is a progress marker only; late messages rejected at the boundary; G8-71 amended (per-batch counts to the organization's log and metrics); G8-62's "terminal" means terminal for one approval generation |
| TD-7 | An email address is never reused across administrator records; re-enable instead |
| TD-8 | Current key `ADMIN_MFA_ENCRYPTION_KEY` (64 lowercase hex) and version (1 to 2,147,483,647); previous keys `ADMIN_MFA_ENCRYPTION_PREVIOUS_KEYS` as `<version>:<64 hex>` entries, comma-separated, at most 8; strict validation; fail closed (no trial decryption); restartable `cmd/admin mfa-rekey` |
| TD-11 | `security_events:reveal_source_ip` for Super Admin and Operations (amends G8-12) |
| TD-12 | No exact-address search in Group 8; masked-prefix filters only (amends DG-5.2) |
| TD-13 | Server-side sanitized display string: categories Cc, Cf, Zl, Zp and Co escaped visibly; at most 512 characters with a truncation flag; React text only |
| TD-14 | Platform audit masks administrators' addresses; `platform_audit:reveal_source_ip` for Super Admin (amends G8-12) |
| TD-15, TD-16 | §7 |
| TD-17 | Holders keep a shared sender ID while the authorization is valid; customers see "Shared (authorized)", never other organizations' names |

## 6. G8-H1 held-backlog fairness gate (production prerequisite)

- **Environment:** the G7-27 configuration, one dispatcher with the approved defaults, the simulator, raised API
  limits, no quotas. No provider throughput is assumed.
- **Calibration C:** ramp from 8 messages per second (× 1.5 per 180 s step) until a step saturates (queue growth over
  2 % of the offered messages, or attempt starts below 0.95 × offered); three 300 s runs at 2 × that rate; C = the
  lowest attempt rate. Not evaluable if not saturated by 10,000 per second or if C < 4.
- **Workload:** R_B = ⌊0.5 C⌋ (approved sender ID B), R_K = ⌊0.25 C⌋ (control organization K), held backlogs
  H ∈ {2,500, 25,000, 100,000} for a suspended sender ID A; baselines with H = 0, alternating, three of each.
- **Settling margin s:** from a separate settling probe (baseline workload, 120 s warm-up, 300 s window):
  s = max(5 s, ⌈2 × max(P99_probe,B, P99_probe,K)⌉), with s < 600 s; re-probe once if a baseline P99 exceeds s/2.
- **Definitions** (W = [t₀, t₀ + 600 s), G = 120 s, results read at t₀ + 780 s with `transaction_timeout = 30 s`):
  accepted set A (accepted in W, ±2 % of R × 600); latency per message with deadline `accepted_at + G`, infinite
  otherwise; F = messages whose first attempt starts before their own deadline; T_B over messages accepted in
  [t₀, t₀ + 600 − s) whose first attempt starts before t₀ + 600. Warm-up messages accepted before t₀ − s must all be
  attempted before t₀, otherwise the run is repeated; three consecutive invalid runs count as failure.
- **Pass, for every H and repetition:** P95_B ≤ baseline + 1.000 s; P99_B ≤ baseline + 60 s; F = |A| for B and K;
  P95_K ≤ max(1.10 × baseline, baseline + 0.250 s); T_B ≥ 0.99 × |A′_B|.
- **On failure:** production stays blocked; the documented alternative claim design (held marker on
  `dispatch_jobs`, a claim index that skips held jobs, release and expiry steps) is implemented and the gate re-run
  unchanged.

## 7. Audit-export attestation (TD-15, TD-16; production prerequisites)

- **Statement bundle:** one object per statement — 8 bytes `SMSAES1\n`, a 4-byte big-endian payload length L
  (1 to 65,536), the exact UTF-8 JSON payload, a 64-byte Ed25519 signature over the payload only; total 76 + L bytes.
  The statement hash is the SHA-256 of all bundle bytes as stored; used for `previous_statement_sha256`, the build
  value, release records, `admin.production_enabled` and checkpoints. One shared Go package with committed test
  vectors (public key only).
- **Envelope:** `format`, `statement_type` (`attestation` or `failure_notice`), `statement_id`, `key_id`,
  `environment`, `export_destination`, `sequence`, `previous_statement_sha256`, `issued_at`, `verifier`,
  `verification_started_at`; attestations add coverage, checkpoint, chain head, `comparison_result = match`,
  `tamper_test_result = passed`, `verification_completed_at`, `not_after` (> `issued_at`, at most 30 days);
  failure notices add `failed_checks`. A failure notice invalidates every lower attestation.
- **Publication:** the head is fixed when a verification starts; the statement may only take slot head + 1 by
  create-if-absent; a moved head discards the run and requires a fresh verification.
- **Store:** compliance-mode immutability; linearizable create-if-absent, strongly consistent reads and listing;
  signing environment create/get/list only; readers get/list; storage administration never held by the deployer.
- **Keys:** pinned in the repository with signing ranges by sequence; retired keys kept for verifying history;
  distrust boundary on compromise; CI check of the key list.
- **Runtime:** attestation and statement ID embedded at build by the protected release job; attestation environment
  variables refused in production builds (`ADMIN_AUDIT_EXPORT_VERIFIED_REF` removed, amends G8-55); the head is
  verified before every state-changing admin operation (`503` if not verifiable) and by a monitor at least every
  60 s; a failure notice invalidates the embedded attestation permanently for the process; read-only operations keep
  the stale-verification policy; the checkpoint is the larger of the database's mark and the externally exported
  record; restore runbook advances `seq` before restart.

## 8. Kept open

TD-2 (comparison rule), TD-6 (lock contention measurement) and TD-9 (carrier sender ID rules; partly settled by
M360's documented 11-character limit) stay open pending evidence or measurement.

## 9. Owner approval checklist (approved 2026-12-10)

**Approved by the owner on 2026-12-10:** items 1 to 20 (G8-82; item 2a: add the index; item 18: the names are kept
outside Git) and item 21 (G8-83).

1. Approach 1; **1b** the G8-58 reading for platform registry records.
2. The consolidated DDL of §2; **2a** no index on `messages` for `fk_messages__sender_id_generation` (exception to
   `AGENTS.md` §10.5) or add it; **2b** the authorization lifecycle; **2c** projection consistency.
3. Deferral (§3). 4. Grants and triggers (§3). 5. G8-52 allowlist extension. 6. Migration sequence (§4).
7. TD-3 and **7a** expiry on the database clock. 8. Actor type `system` (amends G8-51). 9. Pre-expiry alert 14 days.
10. TD-4. 11. G8-H1 (§6). 12. TD-5 and TD-5a. 13. TD-7. 14. TD-8. 15. TD-11 to TD-14.
16. TD-15. 17. TD-16 with 17a storage, 17b publication order, 17c key rotation. 18. TD-16 production
prerequisites (custodian and deputy named by the owner). 19. TD-17. 20. TD-2, TD-6 and TD-9 stay open.
21. The amendments of §10 (review against Groups 9 to 14): **21a** R1 to R5, R7 and R8; **21b** R6, the held
    marker as the default design.

## 10. Review against Groups 9 to 14 (2026-12-10)

This specification was written before Groups 9 to 14 were merged. On 2026-12-10 it was checked against the code on
`main` (M360 adapter, blasts, opt-out lists, status callbacks, prepaid credits and fair sending). The amendments
below belong to checklist item 21 and were **approved by the owner on 2026-12-10** (G8-83). Everything else in §1 to §8 is unchanged.

| # | Group | Finding | Proposed amendment |
| - | ----- | ------- | ------------------ |
| R1 | 11 | The `queued → rejected` transition already exists: the dispatcher uses it for opt-outs (`recipient_opted_out`). `policy_violation` is already in the contract's reason list and in `internal/messaging/status.go` | G8-72 adds **a new use of an existing transition**, not a new transition. No contract change; the implementation PR only checks the reason's description |
| R2 | 11 | The dispatcher checks the opt-out lists just before the hand-off (G11-1), after the age check | Order at the boundary: (1) the sender ID checks of §1 (revoked or a wrong generation → `rejected / policy_violation`; suspended or `T >= authorized_until` → hold); (2) the age check; (3) the opt-out check; (4) the attempt. A held message is checked against the opt-out lists again when it is released |
| R3 | 13 | `transition` settles the reservation: a message that ends `rejected` or `failed` before the provider accepts it releases its reserved credit (G13-6). The sender ID check runs before `billing.Reserve` at acceptance | A `policy_violation` rejection or an expiry releases the reservation through the existing hook. **A held message keeps its reservation while it is held**; the owner's Billing page shows it as reserved. A refusal at acceptance (`sender-id-not-approved`) reserves nothing. No billing change |
| R4 | 12 | `transition` records a status callback event for every customer-visible status change | A `policy_violation` rejection or an expiry sends a status callback through the existing hook. **A hold changes no status and sends nothing.** Sender ID lifecycle changes are not status callback events (G12 events are message statuses only) |
| R5 | 10 | `blasts.sender_id` is checked at blast acceptance; the dispatcher creates the messages later | Blast acceptance requires an approved, authorized sender ID and stores `sender_id_generation` on the blast; expansion copies it to every message without checking again (the boundary does). The expand migration (§4 step 1) adds the column to `blasts` as it does to `messages`, and the back-fill covers existing blasts |
| R6 | 14 | Each claimed job uses one throughput token. A claim that ends without a hand-off (hold, rejection, expiry, opt-out) does not give its token back. With the 60 s hold interval of TD-4, a held backlog of 100,000 messages would be claimed again about 1,667 times a second; Group 14 measured about 440 hand-offs a second per host (`tests/load/README.md`). Held messages would use up their organization's fair share and most of the dispatcher, and G8-H1 would fail by design | (a) **Tokens are counted per hand-off:** the tokens of claimed jobs that start no attempt are given back with the cycle's unused tokens (this also corrects the opt-out and expiry cases of Group 14). (b) **The held marker becomes the default design**, not the fallback of §6: at the boundary, a held message's job is marked held with the sender ID's generation instead of being rescheduled; the claim and the due count (`CountDueDispatchJobs`) skip held jobs; a release step in each cycle clears the marks of a sender ID that is approved and authorized again (batches of 1,000, `FOR UPDATE SKIP LOCKED`, at most 10 per cycle, as TD-5); an expiry step fails held jobs past `MaxMessageAge`. The dispatcher owns all of it, so `sms_admin` gets no privilege on `dispatch_jobs`. (c) G8-H1 (§6) runs with `DISPATCH_MAX_RATE` unset, so calibration C measures the dispatcher, with fair sharing on |
| R7 | 9 | M360 documents a sender ID of at most 11 characters, provisioned on the M360 account ([integration note](../integrations/m360/integration-note.md)) | New sender ID **requests** are limited to 1 to 11 characters; existing sender IDs keep the current 1 to 32 rule until they are reviewed. Approval records that M360 has provisioned the sender ID (a required reference, as for TD-3). The remaining carrier rules stay in TD-9 |
| R8 | 13 | Group 13 left the admin Finance pages to Group 8's exclusions (G13-10); G8-10 excludes billing management | No change: billing administration stays in `smsctl billing`. Group 8 adds no billing page |

**Migration version.** The expand migration is timestamped after `20261210235000` (fair sending).

## 11. Pull request 8.5b implementation notes

Pull request 8.5b (G8-88) implements the sharing transitions of §1.1, TD-3 and TD-17 and runs the G8-H1 gate (§6).
The points below are readings of this specification made while implementing it; none changes an approved decision.
They are listed for the owner's review in the pull request.

1. **Ending an authorization keeps at most one holder.** §1.1 (Ending) is implemented as written: the administrator
   names the organization to keep (or none); every other holder is revoked (its projection and generation end, so its
   queued messages are rejected as `policy_violation`, TD-5), and the kept holder becomes the exclusive holder when
   the authorization ends. This follows §1.1, which is newer than the "suspend or revoke" wording of DG-10.7 in the
   design. Revoking holders needs a reason for the customer (G8-70).
2. **New members are approved from their pending request.** Step B of §1.1 approves a member's projection only when
   the member has a pending request of the sender ID (the request records what the customer asked for and its
   purpose). A member without one is left as it is and can be approved later from the review queue while the
   authorization is active; the comparison rule then finds no conflict, because the member is covered.
3. **Recorded with the operation.** Operations carry the reason for the customer and M360's provisioning reference
   (R7) of the administrator's decision, so that each step applies them in its own transaction. `sender_ids.is_shared`
   lets the client portal show "Shared (authorized)" and the authorization's end date without reading the platform
   registry (TD-17); other organizations are never named.
4. **Actor `system`.** The expiry sweep and the system's abandonment are recorded in the platform audit with actor
   `system` (`sender_id_sharing.expire`, `sender_id_sharing.abandon`). In each organization's audit log and the sender
   ID's history, the sweep's suspension at expiry and its reinstatement after a renewal have actor `system` (source
   `sharing`); the changes an administrator decided have the unnamed `platform_operator`. `cmd/admin` resumes
   operations in progress and runs the sweep every 30 seconds.
5. **Abandonment reported as a result.** When a step can no longer succeed before the authorization is activated (for
   example, its terms expired while the operation was open), the system abandons the operation and the request that
   ran the step answers `200` with `abandoned: true` instead of an error. After activation nothing is abandoned: the
   operation stays in progress, the failure is logged and the stalled-operation alert fires after an hour (metric
   `sms_sender_id_sharing_operations_stalled`); `sms_sender_id_sharing_authorizations_expiring_soon` counts active
   authorizations ending within 14 days.
6. **Expiry is judged by the database clock** (`clock_timestamp()`), as at the dispatcher boundary, never by the
   application's clock.
7. **G8-H1 run.** The gate of §6 was run against the simulator on 2026-12-16 and **passed** (every run valid, every
   criterion met for every held backlog and repetition); the procedure, the harness's readings of §6 and the
   results are in [`tests/load/README.md`](../../tests/load/README.md#g8-h1-held-backlog-fairness-gate-phase-4-group-8-pull-request-85b).
