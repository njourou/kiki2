#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")

echo "=== before ==="
psql "$DBURL" -c "SELECT daily_token_budget, count(*) FROM users GROUP BY 1 ORDER BY 1;"

psql "$DBURL" -v ON_ERROR_STOP=1 <<'SQL'
ALTER TABLE users ALTER COLUMN daily_token_budget SET DEFAULT 200000;

-- restore free daily for personal users zeroed earlier; keep Phyll credits-only; groups stay -1
UPDATE users
SET daily_token_budget = 200000, updated_at = NOW()
WHERE phone_e164 NOT LIKE 'g:%'
  AND phone_e164 <> '+254725548525'
  AND daily_token_budget = 0;
SQL

echo "=== after ==="
psql "$DBURL" -c "SELECT daily_token_budget, count(*) FROM users GROUP BY 1 ORDER BY 1;"
psql "$DBURL" -c "SELECT phone_e164, display_name, daily_token_budget FROM users WHERE phone_e164 IN ('+254796225259','+254725548525','+254725090695') ORDER BY phone_e164;"
echo OK
