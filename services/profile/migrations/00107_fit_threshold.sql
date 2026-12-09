-- +goose Up
-- The person's own bar on the fit score (1.0 to 5.0): a job under it is suggested for a skip.
ALTER TABLE profiles ADD COLUMN fit_threshold NUMERIC(2,1) NOT NULL DEFAULT 4.0,
    ADD CONSTRAINT ck_profiles_fit_threshold CHECK (fit_threshold BETWEEN 1.0 AND 5.0);

-- +goose Down
ALTER TABLE profiles DROP CONSTRAINT ck_profiles_fit_threshold, DROP COLUMN fit_threshold;
