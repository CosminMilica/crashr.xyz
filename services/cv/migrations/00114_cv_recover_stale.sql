-- +goose Up
-- The worker puts back the CV it was writing when it stops. cv_recover takes back only CVs left in writing or
-- checking longer than stale ago, so it never queues again a CV another live worker is writing.
DROP FUNCTION cv_recover(INT);

-- +goose StatementBegin
CREATE FUNCTION cv_recover(max_attempts INT, stale INTERVAL) RETURNS VOID
LANGUAGE sql SECURITY DEFINER SET search_path FROM CURRENT AS $$
    UPDATE cvs SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'queued' END, updated_at = NOW()
    WHERE status IN ('writing', 'checking') AND updated_at < NOW() - stale
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION cv_recover(INT, INTERVAL);

-- +goose StatementBegin
CREATE FUNCTION cv_recover(max_attempts INT) RETURNS VOID
LANGUAGE sql SECURITY DEFINER SET search_path FROM CURRENT AS $$
    UPDATE cvs SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'queued' END, updated_at = NOW()
    WHERE status IN ('writing', 'checking')
$$;
-- +goose StatementEnd
