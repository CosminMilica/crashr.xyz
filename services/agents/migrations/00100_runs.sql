-- +goose Up
-- One row per call to Claude: who asked, for what, with which model, how it ended and how long it took. No prompt and
-- no answer are kept.
CREATE TABLE runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL,
    caller TEXT NOT NULL,
    task TEXT NOT NULL,
    model TEXT NOT NULL,
    outcome TEXT NOT NULL,
    duration_ms BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_runs_outcome CHECK (outcome IN ('ok', 'no_token', 'login_needed', 'usage_limit', 'failed'))
);

CREATE INDEX ix_runs_customer_created ON runs (customer_id, created_at DESC);

ALTER TABLE runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_runs ON runs
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE runs;
