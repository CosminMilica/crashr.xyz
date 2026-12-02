-- +goose Up
-- A run is Claude's or the local model's: which one ran it, and a local run that found no model to answer.
ALTER TABLE runs ADD COLUMN provider TEXT NOT NULL DEFAULT 'claude';
ALTER TABLE runs ADD CONSTRAINT ck_runs_provider CHECK (provider IN ('claude', 'local'));
ALTER TABLE runs DROP CONSTRAINT ck_runs_outcome;
ALTER TABLE runs ADD CONSTRAINT ck_runs_outcome
    CHECK (outcome IN ('ok', 'no_token', 'login_needed', 'usage_limit', 'failed', 'local_unavailable'));

-- +goose Down
DELETE FROM runs WHERE provider <> 'claude' OR outcome = 'local_unavailable';
ALTER TABLE runs DROP CONSTRAINT ck_runs_outcome;
ALTER TABLE runs ADD CONSTRAINT ck_runs_outcome CHECK (outcome IN ('ok', 'no_token', 'login_needed', 'usage_limit', 'failed'));
ALTER TABLE runs DROP CONSTRAINT ck_runs_provider;
ALTER TABLE runs DROP COLUMN provider;
