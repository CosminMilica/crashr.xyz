-- +goose Up
-- The embedding of a job's ad, by the local embed model: what the match score reads to see how close a job is to the
-- roles a person wants (docs/plans/2026-12-02-local-llm.md, phase 3). ad_hash is the job's ad_hash when the vector was
-- made, so a job whose ad changed is embedded again. A catalog job's vector (customer_id NULL) is the same for
-- everyone and is shared; a person's added job has theirs alone. Any request may write a catalog vector, as any may
-- change a catalog job's analysis (00107): it is derived from the ad, not from the person.
CREATE TABLE job_embeddings (
    job_id UUID NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    customer_id UUID,
    ad_hash TEXT,
    vector REAL[] NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (job_id, model)
);

ALTER TABLE job_embeddings ENABLE ROW LEVEL SECURITY;
ALTER TABLE job_embeddings FORCE ROW LEVEL SECURITY;
CREATE POLICY job_embeddings_read ON job_embeddings FOR SELECT
    USING (customer_id IS NULL OR customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY job_embeddings_add ON job_embeddings FOR INSERT
    WITH CHECK (customer_id IS NULL OR customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY job_embeddings_change ON job_embeddings FOR UPDATE
    USING (customer_id IS NULL OR customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id IS NULL OR customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE job_embeddings;
