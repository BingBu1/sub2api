-- Preserve the actor, reason and original result of each administrator operation.
CREATE TABLE IF NOT EXISTS affiliate_admin_operations (
    operation_id VARCHAR(64) PRIMARY KEY,
    kind VARCHAR(16) NOT NULL CHECK (kind IN ('bind', 'rebate')),
    inviter_id BIGINT NOT NULL,
    invitee_id BIGINT NOT NULL,
    actor_id BIGINT NOT NULL,
    amount DECIMAL(20,8) NOT NULL,
    note VARCHAR(500) NOT NULL,
    ledger_id BIGINT,
    available_quota_after DECIMAL(20,8) NOT NULL,
    history_quota_after DECIMAL(20,8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE user_affiliate_ledger
    ADD COLUMN IF NOT EXISTS admin_actor_id BIGINT,
    ADD COLUMN IF NOT EXISTS admin_note VARCHAR(500);

CREATE INDEX IF NOT EXISTS idx_affiliate_admin_operations_invitee
    ON affiliate_admin_operations(invitee_id, created_at);
