-- New submissions only. No historical balance or usage changes.
CREATE TABLE IF NOT EXISTS seedance_holds (
    id uuid PRIMARY KEY,
    user_id bigint NOT NULL,
    api_key_id bigint NOT NULL,
    account_id bigint NOT NULL,
    task_id text,
    amount numeric(20,8) NOT NULL CHECK (amount > 0),
    charged numeric(20,8) CHECK (charged BETWEEN 0 AND amount),
    snapshot jsonb NOT NULL,
    state text NOT NULL DEFAULT 'submitting' CHECK (state IN ('submitting','pending','captured','released')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    next_check timestamptz NOT NULL DEFAULT now() + interval '5 minutes',
    UNIQUE (task_id,api_key_id)
);
CREATE INDEX IF NOT EXISTS seedance_holds_due ON seedance_holds(next_check) WHERE state IN ('pending','submitting');
