-- +goose Up
-- When the person last edited the tailored CV by hand; NULL for a CV as it was written.
ALTER TABLE cvs ADD COLUMN edited_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE cvs DROP COLUMN edited_at;
