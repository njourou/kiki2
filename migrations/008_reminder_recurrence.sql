-- Recurring WhatsApp reminders (daily / weekly). Empty string = one-shot.

ALTER TABLE reminders
    ADD COLUMN IF NOT EXISTS recurrence TEXT NOT NULL DEFAULT '';

ALTER TABLE reminders
    DROP CONSTRAINT IF EXISTS reminders_recurrence_check;

ALTER TABLE reminders
    ADD CONSTRAINT reminders_recurrence_check
    CHECK (recurrence IN ('', 'daily', 'weekly'));
