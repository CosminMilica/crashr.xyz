-- +goose Up
-- The end of the last day to apply for an imported job, where its board states one (posturi.gov.ro): the job closes
-- when it passes, not when its board's list stops showing it. The posturi.gov.ro jobs read before it close 45 days after
-- they were posted, the window a county's first run reads back, unless a run reads them again.
ALTER TABLE jobs ADD COLUMN closes_at TIMESTAMPTZ;
UPDATE jobs SET closes_at = COALESCE(posted_at, created_at) + INTERVAL '45 days' WHERE source = 'import' AND origin = 'posturi-gov';
CREATE INDEX ix_jobs_closes_open ON jobs (closes_at) WHERE source = 'import' AND closed_at IS NULL AND closes_at IS NOT NULL;

-- +goose Down
DROP INDEX ix_jobs_closes_open;
ALTER TABLE jobs DROP COLUMN closes_at;
