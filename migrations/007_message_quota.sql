-- Message-based quota: 20 lifetime free messages (no daily reset),
-- paid credits are messages (KSh 100 = 50). token_credits.balance = paid messages.

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS free_messages_total INT NOT NULL DEFAULT 20,
  ADD COLUMN IF NOT EXISTS free_messages_used INT NOT NULL DEFAULT 0;

ALTER TABLE users
  DROP CONSTRAINT IF EXISTS users_free_messages_used_check;
ALTER TABLE users
  ADD CONSTRAINT users_free_messages_used_check
  CHECK (free_messages_used >= 0 AND free_messages_used <= free_messages_total);

ALTER TABLE token_credits
  ADD COLUMN IF NOT EXISTS pack_size INT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS pack_used INT NOT NULL DEFAULT 0;

-- Disable daily token free for DMs; groups stay unlimited (daily_token_budget < 0).
ALTER TABLE users ALTER COLUMN daily_token_budget SET DEFAULT 0;

UPDATE users
SET daily_token_budget = 0,
    updated_at = NOW()
WHERE daily_token_budget > 0
  AND phone_e164 NOT LIKE 'g:%';

-- Lifetime inbound messages count toward the one-time free allotment.
UPDATE users u
SET free_messages_used = LEAST(
      u.free_messages_total,
      COALESCE((
        SELECT COUNT(*)::INT FROM messages m
        WHERE m.user_id = u.id AND m.direction = 'in'
      ), 0)
    ),
    updated_at = NOW()
WHERE u.phone_e164 NOT LIKE 'g:%';

-- Old token balances are not 1:1 with messages — clear and re-grant goodwill in deploy.
UPDATE token_credits SET balance = 0, pack_size = 0, pack_used = 0, updated_at = NOW();
