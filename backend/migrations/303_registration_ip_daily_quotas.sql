-- Public signups share a daily quota per hashed IPv4 address or IPv6 /64.
-- The application supplies the Beijing date in the user creation transaction.
-- No user foreign key: deleting an account must not refund its slot.
CREATE TABLE IF NOT EXISTS registration_ip_daily_quotas (
    ip_hash       VARCHAR(64) NOT NULL CHECK (length(ip_hash) = 64),
    quota_date    DATE        NOT NULL,
    account_count SMALLINT    NOT NULL CHECK (account_count BETWEEN 1 AND 3),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (ip_hash, quota_date)
);

-- Lifetime counts cannot be attributed to individual calendar days.
DROP TABLE IF EXISTS registration_ip_quotas;
