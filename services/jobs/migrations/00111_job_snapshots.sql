-- +goose Up
-- Daily counts of the open catalog jobs, overall, per area and per skill, for GET /insights (docs/api/jobs.md). The
-- importer writes the day's rows; like followed_boards, the table is shared and has no tenant.
CREATE TABLE job_snapshots (
    day DATE NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('all', 'area', 'skill')),
    name TEXT NOT NULL,
    open INT NOT NULL,
    new INT NOT NULL,
    closed INT NOT NULL,
    PRIMARY KEY (day, kind, name)
);

-- +goose Down
DROP TABLE job_snapshots;
