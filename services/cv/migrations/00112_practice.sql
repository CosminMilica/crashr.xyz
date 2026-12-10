-- +goose Up
-- A mock interview over one round's prep: its questions, the person's answers with their feedback, and where it is.
CREATE TABLE practice_sessions (
    id UUID PRIMARY KEY,
    customer_id UUID NOT NULL,
    subject TEXT NOT NULL,
    job_id UUID NOT NULL,
    round TEXT NOT NULL,
    language TEXT NOT NULL,
    status TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    current INT NOT NULL DEFAULT 0,
    questions JSONB NOT NULL,
    answers JSONB NOT NULL DEFAULT '[]',
    last_seq INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_practice_sessions_status CHECK (status IN ('asking', 'thinking', 'feedback', 'failed', 'done')),
    CONSTRAINT ck_practice_sessions_round CHECK (round IN ('hr', 'technical', 'manager', 'final', 'other')),
    CONSTRAINT ck_practice_sessions_language CHECK (language IN ('en', 'ro'))
);
CREATE INDEX ix_practice_sessions_latest ON practice_sessions (customer_id, job_id, language, round, created_at DESC);

ALTER TABLE practice_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE practice_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_practice_sessions ON practice_sessions
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- The A2UI v1.0 messages that draw a session's surface, in order.
CREATE TABLE practice_messages (
    session_id UUID NOT NULL REFERENCES practice_sessions (id) ON DELETE CASCADE,
    customer_id UUID NOT NULL,
    seq INT NOT NULL,
    message JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (session_id, seq)
);

ALTER TABLE practice_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE practice_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_practice_messages ON practice_messages
    USING (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (customer_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

-- +goose Down
DROP TABLE practice_messages;
DROP TABLE practice_sessions;
