-- +goose Up
-- Whether the profile page asks Claude for questions that would make every CV stronger; the person can turn it off.
ALTER TABLE profiles ADD COLUMN ask_profile_questions BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE profiles DROP COLUMN ask_profile_questions;
