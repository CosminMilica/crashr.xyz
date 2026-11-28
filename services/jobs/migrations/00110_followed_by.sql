-- +goose Up
-- The tenant who first followed a board, so a person can follow only so many (docs/api/jobs.md). NULL for the boards
-- followed before.
ALTER TABLE followed_boards ADD COLUMN customer_id UUID;
CREATE INDEX ix_followed_boards_customer ON followed_boards (customer_id);

-- +goose Down
DROP INDEX ix_followed_boards_customer;
ALTER TABLE followed_boards DROP COLUMN customer_id;
