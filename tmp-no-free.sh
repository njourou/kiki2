#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")

echo "=== before ==="
psql "$DBURL" -c "SELECT daily_token_budget, count(*) FROM users GROUP BY 1 ORDER BY 1;"

# Remove free daily for all personal users (keep groups unlimited at -1).
# budget 0 = credits-only.
psql "$DBURL" -v ON_ERROR_STOP=1 <<'SQL'
ALTER TABLE users ALTER COLUMN daily_token_budget SET DEFAULT 0;

UPDATE users
SET daily_token_budget = 0, updated_at = NOW()
WHERE phone_e164 NOT LIKE 'g:%'
  AND daily_token_budget > 0;

-- clear today's usage counters (free-bucket accounting no longer applies)
DELETE FROM usage_daily
WHERE day = (CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Nairobi')::date
  AND user_id IN (SELECT id FROM users WHERE phone_e164 NOT LIKE 'g:%');
SQL

echo "=== after ==="
psql "$DBURL" -c "SELECT daily_token_budget, count(*) FROM users GROUP BY 1 ORDER BY 1;"
psql "$DBURL" -c "SELECT phone_e164, display_name, daily_token_budget FROM users WHERE phone_e164 IN ('+254796225259','+254725548525','+254725090695') OR phone_e164 LIKE 'g:%120363430205015932%' ORDER BY phone_e164;"
echo OK
