-- +goose Up
-- A batch is the job links a person pasted at once, read in the background one row per link. A person keeps at most
-- their latest batch. The worker resumes after a restart without a tenant, so link_batches_recover, owned by the
-- migration's owner, is the only query that sees every tenant's batches: it puts the links left reading back in the
-- queue and names the unfinished batches, which the worker then reads bound to each tenant.
CREATE TABLE link_batches (
    customer_id UUID NOT NULL,
    subject TEXT NOT NULL,
    id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    PRIMARY KEY (customer_id, id)
);

CREATE TABLE batch_links (
    customer_id UUID NOT NULL,
    batch_id UUID NOT NULL,
    position INT NOT NULL,
    url TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'reading', 'added', 'exists', 'failed')),
    reason TEXT,
    job_id UUID,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, batch_id, position),
    FOREIGN KEY (customer_id, batch_id) REFERENCES link_batches (customer_id, id) ON DELETE CASCADE
);
CREATE INDEX ix_batch_links_unfinished ON batch_links (customer_id, batch_id) WHERE status IN ('queued', 'reading');
-- A job's link without its #fragment or trailing slashes, as a batch compares links.
CREATE INDEX ix_jobs_link ON jobs (rtrim(split_part(url, '#', 1), '/'));

ALTER TABLE link_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE link_batches FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_link_batches ON link_batches
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

ALTER TABLE batch_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE batch_links FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_batch_links ON batch_links
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose StatementBegin
CREATE FUNCTION link_batches_recover() RETURNS TABLE (customer_id UUID, subject TEXT, id UUID)
LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
BEGIN
    UPDATE batch_links SET status = 'queued', updated_at = NOW() WHERE batch_links.status = 'reading';
    RETURN QUERY SELECT b.customer_id, b.subject, b.id FROM link_batches b
        WHERE EXISTS (SELECT 1 FROM batch_links l WHERE l.customer_id = b.customer_id AND l.batch_id = b.id
                      AND l.status = 'queued')
        ORDER BY b.created_at, b.id;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION link_batches_recover();
DROP INDEX ix_jobs_link;
DROP TABLE batch_links;
DROP TABLE link_batches;
