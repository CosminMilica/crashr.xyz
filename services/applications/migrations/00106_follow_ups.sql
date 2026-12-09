-- +goose Up
-- The follow-ups sent on an application; they go with it when it is deleted. Same tenant policy as 00101.
CREATE TABLE follow_ups (
    customer_id UUID NOT NULL,
    subject TEXT NOT NULL,
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL,
    channel TEXT NOT NULL,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, id),
    CONSTRAINT fk_follow_ups_application FOREIGN KEY (customer_id, job_id)
        REFERENCES applications (customer_id, job_id) ON DELETE CASCADE,
    CONSTRAINT ck_follow_ups_channel CHECK (channel IN ('email', 'linkedin', 'phone', 'other'))
);

CREATE INDEX ix_follow_ups_tenant_job_sent ON follow_ups (customer_id, job_id, sent_at);

ALTER TABLE follow_ups ENABLE ROW LEVEL SECURITY;
ALTER TABLE follow_ups FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_follow_ups ON follow_ups
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- The day the person picked to follow up, in place of the computed one.
ALTER TABLE applications ADD COLUMN remind_on DATE;

-- +goose Down
ALTER TABLE applications DROP COLUMN remind_on;
DROP TABLE follow_ups;
