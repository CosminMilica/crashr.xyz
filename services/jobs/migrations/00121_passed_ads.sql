-- +goose Up
-- The public-sector jobs (posturi.gov.ro, BNR) whose announcement named none of the domains, by each key their board
-- lists them under, with a digest of how the list showed them: they are not read again for 30 days while the list shows
-- them the same way, across restarts. Shared like board_backfills: no tenant column and no row-level security.
CREATE TABLE passed_ads (
    origin TEXT NOT NULL,
    board TEXT NOT NULL,
    external_id TEXT NOT NULL,
    listing TEXT NOT NULL,
    passed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (origin, board, external_id)
);

-- +goose Down
DROP TABLE passed_ads;
