-- Timed WhatsApp reminders (kiki2-native — not Hermes cron).

CREATE TABLE IF NOT EXISTS reminders (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    phone_e164  TEXT NOT NULL,
    body        TEXT NOT NULL,
    fire_at     TIMESTAMPTZ NOT NULL,
    timezone    TEXT NOT NULL DEFAULT 'Africa/Nairobi',
    status      TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'fired', 'cancelled')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    fired_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS reminders_due_idx
    ON reminders (fire_at)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS reminders_user_pending_idx
    ON reminders (user_id, fire_at)
    WHERE status = 'pending';
