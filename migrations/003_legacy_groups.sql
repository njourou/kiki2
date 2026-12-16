-- Kiki1 WhatsApp groups (allowlisted) — prompts + prefs only, no full chat history.

CREATE TABLE IF NOT EXISTS legacy_groups (
    group_jid           TEXT PRIMARY KEY,
    slug                TEXT NOT NULL UNIQUE,
    display_name        TEXT NOT NULL DEFAULT '',
    prompt_text         TEXT NOT NULL DEFAULT '',
    memory_text         TEXT NOT NULL DEFAULT '',
    source              TEXT NOT NULL DEFAULT 'v1',
    imported_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    fresh_start_ack_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS legacy_groups_slug_idx ON legacy_groups (slug);
