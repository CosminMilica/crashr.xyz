-- +goose Up
-- The embedding of a role a person wants, by the local embed model, so their match scores keep how close each ad reads
-- to their roles after the service restarts or while the model is down (docs/plans/2026-12-02-local-llm.md, phase 3).
-- A role's vector is the person's alone.
CREATE TABLE role_embeddings (
    customer_id UUID NOT NULL,
    role TEXT NOT NULL,
    model TEXT NOT NULL,
    vector REAL[] NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, model, role)
);

ALTER TABLE role_embeddings ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_embeddings FORCE ROW LEVEL SECURITY;
CREATE POLICY role_embeddings_read ON role_embeddings FOR SELECT
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY role_embeddings_add ON role_embeddings FOR INSERT
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY role_embeddings_change ON role_embeddings FOR UPDATE
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE role_embeddings;
