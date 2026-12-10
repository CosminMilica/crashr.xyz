-- +goose Up
-- One interview prep per round of an application; the preps written before rounds are the 'other' round.
ALTER TABLE interview_preps ADD COLUMN round TEXT NOT NULL DEFAULT 'other';
ALTER TABLE interview_preps ADD CONSTRAINT ck_interview_preps_round CHECK (round IN ('hr', 'technical', 'manager', 'final', 'other'));
ALTER TABLE interview_preps DROP CONSTRAINT uq_interview_preps_job_language;
ALTER TABLE interview_preps ADD CONSTRAINT uq_interview_preps_job_language_round UNIQUE (customer_id, job_id, language, round);

-- A person's STAR stories, written once per language from the profile and reused by every prep. sources holds the
-- text of each fact a story cites, so a changed profile is noticed.
CREATE TABLE stories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL,
    language TEXT NOT NULL,
    title TEXT NOT NULL,
    owner TEXT NOT NULL DEFAULT '',
    about TEXT NOT NULL DEFAULT '',
    from_entry TEXT NOT NULL DEFAULT '',
    situation TEXT NOT NULL,
    task TEXT NOT NULL,
    action TEXT NOT NULL,
    result TEXT NOT NULL,
    reflection TEXT NOT NULL DEFAULT '',
    topics TEXT[] NOT NULL DEFAULT '{}',
    facts TEXT[] NOT NULL DEFAULT '{}',
    sources JSONB NOT NULL DEFAULT '{}',
    position INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'ok',
    edited_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_stories_status CHECK (status IN ('ok', 'rewrite')),
    CONSTRAINT ck_stories_language CHECK (language IN ('en', 'ro'))
);
CREATE INDEX ix_stories_tenant_language ON stories (customer_id, language);

ALTER TABLE stories ENABLE ROW LEVEL SECURITY;
ALTER TABLE stories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_stories ON stories
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- How writing a person's story bank in one language went.
CREATE TABLE story_banks (
    customer_id UUID NOT NULL,
    language TEXT NOT NULL,
    status TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    limit_until TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (customer_id, language),
    CONSTRAINT ck_story_banks_status CHECK (status IN ('writing', 'ready', 'failed')),
    CONSTRAINT ck_story_banks_language CHECK (language IN ('en', 'ro'))
);

ALTER TABLE story_banks ENABLE ROW LEVEL SECURITY;
ALTER TABLE story_banks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_story_banks ON story_banks
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- Sentences a person said they cannot defend: never written for them again.
CREATE TABLE refused_claims (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL,
    text TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_refused_claims_text ON refused_claims (customer_id, lower(text));

ALTER TABLE refused_claims ENABLE ROW LEVEL SECURITY;
ALTER TABLE refused_claims FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_refused_claims ON refused_claims
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE refused_claims;
DROP TABLE story_banks;
DROP TABLE stories;
ALTER TABLE interview_preps NO FORCE ROW LEVEL SECURITY;
DELETE FROM interview_preps WHERE round <> 'other';
ALTER TABLE interview_preps FORCE ROW LEVEL SECURITY;
ALTER TABLE interview_preps DROP CONSTRAINT uq_interview_preps_job_language_round;
ALTER TABLE interview_preps ADD CONSTRAINT uq_interview_preps_job_language UNIQUE (customer_id, job_id, language);
ALTER TABLE interview_preps DROP CONSTRAINT ck_interview_preps_round;
ALTER TABLE interview_preps DROP COLUMN round;
