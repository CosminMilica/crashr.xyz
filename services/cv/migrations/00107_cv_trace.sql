-- +goose Up
-- Every step of a CV the v2 pipeline wrote (internal/pipeline), kept to see which step went wrong; NULL otherwise.
ALTER TABLE cvs ADD COLUMN trace JSONB;

-- +goose Down
ALTER TABLE cvs DROP COLUMN trace;
