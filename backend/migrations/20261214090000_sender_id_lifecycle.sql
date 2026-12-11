-- Sender ID lifecycle, expand step (Phase 4 Group 8, pull request 8.5a; decision log §25: G8-25, G8-59, G8-60,
-- G8-62 to G8-74, G8-78, G8-79, G8-82, G8-83, G8-88; closure specification §1 to §4 and §10 R1 to R8; design DG-6,
-- DG-10).
--
-- Step 1 of the closure specification's migration sequence (§4: expand, back-fill, validate, deploy, contract).
-- It adds, in one transaction:
--
--   platform-owned registry (no tenant_id column, no row-level security; organizations are named
--   target_tenant_id, G8-52). The full schema of §2, including the sharing tables. Pull request 8.5a writes
--   only exclusive holders (mode 'exclusive'); sharing authorizations, terms, members, registry operations and
--   their steps are written by pull request 8.5b (G8-88):
--     sender_id_keys                        one row per comparison key; the per-sender-ID lock row
--     sender_id_sharing_authorizations      documented sharing authorizations (8.5b)
--     sender_id_sharing_terms               their terms (8.5b)
--     sender_id_sharing_members             the organizations they cover (8.5b)
--     sender_id_holders                     current holders (approved or suspended), one per organization
--     sender_id_registry_operations         multi-organization operations (8.5b)
--     sender_id_registry_operation_steps    their single-organization steps (8.5b)
--
--   organization-owned (forced row-level security, the approved tenant policy):
--     sender_id_generations         one row per approval of a sender ID (TD-5): open, then revoked once
--     sender_id_requests            customer requests (G8-63): pending, approved, rejected or withdrawn
--     sender_id_lifecycle_events    insert-only lifecycle history (G8-71)
--
--   sender_ids becomes the dispatch projection: status, status time, approval generation, comparison key and
--   authorized_until (§2). Existing rows read the added defaults (approved, generation 1, dispatchable); the
--   defaults of status and dispatch_ref are dropped at once, so every new row must state them, and a new row can
--   be dispatchable only with a matching registry holder.
--
--   messages.sender_id_generation and blasts.sender_id_generation (R5): the approval generation a message or
--   blast was accepted under. Phase 1 keeps the default 1; the foreign keys follow the back-fill (§4 step 2b).
--
--   dispatch_jobs.held_at, held_sender_id and held_sender_id_generation (R6): the held marker. A job whose sender
--   ID is suspended or past its authorization is marked held instead of being rescheduled; the claim and the due
--   count skip held jobs; the dispatcher clears the mark when the hold no longer applies or the message expires.
--   Its indexes are created concurrently in 20261214090200.
--
--   the audit lists: the organization's log gains the customer actions sender_id.request and
--   sender_id.request_withdraw, the platform operator's decisions (G8-70), the revocation finalization summary
--   (sender_id.finalize, TD-5) and the targets sender_id_request and sender_id; the platform audit gains the
--   administrator decisions (fresh MFA and a reason, G8-62) and the audited queue read sender_id_requests.list.
--
-- Roles (§3; G8-59). sms_admin: the registry with column-limited updates, DELETE only on holders; in an
-- organization's context, sender_ids (insert and column-limited update), generations (insert, state change),
-- requests (decisions; inserts only for the smsctl fixtures, G8-67) and the history (insert). sms_app: SELECT on
-- sender_ids plus UPDATE (status_changed_at) only so that FOR SHARE is permitted, with a trigger refusing every
-- update by sms_app; INSERT on sender_ids revoked; generations SELECT and UPDATE (finalized_at); requests (insert
-- and withdrawal); history (insert); the new message, blast and held columns; no registry privilege.
-- sms_admin_review (G8-59): column-limited SELECT on the requests, sender_ids, tenants and registry records the
-- queue and the conflict indicator need, through two permissive FOR SELECT policies (G8-74): requests
-- USING (status = 'pending'), sender IDs USING (true). No role has BYPASSRLS; no SECURITY DEFINER.
--
-- Comparison keys (G8-78, TD-2): computed by one versioned comparison function. Rule version 1 is the
-- provisional rule (trim, then case-fold), usable only outside production until the carrier rules are confirmed
-- (TODO(telco-confirm): carrier sender ID case and format rules; telco discovery checklist §9).
--
-- Retention: sender ID registry, generations, requests and lifecycle history are retention class audit (G8-56);
-- the held marker is operational. Personal data: request purposes and customer references are customer text.
--
-- Locks: every table except the new ones is changed with NOT VALID constraints and columns whose defaults need
-- no rewrite (PostgreSQL 11+), so writers are blocked only briefly; lock_timeout makes the migration fail instead
-- of queueing behind a long transaction.
--
-- Rollback: Down drops the new tables, columns and constraints and restores the previous grants and audit lists
-- (local development and tests only; production migrations are forward-only, AGENTS.md §10.1). It fails if audit
-- rows with the new actions exist, which is intended.

-- +goose Up
SET LOCAL lock_timeout = '5s';

-- ===== Platform-owned registry (owner sms_migrator; no tenant_id column, no row-level security) =====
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
        REFERENCES sender_id_keys (comparison_key),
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
CREATE INDEX ix_sender_id_sharing_terms__recorded_by_admin_id ON sender_id_sharing_terms (recorded_by_admin_id);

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
CREATE INDEX ix_sender_id_sharing_members__terms_id_authorization_id_comparison_key
    ON sender_id_sharing_members (terms_id, authorization_id, comparison_key);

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
    -- FK1: every holder has the lock row's mode.
    CONSTRAINT fk_sender_id_holders__key_mode FOREIGN KEY (comparison_key, mode)
        REFERENCES sender_id_keys (comparison_key, mode) DEFERRABLE INITIALLY DEFERRED,
    -- FK2: a shared holder uses the lock row's active authorization.
    CONSTRAINT fk_sender_id_holders__key_active_authorization FOREIGN KEY (comparison_key, authorization_id)
        REFERENCES sender_id_keys (comparison_key, active_authorization_id) DEFERRABLE INITIALLY DEFERRED,
    -- FK3: a shared holder is a named member of that authorization.
    CONSTRAINT fk_sender_id_holders__member
        FOREIGN KEY (member_id, terms_id, authorization_id, comparison_key, target_tenant_id)
        REFERENCES sender_id_sharing_members (id, terms_id, authorization_id, comparison_key, target_tenant_id),
    -- FK4: a shared holder has its terms' expiry.
    CONSTRAINT fk_sender_id_holders__terms_expiry FOREIGN KEY (terms_id, authorized_until)
        REFERENCES sender_id_sharing_terms (id, expires_at),
    CONSTRAINT fk_sender_id_holders__target_tenant_id FOREIGN KEY (target_tenant_id) REFERENCES tenants (id)
);
-- At most one exclusive holder per sender ID: two holders without an authorization can never coexist (G8-79).
CREATE UNIQUE INDEX ux_sender_id_holders__comparison_key__exclusive ON sender_id_holders (comparison_key) WHERE mode = 'exclusive';
CREATE INDEX ix_sender_id_holders__member_id ON sender_id_holders (member_id);
CREATE INDEX ix_sender_id_holders__terms_id ON sender_id_holders (terms_id);
CREATE INDEX ix_sender_id_holders__comparison_key_authorization_id ON sender_id_holders (comparison_key, authorization_id);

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
CREATE INDEX ix_sender_id_registry_operations__authorization_id_comparison_key
    ON sender_id_registry_operations (authorization_id, comparison_key);
CREATE INDEX ix_sender_id_registry_operations__initiated_by_admin_id ON sender_id_registry_operations (initiated_by_admin_id);
CREATE INDEX ix_sender_id_registry_operations__initiating_audit_event_id
    ON sender_id_registry_operations (initiating_audit_event_id);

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

-- ===== Organization-owned (forced row-level security) =====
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
    CONSTRAINT fk_sender_id_generations__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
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

-- Customer requests (G8-63, R7). source 'portal': an owner's request (1 to 11 characters, R7); source
-- 'fixture': the smsctl development fixture (G8-67), which may name an existing 1 to 32 character sender ID.
-- comparison_key is computed by the versioned comparison function at insert, so the review queue can show
-- conflicts without reading other organizations' sender ID tables.
CREATE TABLE sender_id_requests (
    id                      uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id               uuid        NOT NULL,
    sender_id               text        NOT NULL,
    comparison_key          text        NOT NULL,
    comparison_rule_version integer     NOT NULL,
    purpose                 text        NOT NULL,
    customer_reference      text,
    status                  text        NOT NULL DEFAULT 'pending',
    source                  text        NOT NULL,
    requested_by            uuid,
    customer_reason         text,
    created_at              timestamptz NOT NULL DEFAULT clock_timestamp(),
    decided_at              timestamptz,
    updated_at              timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT pk_sender_id_requests PRIMARY KEY (id),
    CONSTRAINT ux_sender_id_requests__tenant_id_id UNIQUE (tenant_id, id),
    CONSTRAINT fk_sender_id_requests__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_sender_id_requests__requested_by FOREIGN KEY (tenant_id, requested_by) REFERENCES portal_users (tenant_id, id),
    CONSTRAINT ck_sender_id_requests__sender_id CHECK (
        char_length(sender_id) BETWEEN 1 AND 32 AND sender_id !~ '[[:cntrl:]]'
        AND (source = 'fixture' OR char_length(sender_id) <= 11)),
    CONSTRAINT ck_sender_id_requests__comparison_key CHECK (char_length(comparison_key) BETWEEN 1 AND 128),
    CONSTRAINT ck_sender_id_requests__comparison_rule_version CHECK (comparison_rule_version >= 1),
    CONSTRAINT ck_sender_id_requests__purpose CHECK (char_length(purpose) BETWEEN 10 AND 500 AND purpose !~ '[[:cntrl:]]'),
    CONSTRAINT ck_sender_id_requests__customer_reference CHECK (
        customer_reference IS NULL OR (char_length(customer_reference) BETWEEN 1 AND 64 AND customer_reference !~ '[[:cntrl:]]')),
    CONSTRAINT ck_sender_id_requests__status CHECK (status IN ('pending', 'approved', 'rejected', 'withdrawn')),
    CONSTRAINT ck_sender_id_requests__decided_at CHECK ((status = 'pending') = (decided_at IS NULL)),
    CONSTRAINT ck_sender_id_requests__source CHECK (
           (source = 'portal' AND requested_by IS NOT NULL) OR (source = 'fixture' AND requested_by IS NULL)),
    -- The customer-facing reason (G8-70): required for a rejection, optional for an approval, none otherwise.
    CONSTRAINT ck_sender_id_requests__customer_reason CHECK (
        (customer_reason IS NULL OR (char_length(customer_reason) BETWEEN 10 AND 500 AND customer_reason !~ '[[:cntrl:]]'))
        AND (status <> 'rejected' OR customer_reason IS NOT NULL)
        AND (status NOT IN ('pending', 'withdrawn') OR customer_reason IS NULL))
);
-- One pending request per organization and sender ID (G8-63), compared by the comparison key (G8-78): "Brand" and
-- "BRAND" are the same sender ID.
CREATE UNIQUE INDEX ux_sender_id_requests__tenant_id_comparison_key__pending
    ON sender_id_requests (tenant_id, comparison_key) WHERE status = 'pending';
CREATE INDEX ix_sender_id_requests__tenant_id_created_at ON sender_id_requests (tenant_id, created_at DESC, id DESC);
CREATE INDEX ix_sender_id_requests__tenant_id_requested_by ON sender_id_requests (tenant_id, requested_by);
-- The review queue (oldest first) and the conflict indicator, both read by sms_admin_review.
CREATE INDEX ix_sender_id_requests__created_at__pending ON sender_id_requests (created_at, id) WHERE status = 'pending';
CREATE INDEX ix_sender_id_requests__comparison_key__pending ON sender_id_requests (comparison_key) WHERE status = 'pending';
ALTER TABLE sender_id_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE sender_id_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sender_id_requests
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
-- The reviewer policy (G8-59, G8-74): pending requests of every organization, read only.
CREATE POLICY sender_id_review ON sender_id_requests AS PERMISSIVE FOR SELECT TO sms_admin_review
    USING (status = 'pending');

-- Lifecycle history (G8-71): insert-only, change-rejecting, database-assigned times.
CREATE TABLE sender_id_lifecycle_events (
    id                     uuid        NOT NULL DEFAULT uuidv7(),
    tenant_id              uuid        NOT NULL,
    sender_id              text        NOT NULL,
    request_id             uuid,
    event                  text        NOT NULL,
    status_before          text,
    status_after           text,
    approval_generation    integer,
    actor_type             text        NOT NULL,
    actor_id               uuid,
    source                 text        NOT NULL,
    customer_reason        text,
    -- The M360 provisioning reference recorded with an administrator's approval (R7); never shown to customers.
    provisioning_reference text,
    occurred_at            timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT pk_sender_id_lifecycle_events PRIMARY KEY (id),
    CONSTRAINT fk_sender_id_lifecycle_events__tenant_id FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT fk_sender_id_lifecycle_events__request FOREIGN KEY (tenant_id, request_id)
        REFERENCES sender_id_requests (tenant_id, id),
    CONSTRAINT fk_sender_id_lifecycle_events__actor FOREIGN KEY (tenant_id, actor_id) REFERENCES portal_users (tenant_id, id),
    CONSTRAINT ck_sender_id_lifecycle_events__sender_id CHECK (
        char_length(sender_id) BETWEEN 1 AND 32 AND sender_id !~ '[[:cntrl:]]'),
    CONSTRAINT ck_sender_id_lifecycle_events__event CHECK (event IN (
        'requested', 'request_withdrawn', 'approved', 'rejected', 'suspended', 'reinstated', 'revoked')),
    CONSTRAINT ck_sender_id_lifecycle_events__status CHECK (
        (status_before IS NULL OR status_before IN ('approved', 'suspended', 'revoked'))
        AND (status_after IS NULL OR status_after IN ('approved', 'suspended', 'revoked'))),
    CONSTRAINT ck_sender_id_lifecycle_events__request CHECK (
        event NOT IN ('requested', 'request_withdrawn', 'rejected') OR request_id IS NOT NULL),
    CONSTRAINT ck_sender_id_lifecycle_events__approval_generation CHECK (approval_generation IS NULL OR approval_generation >= 1),
    CONSTRAINT ck_sender_id_lifecycle_events__actor CHECK (
           (actor_type = 'portal_user' AND actor_id IS NOT NULL AND source = 'portal')
        OR (actor_type = 'platform_operator' AND actor_id IS NULL AND source = 'admin')
        OR (actor_type = 'system' AND actor_id IS NULL AND source = 'fixture')),
    CONSTRAINT ck_sender_id_lifecycle_events__customer_reason CHECK (
        customer_reason IS NULL OR (char_length(customer_reason) BETWEEN 10 AND 500 AND customer_reason !~ '[[:cntrl:]]')),
    CONSTRAINT ck_sender_id_lifecycle_events__provisioning_reference CHECK (
        provisioning_reference IS NULL
        OR (char_length(provisioning_reference) BETWEEN 1 AND 128 AND provisioning_reference !~ '[[:cntrl:]]')),
    -- An administrator's approval records that M360 has provisioned the sender ID (R7).
    CONSTRAINT ck_sender_id_lifecycle_events__provisioning CHECK (
        NOT (event = 'approved' AND source = 'admin') OR provisioning_reference IS NOT NULL)
);
CREATE INDEX ix_sender_id_lifecycle_events__tenant_id_sender_id_occurred_at
    ON sender_id_lifecycle_events (tenant_id, sender_id, occurred_at, id);
CREATE INDEX ix_sender_id_lifecycle_events__tenant_id_request_id ON sender_id_lifecycle_events (tenant_id, request_id);
CREATE INDEX ix_sender_id_lifecycle_events__tenant_id_actor_id ON sender_id_lifecycle_events (tenant_id, actor_id);
ALTER TABLE sender_id_lifecycle_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE sender_id_lifecycle_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sender_id_lifecycle_events
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
CREATE TRIGGER sender_id_lifecycle_events_append_only
    BEFORE UPDATE OR DELETE ON sender_id_lifecycle_events
    FOR EACH ROW EXECUTE FUNCTION reject_audit_event_change();
CREATE TRIGGER sender_id_lifecycle_events_no_truncate
    BEFORE TRUNCATE ON sender_id_lifecycle_events
    FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_event_change();

-- ===== sender_ids becomes the dispatch projection (RLS and its policy unchanged) =====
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

-- Cross-scope keys, added after the unique keys they reference.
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

-- ===== Messages, blasts and the held marker =====
-- Phase 1 keeps the default; the foreign keys come after the back-fill (§4 step 2b, 20261214090300).
ALTER TABLE messages ADD COLUMN sender_id_generation integer NOT NULL DEFAULT 1;
ALTER TABLE messages ADD CONSTRAINT ck_messages__sender_id_generation CHECK (sender_id_generation >= 1) NOT VALID;
ALTER TABLE blasts ADD COLUMN sender_id_generation integer NOT NULL DEFAULT 1;
ALTER TABLE blasts ADD CONSTRAINT ck_blasts__sender_id_generation CHECK (sender_id_generation >= 1) NOT VALID;

-- R6: a held job carries the sender ID and generation it was held under; the dispatcher clears the mark when the
-- hold no longer applies to that generation. While a job is held, available_at is its message's expiry
-- (acceptance plus MaxMessageAge), so the expiry step finds expired held jobs by index.
ALTER TABLE dispatch_jobs
    ADD COLUMN held_at                   timestamptz,
    ADD COLUMN held_sender_id            text,
    ADD COLUMN held_sender_id_generation integer;
ALTER TABLE dispatch_jobs ADD CONSTRAINT ck_dispatch_jobs__held CHECK (
    (held_at IS NULL) = (held_sender_id IS NULL) AND (held_at IS NULL) = (held_sender_id_generation IS NULL)
    AND (held_sender_id_generation IS NULL OR held_sender_id_generation >= 1)) NOT VALID;

-- ===== Triggers (§3). SECURITY INVOKER: current_user is the role that changes the row. =====
-- +goose StatementBegin
CREATE FUNCTION sender_id_registry_guard() RETURNS trigger
    LANGUAGE plpgsql
    SECURITY INVOKER
    SET search_path = pg_catalog
AS $$
DECLARE
    latest timestamptz;
BEGIN
    IF TG_OP = 'TRUNCATE' THEN
        RAISE EXCEPTION 'TRUNCATE on % is not allowed', TG_TABLE_NAME USING ERRCODE = 'insufficient_privilege';
    END IF;

    IF TG_TABLE_NAME = 'sender_id_keys' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'sender ID lock rows are never deleted' USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF NEW.comparison_key <> OLD.comparison_key OR NEW.comparison_rule_version <> OLD.comparison_rule_version THEN
            RAISE EXCEPTION 'a sender ID lock row keeps its comparison key' USING ERRCODE = 'check_violation';
        END IF;
        RETURN NEW;

    ELSIF TG_TABLE_NAME = 'sender_id_sharing_authorizations' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'sharing authorizations are never deleted' USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF NEW.id <> OLD.id OR NEW.comparison_key <> OLD.comparison_key OR NEW.created_at <> OLD.created_at THEN
            RAISE EXCEPTION 'a sharing authorization keeps its identity' USING ERRCODE = 'check_violation';
        END IF;
        IF NEW.state <> OLD.state AND NOT (
               (OLD.state = 'preparing' AND NEW.state IN ('active', 'abandoned'))
            OR (OLD.state = 'active' AND NEW.state = 'ended')) THEN
            RAISE EXCEPTION 'sharing authorization state % cannot become %', OLD.state, NEW.state
                USING ERRCODE = 'check_violation';
        END IF;
        RETURN NEW;

    ELSIF TG_TABLE_NAME = 'sender_id_sharing_terms' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'sharing terms are never deleted' USING ERRCODE = 'insufficient_privilege';
        ELSIF TG_OP = 'UPDATE' THEN
            IF OLD.superseded_at IS NOT NULL
               OR (to_jsonb(NEW) - 'superseded_at') <> (to_jsonb(OLD) - 'superseded_at') THEN
                RAISE EXCEPTION 'sharing terms are immutable except superseded_at, once' USING ERRCODE = 'check_violation';
            END IF;
            RETURN NEW;
        END IF;
        -- INSERT: a renewal. Serialize on the lock row, require an active authorization when terms already
        -- exist, and never shorten the authorization.
        PERFORM 1 FROM public.sender_id_keys WHERE comparison_key = NEW.comparison_key FOR UPDATE;
        SELECT max(expires_at) INTO latest FROM public.sender_id_sharing_terms WHERE authorization_id = NEW.authorization_id;
        IF latest IS NOT NULL THEN
            IF NOT EXISTS (SELECT 1 FROM public.sender_id_sharing_authorizations
                           WHERE id = NEW.authorization_id AND state = 'active') THEN
                RAISE EXCEPTION 'terms can be renewed only for an active authorization' USING ERRCODE = 'check_violation';
            END IF;
            IF NEW.expires_at < latest THEN
                RAISE EXCEPTION 'renewed terms cannot shorten the authorization' USING ERRCODE = 'check_violation';
            END IF;
        END IF;
        RETURN NEW;

    ELSIF TG_TABLE_NAME = 'sender_id_sharing_members' THEN
        RAISE EXCEPTION 'sharing members are immutable' USING ERRCODE = 'insufficient_privilege';

    ELSIF TG_TABLE_NAME = 'sender_id_holders' THEN
        IF TG_OP = 'DELETE' THEN
            RETURN OLD;
        END IF;
        IF NEW.status = 'approved' AND NEW.authorized_until <= clock_timestamp() THEN
            RAISE EXCEPTION 'a holder cannot be approved past its authorization' USING ERRCODE = 'check_violation';
        END IF;
        RETURN NEW;

    ELSIF TG_TABLE_NAME = 'sender_id_generations' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'sender ID generations are never deleted' USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF NEW.tenant_id <> OLD.tenant_id OR NEW.sender_id <> OLD.sender_id
           OR NEW.approval_generation <> OLD.approval_generation OR NEW.approved_at <> OLD.approved_at THEN
            RAISE EXCEPTION 'a sender ID generation keeps its identity' USING ERRCODE = 'check_violation';
        END IF;
        IF NEW.state_ref <> OLD.state_ref AND NOT (OLD.state_ref = 'open' AND NEW.state_ref = 'revoked') THEN
            RAISE EXCEPTION 'a sender ID generation can only be revoked' USING ERRCODE = 'check_violation';
        END IF;
        IF OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN
            RAISE EXCEPTION 'revoked_at is set once' USING ERRCODE = 'check_violation';
        END IF;
        IF OLD.finalized_at IS NOT NULL AND NEW.finalized_at IS DISTINCT FROM OLD.finalized_at THEN
            RAISE EXCEPTION 'finalized_at is set once' USING ERRCODE = 'check_violation';
        END IF;
        RETURN NEW;

    ELSIF TG_TABLE_NAME = 'sender_ids' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'sender IDs are never deleted' USING ERRCODE = 'insufficient_privilege';
        END IF;
        -- sms_app holds UPDATE (status_changed_at) only so that the dispatcher may lock the row FOR SHARE.
        IF current_user = 'sms_app' THEN
            RAISE EXCEPTION 'sms_app cannot change sender IDs' USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF NEW.tenant_id <> OLD.tenant_id OR NEW.sender_id <> OLD.sender_id THEN
            RAISE EXCEPTION 'a sender ID keeps its value' USING ERRCODE = 'check_violation';
        END IF;
        IF OLD.status = 'revoked' AND NEW.approval_generation = OLD.approval_generation
           AND NEW.status IS DISTINCT FROM OLD.status THEN
            RAISE EXCEPTION 'a revoked generation is terminal' USING ERRCODE = 'check_violation';
        END IF;
        IF NEW.approval_generation < OLD.approval_generation THEN
            RAISE EXCEPTION 'the approval generation never decreases' USING ERRCODE = 'check_violation';
        END IF;
        RETURN NEW;

    ELSIF TG_TABLE_NAME = 'sender_id_requests' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'sender ID requests are never deleted' USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF OLD.status <> 'pending' THEN
            RAISE EXCEPTION 'a decided sender ID request is immutable' USING ERRCODE = 'check_violation';
        END IF;
        IF (to_jsonb(NEW) - ARRAY['status', 'decided_at', 'customer_reason', 'updated_at'])
           <> (to_jsonb(OLD) - ARRAY['status', 'decided_at', 'customer_reason', 'updated_at']) THEN
            RAISE EXCEPTION 'only the decision of a sender ID request can change' USING ERRCODE = 'check_violation';
        END IF;
        -- Customers withdraw; platform operators (and the smsctl fixture) decide.
        IF current_user = 'sms_app' AND NEW.status <> 'withdrawn' THEN
            RAISE EXCEPTION 'sms_app can only withdraw a sender ID request' USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF current_user = 'sms_admin' AND NEW.status NOT IN ('approved', 'rejected') THEN
            RAISE EXCEPTION 'sms_admin can only approve or reject a sender ID request' USING ERRCODE = 'insufficient_privilege';
        END IF;
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'sender_id_registry_guard: unexpected table %', TG_TABLE_NAME;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER sender_id_keys_guard BEFORE UPDATE OR DELETE ON sender_id_keys
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_sharing_authorizations_guard BEFORE UPDATE OR DELETE ON sender_id_sharing_authorizations
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_sharing_terms_guard BEFORE INSERT OR UPDATE OR DELETE ON sender_id_sharing_terms
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_sharing_members_guard BEFORE UPDATE OR DELETE ON sender_id_sharing_members
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_holders_guard BEFORE INSERT OR UPDATE OR DELETE ON sender_id_holders
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_generations_guard BEFORE UPDATE OR DELETE ON sender_id_generations
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_ids_guard BEFORE UPDATE OR DELETE ON sender_ids
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_requests_guard BEFORE UPDATE OR DELETE ON sender_id_requests
    FOR EACH ROW EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_keys_no_truncate BEFORE TRUNCATE ON sender_id_keys
    FOR EACH STATEMENT EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_sharing_authorizations_no_truncate BEFORE TRUNCATE ON sender_id_sharing_authorizations
    FOR EACH STATEMENT EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_sharing_terms_no_truncate BEFORE TRUNCATE ON sender_id_sharing_terms
    FOR EACH STATEMENT EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_sharing_members_no_truncate BEFORE TRUNCATE ON sender_id_sharing_members
    FOR EACH STATEMENT EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_generations_no_truncate BEFORE TRUNCATE ON sender_id_generations
    FOR EACH STATEMENT EXECUTE FUNCTION sender_id_registry_guard();
CREATE TRIGGER sender_id_requests_no_truncate BEFORE TRUNCATE ON sender_id_requests
    FOR EACH STATEMENT EXECUTE FUNCTION sender_id_registry_guard();
GRANT EXECUTE ON FUNCTION sender_id_registry_guard() TO sms_app, sms_admin;

-- ===== Audit lists =====
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'opt_out.add', 'opt_out.remove',
    'webhook_endpoint.create', 'webhook_endpoint.update', 'webhook_endpoint.delete', 'webhook_endpoint.rotate_secret',
    'billing.rate_set', 'billing.top_up', 'billing.adjust',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'sender_id.request', 'sender_id.request_withdraw', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke', 'sender_id.finalize'
)) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__target;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('portal_user', 'portal_session', 'api_key', 'webhook_endpoint', 'sender_id_request', 'sender_id')
        AND target_id IS NOT NULL)
) NOT VALID;
ALTER TABLE security_audit_events VALIDATE CONSTRAINT ck_security_audit_events__target;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__action;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__action CHECK (action IN (
    'admin.bootstrap', 'admin.invite', 'admin.invite_revoke', 'admin.setup_complete',
    'admin.credential_reset', 'admin.disable', 'admin.enable', 'admin.role_change', 'admin.mfa_reset',
    'admin.sessions_revoke',
    'admin.sign_in', 'admin.sign_out', 'admin.mfa_enrol', 'admin.mfa_failure', 'admin.recovery_code_use',
    'admin.recovery_codes_regenerate', 'admin.password_change', 'admin.throttled', 'admin.step_up',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'platform_audit.list', 'tenant_data.read',
    'security_events.list', 'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
    'sender_id_requests.list', 'sender_id.approve', 'sender_id.reject', 'sender_id.suspend',
    'sender_id.reinstate', 'sender_id.revoke',
    'admin.production_enabled'
)) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__action;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change',
        'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
        'rate_limit.update', 'rate_limit.reset', 'quota.update',
        'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
        'sender_id.approve', 'sender_id.reject', 'sender_id.suspend', 'sender_id.reinstate', 'sender_id.revoke')
    OR (fresh_mfa AND reason IS NOT NULL)
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__step_up;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__organization;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__organization CHECK (
    action NOT IN ('tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
                   'rate_limit.update', 'rate_limit.reset', 'quota.update', 'tenant_data.read',
                   'sender_id.approve', 'sender_id.reject', 'sender_id.suspend', 'sender_id.reinstate',
                   'sender_id.revoke')
    OR outcome <> 'success' OR target_tenant_id IS NOT NULL
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__organization;

-- A sender ID target is the sender ID's original value (1 to 32 characters, no control characters), which is
-- unique within the organization named by target_tenant_id. Every other target keeps the identifier pattern.
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__target;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request',
                        'rate_limit_policy', 'quota', 'platform_security_event', 'platform_audit_event')
        AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
    OR (target_type = 'sender_id' AND char_length(target_id) BETWEEN 1 AND 32 AND target_id !~ '[[:cntrl:]]')
) NOT VALID;
ALTER TABLE platform_admin_audit_events VALIDATE CONSTRAINT ck_platform_admin_audit_events__target;

-- ===== Grants (§3) =====
-- sms_admin: the registry (platform records), with column-limited updates; DELETE only on holders.
GRANT SELECT ON sender_id_keys TO sms_admin;
GRANT INSERT (comparison_key, comparison_rule_version) ON sender_id_keys TO sms_admin;
GRANT UPDATE (mode, active_authorization_id, active_authorization_state, updated_at) ON sender_id_keys TO sms_admin;
GRANT SELECT ON sender_id_sharing_authorizations TO sms_admin;
GRANT INSERT (comparison_key) ON sender_id_sharing_authorizations TO sms_admin;
GRANT UPDATE (state, activated_at, ended_at, abandoned_at) ON sender_id_sharing_authorizations TO sms_admin;
GRANT SELECT ON sender_id_sharing_terms TO sms_admin;
GRANT INSERT (authorization_id, comparison_key, document_reference, document_description, document_date,
              approval_party, approval_reference, approval_date, customer_note, expires_at, recorded_by_admin_id)
    ON sender_id_sharing_terms TO sms_admin;
GRANT UPDATE (superseded_at) ON sender_id_sharing_terms TO sms_admin;
GRANT SELECT ON sender_id_sharing_members TO sms_admin;
GRANT INSERT (terms_id, authorization_id, comparison_key, target_tenant_id) ON sender_id_sharing_members TO sms_admin;
GRANT SELECT, DELETE ON sender_id_holders TO sms_admin;
GRANT INSERT (comparison_key, target_tenant_id, original_value, approval_generation, status, dispatch_ref, mode,
              authorization_id, terms_id, member_id, authorized_until) ON sender_id_holders TO sms_admin;
GRANT UPDATE (approval_generation, status, dispatch_ref, mode, authorization_id, terms_id, member_id,
              authorized_until, updated_at) ON sender_id_holders TO sms_admin;
GRANT SELECT ON sender_id_registry_operations TO sms_admin;
GRANT INSERT (comparison_key, authorization_id, kind, initiated_by_actor_type, initiated_by_admin_id,
              initiating_audit_event_id) ON sender_id_registry_operations TO sms_admin;
GRANT UPDATE (state, completed_at) ON sender_id_registry_operations TO sms_admin;
GRANT SELECT ON sender_id_registry_operation_steps TO sms_admin;
GRANT INSERT (operation_id, step_number, target_tenant_id, action) ON sender_id_registry_operation_steps TO sms_admin;
GRANT UPDATE (completed_at) ON sender_id_registry_operation_steps TO sms_admin;

-- sms_admin, in one organization's context: the projection, the generations, the requests and the history.
GRANT SELECT ON sender_ids TO sms_admin;
GRANT INSERT (tenant_id, sender_id, status, dispatch_ref, approval_generation, generation_ref, comparison_key,
              authorized_until) ON sender_ids TO sms_admin;
GRANT UPDATE (status, dispatch_ref, status_changed_at, approval_generation, generation_ref, comparison_key,
              authorized_until) ON sender_ids TO sms_admin;
GRANT SELECT ON sender_id_generations TO sms_admin;
GRANT INSERT (tenant_id, sender_id, approval_generation) ON sender_id_generations TO sms_admin;
GRANT UPDATE (state_ref, revoked_at) ON sender_id_generations TO sms_admin;
GRANT SELECT ON sender_id_requests TO sms_admin;
-- The smsctl fixture (G8-67) records an approved request; administrators never create requests.
GRANT INSERT (tenant_id, sender_id, comparison_key, comparison_rule_version, purpose, source)
    ON sender_id_requests TO sms_admin;
GRANT UPDATE (status, decided_at, customer_reason, updated_at) ON sender_id_requests TO sms_admin;
GRANT SELECT ON sender_id_lifecycle_events TO sms_admin;
GRANT INSERT (tenant_id, sender_id, request_id, event, status_before, status_after, approval_generation, actor_type,
              source, customer_reason, provisioning_reference) ON sender_id_lifecycle_events TO sms_admin;

-- sms_app: read the projection and lock it FOR SHARE (the trigger refuses every update); no inserts.
REVOKE INSERT ON sender_ids FROM sms_app;
GRANT UPDATE (status_changed_at) ON sender_ids TO sms_app;
GRANT SELECT ON sender_id_generations TO sms_app;
GRANT UPDATE (finalized_at) ON sender_id_generations TO sms_app;
GRANT SELECT ON sender_id_requests TO sms_app;
GRANT INSERT (tenant_id, sender_id, comparison_key, comparison_rule_version, purpose, customer_reference, source,
              requested_by) ON sender_id_requests TO sms_app;
GRANT UPDATE (status, decided_at, updated_at) ON sender_id_requests TO sms_app;
GRANT SELECT ON sender_id_lifecycle_events TO sms_app;
GRANT INSERT (tenant_id, sender_id, request_id, event, actor_type, actor_id, source)
    ON sender_id_lifecycle_events TO sms_app;
GRANT INSERT (sender_id_generation) ON messages TO sms_app;
GRANT INSERT (sender_id_generation) ON blasts TO sms_app;
GRANT UPDATE (held_at, held_sender_id, held_sender_id_generation) ON dispatch_jobs TO sms_app;

-- sms_admin_review (G8-59, G8-74): column-limited SELECT only, for the review queue and the conflict indicator.
GRANT SELECT (id, tenant_id, sender_id, comparison_key, purpose, customer_reference, status, created_at)
    ON sender_id_requests TO sms_admin_review;
GRANT SELECT (tenant_id, sender_id, status) ON sender_ids TO sms_admin_review;
GRANT SELECT (id, display_name, status) ON tenants TO sms_admin_review;
GRANT SELECT (comparison_key, mode) ON sender_id_keys TO sms_admin_review;
GRANT SELECT (comparison_key, target_tenant_id, original_value, status, mode, authorization_id)
    ON sender_id_holders TO sms_admin_review;
GRANT SELECT (id, comparison_key, state) ON sender_id_sharing_authorizations TO sms_admin_review;
CREATE POLICY sender_id_review ON sender_ids AS PERMISSIVE FOR SELECT TO sms_admin_review
    USING (true);

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP POLICY sender_id_review ON sender_ids;
REVOKE ALL ON sender_ids, tenants FROM sms_admin_review;
REVOKE ALL ON sender_ids FROM sms_admin;
REVOKE UPDATE (status_changed_at) ON sender_ids FROM sms_app;
GRANT INSERT ON sender_ids TO sms_app;
REVOKE INSERT (sender_id_generation) ON messages FROM sms_app;
REVOKE INSERT (sender_id_generation) ON blasts FROM sms_app;
REVOKE UPDATE (held_at, held_sender_id, held_sender_id_generation) ON dispatch_jobs FROM sms_app;

ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__target;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('admin_user', 'admin_session', 'tenant', 'sender_id_request', 'sender_id',
                        'rate_limit_policy', 'quota', 'platform_security_event', 'platform_audit_event')
        AND target_id ~ '^[A-Za-z0-9._:-]{1,128}$')
);
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__organization;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__organization CHECK (
    action NOT IN ('tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
                   'rate_limit.update', 'rate_limit.reset', 'quota.update', 'tenant_data.read')
    OR outcome <> 'success' OR target_tenant_id IS NOT NULL
);
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__step_up;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__step_up CHECK (
    outcome <> 'success' OR action NOT IN (
        'admin.invite', 'admin.invite_revoke', 'admin.credential_reset', 'admin.disable', 'admin.enable',
        'admin.role_change', 'admin.mfa_reset', 'admin.sessions_revoke', 'admin.recovery_codes_regenerate',
        'admin.password_change',
        'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
        'rate_limit.update', 'rate_limit.reset', 'quota.update',
        'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip')
    OR (fresh_mfa AND reason IS NOT NULL)
);
ALTER TABLE platform_admin_audit_events DROP CONSTRAINT ck_platform_admin_audit_events__action;
ALTER TABLE platform_admin_audit_events ADD CONSTRAINT ck_platform_admin_audit_events__action CHECK (action IN (
    'admin.bootstrap', 'admin.invite', 'admin.invite_revoke', 'admin.setup_complete',
    'admin.credential_reset', 'admin.disable', 'admin.enable', 'admin.role_change', 'admin.mfa_reset',
    'admin.sessions_revoke',
    'admin.sign_in', 'admin.sign_out', 'admin.mfa_enrol', 'admin.mfa_failure', 'admin.recovery_code_use',
    'admin.recovery_codes_regenerate', 'admin.password_change', 'admin.throttled', 'admin.step_up',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'platform_audit.list', 'tenant_data.read',
    'security_events.list', 'security_events.reveal_source_ip', 'platform_audit.reveal_source_ip',
    'admin.production_enabled'
));
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__target;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__target CHECK (
    (target_type IS NULL AND target_id IS NULL)
    OR (target_type IN ('portal_user', 'portal_session', 'api_key', 'webhook_endpoint') AND target_id IS NOT NULL)
);
ALTER TABLE security_audit_events DROP CONSTRAINT ck_security_audit_events__action;
ALTER TABLE security_audit_events ADD CONSTRAINT ck_security_audit_events__action CHECK (action IN (
    'portal.sign_in', 'portal.sign_out', 'portal.account_locked',
    'api_key.list', 'api_key.create', 'api_key.revoke',
    'audit_log.list',
    'portal_user.create', 'portal_user.unlock', 'portal_user.sessions_revoke',
    'sender_id.approve',
    'rate_limit.update', 'rate_limit.reset', 'quota.update',
    'opt_out.add', 'opt_out.remove',
    'webhook_endpoint.create', 'webhook_endpoint.update', 'webhook_endpoint.delete', 'webhook_endpoint.rotate_secret',
    'billing.rate_set', 'billing.top_up', 'billing.adjust',
    'tenant.create', 'tenant.activate', 'tenant.suspend', 'tenant.reactivate'
));

DROP TRIGGER sender_ids_guard ON sender_ids;
ALTER TABLE dispatch_jobs DROP CONSTRAINT ck_dispatch_jobs__held;
ALTER TABLE dispatch_jobs DROP COLUMN held_sender_id_generation, DROP COLUMN held_sender_id, DROP COLUMN held_at;
ALTER TABLE blasts DROP CONSTRAINT ck_blasts__sender_id_generation;
ALTER TABLE blasts DROP COLUMN sender_id_generation;
ALTER TABLE messages DROP CONSTRAINT ck_messages__sender_id_generation;
ALTER TABLE messages DROP COLUMN sender_id_generation;

ALTER TABLE sender_ids
    DROP CONSTRAINT fk_sender_ids__dispatch_authorization,
    DROP CONSTRAINT fk_sender_ids__holder,
    DROP CONSTRAINT fk_sender_ids__generation_state,
    DROP CONSTRAINT fk_sender_ids__approval_generation;
DROP TABLE sender_id_lifecycle_events;
DROP TABLE sender_id_requests;
DROP TABLE sender_id_generations;
DROP TABLE sender_id_registry_operation_steps;
DROP TABLE sender_id_registry_operations;
DROP TABLE sender_id_holders;
DROP TABLE sender_id_sharing_members;
DROP TABLE sender_id_sharing_terms;
ALTER TABLE sender_id_keys DROP CONSTRAINT fk_sender_id_keys__active_authorization;
DROP TABLE sender_id_sharing_authorizations;
DROP TABLE sender_id_keys;
DROP FUNCTION sender_id_registry_guard();

DROP INDEX ix_sender_ids__tenant_id_comparison_key;
ALTER TABLE sender_ids
    DROP CONSTRAINT ux_sender_ids__holder_projection_reference,
    DROP CONSTRAINT ck_sender_ids__comparison_key,
    DROP CONSTRAINT ck_sender_ids__dispatch_ref,
    DROP CONSTRAINT ck_sender_ids__generation_ref,
    DROP CONSTRAINT ck_sender_ids__approval_generation,
    DROP CONSTRAINT ck_sender_ids__status,
    DROP COLUMN authorized_until,
    DROP COLUMN comparison_key,
    DROP COLUMN generation_ref,
    DROP COLUMN approval_generation,
    DROP COLUMN status_changed_at,
    DROP COLUMN dispatch_ref,
    DROP COLUMN status;
