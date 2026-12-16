#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a
URL="${DATABASE_URL:-${KIKI2_DATABASE_URL:-}}"
if [ -z "$URL" ]; then
  echo "NO_DATABASE_URL" >&2
  exit 1
fi
if ! command -v psql >/dev/null; then
  echo "NO_PSQL" >&2
  exit 1
fi

echo "BEFORE:"
psql "$URL" -c "SELECT phone_e164, workspace_id, daily_token_budget,
  (SELECT COALESCE(SUM(prompt_tokens+completion_tokens),0) FROM usage_daily u
   WHERE u.user_id=users.id AND day=(CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Nairobi')::date) AS used_today
FROM users WHERE phone_e164 LIKE '%725548525%' OR workspace_id='u_254725548525';"

psql "$URL" -v ON_ERROR_STOP=1 <<'SQL'
UPDATE users
SET daily_token_budget = -1, updated_at = NOW()
WHERE phone_e164 LIKE '%725548525%' OR workspace_id = 'u_254725548525';

DELETE FROM usage_daily
WHERE user_id IN (
  SELECT id FROM users
  WHERE phone_e164 LIKE '%725548525%' OR workspace_id = 'u_254725548525'
)
AND day = (CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Nairobi')::date;
SQL

echo "AFTER:"
psql "$URL" -c "SELECT phone_e164, workspace_id, daily_token_budget,
  (SELECT COALESCE(SUM(prompt_tokens+completion_tokens),0) FROM usage_daily u
   WHERE u.user_id=users.id AND day=(CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Nairobi')::date) AS used_today
FROM users WHERE phone_e164 LIKE '%725548525%' OR workspace_id='u_254725548525';"
echo OK
