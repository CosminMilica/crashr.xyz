-- +goose Up
-- The boards whose list was read back over its whole window once (a posturi.gov.ro county's last 45 days); later runs
-- read today and yesterday. Shared like followed_boards: no tenant column and no row-level security.
CREATE TABLE board_backfills (
    platform TEXT NOT NULL,
    board TEXT NOT NULL,
    done_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (platform, board)
);

-- +goose Down
DROP TABLE board_backfills;
