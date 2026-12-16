#!/bin/bash
set -euo pipefail
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
echo "outbox=$(redis-cli -n "${KIKI2_REDIS_DB:-9}" llen kiki2:outbox)"
echo "sent_log=$(redis-cli -n "${KIKI2_REDIS_DB:-9}" llen kiki2:sent)"
redis-cli -n "${KIKI2_REDIS_DB:-9}" lrange kiki2:sent 0 1
psql "$DATABASE_URL" -c "select count(*) as memories from memories where content like '%OUTREACH 2026-12-08%';"
psql "$DATABASE_URL" -c "select count(*) as notes from working_notes where content like '%Nairobi water rationing%' and status='open';"
psql "$DATABASE_URL" -c "select count(*) as msgs from messages where provider_msg_id like 'broadcast-water-%';"
ls -la /srv/kiki2/shared/docs/
journalctl -u kiki2-gateway --since '3 min ago' --no-pager | grep -iE 'outbound|wacloud|undeliver|window|flag' | tail -40
curl -sS http://127.0.0.1:8090/wacloud/status 2>/dev/null | head -c 800 || true
echo
