-- Kiki v2 core schema. Applied once by the migrator under advisory lock.

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_e164      TEXT NOT NULL UNIQUE,
    display_name    TEXT NOT NULL DEFAULT '',
    role            TEXT NOT NULL DEFAULT 'user'
        CHECK (role IN ('user', 'owner')),
    status          TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('pending', 'active', 'paused', 'banned')),
    workspace_id    TEXT NOT NULL UNIQUE,
    daily_token_budget INT NOT NULL DEFAULT 200000,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    accepted_terms_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS users_status_idx ON users (status);

CREATE TABLE IF NOT EXISTS contacts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label           TEXT NOT NULL,
    phone_e164      TEXT NOT NULL,
    notes           TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, phone_e164),
    UNIQUE (user_id, label)
);

CREATE TABLE IF NOT EXISTS messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    direction       TEXT NOT NULL CHECK (direction IN ('in', 'out')),
    provider_msg_id TEXT,
    body            TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, provider_msg_id)
);

CREATE INDEX IF NOT EXISTS messages_user_recent_idx
    ON messages (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS working_notes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL DEFAULT 'open_task'
        CHECK (kind IN ('open_task', 'project', 'note')),
    content         TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'done', 'cancelled')),
    sort_order      INT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS working_notes_user_open_idx
    ON working_notes (user_id, status, sort_order)
    WHERE status = 'open';

-- Long-term facts / past work. Embedding dim matches common OpenAI/text-embedding-3-small (1536).
-- Adjust if the chosen embed model differs.
CREATE TABLE IF NOT EXISTS memories (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL DEFAULT 'fact'
        CHECK (kind IN ('fact', 'preference', 'past_work', 'contact_ctx')),
    content         TEXT NOT NULL,
    embedding       vector(1536),
    source          TEXT NOT NULL DEFAULT 'conversation',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS memories_user_kind_idx
    ON memories (user_id, kind, updated_at DESC);

CREATE INDEX IF NOT EXISTS memories_embedding_idx
    ON memories USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);

CREATE TABLE IF NOT EXISTS relay_slots (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sender_user_id  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recipient_phone TEXT NOT NULL,
    outbound_body   TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending_confirm'
        CHECK (status IN (
            'pending_confirm', 'scheduled', 'sent', 'awaiting_reply',
            'relayed', 'expired', 'cancelled'
        )),
    send_at         TIMESTAMPTZ,
    opened_at       TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS relay_slots_recipient_open_idx
    ON relay_slots (recipient_phone, status)
    WHERE status = 'awaiting_reply';

CREATE TABLE IF NOT EXISTS usage_daily (
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day             DATE NOT NULL,
    prompt_tokens   BIGINT NOT NULL DEFAULT 0,
    completion_tokens BIGINT NOT NULL DEFAULT 0,
    tool_loops      INT NOT NULL DEFAULT 0,
    messages_in     INT NOT NULL DEFAULT 0,
    messages_out    INT NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);

CREATE TABLE IF NOT EXISTS jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status          TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'done', 'failed', 'cancelled')),
    attempts        INT NOT NULL DEFAULT 0,
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS jobs_user_status_idx ON jobs (user_id, status, created_at);
