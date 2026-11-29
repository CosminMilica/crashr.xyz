-- +goose Up
-- The match score the person saw when they saved or skipped a job, and the version of the formula that gave it
-- (SCORE_VERSION in apps/frontend/src/features/jobs/match.ts), so scores of later formulas do not mix with it. Both
-- or neither; the pairing is an equality because a CHECK that comes out NULL passes.
ALTER TABLE applications ADD COLUMN score SMALLINT, ADD COLUMN score_version SMALLINT,
    ADD CONSTRAINT ck_applications_score CHECK ((score IS NULL) = (score_version IS NULL)
                                                AND (score IS NULL OR score BETWEEN 0 AND 100) AND (score_version IS NULL OR score_version > 0));
ALTER TABLE skips ADD COLUMN score SMALLINT, ADD COLUMN score_version SMALLINT,
    ADD CONSTRAINT ck_skips_score CHECK ((score IS NULL) = (score_version IS NULL)
                                         AND (score IS NULL OR score BETWEEN 0 AND 100) AND (score_version IS NULL OR score_version > 0));

-- +goose Down
ALTER TABLE skips DROP CONSTRAINT ck_skips_score, DROP COLUMN score_version, DROP COLUMN score;
ALTER TABLE applications DROP CONSTRAINT ck_applications_score, DROP COLUMN score_version, DROP COLUMN score;
