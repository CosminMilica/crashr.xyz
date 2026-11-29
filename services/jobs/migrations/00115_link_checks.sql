-- +goose Up
-- checked_at is when the importer last opened the link of a job a person added; null until it has. The importer runs
-- without a tenant, so these two functions, owned by the migration's owner, are the only queries that reach people's
-- added jobs: jobs_unchecked lists the links due for a check, oldest first, and jobs_checked records a check and closes
-- the job when its link is gone.
ALTER TABLE jobs ADD COLUMN checked_at TIMESTAMPTZ;
CREATE INDEX ix_jobs_links_open ON jobs (COALESCE(checked_at, created_at))
    WHERE customer_id IS NOT NULL AND source = 'link' AND closed_at IS NULL;

-- +goose StatementBegin
CREATE FUNCTION jobs_unchecked(due TIMESTAMPTZ, most INT) RETURNS TABLE (id UUID, url TEXT)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path FROM CURRENT AS $$
    SELECT j.id, j.url FROM jobs j
    WHERE j.customer_id IS NOT NULL AND j.source = 'link' AND j.closed_at IS NULL AND j.url <> ''
      AND COALESCE(j.checked_at, j.created_at) < due
    ORDER BY COALESCE(j.checked_at, j.created_at), j.id
    LIMIT most
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION jobs_checked(job UUID, gone BOOLEAN) RETURNS VOID
LANGUAGE sql SECURITY DEFINER SET search_path FROM CURRENT AS $$
    UPDATE jobs SET checked_at = NOW(), closed_at = CASE WHEN gone THEN NOW() ELSE closed_at END
    WHERE id = job AND customer_id IS NOT NULL AND source = 'link'
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION jobs_checked(UUID, BOOLEAN);
DROP FUNCTION jobs_unchecked(TIMESTAMPTZ, INT);
DROP INDEX ix_jobs_links_open;
ALTER TABLE jobs DROP COLUMN checked_at;
