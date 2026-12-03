-- +goose Up
-- What happens after applying: contacted, interview, offer and closed, each with the time it was entered, how a
-- closed application ended (only with closed), how the employer made contact, and the person's own note.
ALTER TABLE applications
    ADD COLUMN contacted_at TIMESTAMPTZ,
    ADD COLUMN interview_at TIMESTAMPTZ,
    ADD COLUMN offer_at TIMESTAMPTZ,
    ADD COLUMN closed_at TIMESTAMPTZ,
    ADD COLUMN outcome TEXT,
    ADD COLUMN contact_channel TEXT,
    ADD COLUMN contact_note TEXT,
    ADD COLUMN note TEXT,
    DROP CONSTRAINT ck_applications_status,
    ADD CONSTRAINT ck_applications_status
        CHECK (status IN ('saved', 'cv_ready', 'applied', 'contacted', 'interview', 'offer', 'closed')),
    ADD CONSTRAINT ck_applications_outcome
        CHECK ((status = 'closed') = (outcome IS NOT NULL)
               AND (outcome IS NULL OR outcome IN ('accepted', 'declined', 'rejected', 'withdrew', 'no_reply'))),
    ADD CONSTRAINT ck_applications_contact_channel
        CHECK (contact_channel IS NULL OR contact_channel IN ('email', 'phone', 'linkedin', 'other'));

-- +goose Down
-- The owner sees every tenant's rows only while RLS is not forced.
ALTER TABLE applications NO FORCE ROW LEVEL SECURITY;
UPDATE applications SET status = 'applied' WHERE status NOT IN ('saved', 'cv_ready', 'applied');
ALTER TABLE applications FORCE ROW LEVEL SECURITY;
ALTER TABLE applications
    DROP CONSTRAINT ck_applications_contact_channel,
    DROP CONSTRAINT ck_applications_outcome,
    DROP CONSTRAINT ck_applications_status,
    ADD CONSTRAINT ck_applications_status CHECK (status IN ('saved', 'cv_ready', 'applied')),
    DROP COLUMN note,
    DROP COLUMN contact_note,
    DROP COLUMN contact_channel,
    DROP COLUMN outcome,
    DROP COLUMN closed_at,
    DROP COLUMN offer_at,
    DROP COLUMN interview_at,
    DROP COLUMN contacted_at;
