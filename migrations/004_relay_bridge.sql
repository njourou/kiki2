-- Enrich relay_slots for Ayuma-style "text my driver" bridge.

ALTER TABLE relay_slots
    ADD COLUMN IF NOT EXISTS contact_label TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS preview_token TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS sender_phone TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS reply_body TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS relay_slots_preview_token_uidx
    ON relay_slots (preview_token)
    WHERE preview_token <> '' AND status = 'pending_confirm';

CREATE INDEX IF NOT EXISTS relay_slots_sender_idx
    ON relay_slots (sender_user_id, created_at DESC);
