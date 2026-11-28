-- +goose Up
-- A digest of an imported job's ad as the importer last read it: when the ad changes, Claude's analysis of the old
-- ad no longer holds, so the job's requirements come from the rules again. NULL until the next import reads the ad.
ALTER TABLE jobs ADD COLUMN ad_hash TEXT;

-- +goose Down
ALTER TABLE jobs DROP COLUMN ad_hash;
