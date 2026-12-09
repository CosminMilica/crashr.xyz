-- +goose Up
-- Each analysis of a job ad a person asked Claude for, so the daily cap holds across restarts. Only the last 24 hours
-- count: a person's older rows are pruned when they ask again.
CREATE TABLE analysis_requests (
    customer_id UUID NOT NULL,
    job_id UUID NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ix_analysis_requests_tenant ON analysis_requests (customer_id, requested_at);

ALTER TABLE analysis_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE analysis_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_analysis_requests ON analysis_requests
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE analysis_requests;
