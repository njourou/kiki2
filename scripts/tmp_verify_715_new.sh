#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
journalctl -u kiki2-gateway --since '3 min ago' --no-pager | grep -iE '715576095|UNDELIVERED|promo-ok' | tail -20
curl -sS http://127.0.0.1:8090/v1/wacloud/status > /tmp/wastatus.json
python3 - <<'PY'
import json
d=json.load(open('/tmp/wastatus.json'))
print('outbound_ok', (d.get('counters') or {}).get('outbound_ok'))
for u in (d.get('recent_undelivered') or [])[:8]:
    print('undelivered', u.get('phone'), u.get('reason'), u.get('msg_id'))
PY
redis-cli -n "${KIKI2_REDIS_DB:-9}" lrange kiki2:sent 0 8 | python3 -c '
import sys,json
for line in sys.stdin:
  line=line.strip()
  if not line: continue
  d=json.loads(line)
  if "715576095" in str(d.get("phone","")) or "promo" in str(d.get("id","")):
    print(d.get("id"), d.get("line"), (d.get("body") or "")[:80])
'
psql "$DATABASE_URL" -c "select phone_e164, daily_token_budget, free_messages_total, free_messages_used from users where phone_e164='+254715576095';"
psql "$DATABASE_URL" -c "select state from recharge_sessions where user_id=(select id from users where phone_e164='+254715576095');"
