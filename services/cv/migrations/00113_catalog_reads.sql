-- +goose Up
-- Each catalog job ad the background reader asked Claude to read, so its daily cap holds across restarts. Catalog jobs
-- belong to no person: like job_analyses, the table has no tenant.
CREATE TABLE catalog_reads (
    job_id UUID NOT NULL,
    read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    outcome TEXT NOT NULL,
    kept INT NOT NULL DEFAULT 0,
    dropped INT NOT NULL DEFAULT 0,
    CONSTRAINT ck_catalog_reads_outcome CHECK (outcome IN ('read', 'failed'))
);
CREATE INDEX ix_catalog_reads_read_at ON catalog_reads (read_at);

-- +goose Down
DROP TABLE catalog_reads;
