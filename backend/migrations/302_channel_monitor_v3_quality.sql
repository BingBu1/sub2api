-- Daily passive review only. Never store prompts, request identifiers or credentials.
ALTER TABLE channel_monitor_v3_config ADD COLUMN IF NOT EXISTS quality_rules JSONB NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS quality_through TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS channel_monitor_v3_quality_daily (
    period_end TIMESTAMPTZ NOT NULL,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    account_id BIGINT NOT NULL,
    summary JSONB NOT NULL,
    PRIMARY KEY (period_end, group_id, model, account_id)
);
