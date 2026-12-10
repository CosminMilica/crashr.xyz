-- +goose Up
-- When the CV service last tried to read the requirements of a catalog job whose ad the rules could not read.
ALTER TABLE jobs ADD COLUMN read_tried_at TIMESTAMPTZ;

CREATE INDEX ix_jobs_unread ON jobs (posted_at DESC NULLS LAST, created_at DESC)
    WHERE customer_id IS NULL AND closed_at IS NULL AND requirements_from = 'rules'
      AND must_have = '{}' AND nice_to_have = '{}';

-- +goose Down
DROP INDEX ix_jobs_unread;
ALTER TABLE jobs DROP COLUMN read_tried_at;
