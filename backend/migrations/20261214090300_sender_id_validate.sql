-- Sender ID lifecycle, validate step (Phase 4 Group 8, pull request 8.5a; closure specification §4 steps 2b and 3;
-- §10 R5).
--
-- 2b. Messages and blasts reference the approval generation they were accepted under:
--     fk_messages__sender_id_generation and fk_blasts__sender_id_generation (not deferrable, NO ACTION; indexed
--     by 20261214090200).
-- 3.  Every constraint added NOT VALID by 20261214090000 is validated. VALIDATE CONSTRAINT takes a SHARE UPDATE
--     EXCLUSIVE lock, which does not block reads or writes; the foreign keys are validated after they are added
--     NOT VALID, which needs only a brief lock.
--
-- After this migration, step 4 (deploy every API instance and dispatcher, then cmd/admin) may proceed; no
-- lifecycle change happens before that. Step 5 (contract: drop the defaults of messages.sender_id_generation
-- and blasts.sender_id_generation) is later work, once every writer names the column.
--
-- Rollback: Down drops the two foreign keys. The validated constraints stay valid (validation cannot be undone
-- and needs no undoing).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE messages ADD CONSTRAINT fk_messages__sender_id_generation
    FOREIGN KEY (tenant_id, sender_id, sender_id_generation)
    REFERENCES sender_id_generations (tenant_id, sender_id, approval_generation) NOT VALID;
ALTER TABLE blasts ADD CONSTRAINT fk_blasts__sender_id_generation
    FOREIGN KEY (tenant_id, sender_id, sender_id_generation)
    REFERENCES sender_id_generations (tenant_id, sender_id, approval_generation) NOT VALID;

ALTER TABLE sender_ids VALIDATE CONSTRAINT ck_sender_ids__comparison_key;
ALTER TABLE sender_ids VALIDATE CONSTRAINT fk_sender_ids__approval_generation;
ALTER TABLE sender_ids VALIDATE CONSTRAINT fk_sender_ids__generation_state;
ALTER TABLE sender_ids VALIDATE CONSTRAINT fk_sender_ids__holder;
ALTER TABLE sender_ids VALIDATE CONSTRAINT fk_sender_ids__dispatch_authorization;
ALTER TABLE messages VALIDATE CONSTRAINT ck_messages__sender_id_generation;
ALTER TABLE blasts VALIDATE CONSTRAINT ck_blasts__sender_id_generation;
ALTER TABLE dispatch_jobs VALIDATE CONSTRAINT ck_dispatch_jobs__held;
ALTER TABLE messages VALIDATE CONSTRAINT fk_messages__sender_id_generation;
ALTER TABLE blasts VALIDATE CONSTRAINT fk_blasts__sender_id_generation;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE blasts DROP CONSTRAINT fk_blasts__sender_id_generation;
ALTER TABLE messages DROP CONSTRAINT fk_messages__sender_id_generation;
