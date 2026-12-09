-- +goose Up
-- The interview prep Claude wrote for one of a person's jobs, in one language: written as checked, edited as the
-- person changed it.
CREATE TABLE interview_preps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL,
    subject TEXT NOT NULL,
    job_id UUID NOT NULL,
    language TEXT NOT NULL,
    status TEXT NOT NULL,
    written JSONB,
    edited JSONB,
    model TEXT NOT NULL DEFAULT '',
    refused INT NOT NULL DEFAULT 0,
    reason TEXT NOT NULL DEFAULT '',
    limit_until TIMESTAMPTZ,
    edited_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_interview_preps_job_language UNIQUE (customer_id, job_id, language),
    CONSTRAINT ck_interview_preps_status CHECK (status IN ('writing', 'ready', 'failed')),
    CONSTRAINT ck_interview_preps_language CHECK (language IN ('en', 'ro'))
);

ALTER TABLE interview_preps ENABLE ROW LEVEL SECURITY;
ALTER TABLE interview_preps FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_interview_preps ON interview_preps
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP POLICY tenant_isolation_interview_preps ON interview_preps;
ALTER TABLE interview_preps NO FORCE ROW LEVEL SECURITY;
ALTER TABLE interview_preps DISABLE ROW LEVEL SECURITY;
DROP TABLE interview_preps;
