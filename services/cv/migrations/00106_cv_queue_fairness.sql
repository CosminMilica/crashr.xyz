-- +goose Up
-- A person has at most a few CVs waiting (queued, writing or checking): ix_cvs_pending finds them. The worker takes
-- turns between people: the oldest queued CV of the person whose last CV it took longest ago (claimed_at), and only
-- then one of a person it is already writing for.
ALTER TABLE cvs ADD COLUMN claimed_at TIMESTAMPTZ;
CREATE INDEX ix_cvs_pending ON cvs (customer_id, job_id) WHERE status IN ('queued', 'writing', 'checking');
CREATE INDEX ix_cvs_tenant_claimed ON cvs (customer_id, claimed_at DESC) WHERE claimed_at IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cv_claim()
RETURNS TABLE (id UUID, customer_id UUID, request JSONB, profile_snapshot JSONB, job_snapshot JSONB, created_at TIMESTAMPTZ)
LANGUAGE sql SECURITY DEFINER SET search_path FROM CURRENT AS $$
    UPDATE cvs SET status = 'writing', attempts = cvs.attempts + 1, claimed_at = NOW(), updated_at = NOW()
    WHERE cvs.id = (
        SELECT queued.id FROM cvs queued WHERE queued.status = 'queued'
        ORDER BY EXISTS (SELECT 1 FROM cvs busy WHERE busy.customer_id = queued.customer_id AND busy.status IN ('writing', 'checking')),
                 (SELECT max(taken.claimed_at) FROM cvs taken WHERE taken.customer_id = queued.customer_id) NULLS FIRST,
                 queued.created_at, queued.id
        LIMIT 1 FOR UPDATE OF queued SKIP LOCKED)
    RETURNING cvs.id, cvs.customer_id, cvs.request, cvs.profile_snapshot, cvs.job_snapshot, cvs.created_at
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cv_claim()
RETURNS TABLE (id UUID, customer_id UUID, request JSONB, profile_snapshot JSONB, job_snapshot JSONB, created_at TIMESTAMPTZ)
LANGUAGE sql SECURITY DEFINER SET search_path FROM CURRENT AS $$
    UPDATE cvs SET status = 'writing', attempts = cvs.attempts + 1, updated_at = NOW()
    WHERE cvs.id = (SELECT queued.id FROM cvs queued WHERE queued.status = 'queued'
                    ORDER BY queued.created_at, queued.id LIMIT 1 FOR UPDATE SKIP LOCKED)
    RETURNING cvs.id, cvs.customer_id, cvs.request, cvs.profile_snapshot, cvs.job_snapshot, cvs.created_at
$$;
-- +goose StatementEnd
DROP INDEX ix_cvs_tenant_claimed;
DROP INDEX ix_cvs_pending;
ALTER TABLE cvs DROP COLUMN claimed_at;
