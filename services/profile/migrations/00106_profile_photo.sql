-- +goose Up
-- The person's photo for CVs that include one: a small JPEG or PNG the web app resizes, and its type; NULL when none.
ALTER TABLE profiles ADD COLUMN photo BYTEA, ADD COLUMN photo_type TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE profiles DROP COLUMN photo, DROP COLUMN photo_type;
