#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a
URL="${DATABASE_URL:-${KIKI2_DATABASE_URL:-}}"

echo "=== SCHEMA messages/notes ==="
psql "$URL" -c "\dt" | head -60
psql "$URL" -c "\d messages" 2>/dev/null | head -40 || true

PHYLL_UID=$(psql "$URL" -Atc "SELECT id::text FROM users WHERE phone_e164='+254725548525' LIMIT 1")
echo "PHYLL_UID=$PHYLL_UID"

echo "=== RECENT MESSAGES (last 40) ==="
psql "$URL" -c "SELECT created_at AT TIME ZONE 'Africa/Nairobi' AS ts, direction, left(regexp_replace(body, E'[\\n\\r]+', ' | ', 'g'), 320) AS body FROM messages WHERE user_id='$PHYLL_UID'::uuid ORDER BY created_at DESC LIMIT 40;"

echo "=== MEMORY TABLES ==="
psql "$URL" -Atc "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY 1;"

echo "=== NOTES / MEMORIES mentioning deny phrases ==="
for t in working_notes memories long_term_memories user_memories notes; do
  if psql "$URL" -Atc "SELECT to_regclass('public.$t')" | grep -q "$t"; then
    echo "-- $t --"
    psql "$URL" -c "SELECT * FROM $t WHERE user_id='$PHYLL_UID'::uuid ORDER BY 1 DESC LIMIT 5;" 2>/dev/null | head -50 || true
  fi
done

echo "=== WORKSPACE text hits ==="
grep -RniE 'unhook|not attached|no publishing|no working route|cannot post|can.t publish|session has no|upload is yours|no route' \
  /srv/kiki2/workspaces/u_254725548525/ 2>/dev/null | grep -vE 'inbox/|docs/.*poster|\.jpg|\.png' | head -50 || true

echo "=== shop skill ==="
sed -n '1,80p' /srv/kiki2/workspaces/u_254725548525/skills/phyll-shop/SKILL.md 2>/dev/null || true
sed -n '1,40p' /srv/kiki2/workspaces/u_254725548525/docs/REPOS.md 2>/dev/null || true

echo "=== journal worker last social-ish ==="
journalctl -u kiki2-worker --since '12 hours ago' --no-pager 2>/dev/null | grep -iE 'phyll|composio|run_action|connection|725548525|u_254725548525' | tail -100 || true

echo "=== hermes logs ==="
ls /srv/kiki2/.hermes/logs 2>/dev/null | tail -20 || true
find /srv/kiki2/var /srv/kiki2/.hermes -name '*.log' 2>/dev/null | head -30
