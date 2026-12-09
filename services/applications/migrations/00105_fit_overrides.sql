-- +goose Up
-- Keep anyway: a job the person kept although its fit was under their bar, with the fit and the formula's version at
-- that moment, so the overrides show where the score is wrong. Same tenant policy as 00101.
CREATE TABLE fit_overrides (
    customer_id UUID NOT NULL,
    subject TEXT NOT NULL,
    job_id UUID NOT NULL,
    fit NUMERIC(2,1) NOT NULL,
    score_version SMALLINT NOT NULL,
    kept_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, job_id),
    CONSTRAINT ck_fit_overrides_fit CHECK (fit BETWEEN 1.0 AND 5.0),
    CONSTRAINT ck_fit_overrides_score_version CHECK (score_version > 0)
);

CREATE INDEX ix_fit_overrides_tenant_kept ON fit_overrides (customer_id, kept_at DESC);

ALTER TABLE fit_overrides ENABLE ROW LEVEL SECURITY;
ALTER TABLE fit_overrides FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_fit_overrides ON fit_overrides
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- The fit (1.0 to 5.0) the person saw beside the score when they saved or skipped a job; it goes only with a score.
ALTER TABLE applications ADD COLUMN fit NUMERIC(2,1),
    ADD CONSTRAINT ck_applications_fit CHECK (fit IS NULL OR (score_version IS NOT NULL AND fit BETWEEN 1.0 AND 5.0));
ALTER TABLE skips ADD COLUMN fit NUMERIC(2,1),
    ADD CONSTRAINT ck_skips_fit CHECK (fit IS NULL OR (score_version IS NOT NULL AND fit BETWEEN 1.0 AND 5.0));

-- +goose Down
ALTER TABLE skips DROP CONSTRAINT ck_skips_fit, DROP COLUMN fit;
ALTER TABLE applications DROP CONSTRAINT ck_applications_fit, DROP COLUMN fit;
DROP TABLE fit_overrides;
