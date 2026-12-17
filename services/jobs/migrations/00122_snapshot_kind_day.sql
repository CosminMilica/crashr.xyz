-- +goose NO TRANSACTION
-- +goose Up
-- GET /insights reads job_snapshots by kind over a window of days; the primary key starts with the day.
CREATE INDEX CONCURRENTLY IF NOT EXISTS ix_job_snapshots_kind_day ON job_snapshots (kind, day);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS ix_job_snapshots_kind_day;
