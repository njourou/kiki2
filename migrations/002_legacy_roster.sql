-- Kiki1 → Kiki2 phone roster for one-time fresh-start acknowledgements.
-- No notes, memories, or chat history are imported here.

CREATE TABLE IF NOT EXISTS legacy_roster (
    phone_e164          TEXT PRIMARY KEY,
    legacy_name         TEXT NOT NULL DEFAULT '',
    legacy_username     TEXT NOT NULL DEFAULT '',
    source              TEXT NOT NULL DEFAULT 'v1',
    imported_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    fresh_start_ack_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS legacy_roster_pending_ack_idx
    ON legacy_roster (phone_e164)
    WHERE fresh_start_ack_at IS NULL;
