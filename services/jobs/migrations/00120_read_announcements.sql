-- +goose Up
-- A public-sector job's requirements are read from the announcement it attaches, not only from its page. The
-- posturi.gov.ro counties read back their whole window again and their open jobs are read again (read_at), so the jobs
-- kept before get their announcement too.
DELETE FROM board_backfills WHERE platform = 'posturi-gov';
UPDATE jobs SET read_at = NULL WHERE source = 'import' AND origin = 'posturi-gov' AND closed_at IS NULL;

-- +goose Down
SELECT 1;
