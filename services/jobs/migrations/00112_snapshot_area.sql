-- +goose Up
-- Skill rows per area too, so each position has its own skill trend; area '' counts every catalog job.
ALTER TABLE job_snapshots ADD COLUMN area TEXT NOT NULL DEFAULT '';
ALTER TABLE job_snapshots DROP CONSTRAINT job_snapshots_pkey;
ALTER TABLE job_snapshots ADD PRIMARY KEY (day, kind, area, name);

-- +goose Down
DELETE FROM job_snapshots WHERE area <> '';
ALTER TABLE job_snapshots DROP CONSTRAINT job_snapshots_pkey;
ALTER TABLE job_snapshots ADD PRIMARY KEY (day, kind, name);
ALTER TABLE job_snapshots DROP COLUMN area;
