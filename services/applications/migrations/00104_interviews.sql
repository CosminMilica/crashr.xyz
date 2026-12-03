-- +goose Up
-- The interviews of an application; they go with it when it is deleted. Same tenant policy as 00101.
CREATE TABLE interviews (
    customer_id UUID NOT NULL,
    subject TEXT NOT NULL,
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL,
    round TEXT NOT NULL,
    format TEXT NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    minutes SMALLINT NOT NULL,
    place TEXT,
    with_whom TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, id),
    CONSTRAINT fk_interviews_application FOREIGN KEY (customer_id, job_id)
        REFERENCES applications (customer_id, job_id) ON DELETE CASCADE,
    CONSTRAINT ck_interviews_round CHECK (round IN ('hr', 'technical', 'manager', 'final', 'other')),
    CONSTRAINT ck_interviews_format CHECK (format IN ('video', 'phone', 'onsite')),
    CONSTRAINT ck_interviews_minutes CHECK (minutes BETWEEN 5 AND 600)
);

CREATE INDEX ix_interviews_tenant_job_starts ON interviews (customer_id, job_id, starts_at);

ALTER TABLE interviews ENABLE ROW LEVEL SECURITY;
ALTER TABLE interviews FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_interviews ON interviews
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE interviews;
